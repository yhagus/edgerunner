package data

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

// takeoverMemory is how long Redis keeps how a takeover ended.
const takeoverMemory = 10 * time.Minute

// Takeovers implements biz.Takeovers.
type Takeovers struct {
	Redis *Redis
	// TTL is how long control outlasts the latest sign of life, 30 seconds by
	// default, and Grace how long a closed preview has to come back, 10 seconds
	// by default.
	TTL, Grace time.Duration
}

func (t *Takeovers) ttl() time.Duration   { return cmp.Or(t.TTL, 30*time.Second) }
func (t *Takeovers) grace() time.Duration { return cmp.Or(t.Grace, 10*time.Second) }

// Beat implements biz.Takeovers.
func (t *Takeovers) Beat() time.Duration { return t.ttl() / 3 }

// A takeover is a hash. With a holder it has
//
//	id, user, name, session, viewer, claimed  the biz.TakeoverHolder
//	expires  when control ends, by the clock of Redis
//	lost     set after the preview of the holder closed
//	paused   set while the automation has stopped
//
// and without one how the last takeover ended: endReason, endUser, endName.
// closed is set when nobody can claim it any more. The channel only makes the
// followers look at the hash at once.
func takeoverKey(run string) (name, channel string) { return "takeover:" + run, "takeover:" + run }

// takeoverScript ends a takeover that is due, does one operation and returns
// whether that applied, the milliseconds left and the hash.
var takeoverScript = redis.NewScript(`
local key, op, id, value = KEYS[1], ARGV[1], ARGV[2], ARGV[3]
local ttl, grace = tonumber(ARGV[4]), tonumber(ARGV[5])
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
local applied, changed = 0, false
local function get(field) return redis.call('HGET', key, field) or '' end
local function left() return tonumber(get('expires')) - now end
local function last(ms) redis.call('HSET', key, 'expires', string.format('%.0f', now + ms)) end
local function finish(reason)
  local user, name = get('user'), get('name')
  redis.call('DEL', key)
  redis.call('HSET', key, 'endReason', reason, 'endUser', user, 'endName', name)
  changed = true
end

if get('id') ~= '' and left() <= 0 then finish(get('lost') ~= '' and 'disconnected' or 'expired') end
local holder = get('id')
if op == 'claim' then
  if holder == '' and get('closed') == '' then
    redis.call('DEL', key)
    redis.call('HSET', key, 'id', id, 'viewer', value, unpack(ARGV, 8))
    last(ttl)
    applied, changed = 1, true
  end
elseif op == 'close' then
  if holder ~= '' then finish('run_ended') end
  redis.call('HSET', key, 'closed', '1')
  applied = 1
elseif holder == '' then
  -- There is nothing to change.
elseif op == 'alive' and get('viewer') == value then
  if get('lost') == '' then last(ttl) end
  applied = 1
elseif op == 'disconnect' and get('viewer') == value then
  redis.call('HSET', key, 'lost', '1')
  last(math.min(left(), grace))
  applied, changed = 1, true
elseif holder == id then
  applied = 1
  if op == 'renew' then
    if value ~= '' and value ~= get('viewer') then
      redis.call('HSET', key, 'viewer', value)
      redis.call('HDEL', key, 'lost')
      changed = true
    end
    if get('lost') == '' then last(ttl) end
  elseif op == 'pause' then
    changed = get('paused') ~= value
    redis.call('HSET', key, 'paused', value)
  elseif op == 'end' then
    finish(value)
  end
end

if redis.call('EXISTS', key) == 1 then redis.call('PEXPIRE', key, ttl + tonumber(ARGV[6])) end
if changed then redis.call('PUBLISH', ARGV[7], '') end
return {applied, get('id') ~= '' and left() or 0, redis.call('HGETALL', key)}`)

