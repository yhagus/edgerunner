package data

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
)

const (
	gitSyncTask = "git:sync"
	// gitQueue has its own workers, so slow remotes never delay other jobs.
	gitQueue = "git"
	// gitSyncConcurrency bounds the memory and bandwidth a worker process
	// spends on syncs.
	gitSyncConcurrency = 4
	// gitSyncRetries covers interrupted syncs and database errors. A sync the
	// remote failed waits for the next request instead.
	gitSyncRetries = 3
	// gitSyncRetryDelay lets another worker take over from a stopping one.
	gitSyncRetryDelay = 5 * time.Second
	// gitTaskMargin lets a sync that ran into its own timeout record that.
	gitTaskMargin = time.Minute
)

// GitSyncQueue queues syncs of Tracked Repositories.
type GitSyncQueue struct {
	client  *asynq.Client
	timeout time.Duration
}

// NewGitSyncQueue connects lazily to logical database db of Redis at addr.
// syncTimeout is the longest a sync takes. Close releases the connection.
func NewGitSyncQueue(addr string, db int, syncTimeout time.Duration) *GitSyncQueue {
	return &GitSyncQueue{client: asynq.NewClient(queueRedis(addr, db)), timeout: syncTimeout + gitTaskMargin}
}

func (q *GitSyncQueue) Close() error { return q.client.Close() }

// EnqueueSync queues a sync of the Tracked Repository.
func (q *GitSyncQueue) EnqueueSync(ctx context.Context, repositoryID string) error {
	task := asynq.NewTask(gitSyncTask, []byte(repositoryID), asynq.Queue(gitQueue), asynq.MaxRetry(gitSyncRetries), asynq.Timeout(q.timeout))
	if _, err := q.client.EnqueueContext(ctx, task); err != nil {
		return fmt.Errorf("enqueue git sync: %w", err)
	}
	return nil
}

// NewGitSyncWorker prepares a worker that passes each queued repository ID to
// sync. Syncs that it interrupts when it stops are queued again.
func NewGitSyncWorker(addr string, db int, logger *slog.Logger, sync func(context.Context, string) error) *TaskWorker {
	return newTaskWorker(addr, db, logger, taskOptions{queue: gitQueue, concurrency: gitSyncConcurrency, component: "git-sync",
		span: "git.sync", id: "tracked_repository.id", failure: "git sync not finished",
		retryDelay: gitSyncRetryDelay, interrupt: true, shutdownTimeout: 10 * time.Second}, sync)
}
