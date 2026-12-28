package data

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
)

// scriptTimeout bounds one script call, including connecting to Redis.
const scriptTimeout = 2 * time.Second

// run executes script. A failure matches biz.Unavailable unless ctx ended.
func (r *Redis) run(ctx context.Context, script *redis.Script, keys []string, args ...any) *redis.Cmd {
	callCtx, cancel := context.WithTimeout(ctx, scriptTimeout)
	defer cancel()
	reply := script.Run(callCtx, r.client, keys, args...)
	// The connection has the deadline of ctx too, and may notice it first.
	deadline, limited := ctx.Deadline()
	switch err := reply.Err(); {
	case err == nil:
	case ctx.Err() != nil:
		reply.SetErr(ctx.Err())
	case limited && !time.Now().Before(deadline):
		reply.SetErr(context.DeadlineExceeded)
	default:
		reply.SetErr(fmt.Errorf("%w: %w", biz.Unavailable, err))
	}
	return reply
}

// wakeups signals whenever something was published on channel, and also after
// every connect, because messages may have been missed before it. Signals
// merge, so each one only says to look at the stored state again. While Redis
// is away there are none: look from time to time as well. The caller calls
// stop.
func (r *Redis) wakeups(ctx context.Context, channel string) (wake <-chan struct{}, stop func()) {
	signal := make(chan struct{}, 1)
	pubsub := r.client.Subscribe(ctx) // Without a channel this does not connect yet.
	var listener sync.WaitGroup
	listener.Go(func() {
		_ = pubsub.Subscribe(ctx, channel) // Receiving below tries again until stop.
		for range pubsub.ChannelWithSubscriptions() {
			select {
			case signal <- struct{}{}:
			default:
			}
		}
	})
	return signal, func() {
		_ = pubsub.Close() // The connection is of no more use either way.
		listener.Wait()
	}
}
