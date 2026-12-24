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

// leaseTTL is short enough to wait for and leaves slow machines room to renew.
const leaseTTL = 3 * time.Second

func acquire(t *testing.T, leases biz.Leases, key, owner string) biz.Lease {
	t.Helper()
	lease, err := leases.Acquire(t.Context(), key, owner)
	if err != nil {
		t.Fatalf("Acquire for %s: %v", owner, err)
	}
	t.Cleanup(func() { _ = lease.Release(context.Background()) }) // The test may have released or lost it.
	return lease
}

func wantHeldBy(t *testing.T, leases biz.Leases, key, owner string) {
	t.Helper()
	if got, err := leases.Owner(t.Context(), key); err != nil || got != owner {
		t.Errorf("Owner = %q, %v, want %q", got, err, owner)
	}
	if owner == "" {
		return
	}
	_, err := leases.Acquire(t.Context(), key, "intruder")
	if held, ok := errors.AsType[*biz.LeaseHeldError](err); !ok || held.Owner != owner {
		t.Errorf("Acquire of a held lease = %v, want it held by %s", err, owner)
	}
}

// wantEnded requires that ctx ends with cause within limit.
func wantEnded(t *testing.T, name string, ctx context.Context, limit time.Duration, cause error) {
	t.Helper()
	select {
	case <-ctx.Done():
		if got := context.Cause(ctx); !errors.Is(got, cause) {
			t.Errorf("%s ended with %v, want %v", name, got, cause)
		}
	case <-time.After(limit):
		t.Errorf("%s goes on after %v, want %v", name, limit, cause)
	}
}

func TestLeaseHasOneHolder(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	key := "chat-turn:" + uuid.NewString()
	var mu sync.Mutex
	var won []biz.Lease
	var contenders sync.WaitGroup
	for range 8 {
		leases := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), TTL: leaseTTL}
		contenders.Go(func() {
			lease, err := leases.Acquire(t.Context(), key, "winner")
			if _, held := errors.AsType[*biz.LeaseHeldError](err); err != nil && !held {
				t.Errorf("Acquire = %v, want a lease or LeaseHeldError", err)
			}
			if err == nil {
				mu.Lock()
				defer mu.Unlock()
				won = append(won, lease)
			}
		})
	}
	contenders.Wait()
	if len(won) != 1 {
		t.Fatalf("%d of 8 contenders hold the lease, want 1", len(won))
	}
	leases := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), TTL: leaseTTL}
	time.Sleep(leaseTTL + time.Second) // Renewals carry it over its TTL.
	wantHeldBy(t, leases, key, "winner")
	if err := won[0].Held().Err(); err != nil {
		t.Errorf("Held after renewals = %v, want nil", err)
	}

	if err := won[0].Release(t.Context()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	wantHeldBy(t, leases, key, "")
	wantEnded(t, "Work after Release", won[0].Work(), time.Second, context.Canceled)
	wantEnded(t, "Held after Release", won[0].Held(), time.Second, context.Canceled)
	acquire(t, leases, key, "next")
	if err := won[0].Release(t.Context()); err != nil {
		t.Errorf("second Release = %v, want nil", err)
	}
	wantHeldBy(t, leases, key, "next")
}

func TestLeaseHolderIsAskedToStop(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	key := "chat-turn:" + uuid.NewString()
	// The default TTL renews every 3 seconds: a quicker stop was delivered.
	holders := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	others := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	if err := others.Stop(t.Context(), key, "turn-1"); !errors.Is(err, biz.ErrLeaseNotHeld) {
		t.Errorf("Stop of a free lease = %v, want ErrLeaseNotHeld", err)
	}
	lease := acquire(t, holders, key, "turn-1")
	time.Sleep(500 * time.Millisecond) // Let the holder start listening.
	if err := others.Stop(t.Context(), key, "turn-0"); !errors.Is(err, biz.ErrLeaseNotHeld) {
		t.Errorf("Stop of an earlier turn = %v, want ErrLeaseNotHeld", err)
	}
	if err := lease.Work().Err(); err != nil {
		t.Fatalf("Work before Stop = %v, want nil", err)
	}
	if err := others.Stop(t.Context(), key, "turn-1"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	wantEnded(t, "Work", lease.Work(), time.Second, biz.ErrStopRequested)
	// The holder still owns the key while it saves its results.
	wantHeldBy(t, others, key, "turn-1")
	if err := lease.Held().Err(); err != nil {
		t.Errorf("Held after Stop = %v, want nil", err)
	}
	if err := lease.Release(t.Context()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	// A later holder does not inherit the request.
	next := acquire(t, others, key, "turn-2")
	time.Sleep(500 * time.Millisecond)
	if err := next.Work().Err(); err != nil {
		t.Errorf("Work of the next holder = %v, want nil", err)
	}
}

func TestLeaseOutlivesTheContextOfItsWork(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	key := "test-run:" + uuid.NewString()
	leases := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), TTL: leaseTTL}
	ctx, shutDown := context.WithCancel(t.Context())
	lease, err := leases.Acquire(ctx, key, "worker")
	if err != nil {
		t.Fatal(err)
	}
	shutDown()
	wantEnded(t, "Work", lease.Work(), time.Second, context.Canceled)
	time.Sleep(leaseTTL + time.Second)
	wantHeldBy(t, leases, key, "worker")
	if err := lease.Release(ctx); err != nil {
		t.Errorf("Release after shutdown = %v, want nil", err)
	}
	wantHeldBy(t, leases, key, "")
}

