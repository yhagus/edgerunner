package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"edgerunner/internal/biz"
	"edgerunner/internal/telemetry"
)

const (
	periodicTaskPrefix = "periodic:"
	// periodicRetryDelay is the pause after Redis refused a run.
	periodicRetryDelay = 5 * time.Second
)

// PeriodicScheduler queues each job once per interval. Any number of worker
// processes may run one over the same jobs.
type PeriodicScheduler struct {
	Queue  *Queue
	Jobs   []biz.PeriodicJob
	Logger *slog.Logger
}

// Run queues due jobs until ctx ends, then returns nil.
func (p *PeriodicScheduler) Run(ctx context.Context) error {
	var schedules sync.WaitGroup
	for _, job := range p.Jobs {
		schedules.Go(func() { p.schedule(ctx, job) })
	}
	schedules.Wait()
	return nil
}

func (p *PeriodicScheduler) schedule(ctx context.Context, job biz.PeriodicJob) {
	for {
		start := time.Now().Truncate(job.Every)
		end := start.Add(job.Every)
		err := p.Queue.enqueuePeriodic(ctx, job, start, end)
		wait := time.Until(end)
		if err != nil && ctx.Err() == nil {
			p.Logger.WarnContext(ctx, "periodic job not queued", "job", job.Name, "error", err)
			wait = min(wait, periodicRetryDelay)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// enqueuePeriodic queues the run of job for the interval from start to end
// unless some process already did.
func (q *Queue) enqueuePeriodic(ctx context.Context, job biz.PeriodicJob, start, end time.Time) error {
	id := fmt.Sprintf("%s%s:%d", periodicTaskPrefix, job.Name, start.Unix())
	_, err := q.client.EnqueueContext(ctx, asynq.NewTask(periodicTaskPrefix+job.Name, nil),
		// The ID stays taken after the run finished, until the interval is over.
		asynq.TaskID(id), asynq.Retention(job.Every),
		asynq.Deadline(end), asynq.MaxRetry(0))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// runPeriodic runs the job a task names.
func (s *QueueServer) runPeriodic(ctx context.Context, task *asynq.Task) error {
	name := strings.TrimPrefix(task.Type(), periodicTaskPrefix)
	job, ok := s.jobs[name]
	if !ok {
		return fmt.Errorf("unknown periodic job %q", name) // Queued by a newer release.
	}
	ctx, span := telemetry.Tracer().Start(ctx, "job."+name, trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "asynq")))
	defer span.End()
	started := time.Now()
	err := job.Run(ctx)
	outcome := "success"
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, "job failed")
	}
	if s.recorder != nil {
		s.recorder.RecordJob(ctx, name, outcome, time.Since(started))
	}
	return err
}
