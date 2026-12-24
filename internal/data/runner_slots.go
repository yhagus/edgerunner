package data

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

const (
	// waiterTTL is how long a request that died keeps its place in line, and
	// waiterPoll how often one looks at the line without being woken up. Then
	// it also sees a new ceiling.
	waiterTTL  = 10 * time.Second
	waiterPoll = 2 * time.Second
)

const (
	// runnerTasks is how many tasks of each kind a worker takes from the
	// queue at once. Most of them wait for a slot, so it is no limit of its own:
	// one worker can fill the highest ceiling with either kind.
	runnerTasks = biz.MaxRunners
	// noTaskTimeout is for tasks that wait for a slot for an unknown time and
	// then bound their work themselves. Without a timeout, Asynq sets one.
	noTaskTimeout = 10 * 365 * 24 * time.Hour
)

// RunnerSlots implements biz.RunnerSlots.
type RunnerSlots struct {
	Redis *Redis
	// TTL is how long a slot outlives a holder that died, 30 seconds by
	// default. That is longer than the lease of a turn or a Test Run, whose
	// loss ends the runner.
	TTL time.Duration
}

// The state of the slots, in sorted sets with IDs of slots as members:
//
//	held     slots that are taken, by when they expire
//	within   a hash: the slot that a slot shares, by its ID
//	waiting  requests, by their place in line
//	alive    the same requests, by when they expire
//
// Times are those of Redis, in milliseconds.
var slotKeys = []string{"{runner-slots}:held", "{runner-slots}:within", "{runner-slots}:waiting", "{runner-slots}:alive"}

// slotChannel wakes up the requests when a slot may be free.
const slotChannel = "runner-slots"

// What takeSlotScript answers.
const (
	slotWaiting = iota
	slotGranted
	slotShared // Granted within the slot of the parent.
)

// takeSlotScript grants a slot or keeps the request in line. Granting it again
// changes nothing, in case a reply got lost.
//
// A slot that shares another one does not count as long as that one is held.
var takeSlotScript = redis.NewScript(`
local held, within, waiting, alive = KEYS[1], KEYS[2], KEYS[3], KEYS[4]
local id, since, ceiling, ttl, waiterTTL, parent = ARGV[1], ARGV[2], tonumber(ARGV[3]), ARGV[4], ARGV[5], ARGV[6]
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
for _, dead in ipairs(redis.call('ZRANGEBYSCORE', held, '-inf', now)) do
	redis.call('ZREM', held, dead)
	redis.call('HDEL', within, dead)
end
for _, dead in ipairs(redis.call('ZRANGEBYSCORE', alive, '-inf', now)) do
	redis.call('ZREM', alive, dead)
	redis.call('ZREM', waiting, dead)
end
if redis.call('ZSCORE', held, id) then return 1 + redis.call('HEXISTS', within, id) end

local used, shared = 0, false
for _, holder in ipairs(redis.call('ZRANGE', held, 0, -1)) do
	local other = redis.call('HGET', within, holder)
	if not other or not redis.call('ZSCORE', held, other) then
		used = used + 1
	elseif other == parent then
		shared = true
	end
end
redis.call('ZADD', waiting, since, id)
redis.call('ZADD', alive, now + waiterTTL, id)
local answer = 1
if used + redis.call('ZRANK', waiting, id) >= ceiling then
	if parent == '' or shared or not redis.call('ZSCORE', held, parent) then return 0 end
	redis.call('HSET', within, id, parent)
	answer = 2
end
redis.call('ZADD', held, now + ttl, id)
redis.call('ZREM', waiting, id)
redis.call('ZREM', alive, id)
return answer`)

// renewSlotScript also restores a slot that Redis lost or let expire during
// an outage: its runner still exists, so it counts.
var renewSlotScript = redis.NewScript(`
local time = redis.call('TIME')
redis.call('ZADD', KEYS[1], time[1] * 1000 + math.floor(time[2] / 1000) + ARGV[2], ARGV[1])
if ARGV[3] ~= '' then redis.call('HSET', KEYS[2], ARGV[1], ARGV[3]) end
return 1`)

// dropSlotScript frees a slot, or takes a request out of the line.
var dropSlotScript = redis.NewScript(`
redis.call('ZREM', KEYS[1], ARGV[1])
redis.call('HDEL', KEYS[2], ARGV[1])
redis.call('ZREM', KEYS[3], ARGV[1])
redis.call('ZREM', KEYS[4], ARGV[1])
return redis.call('PUBLISH', ARGV[2], '')`)

// Wait implements biz.RunnerSlots.
func (s *RunnerSlots) Wait(ctx context.Context, request biz.RunnerSlotRequest) (_ biz.RunnerSlot, err error) {
	slot := &runnerSlot{redis: s.Redis, id: rand.Text(), ttl: cmp.Or(s.TTL, 30*time.Second)}
	defer func() {
		if err != nil {
			// Redis may have granted it all the same. Otherwise it expires.
			_ = slot.drop(ctx)
		}
	}()
	var wake <-chan struct{}
	for {
		ceiling, err := request.Ceiling(ctx)
		if err != nil {
			return nil, err
		}
		answer, err := s.Redis.run(ctx, takeSlotScript, slotKeys, slot.id, request.Since.UnixMicro(), ceiling,
			slot.ttl.Milliseconds(), waiterTTL.Milliseconds(), request.Parent).Int()
		if err != nil {
			return nil, fmt.Errorf("take runner slot: %w", err)
		}
		if answer == slotShared {
			slot.parent = request.Parent
		}
		if answer != slotWaiting {
			slot.hold(ctx)
			return slot, nil
		}
		if request.Waiting != nil {
			if err := request.Waiting(ctx); err != nil {
				return nil, err
			}
		}
		if wake == nil {
			var stop func()
			wake, stop = s.Redis.wakeups(ctx, slotChannel)
			defer stop()
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-wake:
		case <-time.After(waiterPoll):
		}
	}
}

type runnerSlot struct {
	redis *Redis
	id    string
	// parent is the slot that this one shares, or empty.
	parent string
	ttl    time.Duration

	stop       context.CancelFunc
	renewing   sync.WaitGroup
	release    sync.Once
	releaseErr error
}

func (s *runnerSlot) ID() string { return s.id }

// hold renews the slot until Release.
func (s *runnerSlot) hold(ctx context.Context) {
	ctx, s.stop = context.WithCancel(context.WithoutCancel(ctx))
	s.renewing.Go(func() {
		wait := s.ttl / 3
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = s.ttl / 3
			if err := s.redis.run(ctx, renewSlotScript, slotKeys, s.id, s.ttl.Milliseconds(), s.parent).Err(); err != nil {
				wait = s.ttl / 15 // Try again soon: there is little time left.
			}
		}
	})
}

// Release implements biz.RunnerSlot.
func (s *runnerSlot) Release(ctx context.Context) error {
	s.release.Do(func() {
		s.stop()
		s.renewing.Wait()
		if err := s.drop(ctx); err != nil {
			s.releaseErr = fmt.Errorf("release runner slot: %w", err)
		}
	})
	return s.releaseErr
}

func (s *runnerSlot) drop(ctx context.Context) error {
	return s.redis.run(context.WithoutCancel(ctx), dropSlotScript, slotKeys, s.id, slotChannel).Err()
}
