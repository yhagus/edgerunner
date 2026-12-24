package biz

import (
	"context"
	"encoding/json"
	"errors"
)

// EventsLost is the type of the event that tells a viewer that events are
// missing at this point, because they are no longer kept or never arrived. The
// viewer loads the subject from the API again and goes on with the events that
// follow, which start with the oldest one still kept.
const EventsLost = "reset"

var (
	// ErrSubjectFinished rejects an event for a subject after its final event.
	ErrSubjectFinished = errors.New("the subject has had its final event")
	// ErrEventTooLarge rejects an event that a viewer would never receive.
	ErrEventTooLarge = errors.New("the event is too large")
)

// LiveEvents carries what happens to a subject, such as a Chat Thread or a
// Test Run, to its viewers in any process. A subject is named by its kind and
// ID, as in "test-run:<id>", and needs no preparation. Events are kept for a
// while so that a viewer can catch up; they are not a record.
//
// Every method returns an error matching Unavailable within seconds when
// Redis cannot be reached.
type LiveEvents interface {
	// Publish appends an event with data encoded as JSON. It never waits for
	// viewers. Events appear in the order in which the calls return.
	//
	// After an error the event may be missing. Viewers learn that with the next
	// event this process publishes for the subject, so the work goes on.
	Publish(ctx context.Context, subject, eventType string, data any) error
	// Finish publishes the final event of a subject: viewers stop following
	// after it. Try it again after an error other than ErrSubjectFinished,
	// because viewers wait for it.
	Finish(ctx context.Context, subject, eventType string, data any) error
	// Follow passes the events of subject after the event with the ID after to
	// send, in order and each once: those that are kept, then new ones. An
	// empty ID starts at the subject's first event.
	//
	// The first call to send comes at once and may have no events. Later calls
	// without events come at a steady interval while nothing happens, so that
	// send can check on its viewer. A slow send delays only this viewer.
	//
	// Follow returns nil after the final event, without calling send when the
	// viewer had seen that one. Otherwise it returns the error of send, of ctx
	// or of Redis.
	Follow(ctx context.Context, subject, after string, send func([]LiveEvent) error) error
}

// LiveEvent is an event as a viewer receives it.
type LiveEvent struct {
	// ID resumes after this event. It is empty for EventsLost.
	ID   string
	Type string
	// Data is JSON without line breaks.
	Data json.RawMessage
}
