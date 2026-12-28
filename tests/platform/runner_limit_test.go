package platform_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// slotTTL is short enough to wait for and leaves slow machines room to renew.
const slotTTL = 3 * time.Second

// briefly is ample for a request that must not wait, and long enough to
// notice one that wrongly got through.
const briefly = 1500 * time.Millisecond

// stubRunners is the RunnerExecutor below the limit.
type stubRunners struct{ err error }

func (s *stubRunners) Create(context.Context, biz.RunnerSpec) (biz.Runner, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &stubRunner{done: make(chan struct{})}, nil
}

type stubRunner struct {
	biz.Runner
	done chan struct{}
	end  sync.Once
}

func (r *stubRunner) Done() <-chan struct{} { return r.done }
func (r *stubRunner) Destroy(context.Context) error {
	r.end.Do(func() { close(r.done) })
	return nil
}

// runnerLimit is the limit as one process of the stack sees it.
type runnerLimit struct {
	*biz.LimitedRunners
	runners *stubRunners
}

func newRunnerLimit(t *testing.T, stack *support.Stack, redisAddr string, ceiling int) runnerLimit {
	t.Helper()
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	runners := &stubRunners{}
	return runnerLimit{runners: runners, LimitedRunners: &biz.LimitedRunners{Runners: runners, Logger: slog.New(slog.DiscardHandler),
		Slots: &data.RunnerSlots{Redis: openRedis(t, stack, redisAddr), TTL: slotTTL},
		Settings: biz.RunnerSettingsUsecase{Repo: store, Defaults: biz.RunnerSettings{MaxConcurrent: ceiling, TurnTimeout: time.Minute,
			RunTimeout: time.Minute, IdleTimeout: time.Minute, MaxPromptTurns: 10}}}}
}

// reserve requires a slot within limit.
func (l runnerLimit) reserve(t *testing.T, request biz.RunnerRequest, limit time.Duration) *biz.RunnerReservation {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	reservation, err := l.Reserve(ctx, request)
	if err != nil {
		t.Fatalf("Reserve = %v, want a slot within %v", err, limit)
	}
	t.Cleanup(func() { reservation.Release(context.Background()) })
	return reservation
}

// wantFull requires that request finds no slot.
func (l runnerLimit) wantFull(t *testing.T, request biz.RunnerRequest) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), briefly)
	defer cancel()
	reservation, err := l.Reserve(ctx, request)
	if err == nil {
		reservation.Release(t.Context())
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Reserve = %v, want it to wait until its context ends", err)
	}
}

// queue asks for a slot in the background and returns once it waits. The slot
// arrives on the channel.
func (l runnerLimit) queue(t *testing.T, since time.Time) <-chan *biz.RunnerReservation {
	t.Helper()
	waits, granted := make(chan struct{}), make(chan *biz.RunnerReservation, 1)
	var once sync.Once
	go func() {
		reservation, err := l.Reserve(t.Context(), biz.RunnerRequest{Since: since, Waiting: func(context.Context) error {
			once.Do(func() { close(waits) })
			return nil
		}})
		if err == nil {
			granted <- reservation
		}
	}()
	select {
	case <-waits:
	case <-time.After(10 * time.Second):
		t.Fatal("the request does not wait")
	}
	return granted
}

func granted(t *testing.T, waiting <-chan *biz.RunnerReservation) *biz.RunnerReservation {
	t.Helper()
	select {
	case reservation := <-waiting:
		return reservation
	case <-time.After(10 * time.Second):
		t.Fatal("no slot was granted")
		return nil
	}
}

func TestRunnerCeilingSpansProcesses(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	one := newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 2)
	other := newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 2)
	first := one.reserve(t, biz.RunnerRequest{}, briefly)
	other.reserve(t, biz.RunnerRequest{}, briefly)
	time.Sleep(slotTTL + time.Second) // Renewals carry the slots over their TTL.
	other.wantFull(t, biz.RunnerRequest{})

	// The earliest request goes first, whenever it got in line.
	start := time.Now()
	line := make([]<-chan *biz.RunnerReservation, 5)
	for i := len(line) - 1; i >= 0; i-- {
		line[i] = []runnerLimit{one, other}[i%2].queue(t, start.Add(time.Duration(i)*time.Millisecond))
	}
	latest := first
	for i, next := range line[:4] {
		latest.Release(t.Context())
		latest.Release(t.Context()) // Frees nothing else.
		latest = granted(t, next)
		for _, later := range line[i+1:] {
			if len(later) > 0 {
				t.Fatalf("a later request than %d got a slot", i)
			}
		}
	}
	late, second := line[4], latest
	select {
	case <-late:
		t.Fatal("two slots were granted for one")
	case <-time.After(briefly):
	}

	// A new ceiling applies to those who wait, in every process.
	if _, err := one.Settings.Update(t.Context(), biz.RunnerSettingsPatch{MaxConcurrent: new(3)}); err != nil {
		t.Fatal(err)
	}
	if third := granted(t, late); third.Settings.MaxConcurrent != 3 || second.Settings.MaxConcurrent != 2 {
		t.Errorf("ceilings = %d and %d, want those of the moment, 2 and 3", second.Settings.MaxConcurrent, third.Settings.MaxConcurrent)
	}
}

