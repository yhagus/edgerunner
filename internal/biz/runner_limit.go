package biz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// runnerSlotTimeout bounds giving a slot back.
const runnerSlotTimeout = 5 * time.Second

// RunnerSlots counts the runners of all processes against one ceiling.
type RunnerSlots interface {
	// Wait takes a slot, and waits in line until one is free. The caller
	// releases it. Wait returns the cause of ctx when that ends first, the
	// error of a function of the request, and Unavailable when Redis cannot be
	// reached.
	Wait(ctx context.Context, request RunnerSlotRequest) (RunnerSlot, error)
}

// RunnerSlotRequest says who needs a slot.
type RunnerSlotRequest struct {
	// Since is the place in line: the earliest goes first.
	Since time.Time
	// Parent is the ID of the slot whose holder waits for this one, or empty.
	Parent string
	// Ceiling returns how many slots there are now.
	Ceiling func(ctx context.Context) (int, error)
	// Waiting is called while no slot is free: at once and then every few
	// seconds. Its error ends the wait.
	Waiting func(ctx context.Context) error
}

// RunnerSlot is the right to have one runner. When the process of its holder
// dies, the slot becomes free by itself.
type RunnerSlot interface {
	ID() string
	// Release frees the slot. After an error it becomes free by itself.
	// Releasing again does nothing.
	Release(ctx context.Context) error
}

// LimitedRunners is the RunnerExecutor that everything uses. It keeps the
// runners of all processes below RunnerSettings.MaxConcurrent: Chat Thread
// turns, queued Test Runs and those that an agent starts. What finds no free
// slot waits, the earliest request first, whatever its kind.
//
// A turn waits for the Test Runs that its agent starts, so they must never
// wait for a slot that only the end of a turn frees. When no slot is free, one
// Test Run at a time therefore shares the slot of its turn, whose own runner
// is idle meanwhile. So every turn may add one container to the ceiling, and
// there are never more than twice as many containers as slots.
type LimitedRunners struct {
	Runners  RunnerExecutor
	Slots    RunnerSlots
	Settings RunnerSettingsUsecase
	Logger   *slog.Logger

	// watching counts the runners whose slots are not free yet.
	watching sync.WaitGroup
}

// RunnerRequest asks for a RunnerReservation.
type RunnerRequest struct {
	// Since is when the user asked for the work; zero means now.
	Since time.Time
	// Within is the reservation of the turn that waits for this runner, or nil.
	Within *RunnerReservation
	// Waiting is that of a RunnerSlotRequest. Optional.
	Waiting func(ctx context.Context) error
}

// RunnerReservation is a slot for one runner, with the settings of the moment
// it was granted. They hold for the whole run.
type RunnerReservation struct {
	Settings RunnerSettings

	slot   RunnerSlot
	logger *slog.Logger
	mu     sync.Mutex
	runner Runner // nil until Create.
}

// Reserve waits for a slot. Reserve before the work starts, so that waiting
// counts toward no timeout and prepares nothing that gets old. The caller
// releases the reservation. For errors see RunnerSlots.Wait.
func (l *LimitedRunners) Reserve(ctx context.Context, request RunnerRequest) (*RunnerReservation, error) {
	reservation := &RunnerReservation{logger: l.Logger}
	slotRequest := RunnerSlotRequest{Since: request.Since, Waiting: request.Waiting, Ceiling: func(ctx context.Context) (int, error) {
		settings, err := l.Settings.Current(ctx)
		if err != nil {
			return 0, fmt.Errorf("read runner settings: %w", err)
		}
		reservation.Settings = settings
		return settings.MaxConcurrent, nil
	}}
	if slotRequest.Since.IsZero() {
		slotRequest.Since = time.Now()
	}
	if request.Within != nil {
		slotRequest.Parent = request.Within.slot.ID()
	}
	var err error
	if reservation.slot, err = l.Slots.Wait(ctx, slotRequest); err != nil {
		return nil, err
	}
	return reservation, nil
}

// Create implements RunnerExecutor. The runner uses spec.Reservation. Without
// one, Create waits for a slot itself, which is wrong for a tool of a turn.
// The slot becomes free when the runner is gone, for whatever reason.
func (l *LimitedRunners) Create(ctx context.Context, spec RunnerSpec) (_ Runner, err error) {
	reservation := spec.Reservation
	if reservation == nil {
		if reservation, err = l.Reserve(ctx, RunnerRequest{}); err != nil {
			return nil, err
		}
		defer func() {
			if err != nil {
				reservation.Release(ctx)
			}
		}()
	}
	reservation.mu.Lock()
	defer reservation.mu.Unlock()
	if reservation.runner != nil {
		return nil, errors.New("the runner reservation was used before")
	}
	if spec.IdleTimeout == 0 {
		spec.IdleTimeout = reservation.Settings.IdleTimeout
	}
	runner, err := l.Runners.Create(ctx, spec)
	if err != nil {
		return nil, err
	}
	reservation.runner = runner
	l.watching.Go(func() {
		<-runner.Done()
		reservation.free(ctx)
	})
	return runner, nil
}

// Drain waits until the slots of all runners are free, after the runners were
// destroyed. It returns the error of ctx when that ends first.
func (l *LimitedRunners) Drain(ctx context.Context) error {
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		l.watching.Wait()
	}()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Release gives the slot back. While there is still a runner, which could not
// be removed, that happens only once it is gone. Releasing again does nothing.
func (r *RunnerReservation) Release(ctx context.Context) {
	r.mu.Lock()
	runner := r.runner
	r.mu.Unlock()
	if runner != nil {
		select {
		case <-runner.Done():
		default:
			return // LimitedRunners waits for the end of the runner.
		}
	}
	r.free(ctx)
}

func (r *RunnerReservation) free(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), runnerSlotTimeout)
	defer cancel()
	if err := r.slot.Release(ctx); err != nil { // It becomes free by itself.
		r.logger.WarnContext(ctx, "runner slot not released", "error", err)
	}
}