func TestLeaseIsLostWithRedis(t *testing.T) {
	t.Parallel()
	for _, fault := range []linkState{linkCut, linkFrozen} {
		t.Run(string(fault), func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, nil)
			key := "test-run:" + uuid.NewString()
			link := newRedisLink(t, stack.Env["REDIS_ADDR"])
			cutOff := &data.Leases{Redis: openRedis(t, stack, link.addr), TTL: leaseTTL}
			others := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"]), TTL: leaseTTL}
			lease := acquire(t, cutOff, key, "cut off")
			time.Sleep(leaseTTL / 2)

			link.set(fault)
			wantEnded(t, "Held", lease.Held(), leaseTTL, biz.ErrLeaseLost)
			wantEnded(t, "Work", lease.Work(), time.Second, biz.ErrLeaseLost)
			// The work gets time to stop before somebody else can start.
			wantHeldBy(t, others, key, "cut off")
			started := time.Now()
			if _, err := cutOff.Acquire(t.Context(), key, "cut off"); !errors.Is(err, biz.Unavailable) {
				t.Errorf("Acquire = %v, want Unavailable", err)
			}
			if err := cutOff.Stop(t.Context(), key, "cut off"); !errors.Is(err, biz.Unavailable) {
				t.Errorf("Stop = %v, want Unavailable", err)
			}
			if _, err := cutOff.Owner(t.Context(), key); !errors.Is(err, biz.Unavailable) {
				t.Errorf("Owner = %v, want Unavailable", err)
			}
			if fault == linkCut {
				if err := lease.Release(t.Context()); !errors.Is(err, biz.Unavailable) {
					t.Errorf("Release = %v, want Unavailable", err)
				}
			}
			if took := time.Since(started); took > 2*eventuallyGone {
				t.Errorf("failures took %v", took)
			}

			time.Sleep(leaseTTL)
			next := acquire(t, others, key, "next")
			link.set(linkUp)
			if err := lease.Release(t.Context()); fault == linkFrozen && err != nil {
				t.Errorf("Release of a lost lease = %v, want nil", err)
			}
			wantHeldBy(t, others, key, "next")
			if err := next.Held().Err(); err != nil {
				t.Errorf("Held of the next holder = %v, want nil", err)
			}
		})
	}
}

func TestLeaseSurvivesAShortOutage(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	key := "test-run:" + uuid.NewString()
	link := newRedisLink(t, stack.Env["REDIS_ADDR"])
	others := &data.Leases{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	lease := acquire(t, &data.Leases{Redis: openRedis(t, stack, link.addr)}, key, "worker")
	time.Sleep(500 * time.Millisecond)
	link.set(linkCut)
	// Nobody can wake the holder now, but the request is stored.
	if err := others.Stop(t.Context(), key, "worker"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	time.Sleep(4 * time.Second)
	if err := lease.Work().Err(); err != nil {
		t.Fatalf("Work during a short outage = %v, want nil", err)
	}
	link.set(linkUp)
	wantEnded(t, "Work", lease.Work(), 4*time.Second, biz.ErrStopRequested)
	if err := lease.Held().Err(); err != nil {
		t.Errorf("Held after a short outage = %v, want nil", err)
	}
}

func TestLeaseIsLostToALaterHolder(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	key := "test-run:" + uuid.NewString()
	redis := openRedis(t, stack, stack.Env["REDIS_ADDR"])
	leases := &data.Leases{Redis: redis, TTL: leaseTTL}
	first := acquire(t, leases, key, "same owner")
	// As when Redis restarts without its data.
	if err := redis.Delete(t.Context(), "lease:"+key); err != nil {
		t.Fatal(err)
	}
	second := acquire(t, leases, key, "same owner")
	wantEnded(t, "Held of the first holder", first.Held(), leaseTTL, biz.ErrLeaseLost)
	if err := first.Release(t.Context()); err != nil {
		t.Errorf("Release of a lost lease = %v, want nil", err)
	}
	wantHeldBy(t, leases, key, "same owner")
	if err := second.Held().Err(); err != nil {
		t.Errorf("Held of the second holder = %v, want nil", err)
	}
}