// do runs one operation. holder are the fields of a new holder.
func (t *Takeovers) do(ctx context.Context, run, operation, id, value string, holder ...any) (applied bool, _ biz.Takeover, err error) {
	name, channel := takeoverKey(run)
	args := append([]any{operation, id, value, t.ttl().Milliseconds(), t.grace().Milliseconds(), takeoverMemory.Milliseconds(), channel}, holder...)
	// Whatever time is left counts from now at the earliest.
	asked := time.Now()
	reply, err := t.Redis.run(ctx, takeoverScript, []string{name}, args...).Slice()
	if err != nil {
		return false, biz.Takeover{}, fmt.Errorf("%s takeover: %w", operation, err)
	}
	fields := map[string]string{}
	list := reply[2].([]any)
	for i := 0; i < len(list); i += 2 {
		fields[list[i].(string)] = list[i+1].(string)
	}
	takeover := biz.Takeover{Closed: fields["closed"] != ""}
	switch {
	case fields["id"] != "":
		claimed, err := strconv.ParseInt(fields["claimed"], 10, 64)
		if err != nil {
			return false, biz.Takeover{}, fmt.Errorf("read takeover: %w", err)
		}
		takeover.Holder = &biz.TakeoverHolder{ID: fields["id"], User: biz.TestRunUser{ID: fields["user"], Name: fields["name"]},
			SessionID: fields["session"], ViewerID: fields["viewer"], ClaimedAt: time.UnixMilli(claimed).UTC()}
		takeover.ExpiresAt = asked.Add(time.Duration(reply[1].(int64)) * time.Millisecond)
		takeover.Paused = fields["paused"] == "1"
	case fields["endReason"] != "":
		takeover.Ended = &biz.TakeoverEnd{Reason: biz.TakeoverEndReason(fields["endReason"]), User: biz.TestRunUser{ID: fields["endUser"], Name: fields["endName"]}}
	}
	return reply[0].(int64) == 1, takeover, nil
}

// Claim implements biz.Takeovers.
func (t *Takeovers) Claim(ctx context.Context, run string, holder biz.TakeoverHolder) (biz.Takeover, error) {
	applied, takeover, err := t.do(ctx, run, "claim", holder.ID, holder.ViewerID, "user", holder.User.ID, "name", holder.User.Name,
		"session", holder.SessionID, "claimed", holder.ClaimedAt.UnixMilli())
	switch {
	case err != nil || applied:
		return takeover, err
	case takeover.Holder != nil:
		return biz.Takeover{}, &biz.TakeoverHeldError{Holder: *takeover.Holder}
	default:
		return biz.Takeover{}, biz.ErrTakeoverClosed
	}
}

// Renew implements biz.Takeovers.
func (t *Takeovers) Renew(ctx context.Context, run, id, viewerID string) (biz.Takeover, error) {
	applied, takeover, err := t.do(ctx, run, "renew", id, viewerID)
	if err == nil && !applied {
		return biz.Takeover{}, biz.TakeoverLost
	}
	return takeover, err
}

// End implements biz.Takeovers.
func (t *Takeovers) End(ctx context.Context, run, id string, reason biz.TakeoverEndReason) error {
	_, _, err := t.do(ctx, run, "end", id, string(reason))
	return err
}

// SetPaused implements biz.Takeovers.
func (t *Takeovers) SetPaused(ctx context.Context, run, id string, paused bool) error {
	value := ""
	if paused {
		value = "1"
	}
	_, _, err := t.do(ctx, run, "pause", id, value)
	return err
}

// Close implements biz.Takeovers.
func (t *Takeovers) Close(ctx context.Context, run string) error {
	_, _, err := t.do(ctx, run, "close", "", "")
	return err
}

// Current implements biz.Takeovers.
func (t *Takeovers) Current(ctx context.Context, run string) (biz.Takeover, error) {
	_, takeover, err := t.do(ctx, run, "look", "", "")
	return takeover, err
}

// Alive implements biz.Takeovers.
func (t *Takeovers) Alive(ctx context.Context, run, viewerID string) error {
	_, _, err := t.do(ctx, run, "alive", "", viewerID)
	return err
}

// Disconnect implements biz.Takeovers.
func (t *Takeovers) Disconnect(ctx context.Context, run, viewerID string) error {
	_, _, err := t.do(ctx, run, "disconnect", "", viewerID)
	return err
}

// Follow implements biz.Takeovers.
func (t *Takeovers) Follow(ctx context.Context, run string, seen func(biz.Takeover)) {
	_, channel := takeoverKey(run)
	wake, stop := t.Redis.wakeups(ctx, channel)
	defer stop()
	for {
		wait := t.ttl() / 5
		takeover, err := t.Current(ctx, run)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			seen(takeover)
			if takeover.Holder != nil {
				// Look right after control may have ended.
				wait = min(wait, time.Until(takeover.ExpiresAt)+10*time.Millisecond)
			}
		} else {
			wait = t.ttl() / 15
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(wait):
		}
	}
}

var attendScript = redis.NewScript(`return redis.call('SET', KEYS[1], '1', 'NX', 'PX', ARGV[1]) and 1 or 0`)

// Attend implements biz.Takeovers.
func (t *Takeovers) Attend(ctx context.Context, viewerID string) (bool, error) {
	first, err := t.Redis.run(ctx, attendScript, []string{"viewer:" + viewerID}, biz.ViewerTTL.Milliseconds()).Bool()
	if err != nil {
		return false, fmt.Errorf("attend viewer: %w", err)
	}
	return first, nil
}
