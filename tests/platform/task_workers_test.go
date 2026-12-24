package platform_test

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// TestTaskWorkersStopInOrder stops each worker in the middle of a task, and twice,
// as may happen when a server does not start.
func TestTaskWorkersStopInOrder(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	addr, logger := stack.Env["REDIS_ADDR"], slog.New(slog.DiscardHandler)
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	type handler = func(ctx context.Context, id string) error
	syncs, turns, runs, webhooks := data.NewGitSyncQueue(addr, db, time.Minute), data.NewChatTurnQueue(addr, db), data.NewTestRunQueue(addr, db), data.NewWebhookQueue(addr, db)
	for _, queue := range []io.Closer{syncs, turns, runs, webhooks} {
		t.Cleanup(func() { queue.Close() })
	}
	for name, c := range map[string]struct {
		worker  func(addr string, db int, logger *slog.Logger, do handler) *data.TaskWorker
		enqueue handler
		// interrupted tells whether the task has to end before it is done.
		interrupted bool
	}{
		"git sync":  {data.NewGitSyncWorker, syncs.EnqueueSync, true},
		"chat turn": {data.NewChatTurnWorker, turns.EnqueueTurn, true},
		"test run":  {data.NewTestRunWorker, runs.EnqueueTestRun, true},
		"webhook":   {data.NewWebhookWorker, webhooks.EnqueueDelivery, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			began, stopping, interrupted := make(chan string, 1), make(chan struct{}), make(chan bool, 1)
			worker := c.worker(addr, db, logger, func(ctx context.Context, id string) error {
				began <- id
				<-stopping
				select {
				case <-ctx.Done():
					interrupted <- true
				case <-time.After(500 * time.Millisecond): // The rest of the work.
					interrupted <- false
				}
				return nil
			})
			served := make(chan error, 1)
			go func() { served <- worker.Start(t.Context()) }()
			if err := c.enqueue(t.Context(), unknownID); err != nil {
				t.Fatal(err)
			}
			if id := <-began; id != unknownID {
				t.Errorf("task of %q, want %q", id, unknownID)
			}
			close(stopping)
			for range 2 {
				if err := worker.Stop(t.Context()); err != nil {
					t.Errorf("Stop: %v", err)
				}
			}
			select {
			case got := <-interrupted:
				if got != c.interrupted {
					t.Errorf("task was interrupted: %t, want %t", got, c.interrupted)
				}
			default:
				t.Error("Stop did not wait for the task")
			}
			if err := <-served; err != nil {
				t.Errorf("Start: %v", err)
			}
		})
	}
}
