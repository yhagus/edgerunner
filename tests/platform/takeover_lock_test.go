package platform_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// The times of a takeover in tests: long enough for a slow machine to renew.
const (
	takeoverTTL   = 3 * time.Second
	takeoverGrace = time.Second
)

// takeoversOf returns the takeovers as one process sees them, which reaches
// the Redis of the stack at addr.
func takeoversOf(t *testing.T, stack *support.Stack, addr string) *data.Takeovers {
	t.Helper()
	return &data.Takeovers{Redis: openRedis(t, stack, addr), TTL: takeoverTTL, Grace: takeoverGrace}
}

func holder(name string) biz.TakeoverHolder {
	return biz.TakeoverHolder{ID: uuid.NewString(), User: biz.TestRunUser{ID: uuid.NewString(), Name: name},
		SessionID: uuid.NewString(), ViewerID: uuid.NewString(), ClaimedAt: time.Now().UTC().Truncate(time.Millisecond)}
}

func claim(t *testing.T, takeovers biz.Takeovers, run string, by biz.TakeoverHolder) {
	t.Helper()
	takeover, err := takeovers.Claim(t.Context(), run, by)
	if err != nil || takeover.Holder == nil || *takeover.Holder != by || takeover.Paused || takeover.Ended != nil {
		t.Fatalf("Claim = %+v, %v, want it for %+v", takeover, err, by)
	}
}

