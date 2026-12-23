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

// Everything Asynq knows about Git syncs is in this file: the queue, its
// workers and the periodic job.

const (
	gitSyncTask    = "git:sync"
	gitSyncDueTask = "git:sync-due"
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

// GitSyncJobs are the jobs a GitSyncWorker runs.
type GitSyncJobs interface {
	// Sync syncs one Tracked Repository.
	Sync(ctx context.Context, repositoryID string) error
	// SyncDue queues the Tracked Repositories that are due.
	SyncDue(ctx context.Context) error
}

// GitSyncWorker syncs queued Tracked Repositories and periodically queues
// the due ones. It runs as a Kratos server.
type GitSyncWorker struct {
	jobs      GitSyncJobs
	server    *asynq.Server
	scheduler *asynq.Scheduler
	interval  time.Duration

	// ctx ends when the worker stops, which interrupts running syncs.
	ctx    context.Context
	cancel context.CancelCauseFunc
}

// NewGitSyncWorker prepares a worker that calls jobs.SyncDue every interval.
func NewGitSyncWorker(addr string, db int, interval time.Duration, logger *slog.Logger, jobs GitSyncJobs) *GitSyncWorker {
	logger = logger.With("component", "git-sync")
	w := &GitSyncWorker{jobs: jobs, interval: interval}
	w.ctx, w.cancel = context.WithCancelCause(context.Background())
	w.server = asynq.NewServer(queueRedis(addr, db), asynq.Config{
		Concurrency:     gitSyncConcurrency,
		Queues:          map[string]int{gitQueue: 1},
		BaseContext:     func() context.Context { return w.ctx },
		ShutdownTimeout: 10 * time.Second,
		RetryDelayFunc:  func(int, error, *asynq.Task) time.Duration { return gitSyncRetryDelay },
		Logger:          queueLogger{logger},
		LogLevel:        asynq.WarnLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, t *asynq.Task, err error) {
			logger.Warn("git sync job failed", "job", t.Type(), "error", err)
		}),
	})
	w.scheduler = asynq.NewScheduler(queueRedis(addr, db), &asynq.SchedulerOpts{
		Logger: queueLogger{logger}, LogLevel: asynq.WarnLevel,
		PostEnqueueFunc: func(_ *asynq.TaskInfo, err error) {
			if err != nil {
				logger.Warn("periodic git sync not queued", "error", err)
			}
		},
	})
	return w
}

// Start blocks until Stop, as Kratos expects of a server.
func (w *GitSyncWorker) Start(context.Context) error {
	due := asynq.NewTask(gitSyncDueTask, nil, asynq.Queue(gitQueue), asynq.MaxRetry(0), asynq.Timeout(gitTaskMargin))
	if _, err := w.scheduler.Register("@every "+w.interval.String(), due); err != nil {
		return fmt.Errorf("schedule git syncs: %w", err)
	}
	mux := asynq.NewServeMux()
	mux.HandleFunc(gitSyncTask, w.sync)
	mux.HandleFunc(gitSyncDueTask, func(ctx context.Context, _ *asynq.Task) error { return w.jobs.SyncDue(ctx) })
	if err := w.server.Start(mux); err != nil {
		return err
	}
	if err := w.scheduler.Start(); err != nil {
		return err
	}
	<-w.ctx.Done()
	return nil
}

// Stop interrupts running syncs, which are queued again, and waits for them
// to let go of their repositories.
func (w *GitSyncWorker) Stop(ctx context.Context) error {
	w.cancel(errors.New("worker stopping"))
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		w.scheduler.Shutdown()
		w.server.Shutdown()
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *GitSyncWorker) sync(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	ctx, span := telemetry.Tracer().Start(ctx, "git.sync", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq"), attribute.String("tracked_repository.id", id)))
	defer span.End()
	err := w.jobs.Sync(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "sync not finished")
	}
	return err
}
