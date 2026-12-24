package biz

import (
	"context"
	"errors"
)

// Why the contexts of a Lease ended, as context.Cause tells.
var (
	// ErrLeaseLost ends work whose lease may now belong to somebody else.
	ErrLeaseLost = errors.New("the lease was lost")
	// ErrStopRequested ends work that Leases.Stop asked to stop.
	ErrStopRequested = errors.New("the lease holder was asked to stop")
)

// ErrLeaseNotHeld reports that the named owner does not hold the lease.
var ErrLeaseNotHeld = errors.New("the lease is not held by this owner")

// LeaseHeldError rejects a second holder of a lease.
type LeaseHeldError struct {
	// Owner is who holds the lease.
	Owner string
}

func (e *LeaseHeldError) Error() string { return "the lease is held by " + e.Owner }

// Leases grants exclusive ownership of keys across processes, such as the one
// active turn of a Chat Thread. A key is named by its kind and ID, as in
// "chat-turn:<thread ID>". An owner is any text that identifies the holder and
// what it holds the lease for, such as the ID of the turn.
//
// Every method returns an error matching Unavailable within seconds when
// Redis cannot be reached.
type Leases interface {
	// Acquire takes the lease on key for owner or returns a *LeaseHeldError.
	// The holder renews it in the background until Release, which the caller
	// owes. Work that outlives a request needs a ctx that does too: see
	// Lease.Work.
	Acquire(ctx context.Context, key, owner string) (Lease, error)
	// Owner returns who holds the lease on key, or "" when nobody does.
	Owner(ctx context.Context, key string) (string, error)
	// Stop asks owner, in whatever process, to stop the work under its lease
	// on key and returns without waiting for that. ErrLeaseNotHeld means that
	// there is nothing to stop: the work ended or its process died.
	Stop(ctx context.Context, key, owner string) error
}

// Lease is exclusive ownership of a key. When the holder's process dies or
// loses Redis, the lease ends by itself. The holder learns of that a few
// seconds before anybody else can take the lease, and stops within them.
type Lease interface {
	// Work is for what the lease guards. It ends when that has to stop: with
	// the ctx given to Acquire, on Leases.Stop (cause ErrStopRequested), and
	// with Held.
	Work() context.Context
	// Held is for cleaning up and saving results after Work ended. It ends
	// only when the lease is lost (cause ErrLeaseLost) or released.
	Held() context.Context
	// Release ends both contexts and frees the key unless the lease was lost.
	// It works after ctx ended. After an error the lease ends by itself.
	// Releasing again does nothing.
	Release(ctx context.Context) error
}