// awaitTakeoverEnd waits until nobody has control and returns how long that
// took. It requires the reason.
func awaitTakeoverEnd(t *testing.T, takeovers biz.Takeovers, run string, reason biz.TakeoverEndReason) time.Duration {
	t.Helper()
	started := time.Now()
	for {
		takeover, err := takeovers.Current(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		if takeover.Holder == nil {
			if takeover.Ended == nil || takeover.Ended.Reason != reason {
				t.Errorf("ended = %+v, want %s", takeover.Ended, reason)
			}
			return time.Since(started)
		}
		if time.Since(started) > 4*takeoverTTL {
			t.Fatalf("%+v keeps control", takeover.Holder)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTakeoverHasOneHolder(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	run := uuid.NewString()
	var mu sync.Mutex
	var winners []biz.TakeoverHolder
	var refused []error
	var contenders sync.WaitGroup
	for range 8 {
		takeovers, by := takeoversOf(t, stack, stack.Env["REDIS_ADDR"]), holder("Ana")
		contenders.Go(func() {
			_, err := takeovers.Claim(t.Context(), run, by)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				winners = append(winners, by)
			} else {
				refused = append(refused, err)
			}
		})
	}
	contenders.Wait()
	if len(winners) != 1 {
		t.Fatalf("%d of 8 contenders have control, want 1", len(winners))
	}
	winner := winners[0]
	for _, err := range refused {
		if held, ok := errors.AsType[*biz.TakeoverHeldError](err); !ok || held.Holder != winner || !errors.Is(err, biz.TakeoverHeld) {
			t.Errorf("Claim of a held browser = %v, want it held by %+v", err, winner)
		}
	}

	takeovers := takeoversOf(t, stack, stack.Env["REDIS_ADDR"])
	other := holder("Ben")
	if _, err := takeovers.Renew(t.Context(), run, other.ID, ""); !errors.Is(err, biz.TakeoverLost) {
		t.Errorf("Renew by somebody else = %v, want TakeoverLost", err)
	}
	if err := takeovers.End(t.Context(), run, other.ID, biz.TakeoverReleased); err != nil {
		t.Errorf("End by somebody else = %v", err)
	}
	if err := takeovers.SetPaused(t.Context(), run, winner.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, err := takeovers.Current(t.Context(), run); err != nil || got.Holder == nil || *got.Holder != winner || !got.Paused {
		t.Errorf("Current = %+v, %v, want a pause for %+v", got, err, winner)
	}

	if err := takeovers.End(t.Context(), run, winner.ID, biz.TakeoverReleased); err != nil {
		t.Fatal(err)
	}
	want := biz.TakeoverEnd{Reason: biz.TakeoverReleased, User: winner.User}
	if got, err := takeovers.Current(t.Context(), run); err != nil || got.Holder != nil || got.Ended == nil || *got.Ended != want {
		t.Errorf("Current after the release = %+v, %v, want %+v", got, err, want)
	}
	claim(t, takeovers, run, other)
	if err := takeovers.Close(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	awaitTakeoverEnd(t, takeovers, run, biz.TakeoverRunEnded)
	if _, err := takeovers.Claim(t.Context(), run, winner); !errors.Is(err, biz.ErrTakeoverClosed) {
		t.Errorf("Claim after the end of the run = %v, want ErrTakeoverClosed", err)
	}
}

func TestTakeoverLastsAsLongAsItsHolder(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	takeovers := takeoversOf(t, stack, stack.Env["REDIS_ADDR"])
	// keep shows signs of life for longer than the lock lasts without them.
	keep := func(t *testing.T, sign func() error) {
		t.Helper()
		for deadline := time.Now().Add(takeoverTTL + time.Second); time.Now().Before(deadline); time.Sleep(takeovers.Beat() / 2) {
			if err := sign(); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Run("renewed by its preview", func(t *testing.T) {
		t.Parallel()
		run, by := uuid.NewString(), holder("Ana")
		claim(t, takeovers, run, by)
		keep(t, func() error { return takeovers.Alive(t.Context(), run, by.ViewerID) })
		if got, err := takeovers.Current(t.Context(), run); err != nil || got.Holder == nil {
			t.Fatalf("Current = %+v, %v", got, err)
		}
		for range 3 { // Another preview does not count.
			if err := takeovers.Alive(t.Context(), run, uuid.NewString()); err != nil {
				t.Fatal(err)
			}
		}
		if took := awaitTakeoverEnd(t, takeovers, run, biz.TakeoverExpired); took < takeoverTTL/2 {
			t.Errorf("control ended after %s", took)
		}
		if _, err := takeovers.Renew(t.Context(), run, by.ID, by.ViewerID); !errors.Is(err, biz.TakeoverLost) {
			t.Errorf("Renew after the end = %v, want TakeoverLost", err)
		}
	})
	t.Run("renewed by a request", func(t *testing.T) {
		t.Parallel()
		run, by := uuid.NewString(), holder("Ana")
		by.ViewerID = ""
		claim(t, takeovers, run, by)
		keep(t, func() error { _, err := takeovers.Renew(t.Context(), run, by.ID, ""); return err })
	})
	t.Run("closed preview", func(t *testing.T) {
		t.Parallel()
		run, by := uuid.NewString(), holder("Ana")
		claim(t, takeovers, run, by)
		if err := takeovers.Disconnect(t.Context(), run, by.ViewerID); err != nil {
			t.Fatal(err)
		}
		// Neither of these brings the preview back.
		if _, err := takeovers.Renew(t.Context(), run, by.ID, by.ViewerID); err != nil {
			t.Error(err)
		}
		if err := takeovers.Alive(t.Context(), run, by.ViewerID); err != nil {
			t.Error(err)
		}
		if took := awaitTakeoverEnd(t, takeovers, run, biz.TakeoverDisconnected); took > takeoverGrace+time.Second {
			t.Errorf("control ended after %s, want %s", took, takeoverGrace)
		}
	})
	t.Run("another preview in time", func(t *testing.T) {
		t.Parallel()
		run, by := uuid.NewString(), holder("Ana")
		claim(t, takeovers, run, by)
		if err := takeovers.Disconnect(t.Context(), run, by.ViewerID); err != nil {
			t.Fatal(err)
		}
		again := uuid.NewString()
		got, err := takeovers.Renew(t.Context(), run, by.ID, again)
		if err != nil || got.Holder.ViewerID != again {
			t.Fatalf("Renew = %+v, %v", got, err)
		}
		// The old one is history.
		if err := takeovers.Disconnect(t.Context(), run, by.ViewerID); err != nil {
			t.Fatal(err)
		}
		if took := awaitTakeoverEnd(t, takeovers, run, biz.TakeoverExpired); took < takeoverGrace+takeoverGrace/2 {
			t.Errorf("control ended after %s", took)
		}
	})
}

func TestTakeoverIsFollowedEverywhere(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	link := newRedisLink(t, stack.Env["REDIS_ADDR"])
	run, by := uuid.NewString(), holder("Ana")
	takeovers := takeoversOf(t, stack, stack.Env["REDIS_ADDR"])
	seen := make(chan biz.Takeover, 1000)
	ctx, cancel := context.WithCancel(t.Context())
	var following sync.WaitGroup
	following.Go(func() {
		takeoversOf(t, stack, link.addr).Follow(ctx, run, func(takeover biz.Takeover) { seen <- takeover })
	})
	defer following.Wait()
	defer cancel()
	await := func(what string, wanted func(biz.Takeover) bool) time.Duration {
		t.Helper()
		for started := time.Now(); ; {
			select {
			case takeover := <-seen:
				if wanted(takeover) {
					return time.Since(started)
				}
			case <-time.After(3 * takeoverTTL):
				t.Fatalf("the follower never saw %s", what)
			}
		}
	}
	free := func(takeover biz.Takeover) bool { return takeover.Holder == nil }
	await("nobody", free)
	claim(t, takeovers, run, by)
	await("the holder", func(takeover biz.Takeover) bool { return takeover.Holder != nil && *takeover.Holder == by })
	if err := takeovers.End(t.Context(), run, by.ID, biz.TakeoverReleased); err != nil {
		t.Fatal(err)
	}
	await("the release", free)

	// Without Redis, the last thing known holds until it expires.
	claim(t, takeovers, run, by)
	var last biz.Takeover
	await("the holder again", func(takeover biz.Takeover) bool { last = takeover; return takeover.Holder != nil })
	link.set(linkCut)
	if left := time.Until(last.ExpiresAt); left <= 0 || left > takeoverTTL {
		t.Errorf("control is known for %s, want up to %s", left, takeoverTTL)
	}
	link.set(linkUp)
	await("the end", func(takeover biz.Takeover) bool {
		return takeover.Ended != nil && takeover.Ended.Reason == biz.TakeoverExpired
	})
}

func TestViewerIDWorksOnce(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	takeovers, viewer := takeoversOf(t, stack, stack.Env["REDIS_ADDR"]), uuid.NewString()
	for i, want := range []bool{true, false, false} {
		if got, err := takeovers.Attend(t.Context(), viewer); err != nil || got != want {
			t.Errorf("Attend %d = %t, %v, want %t", i, got, err, want)
		}
	}
}
