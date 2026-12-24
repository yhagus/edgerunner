package server

import (
	"fmt"
	"net/http"
	"time"

	"edgerunner/internal/biz"
)

// reconnectDelay is how long a browser waits before it connects again.
const reconnectDelay = 2 * time.Second

// ServeLiveEvents streams the events of subject as server-sent events until
// the final one. Call it from the Serve of a RawRoute with Live set, after
// checking that the subject exists and belongs to what the path names.
//
// A client resumes with the ID of the last event it has, in the Last-Event-ID
// header that EventSource sends when it reconnects, or in the query parameter
// lastEventId for a new EventSource. When it has the final event already, the
// answer is 204, which stops EventSource from reconnecting.
func ServeLiveEvents(w http.ResponseWriter, r *http.Request, events biz.LiveEvents, subject string) error {
	after := r.Header.Get("Last-Event-ID")
	if after == "" {
		after = r.URL.Query().Get("lastEventId")
	}
	header := w.Header()
	begin := func() {
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-store, no-transform") // A compressing proxy would hold events back.
		header.Set("X-Accel-Buffering", "no")                 // So would a buffering nginx.
	}
	if r.Method == http.MethodHead {
		begin()
		return nil
	}
	begun := false
	err := events.Follow(r.Context(), subject, after, func(batch []biz.LiveEvent) error {
		switch {
		case !begun:
			begun = true
			begin()
			if _, err := fmt.Fprintf(w, "retry: %d\n\n", reconnectDelay.Milliseconds()); err != nil {
				return err
			}
		case len(batch) == 0:
			// A comment keeps proxies from closing an idle connection and finds
			// out whether the client is still there.
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return err
			}
		}
		for _, event := range batch {
			if err := writeEvent(w, event); err != nil {
				return err
			}
		}
		return http.NewResponseController(w).Flush()
	})
	if err == nil && !begun {
		w.WriteHeader(http.StatusNoContent)
	}
	return err
}

// writeEvent writes one event. Its type and data have no line breaks, which
// would end the field.
func writeEvent(w http.ResponseWriter, event biz.LiveEvent) error {
	if event.ID != "" {
		if _, err := fmt.Fprintf(w, "id: %s\n", event.ID); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, event.Data)
	return err
}
