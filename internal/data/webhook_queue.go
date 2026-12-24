package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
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

// WebhookQueue queues messages about Scheduled Runs.
type WebhookQueue struct{ client *asynq.Client }

// NewWebhookQueue connects lazily to logical database db of Redis at addr.
// Close releases the connection.
func NewWebhookQueue(addr string, db int) *WebhookQueue {
	return &WebhookQueue{client: asynq.NewClient(queueRedis(addr, db))}
}

func (q *WebhookQueue) Close() error { return q.client.Close() }

// EnqueueDelivery implements biz.WebhookQueue. A task is not repeated, because
// the delivery is queued again when it is due.
func (q *WebhookQueue) EnqueueDelivery(ctx context.Context, id string) error {
	task := asynq.NewTask(webhookTask, []byte(id), asynq.Queue(webhookQueue), asynq.MaxRetry(0), asynq.Timeout(webhookTaskTimeout), asynq.Unique(webhookTaskTimeout))
	if _, err := q.client.EnqueueContext(ctx, task); err != nil && !errors.Is(err, asynq.ErrDuplicateTask) {
		return fmt.Errorf("enqueue webhook delivery: %w", err)
	}
	return nil
}

// NewWebhookWorker prepares a worker that passes each queued delivery ID to
// deliver. When it stops, it waits for the messages that are being sent.
func NewWebhookWorker(addr string, db int, logger *slog.Logger, deliver func(context.Context, string) error) *TaskWorker {
	return newTaskWorker(addr, db, logger, taskOptions{queue: webhookQueue, concurrency: webhookConcurrency, component: "webhooks",
		span: "webhook.deliver", id: "webhook_delivery.id", failure: "webhook delivery not recorded", shutdownTimeout: 10 * time.Second}, deliver)
}
