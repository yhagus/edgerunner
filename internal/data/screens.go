package data

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

const (
	// maxScreenChunk is the most bytes in one element of a queue.
	maxScreenChunk = 64 << 10
	// acceptTimeout is how long a viewer waits for the worker to take the call.
	acceptTimeout = 10 * time.Second
)

// Screens implements biz.Screens. The API and the workers may run on different
// hosts and have only Redis in common, so the bytes of each viewer pass
// through it, a few milliseconds at a time.
type Screens struct {
	Redis *Redis
	// TTL is how long Redis keeps what belongs to a process that died, 15
	// seconds by default. The other side notices after two thirds of it.
	TTL time.Duration
	// Window is how many bytes may wait in Redis for each side of a connection,
	// 512 KiB by default. The sender waits when it is used up.
	Window int
}

func (s *Screens) ttl() time.Duration { return cmp.Or(s.TTL, 15*time.Second) }
func (s *Screens) window() int        { return cmp.Or(s.Window, 512<<10) }
func (s *Screens) chunk() int         { return min(maxScreenChunk, s.window()) }

// A screen on offer is a key that expires with its worker, and a list of the
// calls that the worker has not taken yet. A call is the ID of a line.
func screenKeys(screen string) (offer, calls, channel string) {
	return "screen:" + screen, "screen:" + screen + ":calls", "screen:" + screen
}

// offerScript renews an offer and takes the calls.
var offerScript = redis.NewScript(`
redis.call('SET', KEYS[1], '1', 'PX', ARGV[1])
local calls = redis.call('LRANGE', KEYS[2], 0, -1)
redis.call('DEL', KEYS[2])
return calls`)

// withdrawScript ends an offer and returns the calls that came too late.
var withdrawScript = redis.NewScript(`
local calls = redis.call('LRANGE', KEYS[2], 0, -1)
redis.call('DEL', KEYS[1], KEYS[2])
return calls`)

// callScript opens a line to a screen on offer.
var callScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
redis.call('HSET', KEYS[3], 'open', '1')
redis.call('PEXPIRE', KEYS[3], ARGV[2])
redis.call('RPUSH', KEYS[2], ARGV[1])
redis.call('PEXPIRE', KEYS[2], ARGV[2])
redis.call('PUBLISH', ARGV[3], '')
return 1`)

// Offer implements biz.Screens.
func (s *Screens) Offer(ctx context.Context, screen string, limit int, watch func(ctx context.Context, viewer io.ReadWriter)) {
	offer, calls, channel := screenKeys(screen)
	keys := []string{offer, calls}
	wake, stop := s.Redis.wakeups(ctx, channel)
	defer stop()
	var viewers sync.WaitGroup
	defer viewers.Wait()
	free := make(chan struct{}, limit)
	defer func() {
		late, err := s.Redis.run(context.WithoutCancel(ctx), withdrawScript, keys).StringSlice()
		if err != nil {
			return // The offer expires, and with it the calls.
		}
		for _, id := range late {
			s.hangUp(ctx, id, lineEnded)
		}
	}()
	for {
		// After an error the viewers are still there: try again soon.
		ids, _ := s.Redis.run(ctx, offerScript, keys, s.ttl().Milliseconds()).StringSlice()
		for _, id := range ids {
			select {
			case free <- struct{}{}:
			default:
				s.hangUp(ctx, id, lineBusy)
				continue
			}
			viewers.Go(func() {
				defer func() { <-free }()
				viewer := s.pickUp(ctx, id, sideWorker)
				defer viewer.Close()
				watch(ctx, viewer)
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(s.ttl() / 5):
		}
	}
}

// Connect implements biz.Screens.
func (s *Screens) Connect(ctx context.Context, screen string) (io.ReadWriteCloser, error) {
	offer, calls, channel := screenKeys(screen)
	id := rand.Text()
	taken, err := s.Redis.run(ctx, callScript, []string{offer, calls, lineKey(id)}, id, s.ttl().Milliseconds(), channel).Bool()
	if err != nil {
		return nil, fmt.Errorf("connect to a screen: %w", err)
	}
	if !taken {
		return nil, biz.ErrNoScreen
	}
	l := s.pickUp(ctx, id, sideViewer)
	select {
	case <-l.answered:
		return l, nil
	case <-l.life.Done():
		err = context.Cause(l.life)
	case <-time.After(acceptTimeout):
		err = biz.ErrNoScreen
	}
	l.Close()
	if errors.Is(err, io.EOF) { // It hung up instead of answering.
		err = biz.ErrNoScreen
	}
	return nil, err
}

// The sides of a line.
const (
	sideViewer = "viewer"
	sideWorker = "worker"
)

// Why a line was closed.
const (
	lineEnded = "ended"
	lineBusy  = "busy"
)

// A line between a viewer and a worker is a hash with
//
//	seen:<side>    when the side was last there, by the clock of Redis
//	queued:<side>  how many bytes wait for the side
//	closed         why the line ended
//
// and a list with the bytes for each side. All expire together unless a side
// is there. The channel of a side wakes it up when bytes arrive, when there is
// room again for its own, and at the end.
func lineKey(id string) string           { return "line:" + id }
func queueKey(id, side string) string    { return "line:" + id + ":" + side }
func lineChannel(id, side string) string { return queueKey(id, side) }
func queuedField(side string) string     { return "queued:" + side }
func seenField(side string) string       { return "seen:" + side }
func otherSide(side string) (other string) {
	return map[string]string{sideViewer: sideWorker, sideWorker: sideViewer}[side]
}

// beatScript shows that a side is there. It returns how many milliseconds ago
// the other one was, or -1 when it never was, or -2 when the line is gone; and
// why the line was closed.
var beatScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return {-2, ''} end
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
if redis.call('HSET', KEYS[1], ARGV[1], string.format('%.0f', now)) == 1 then redis.call('PUBLISH', ARGV[4], '') end
for _, key in ipairs(KEYS) do redis.call('PEXPIRE', key, ARGV[3]) end
local state = redis.call('HMGET', KEYS[1], ARGV[2], 'closed')
return {state[1] and now - state[1] or -1, state[2] or ''}`)

