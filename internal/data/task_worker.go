package data

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"edgerunner/internal/telemetry"
)

// TaskWorker passes the IDs in one queue to a function. It runs as a Kratos
// server.
type TaskWorker struct {
	server  *asynq.Server
	options taskOptions
	do      func(ctx context.Context, id string) error

	// stopping ends when the worker stops.
	stopping context.Context
	stop     context.CancelCauseFunc
}

// taskOptions describes the tasks of a TaskWorker.
type taskOptions struct {
	// queue has no other worker, so its tasks never delay those of others.
	queue       string
	concurrency int
	// component names the worker in logs, and span a task in traces, where the
	// attribute id has its ID.
	component, span, id string
	// failure says what an error of a task means.
	failure string
	// retryDelay is the pause before a failed task runs again, if its queue
	// repeats it at all.
	retryDelay time.Duration
	// interrupt ends the context of the tasks when the worker stops. Then, as
	// without it, the worker waits for them until shutdownTimeout.
	interrupt       bool
	shutdownTimeout time.Duration
}

func newTaskWorker(addr string, db int, logger *slog.Logger, options taskOptions, do func(context.Context, string) error) *TaskWorker {
	logger = logger.With("component", options.component)
	w := &TaskWorker{options: options, do: do}
	w.stopping, w.stop = context.WithCancelCause(context.Background())
	tasks := context.Background()
	if options.interrupt {
		tasks = w.stopping
	}
	w.server = asynq.NewServer(queueRedis(addr, db), asynq.Config{
		Concurrency:     options.concurrency,
		Queues:          map[string]int{options.queue: 1},
		BaseContext:     func() context.Context { return tasks },
		ShutdownTimeout: options.shutdownTimeout,
		RetryDelayFunc:  func(int, error, *asynq.Task) time.Duration { return options.retryDelay },
		Logger:          queueLogger{logger},
		LogLevel:        asynq.WarnLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, _ *asynq.Task, err error) {
			logger.Warn(options.failure, "error", err)
		}),
	})
	return w
}

// Start blocks until Stop, as Kratos expects of a server.
func (w *TaskWorker) Start(context.Context) error {
	if err := w.server.Start(asynq.HandlerFunc(w.process)); err != nil {
		return err
	}
	<-w.stopping.Done()
	return nil
}

// Stop takes no more tasks and waits for the running ones. Those that are still
// queued wait for another worker. It can be called more than once.
func (w *TaskWorker) Stop(ctx context.Context) error {
	w.stop(errors.New("worker stopping"))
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

func (w *TaskWorker) process(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	ctx, span := telemetry.Tracer().Start(ctx, w.options.span, trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String(w.options.id, id)))
	defer span.End()
	err := w.do(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, w.options.failure)
	}
	return err
}
