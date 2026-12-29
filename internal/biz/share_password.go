package biz

import "context"

type sharePasswordKey struct{}

// WithSharePassword carries recipient credentials only for this request.
func WithSharePassword(ctx context.Context, password string) context.Context {
	return context.WithValue(ctx, sharePasswordKey{}, password)
}

func SharePassword(ctx context.Context) string {
	password, _ := ctx.Value(sharePasswordKey{}).(string)
	return password
}