// sendScript queues bytes for the other side. It returns 0 when there is no
// room for them and -1 when the line has ended.
var sendScript = redis.NewScript(`
local data, queued, window = ARGV[1], ARGV[2], tonumber(ARGV[3])
if redis.call('EXISTS', KEYS[1]) == 0 or redis.call('HEXISTS', KEYS[1], 'closed') == 1 then return -1 end
local waiting = tonumber(redis.call('HGET', KEYS[1], queued) or 0)
if waiting > 0 and waiting + #data > window then return 0 end
redis.call('RPUSH', KEYS[2], data)
redis.call('PEXPIRE', KEYS[2], redis.call('PTTL', KEYS[1]))
redis.call('HINCRBY', KEYS[1], queued, #data)
redis.call('PUBLISH', ARGV[4], '')
return 1`)

// receiveScript takes some of the bytes for a side. It returns them, why the
// line was closed, and 0 when the line is gone. Only a sender that may wait for
// room is woken up.
var receiveScript = redis.NewScript(`
local queued, most, full = ARGV[1], tonumber(ARGV[2]), tonumber(ARGV[3])
if redis.call('EXISTS', KEYS[1]) == 0 then return {'', '', 0} end
local parts, bytes = {}, 0
while bytes < most do
  local part = redis.call('LPOP', KEYS[2])
  if not part then break end
  parts[#parts + 1] = part
  bytes = bytes + #part
end
if bytes > 0 then
  local left = redis.call('HINCRBY', KEYS[1], queued, -bytes)
  if left + bytes > full then redis.call('PUBLISH', ARGV[4], '') end
end
return {table.concat(parts), redis.call('HGET', KEYS[1], 'closed') or '', 1}`)

