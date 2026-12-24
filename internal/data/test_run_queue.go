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
	client *asynq.Client
}

// NewTestRunQueue connects lazily to logical database db of Redis at addr.
// Close releases the connection.
func NewTestRunQueue(addr string, db int) *TestRunQueue {
	return &TestRunQueue{client: asynq.NewClient(queueRedis(addr, db))}
}

func (q *TestRunQueue) Close() error { return q.client.Close() }

// EnqueueTestRun implements biz.TestRunQueue.
func (q *TestRunQueue) EnqueueTestRun(ctx context.Context, id string) error {
	task := asynq.NewTask(testRunTask, []byte(id), asynq.Queue(testRunQueue), asynq.TaskID(id), asynq.MaxRetry(testRunRetries), asynq.Timeout(noTaskTimeout))
	if _, err := q.client.EnqueueContext(ctx, task); err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
		return fmt.Errorf("enqueue test run: %w", err)
	}
	return nil
}

// NewTestRunWorker prepares a worker that passes each queued run ID to execute.
// When it stops, it ends the runs and waits until they have cleaned up.
func NewTestRunWorker(addr string, db int, logger *slog.Logger, execute func(context.Context, string) error) *TaskWorker {
	return newTaskWorker(addr, db, logger, taskOptions{queue: testRunQueue, concurrency: runnerTasks, component: "test-runs",
		span: "test_run.execute", id: "test_run.id", failure: "test run not started",
		retryDelay: testRunRetryDelay, interrupt: true, shutdownTimeout: testRunShutdownTimeout}, execute)
}
