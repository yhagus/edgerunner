package data

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// AccessChanges implements biz.AccessChanges.
type AccessChanges struct{ Redis *Redis }

func accessChannel(userID string) string { return "access:" + userID }

var announceScript = redis.NewScript(`return redis.call('PUBLISH', ARGV[1], '')`)

// Announce implements biz.AccessChanges.
func (a *AccessChanges) Announce(ctx context.Context, userID string) error {
	if err := a.Redis.run(ctx, announceScript, nil, accessChannel(userID)).Err(); err != nil {
		return fmt.Errorf("announce changed access: %w", err)
	}
	return nil
}

// Watch implements biz.AccessChanges.
func (a *AccessChanges) Watch(ctx context.Context, userID string) (changed <-chan struct{}, stop func()) {
	return a.Redis.wakeups(ctx, accessChannel(userID))
}
