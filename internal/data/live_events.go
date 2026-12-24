package data

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

const (
	// maxEventBytes is the largest event. It has room for the largest text a
	// runner reports with every character escaped.
	maxEventBytes = 512 << 10
	// followBatch is how many events a viewer reads at once.
	followBatch = 500
)

// eventTypes are the types an event can have. EventSource uses "open" and
// "error" for the connection itself.
var eventTypes = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)

// LiveEventLimits bounds what Redis keeps of one subject. Zero values select
// the defaults.
type LiveEventLimits struct {
	// Events and Bytes are how much is kept; the oldest events go first. The
	// defaults are 10,000 events and 4 MiB.
	Events, Bytes int
	// Retention is how long events are kept after the latest one, 2 hours by
	// default. FinishedRetention replaces it after the final event, 10 minutes
	// by default.
	Retention, FinishedRetention time.Duration
}

// LiveEvents implements biz.LiveEvents. The zero value of the other fields
// than Redis selects the defaults. Share one between the publishers of a
// process: it remembers which subjects lost an event.
type LiveEvents struct {
	Redis  *Redis
	Limits LiveEventLimits
	// Idle is how often Follow calls send while nothing happens, 15 seconds by
	// default. It also bounds how long a viewer goes without noticing that
	// Redis is away.
	Idle time.Duration

	mu sync.Mutex
	// failed holds the subjects whose last event may not have been stored.
	failed map[string]struct{}
}

// A subject is stored as a list with its latest events and a hash with
//
//	epoch  when the subject started, which tells apart two lists of a subject
//	last   the number of the latest event, counting from 1
//	bytes  the size of the list
//	final  set once the latest event is the final one
//
// An event ID is "<epoch>-<number>". Numbers have no holes, so a viewer that
// needs a number below the oldest one in the list has missed something. The
// channel only wakes viewers up: they read the list, each at its own pace.
func subjectKeys(subject string) (keys []string, channel string) {
	return []string{"live:" + subject, "live:" + subject + ":events"}, "live:" + subject
}

// publishScript appends an event. It returns 0 when the subject is finished.
var publishScript = redis.NewScript(`
local state, events = KEYS[1], KEYS[2]
local event, final, failed = ARGV[1], ARGV[2] == '1', ARGV[3] == '1'
local max_events, max_bytes, retention, channel = tonumber(ARGV[4]), tonumber(ARGV[5]), ARGV[6], ARGV[7]
if redis.call('HEXISTS', state, 'final') == 1 then return 0 end
if redis.call('EXISTS', state) == 0 then
  local now = redis.call('TIME')
  redis.call('HSET', state, 'epoch', now[1] .. string.format('%06d', now[2]), 'last', 0)
  redis.call('DEL', events)
end
if failed then
  -- Skipping a number shows every viewer the hole.
  redis.call('HINCRBY', state, 'last', 1)
  redis.call('DEL', events)
end
redis.call('HINCRBY', state, 'last', 1)
local bytes = #event
if redis.call('RPUSH', events, event) == 1 then
  redis.call('HSET', state, 'bytes', bytes)
else
  bytes = redis.call('HINCRBY', state, 'bytes', bytes)
end
while redis.call('LLEN', events) > max_events or bytes > max_bytes do
  bytes = redis.call('HINCRBY', state, 'bytes', -#redis.call('LPOP', events))
end
if final then redis.call('HSET', state, 'final', 1) end
redis.call('PEXPIRE', state, retention)
redis.call('PEXPIRE', events, retention)
redis.call('PUBLISH', channel, '')
return 1`)

// readScript returns the events after a position as
// {epoch, number before the first event, latest number, lost, final, events}.
var readScript = redis.NewScript(`
local epoch, from, count = ARGV[1], tonumber(ARGV[2]), tonumber(ARGV[3])
local state = redis.call('HMGET', KEYS[1], 'epoch', 'last', 'final')
local current, last = state[1] or '', tonumber(state[2] or 0)
local oldest = last
if state[1] then oldest = last - redis.call('LLEN', KEYS[2]) end
local lost = (epoch ~= '' and epoch ~= current) or from < oldest or from > last
if lost then from = oldest end
local events = {}
if from < last then events = redis.call('LRANGE', KEYS[2], from - oldest, from - oldest + count - 1) end
return {current, from, last, lost and 1 or 0, state[3] and 1 or 0, events}`)

// Publish implements biz.LiveEvents.
func (l *LiveEvents) Publish(ctx context.Context, subject, eventType string, data any) error {
	return l.append(ctx, subject, eventType, data, false)
}

// Finish implements biz.LiveEvents.
func (l *LiveEvents) Finish(ctx context.Context, subject, eventType string, data any) error {
	return l.append(ctx, subject, eventType, data, true)
}

