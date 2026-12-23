package server

import (
	"context"
	"sync"
)

// Dispatcher hands due work, such as committed outbox events or periodic
// jobs, to the queue until its context ends.
type Dispatcher interface {
	Run(ctx context.Context) error
}

// QueueProcessor runs queued work in the background.
type QueueProcessor interface {
	Start() error
	Shutdown()
}

// Worker runs background processing as a Kratos server: the dispatchers and
// the queue processor start and stop together.
type Worker struct {
	queue       QueueProcessor
	dispatchers []Dispatcher

	mu      sync.Mutex
	cancel  context.CancelFunc
	stopped chan struct{}
	done    sync.WaitGroup
}

// NewWorker returns a Worker for app.Run.
func NewWorker(queue QueueProcessor, dispatchers ...Dispatcher) *Worker {
	return &Worker{queue: queue, dispatchers: dispatchers, stopped: make(chan struct{})}
}

// Start blocks until Stop, as Kratos expects of a server.
func (w *Worker) Start(ctx context.Context) error {
	if err := w.queue.Start(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	for _, d := range w.dispatchers {
		// Run logs failed rounds itself and returns only once ctx is cancelled.
		w.done.Go(func() { _ = d.Run(ctx) })
	}
	<-w.stopped
	return nil
}

// Stop ends dispatch, then lets running deliveries finish within the queue's
// shutdown timeout.
func (w *Worker) Stop(ctx context.Context) error {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
	}
	w.mu.Unlock()
	finished := make(chan struct{})
	go func() {
		w.done.Wait()
		w.queue.Shutdown()
		close(finished)
	}()
	defer close(w.stopped)
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
