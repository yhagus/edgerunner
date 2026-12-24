package data

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

const (
	// defaultRequestTTL is how long a request waits without a deadline.
	defaultRequestTTL = 10 * time.Second
	// requestPoll is how often either side looks when no message arrives.
	requestPoll = time.Second
)

// AuthStateRequests implements biz.AuthStateRequests. A request is a key that
// expires when its sender gives up, and its ID waits in the list of the run.
// The answer is a key as well. Neither holds a session.
type AuthStateRequests struct {
	Redis  *Redis
	Logger *slog.Logger
}

func requestsKey(run string) string { return "auth-state-requests:" + run }
func requestKey(id string) string   { return "auth-state-request:" + id }
func answerKey(id string) string    { return "auth-state-answer:" + id }

var askScript = redis.NewScript(`
redis.call('SET', KEYS[2], ARGV[2], 'PX', ARGV[3])
redis.call('RPUSH', KEYS[1], ARGV[1])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
redis.call('PUBLISH', KEYS[1], '')
return 1`)

// takeScript returns the next request, or nothing, with the ID and the
// milliseconds left.
var takeScript = redis.NewScript(`
while true do
  local id = redis.call('LPOP', KEYS[1])
  if not id then return {} end
  local request = redis.call('GET', ARGV[1] .. id)
  if request then return {id, request, redis.call('PTTL', ARGV[1] .. id)} end
end`)

var answerScript = redis.NewScript(`
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
redis.call('PUBLISH', KEYS[1], '')
return 1`)

var fetchScript = redis.NewScript(`return redis.call('GETDEL', KEYS[1]) or ''`)

// Send implements biz.AuthStateRequests.
func (r *AuthStateRequests) Send(ctx context.Context, run string, request biz.AuthStateRequest) (biz.AuthStateAnswer, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return biz.AuthStateAnswer{}, err
	}
	ttl := defaultRequestTTL
	if deadline, ok := ctx.Deadline(); ok {
		ttl = time.Until(deadline)
	}
	if ttl < time.Millisecond {
		return biz.AuthStateAnswer{}, context.DeadlineExceeded
	}
	id := rand.Text()
	wake, stop := r.Redis.wakeups(ctx, answerKey(id))
	defer stop()
	if err := r.Redis.run(ctx, askScript, []string{requestsKey(run), requestKey(id)}, id, body, ttl.Milliseconds()).Err(); err != nil {
		return biz.AuthStateAnswer{}, fmt.Errorf("request browser auth state: %w", err)
	}
	for {
		reply, err := r.Redis.run(ctx, fetchScript, []string{answerKey(id)}).Text()
		if err != nil {
			return biz.AuthStateAnswer{}, fmt.Errorf("await browser auth state: %w", err)
		}
		if reply != "" {
			var answer biz.AuthStateAnswer
			err := json.Unmarshal([]byte(reply), &answer)
			return answer, err
		}
		select {
		case <-ctx.Done():
			return biz.AuthStateAnswer{}, ctx.Err()
		case <-wake:
		case <-time.After(requestPoll):
		}
	}
}

// Serve implements biz.AuthStateRequests.
func (r *AuthStateRequests) Serve(ctx context.Context, run string, answer func(ctx context.Context, request biz.AuthStateRequest) biz.AuthStateAnswer) {
	wake, stop := r.Redis.wakeups(ctx, requestsKey(run))
	defer stop()
	for ctx.Err() == nil {
		next, err := r.Redis.run(ctx, takeScript, []string{requestsKey(run)}, requestKey("")).Slice()
		if err == nil && len(next) == 3 {
			r.serve(ctx, next[0].(string), []byte(next[1].(string)), time.Duration(next[2].(int64))*time.Millisecond, answer)
			continue
		}
		select { // After an error the request is still there: try again soon.
		case <-ctx.Done():
		case <-wake:
		case <-time.After(requestPoll):
		}
	}
}

// serve answers one request, whose sender waits for the time left.
func (r *AuthStateRequests) serve(ctx context.Context, id string, body []byte, left time.Duration, answer func(ctx context.Context, request biz.AuthStateRequest) biz.AuthStateAnswer) {
	var request biz.AuthStateRequest
	if err := json.Unmarshal(body, &request); err != nil {
		r.Logger.ErrorContext(ctx, "request for a browser auth state not readable", "error", err)
		return
	}
	work, cancel := context.WithTimeout(ctx, left)
	defer cancel()
	reply, err := json.Marshal(answer(work, request))
	if err == nil {
		// Also when the run ends just now.
		err = r.Redis.run(context.WithoutCancel(ctx), answerScript, []string{answerKey(id)}, reply, defaultRequestTTL.Milliseconds()).Err()
	}
	if err != nil {
		r.Logger.WarnContext(ctx, "answer about a browser auth state not sent", "error", err)
	}
}
