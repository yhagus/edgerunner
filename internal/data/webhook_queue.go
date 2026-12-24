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
	webhookTask = "webhook:deliver"
	// webhookQueue has its own workers, so slow receivers never delay other
	// jobs.
	webhookQueue       = "webhooks"
	webhookConcurrency = 4
	// webhookTaskTimeout outlasts the time limit of one attempt.
	webhookTaskTimeout = 30 * time.Second
)

// WebhookQueue queues messages about failed Scheduled Runs.
type WebhookQueue struct{ client *asynq.Client }

// NewWebhookQueue connects lazily to logical database db of Redis at addr.
// Close releases the connection.
func NewWebhookQueue(addr string, db int) *WebhookQueue {
	return &WebhookQueue{client: asynq.NewClient(queueRedis(addr, db))}
}

func (q *WebhookQueue) Close() error { return q.client.Close() }

// EnqueueDelivery implements biz.WebhookQueue. A task is not repeated, because
// the delivery is queued again when it is due.
func (q *WebhookQueue) EnqueueDelivery(ctx context.Context, runID string) error {
	task := asynq.NewTask(webhookTask, []byte(runID), asynq.Queue(webhookQueue), asynq.MaxRetry(0), asynq.Timeout(webhookTaskTimeout), asynq.Unique(webhookTaskTimeout))
	if _, err := q.client.EnqueueContext(ctx, task); err != nil && !errors.Is(err, asynq.ErrDuplicateTask) {
		return fmt.Errorf("enqueue webhook delivery: %w", err)
	}
	return nil
}

// WebhookServer delivers queued messages. It runs as a Kratos server.
type WebhookServer struct {
	server  *asynq.Server
	deliver func(ctx context.Context, runID string) error
	stopped chan struct{}
}

// NewWebhookServer prepares a server that passes each queued run ID to deliver.
func NewWebhookServer(addr string, db int, logger *slog.Logger, deliver func(context.Context, string) error) *WebhookServer {
	logger = logger.With("component", "webhooks")
	return &WebhookServer{deliver: deliver, stopped: make(chan struct{}), server: asynq.NewServer(queueRedis(addr, db), asynq.Config{
		Concurrency:     webhookConcurrency,
		Queues:          map[string]int{webhookQueue: 1},
		ShutdownTimeout: 10 * time.Second,
		Logger:          queueLogger{logger},
		LogLevel:        asynq.WarnLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, _ *asynq.Task, err error) {
			logger.Warn("webhook delivery not recorded", "error", err)
		}),
	})}
}

// Start blocks until Stop, as Kratos expects of a server.
func (s *WebhookServer) Start(context.Context) error {
	if err := s.server.Start(asynq.HandlerFunc(s.process)); err != nil {
		return err
	}
	<-s.stopped
	return nil
}

// Stop waits for the messages that are being sent.
func (s *WebhookServer) Stop(ctx context.Context) error {
	close(s.stopped)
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

func (s *WebhookServer) process(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	ctx, span := telemetry.Tracer().Start(ctx, "webhook.deliver", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String("test_run.id", id)))
	defer span.End()
	err := s.deliver(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delivery not recorded")
	}
	return err
}