func (l *LiveEvents) append(ctx context.Context, subject, eventType string, data any, final bool) error {
	event, err := encodeEvent(eventType, data)
	if err != nil {
		return fmt.Errorf("publish live event: %w", err)
	}
	retention := cmp.Or(l.Limits.Retention, 2*time.Hour)
	if final {
		retention = cmp.Or(l.Limits.FinishedRetention, 10*time.Minute)
	}
	keys, channel := subjectKeys(subject)
	stored, err := l.Redis.run(ctx, publishScript, keys, event, final, l.hasFailed(subject),
		cmp.Or(l.Limits.Events, 10_000), cmp.Or(l.Limits.Bytes, 4<<20), retention.Milliseconds(), channel).Bool()
	l.setFailed(subject, err != nil)
	if err != nil {
		return fmt.Errorf("publish live event: %w", err)
	}
	if !stored {
		return fmt.Errorf("publish live event: %w", biz.ErrSubjectFinished)
	}
	return nil
}

func (l *LiveEvents) hasFailed(subject string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, failed := l.failed[subject]
	return failed
}

func (l *LiveEvents) setFailed(subject string, failed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case !failed:
		delete(l.failed, subject)
	case l.failed == nil:
		l.failed = map[string]struct{}{subject: {}}
	default:
		l.failed[subject] = struct{}{}
	}
}

// encodeEvent returns the stored form of an event: its type, a line break and
// its data as JSON, which has no line breaks.
func encodeEvent(eventType string, data any) ([]byte, error) {
	if !eventTypes.MatchString(eventType) || eventType == "open" || eventType == "error" || eventType == biz.EventsLost {
		return nil, fmt.Errorf("invalid event type %q", eventType)
	}
	var event bytes.Buffer
	event.WriteString(eventType + "\n")
	encoder := json.NewEncoder(&event)
	encoder.SetEscapeHTML(false) // Viewers parse the data; escaping only makes it larger.
	if err := encoder.Encode(data); err != nil {
		return nil, err
	}
	encoded := bytes.TrimSuffix(event.Bytes(), []byte("\n"))
	if len(encoded) > maxEventBytes {
		return nil, biz.ErrEventTooLarge
	}
	return encoded, nil
}

// position is the place of a viewer in a subject: after the event with this
// number. The zero position is the start of whatever the subject has.
type position struct {
	epoch  string
	number int64
}

// parsePosition reads an event ID. It comes from the viewer; one that never
// was an ID becomes a position that no subject has.
func parsePosition(id string) position {
	if id == "" {
		return position{}
	}
	epoch, number, _ := strings.Cut(id, "-")
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil || epoch == "" {
		return position{epoch: "unknown"}
	}
	return position{epoch, n}
}

func (p position) String() string { return p.epoch + "-" + strconv.FormatInt(p.number, 10) }

// Follow implements biz.LiveEvents.
func (l *LiveEvents) Follow(ctx context.Context, subject, after string, send func([]biz.LiveEvent) error) error {
	_, channel := subjectKeys(subject)
	wake, stop := l.Redis.wakeups(ctx, channel)
	defer stop()
	at := parsePosition(after)
	var quietUntil time.Time // Zero, so that the first call to send comes at once.
	for {
		page, err := l.read(ctx, subject, at)
		if err != nil {
			return fmt.Errorf("follow live events: %w", err)
		}
		at = page.next
		if len(page.events) > 0 || !page.finished && !time.Now().Before(quietUntil) {
			if err := send(page.events); err != nil {
				return err
			}
			quietUntil = time.Now().Add(cmp.Or(l.Idle, 15*time.Second))
		}
		if page.finished {
			return nil
		}
		if page.more {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wake:
		case <-time.After(time.Until(quietUntil)):
		}
	}
}

// eventPage is what a viewer reads at once.
type eventPage struct {
	events []biz.LiveEvent
	next   position
	// more tells that later events are stored already, finished that next is
	// after the final event.
	more, finished bool
}

func (l *LiveEvents) read(ctx context.Context, subject string, at position) (eventPage, error) {
	keys, _ := subjectKeys(subject)
	reply, err := l.Redis.run(ctx, readScript, keys, at.epoch, at.number, followBatch).Slice()
	if err != nil {
		return eventPage{}, err
	}
	// The script fixes these types.
	next := position{reply[0].(string), reply[1].(int64)}
	last, lost, final, stored := reply[2].(int64), reply[3].(int64) == 1, reply[4].(int64) == 1, reply[5].([]any)
	var page eventPage
	if lost {
		page.events = append(page.events, biz.LiveEvent{Type: biz.EventsLost, Data: json.RawMessage("{}")})
	}
	for _, event := range stored {
		next.number++
		eventType, data, _ := strings.Cut(event.(string), "\n")
		page.events = append(page.events, biz.LiveEvent{ID: next.String(), Type: eventType, Data: json.RawMessage(data)})
	}
	page.next, page.more, page.finished = next, next.number < last, final && next.number == last
	return page, nil
}
