package service

import (
	"context"
	"net/http"
)

type shareActivityKey struct{}

// TrackShareResponse defers counters until the HTTP transport writes the whole response.
func TrackShareResponse(ctx context.Context) (context.Context, func() error) {
	var complete func() error
	ctx = context.WithValue(ctx, derivativeKey{}, new(http.HandlerFunc))
	return context.WithValue(ctx, shareActivityKey{}, &complete), func() error {
		if complete != nil {
			return complete()
		}
		return nil
	}
}

type shareActivityStore interface {
	RecordShareActivity(ctx context.Context, token string, download, finding bool) error
}

func recordShareActivity(ctx context.Context, store shareActivityStore, token string, download, finding bool) {
	if target, ok := ctx.Value(shareActivityKey{}).(*func() error); ok {
		*target = func() error { return store.RecordShareActivity(context.WithoutCancel(ctx), token, download, finding) }
	}
}