func TestRunnerSlotEndsWithItsRunner(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	limit := newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 1)

	reservation := limit.reserve(t, biz.RunnerRequest{}, briefly)
	limit.runners.err = biz.ErrRunnerUnavailable
	if _, err := limit.Create(t.Context(), biz.RunnerSpec{Reservation: reservation}); !errors.Is(err, biz.ErrRunnerUnavailable) {
		t.Fatalf("Create = %v, want ErrRunnerUnavailable", err)
	}
	reservation.Release(t.Context())
	if _, err := limit.Create(t.Context(), biz.RunnerSpec{}); !errors.Is(err, biz.ErrRunnerUnavailable) {
		t.Fatalf("Create = %v, want ErrRunnerUnavailable", err)
	}
	limit.runners.err = nil

	reservation = limit.reserve(t, biz.RunnerRequest{}, briefly)
	runner, err := limit.Create(t.Context(), biz.RunnerSpec{Reservation: reservation})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limit.Create(t.Context(), biz.RunnerSpec{Reservation: reservation}); err == nil {
		t.Error("one reservation made two runners")
	}
	// A runner that could not be removed still counts.
	reservation.Release(t.Context())
	limit.wantFull(t, biz.RunnerRequest{})
	_ = runner.Destroy(t.Context()) // Never fails.

	// Without a reservation, Create waits for a slot itself.
	runner, err = limit.Create(t.Context(), biz.RunnerSpec{})
	if err != nil {
		t.Fatal(err)
	}
	limit.wantFull(t, biz.RunnerRequest{})
	_ = runner.Destroy(t.Context())
	if err := limit.Drain(t.Context()); err != nil {
		t.Fatal(err)
	}
	limit.reserve(t, biz.RunnerRequest{}, briefly)
}

// Every slot is held by a turn whose agent starts Test Runs.
func TestTurnsNeverWaitForEachOthersSlots(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	limit := newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 2)
	turns := []*biz.RunnerReservation{limit.reserve(t, biz.RunnerRequest{}, briefly), limit.reserve(t, biz.RunnerRequest{}, briefly)}
	queued := limit.queue(t, time.Now().Add(-time.Hour)) // First in line, and still not in the way.
	runs := make([]*biz.RunnerReservation, len(turns))
	for i, turn := range turns {
		runs[i] = limit.reserve(t, biz.RunnerRequest{Within: turn}, briefly)
		limit.wantFull(t, biz.RunnerRequest{Within: turn}) // One at a time.
	}
	runs[0].Release(t.Context())
	again := limit.reserve(t, biz.RunnerRequest{Within: turns[0]}, briefly)

	// The end of a Test Run that shares a slot frees none, and one that
	// outlives its turn takes over the slot.
	turns[0].Release(t.Context())
	select {
	case <-queued:
		t.Fatal("a slot in use was granted again")
	case <-time.After(briefly):
	}
	again.Release(t.Context())
	granted(t, queued).Release(t.Context())
	runs[1].Release(t.Context())

	// With a free slot, a Test Run takes it and counts.
	run := limit.reserve(t, biz.RunnerRequest{Within: turns[1]}, briefly)
	limit.wantFull(t, biz.RunnerRequest{})
	run.Release(t.Context())
	limit.reserve(t, biz.RunnerRequest{}, briefly)
}

func TestWaitingForARunnerEnds(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	limit := newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 1)
	held := limit.reserve(t, biz.RunnerRequest{}, briefly)

	unwanted := errors.New("cancelled meanwhile")
	if _, err := limit.Reserve(t.Context(), biz.RunnerRequest{Since: time.Now().Add(-time.Hour), Waiting: func(context.Context) error { return unwanted }}); !errors.Is(err, unwanted) {
		t.Errorf("Reserve = %v, want the error of Waiting", err)
	}
	limit.wantFull(t, biz.RunnerRequest{Since: time.Now().Add(-time.Hour)})
	// Neither of them is in line any more.
	held.Release(t.Context())
	limit.reserve(t, biz.RunnerRequest{}, briefly)
}

func TestRunnerSlotSurvivesRedis(t *testing.T) {
	t.Parallel()
	for _, fault := range []linkState{linkCut, linkFrozen} {
		t.Run(string(fault), func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, nil)
			link := newRedisLink(t, stack.Env["REDIS_ADDR"])
			cutOff, others := newRunnerLimit(t, stack, link.addr, 1), newRunnerLimit(t, stack, stack.Env["REDIS_ADDR"], 1)
			cutOff.reserve(t, biz.RunnerRequest{}, briefly)
			link.set(fault)
			if _, err := cutOff.Reserve(t.Context(), biz.RunnerRequest{}); !errors.Is(err, biz.Unavailable) {
				t.Errorf("Reserve = %v, want Unavailable", err)
			}
			// Nobody renews the slot, as when a worker was killed.
			next := others.reserve(t, biz.RunnerRequest{}, 3*slotTTL)
			next.Release(t.Context())
			link.set(linkUp)
			// The runner is still there, so it counts again.
			time.Sleep(slotTTL)
			others.wantFull(t, biz.RunnerRequest{})
		})
	}
}

// Redis gives up on a call at the very moment that its context ends. Waiting for
// a slot then ends like any other wait, and does not look like an outage.
func TestRunnerSlotWaitEndsWithItsContext(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	link := newRedisLink(t, stack.Env["REDIS_ADDR"])
	link.set(linkFrozen)
	slots := &data.RunnerSlots{Redis: openRedis(t, stack, link.addr)}
	var requests sync.WaitGroup
	for i := range 40 {
		requests.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond+time.Duration(i)*5*time.Millisecond)
			defer cancel()
			_, err := slots.Wait(ctx, biz.RunnerSlotRequest{Since: time.Now(), Ceiling: func(context.Context) (int, error) { return 1, nil }})
			if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, biz.Unavailable) {
				t.Errorf("Wait = %v, want DeadlineExceeded", err)
			}
		})
	}
	requests.Wait()
}
