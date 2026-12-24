package data

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

// Leases implements biz.Leases.
type Leases struct {
	Redis *Redis
	// TTL is how long a lease outlives a holder that died, 15 seconds by
	// default. A holder renews after a fifth of it and gives up after two
	// thirds without success, which leaves its work the last third to stop.
	TTL time.Duration
}

// A lease is a hash that expires with the lease:
//
//	token  identifies this holding of the lease, so that a holder never
//	       touches the lease of a later one
//	owner  who holds it
//	stop   set once the holder is asked to stop
//
// The channel only makes the holder look at the hash at once.
func leaseKey(key string) (name, channel string) { return "lease:" + key, "lease:" + key }

// acquireScript returns the owner of a lease that is taken already.
var acquireScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return redis.call('HGET', KEYS[1], 'owner') end
redis.call('HSET', KEYS[1], 'token', ARGV[1], 'owner', ARGV[2])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return ''`)

// What renewScript finds.
const (
	leaseLost = iota
	leaseHeld
	leaseStop
)

var renewScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'token') ~= ARGV[1] then return 0 end
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return 1 + redis.call('HEXISTS', KEYS[1], 'stop')`)

var releaseScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'token') ~= ARGV[1] then return 0 end
return redis.call('DEL', KEYS[1])`)

var stopScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'owner') ~= ARGV[1] then return 0 end
redis.call('HSET', KEYS[1], 'stop', 1)
redis.call('PUBLISH', ARGV[2], '')
return 1`)

var ownerScript = redis.NewScript(`return redis.call('HGET', KEYS[1], 'owner') or ''`)

// Acquire implements biz.Leases.
func (l *Leases) Acquire(ctx context.Context, key, owner string) (biz.Lease, error) {
	if owner == "" {
		return nil, errors.New("acquire lease: no owner")
	}
	name, channel := leaseKey(key)
	taken := &lease{redis: l.Redis, name: name, channel: channel, token: rand.Text(), ttl: cmp.Or(l.TTL, 15*time.Second)}
	// The lease lasts from some time after this one.
	asked := time.Now()
	holder, err := l.Redis.run(ctx, acquireScript, []string{name}, taken.token, owner, taken.ttl.Milliseconds()).Text()
	if err != nil {
		// Redis may have granted it all the same.
		_ = taken.free(ctx) // Otherwise it expires.
		return nil, fmt.Errorf("acquire lease: %w", err)
	}
	if holder != "" {
		return nil, &biz.LeaseHeldError{Owner: holder}
	}
	taken.hold(ctx, asked)
	return taken, nil
}

// Owner implements biz.Leases.
func (l *Leases) Owner(ctx context.Context, key string) (string, error) {
	name, _ := leaseKey(key)
	owner, err := l.Redis.run(ctx, ownerScript, []string{name}).Text()
	if err != nil {
		return "", fmt.Errorf("read lease owner: %w", err)
	}
	return owner, nil
}

// Stop implements biz.Leases.
func (l *Leases) Stop(ctx context.Context, key, owner string) error {
	name, channel := leaseKey(key)
	asked, err := l.Redis.run(ctx, stopScript, []string{name}, owner, channel).Bool()
	if err != nil {
		return fmt.Errorf("stop lease holder: %w", err)
	}
	if !asked {
		return biz.ErrLeaseNotHeld
	}
	return nil
}

type lease struct {
	redis                *Redis
	name, channel, token string
	ttl                  time.Duration

	work, held       context.Context
	endWork, endHeld context.CancelCauseFunc
	renewing         sync.WaitGroup
	release          sync.Once
	releaseErr       error
}

func (l *lease) Work() context.Context { return l.work }
func (l *lease) Held() context.Context { return l.held }

// hold starts renewing the lease, which was granted after asked.
func (l *lease) hold(ctx context.Context, asked time.Time) {
	l.held, l.endHeld = context.WithCancelCause(context.WithoutCancel(ctx))
	l.work, l.endWork = context.WithCancelCause(ctx)
	l.renewing.Go(func() { l.renew(asked) })
}

// end ends both contexts, unless they ended before.
func (l *lease) end(cause error) {
	l.endWork(cause)
	l.endHeld(cause)
}

// renew keeps the lease until held ends, and ends it when it cannot.
func (l *lease) renew(confirmed time.Time) {
	wake, stop := l.redis.wakeups(l.held, l.channel)
	defer stop()
	patience := l.ttl * 2 / 3
	// The timer ends the lease on time even while a renewal is under way.
	giveUp := time.AfterFunc(time.Until(confirmed.Add(patience)), func() { l.end(biz.ErrLeaseLost) })
	defer giveUp.Stop()
	wait := l.ttl / 5
	for {
		select {
		case <-l.held.Done():
			return
		case <-wake:
		case <-time.After(wait):
		}
		asked := time.Now()
		state, err := l.redis.run(l.held, renewScript, []string{l.name}, l.token, l.ttl.Milliseconds()).Int()
		if err != nil {
			wait = l.ttl / 15 // Try again soon: there is little time left.
			continue
		}
		wait = l.ttl / 5
		if state == leaseLost {
			l.end(biz.ErrLeaseLost)
			return
		}
		giveUp.Reset(time.Until(asked.Add(patience)))
		if state == leaseStop {
			l.endWork(biz.ErrStopRequested)
		}
	}
}

// Release implements biz.Lease.
func (l *lease) Release(ctx context.Context) error {
	l.release.Do(func() {
		l.end(context.Canceled)
		l.renewing.Wait()
		if err := l.free(ctx); err != nil {
			l.releaseErr = fmt.Errorf("release lease: %w", err)
		}
	})
	return l.releaseErr
}

// free deletes the lease if it is still this one.
func (l *lease) free(ctx context.Context) error {
	return l.redis.run(context.WithoutCancel(ctx), releaseScript, []string{l.name}, l.token).Err()
}
