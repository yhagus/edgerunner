package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"edgerunner/internal/telemetry"
)

const (
	testRunTask = "test_run:execute"
	// testRunQueue has its own workers, so long runs never delay other jobs.
	testRunQueue = "test-runs"
	// testRunRetries is as good as unlimited. A task fails only before its run
	// has started, while PostgreSQL or Redis cannot be reached.
	testRunRetries = 10_000
	// testRunRetryDelay lets another worker take over from a stopping one.
	testRunRetryDelay = 5 * time.Second
	// testRunShutdownTimeout is how long a stopping worker waits for its runs
	// to remove their runners and record their end.
	testRunShutdownTimeout = 10 * time.Second
)

// TestRunQueue queues Test Runs.
type TestRunQueue struct {
	client  *asynq.Client
	timeout time.Duration
}

// NewTestRunQueue connects lazily to logical database db of Redis at addr.
// timeout is the longest that everything about a run may take. Close releases
// the connection.
func NewTestRunQueue(addr string, db int, timeout time.Duration) *TestRunQueue {
	return &TestRunQueue{client: asynq.NewClient(queueRedis(addr, db)), timeout: timeout}
}

func (q *TestRunQueue) Close() error { return q.client.Close() }

// EnqueueTestRun implements biz.TestRunQueue.
func (q *TestRunQueue) EnqueueTestRun(ctx context.Context, id string) error {
	task := asynq.NewTask(testRunTask, []byte(id), asynq.Queue(testRunQueue), asynq.TaskID(id), asynq.MaxRetry(testRunRetries), asynq.Timeout(q.timeout))
	if _, err := q.client.EnqueueContext(ctx, task); err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
		return fmt.Errorf("enqueue test run: %w", err)
	}
	return nil
}

// TestRunServer executes queued Test Runs. It runs as a Kratos server.
type TestRunServer struct {
	server  *asynq.Server
	execute func(ctx context.Context, id string) error

	// ctx ends when the server stops, which ends the runs.
	ctx    context.Context
	cancel context.CancelCauseFunc
}

// NewTestRunServer prepares a server that passes each queued run ID to
// execute, up to concurrency at once.
func NewTestRunServer(addr string, db, concurrency int, logger *slog.Logger, execute func(context.Context, string) error) *TestRunServer {
	logger = logger.With("component", "test-runs")
	s := &TestRunServer{execute: execute}
	s.ctx, s.cancel = context.WithCancelCause(context.Background())
	s.server = asynq.NewServer(queueRedis(addr, db), asynq.Config{
		Concurrency:     concurrency,
		Queues:          map[string]int{testRunQueue: 1},
		BaseContext:     func() context.Context { return s.ctx },
		ShutdownTimeout: testRunShutdownTimeout,
		RetryDelayFunc:  func(int, error, *asynq.Task) time.Duration { return testRunRetryDelay },
		Logger:          queueLogger{logger},
		LogLevel:        asynq.WarnLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, _ *asynq.Task, err error) {
			logger.Warn("test run not started", "error", err)
		}),
	})
	return s
}

// Start blocks until Stop, as Kratos expects of a server.
func (s *TestRunServer) Start(context.Context) error {
	if err := s.server.Start(asynq.HandlerFunc(s.process)); err != nil {
		return err
	}
	<-s.ctx.Done()
	return nil
}

// Stop ends the runs and waits until they have cleaned up. Runs that are
// still queued stay there.
func (s *TestRunServer) Stop(ctx context.Context) error {
	s.cancel(errors.New("worker stopping"))
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		s.server.Shutdown()
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *TestRunServer) process(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	ctx, span := telemetry.Tracer().Start(ctx, "test_run.execute", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String("test_run.id", id)))
	defer span.End()
	err := s.execute(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "test run not started")
	}
	return err
}
