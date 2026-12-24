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
	chatTurnTask = "chat:turn"
	// chatQueue has its own workers, because a turn takes minutes.
	chatQueue = "chat"
	// chatTurnRetries and chatTurnRetryDelay cover database and Redis errors
	// before and after a turn, and outlast the lease of a worker that died. The
	// agent never runs twice: see biz.ChatTurnRunner.
	chatTurnRetries    = 20
	chatTurnRetryDelay = 5 * time.Second
)

// ChatTurnQueue implements biz.ChatTurnQueue.
type ChatTurnQueue struct {
	client    *asynq.Client
	inspector *asynq.Inspector
	timeout   time.Duration
}

// NewChatTurnQueue connects lazily to logical database db of Redis at addr.
// timeout is the longest a turn takes with everything around it. Close
// releases the connections.
func NewChatTurnQueue(addr string, db int, timeout time.Duration) *ChatTurnQueue {
	return &ChatTurnQueue{client: asynq.NewClient(queueRedis(addr, db)), inspector: asynq.NewInspector(queueRedis(addr, db)), timeout: timeout}
}

func (q *ChatTurnQueue) Close() error { return errors.Join(q.client.Close(), q.inspector.Close()) }

// EnqueueTurn implements biz.ChatTurnQueue.
func (q *ChatTurnQueue) EnqueueTurn(ctx context.Context, turnID string) error {
	task := asynq.NewTask(chatTurnTask, []byte(turnID), asynq.TaskID(turnID), asynq.Queue(chatQueue), asynq.MaxRetry(chatTurnRetries), asynq.Timeout(q.timeout))
	_, err := q.client.EnqueueContext(ctx, task)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		err = q.revive(turnID)
	}
	if err != nil {
		return fmt.Errorf("enqueue chat turn: %w", err)
	}
	return nil
}

// revive runs the task of a turn again if it used up its retries.
func (q *ChatTurnQueue) revive(turnID string) error {
	info, err := q.inspector.GetTaskInfo(chatQueue, turnID)
	if errors.Is(err, asynq.ErrTaskNotFound) {
		return nil // It has just been processed.
	}
	if err != nil || info.State != asynq.TaskStateArchived {
		return err
	}
	return q.inspector.RunTask(chatQueue, turnID)
}

// ChatTurnWorker executes queued turns. It runs as a Kratos server.
type ChatTurnWorker struct {
	server *asynq.Server
	run    func(ctx context.Context, turnID string) error

	// ctx ends when the worker stops, which interrupts running turns.
	ctx    context.Context
	cancel context.CancelCauseFunc
}

// NewChatTurnWorker prepares a worker that passes the IDs of queued turns to
// run, up to concurrency at a time.
func NewChatTurnWorker(addr string, db, concurrency int, logger *slog.Logger, run func(context.Context, string) error) *ChatTurnWorker {
	logger = logger.With("component", "chat")
	w := &ChatTurnWorker{run: run}
	w.ctx, w.cancel = context.WithCancelCause(context.Background())
	w.server = asynq.NewServer(queueRedis(addr, db), asynq.Config{
		Concurrency:     concurrency,
		Queues:          map[string]int{chatQueue: 1},
		BaseContext:     func() context.Context { return w.ctx },
		ShutdownTimeout: 12 * time.Second, // Kratos waits for 15.
		RetryDelayFunc:  func(int, error, *asynq.Task) time.Duration { return chatTurnRetryDelay },
		Logger:          queueLogger{logger},
		LogLevel:        asynq.WarnLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, _ *asynq.Task, err error) {
			logger.Warn("chat turn not finished", "error", err)
		}),
	})
	return w
}

// Start blocks until Stop, as Kratos expects of a server.
func (w *ChatTurnWorker) Start(context.Context) error {
	if err := w.server.Start(asynq.HandlerFunc(w.process)); err != nil {
		return err
	}
	<-w.ctx.Done()
	return nil
}

// Stop interrupts running turns and waits until their ends are stored. Queued
// turns wait for another worker.
func (w *ChatTurnWorker) Stop(ctx context.Context) error {
	w.cancel(errors.New("worker stopping"))
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		w.server.Shutdown()
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *ChatTurnWorker) process(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	ctx, span := telemetry.Tracer().Start(ctx, "chat.turn", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String("chat_turn.id", id)))
	defer span.End()
	err := w.run(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "turn not finished")
	}
	return err
}