// hangUpScript closes a line. The bytes in it can still be read for a while.
var hangUpScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
redis.call('HSETNX', KEYS[1], 'closed', ARGV[1])
redis.call('PUBLISH', ARGV[2], '')
redis.call('PUBLISH', ARGV[3], '')
return 1`)

func (s *Screens) hangUp(ctx context.Context, id, why string) {
	_ = s.Redis.run(context.WithoutCancel(ctx), hangUpScript, []string{lineKey(id)}, why,
		lineChannel(id, sideViewer), lineChannel(id, sideWorker)).Err() // Otherwise it expires.
}

// errSideLost ends a line whose other side has died or cannot reach Redis.
var errSideLost = errors.New("the other side of the connection is lost")

// line is one side of a line. Reading and writing may happen at the same time,
// each from one goroutine.
type line struct {
	screens  *Screens
	id, side string

	// life ends when the line is of no more use to this side: with the ctx it
	// was picked up with, on Close, or when a side is lost.
	life context.Context
	end  context.CancelCauseFunc
	// answered is closed when the other side was there.
	answered chan struct{}
	// readable and writable get a value when it is worth looking again.
	readable, writable chan struct{}
	keeping            sync.WaitGroup
	closing            sync.Once

	// received is what Read has not returned yet.
	received []byte
}

// pickUp starts one side of a line.
func (s *Screens) pickUp(ctx context.Context, id, side string) *line {
	l := &line{screens: s, id: id, side: side, answered: make(chan struct{}), readable: make(chan struct{}, 1), writable: make(chan struct{}, 1)}
	l.life, l.end = context.WithCancelCause(ctx)
	l.keeping.Go(l.keep)
	return l
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// keep shows that this side is there, and watches the other one.
func (l *line) keep() {
	other := otherSide(l.side)
	keys := []string{lineKey(l.id), queueKey(l.id, l.side), queueKey(l.id, other)}
	ttl := l.screens.ttl()
	wake, stop := l.screens.Redis.wakeups(l.life, lineChannel(l.id, l.side))
	defer stop()
	confirmed := time.Now()
	var next time.Time // Zero, so that the other side learns of this one at once.
	answered := false
	for {
		if !answered || !time.Now().Before(next) {
			reply, err := l.screens.Redis.run(l.life, beatScript, keys, seenField(l.side), seenField(other), ttl.Milliseconds(), lineChannel(l.id, other)).Slice()
			switch {
			case err != nil && time.Since(confirmed) > ttl*2/3:
				l.end(err)
				return
			case err != nil: // Try again soon.
			case reply[1].(string) == lineBusy:
				l.end(biz.ErrTooManyViewers)
				return
			case !answered && reply[1].(string) != "":
				l.end(io.EOF)
				return
			case reply[0].(int64) == -2, reply[0].(int64) > (ttl * 2 / 3).Milliseconds():
				l.end(errSideLost)
				return
			default:
				confirmed = time.Now()
				if reply[0].(int64) >= 0 && !answered {
					answered = true
					close(l.answered)
				}
			}
			next = time.Now().Add(ttl / 5)
		}
		select {
		case <-l.life.Done():
			return
		case <-wake:
			signal(l.readable)
			signal(l.writable)
		case <-time.After(ttl / 15):
		}
	}
}

// Read implements io.Reader. See biz.Screens for its errors.
func (l *line) Read(p []byte) (int, error) {
	for len(l.received) == 0 {
		if l.life.Err() != nil {
			return 0, context.Cause(l.life)
		}
		screens := l.screens
		reply, err := screens.Redis.run(l.life, receiveScript, []string{lineKey(l.id), queueKey(l.id, l.side)},
			queuedField(l.side), maxScreenChunk, screens.window()-screens.chunk(), lineChannel(l.id, otherSide(l.side))).Slice()
		if err != nil {
			l.end(err) // Bytes may be missing now.
			return 0, context.Cause(l.life)
		}
		l.received = []byte(reply[0].(string))
		switch {
		case len(l.received) > 0:
		case reply[1].(string) != "":
			return 0, io.EOF
		case reply[2].(int64) == 0:
			return 0, errSideLost
		default:
			select {
			case <-l.life.Done():
			case <-l.readable:
			}
		}
	}
	n := copy(p, l.received)
	l.received = l.received[n:]
	return n, nil
}

// Write implements io.Writer. It waits until there is room for p.
func (l *line) Write(p []byte) (int, error) {
	screens, other, written := l.screens, otherSide(l.side), 0
	for len(p) > 0 {
		if l.life.Err() != nil {
			return written, context.Cause(l.life)
		}
		n := min(len(p), screens.chunk())
		state, err := screens.Redis.run(l.life, sendScript, []string{lineKey(l.id), queueKey(l.id, other)},
			p[:n], queuedField(other), screens.window(), lineChannel(l.id, other)).Int()
		switch {
		case err != nil:
			l.end(err) // Nobody knows whether the bytes were queued.
			return written, context.Cause(l.life)
		case state < 0:
			return written, io.ErrClosedPipe
		case state > 0:
			written, p = written+n, p[n:]
		default:
			select {
			case <-l.life.Done():
			case <-l.writable:
			}
		}
	}
	return written, nil
}

// Close hangs up. The other side still reads what was written before.
func (l *line) Close() error {
	l.closing.Do(func() {
		l.screens.hangUp(l.life, l.id, lineEnded)
		l.end(io.ErrClosedPipe)
		l.keeping.Wait()
	})
	return nil
}
