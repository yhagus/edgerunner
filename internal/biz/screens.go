package biz

import (
	"context"
	"errors"
	"io"
)

// Why nobody can watch a screen right now.
var (
	// ErrNoScreen reports that no process offers the screen.
	ErrNoScreen = errors.New("nobody offers this screen")
	// ErrTooManyViewers rejects a viewer beyond the limit of the screen.
	ErrTooManyViewers = errors.New("the screen has too many viewers")
)

// Screens connects the viewers of live browsers, which come to any process
// that serves the API, with the worker that has the runner. A screen is named
// by the ID of its Test Run.
//
// Every viewer has a connection of its own that holds a small, fixed amount of
// data: a viewer who does not read slows down nothing but itself.
type Screens interface {
	// Offer lets up to limit viewers at a time connect to the screen until ctx
	// ends. It calls watch for each of them in a goroutine of its own, and
	// returns after all of these calls have. The ctx of a call ends with that
	// of Offer; its viewer is gone when reading fails, and disconnected when
	// watch returns. Offer goes on while Redis is away.
	Offer(ctx context.Context, screen string, limit int, watch func(ctx context.Context, viewer io.ReadWriter))
	// Connect returns a connection to the screen, which the caller closes and
	// which ends with ctx. It returns ErrNoScreen, ErrTooManyViewers or an
	// error matching Unavailable. Reading returns io.EOF when the other side
	// hung up, and another error when it is lost.
	Connect(ctx context.Context, screen string) (io.ReadWriteCloser, error)
}
