package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"

	"edgerunner/internal/biz"
	"edgerunner/internal/rfb"
)

const (
	// pingInterval keeps proxies from closing a preview in which nothing moves,
	// and pongTimeout is after how long a silent viewer counts as gone.
	pingInterval = 15 * time.Second
	pongTimeout  = 40 * time.Second
	// maxViewerMessage is far above what a VNC client sends at once.
	maxViewerMessage = 2 << 20
	// goodbyeTimeout is how long a viewer may take to confirm the end.
	goodbyeTimeout = 2 * time.Second
	previewChunk   = 64 << 10
)

// previewClosing is how a preview ends: a WebSocket close code with a reason
// that the dashboard reads. The README lists them.
type previewClosing struct {
	code   int
	reason string
}

var (
	closedEnded    = previewClosing{websocket.CloseNormalClosure, "ended"}
	closedShutdown = previewClosing{websocket.CloseGoingAway, "shutdown"}
	closedAccess   = previewClosing{websocket.ClosePolicyViolation, "access_lost"}
	closedProtocol = previewClosing{websocket.CloseProtocolError, "protocol"}
	closedFull     = previewClosing{websocket.CloseTryAgainLater, "too_many_viewers"}
	closedLost     = previewClosing{websocket.CloseInternalServerErr, "lost"}
)

// errViewerLeft ends a preview from the side of the viewer.
var errViewerLeft = errors.New("the viewer left")

// previews carries the screens of live runs to noVNC in browsers.
type previews struct {
	runs       biz.TestRunUsecase
	dashboards []string
}

// serve upgrades r to a WebSocket. Its binary messages are the RFB protocol of
// VNC, cut anywhere; while the browser starts there are none.
func (p previews) serve(w http.ResponseWriter, r *http.Request) error {
	projectID, id := mux.Vars(r)["projectId"], mux.Vars(r)["id"]
	if _, err := p.runs.Previewed(r.Context(), projectID, id); err != nil {
		return err
	}
	if !websocket.IsWebSocketUpgrade(r) {
		return biz.WebSocketRequired
	}
	var refused error
	upgrader := websocket.Upgrader{WriteBufferSize: previewChunk, CheckOrigin: p.fromDashboard,
		// The caller answers like everywhere else.
		Error: func(_ http.ResponseWriter, _ *http.Request, status int, _ error) {
			if refused = biz.WebSocketRequired; status == http.StatusForbidden {
				refused = biz.Forbidden
			}
		}}
	conn, err := upgrader.Upgrade(w, r, nil)
	if refused != nil {
		return refused
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	viewer := newPreviewViewer(r.Context(), conn)
	defer viewer.stop()
	closing := p.show(viewer, projectID, id)
	slog.InfoContext(r.Context(), "live preview closed", "test_run_id", id, "reason", closing.reason)
	viewer.sayGoodbye(closing)
	return nil
}

// fromDashboard admits pages of this host and of the dashboards. The URL is
// what opens a preview, so this only keeps other sites from using one that
// leaked.
func (p previews) fromDashboard(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || slices.Contains(p.dashboards, origin) {
		return true // Only browsers send one, and always do.
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// show passes on the screen until the preview ends, and says how it ended.
func (p previews) show(viewer *previewViewer, projectID, id string) previewClosing {
	screen, err := p.runs.ConnectScreen(viewer.ctx, projectID, id)
	if err == nil {
		defer screen.Close()
		// This is where a viewer could get the controls: see rfb.Filter.
		viewer.listen(screen, &rfb.Filter{})
		if err = viewer.copyFrom(screen); errors.Is(err, io.EOF) && !p.runs.PreviewEnds(viewer.ctx, projectID, id) {
			err = io.ErrUnexpectedEOF
		}
	}
	if viewer.ctx.Err() != nil {
		err = context.Cause(viewer.ctx)
	}
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, biz.ErrPreviewEnded), errors.Is(err, biz.NotFound), errors.Is(err, errViewerLeft):
		return closedEnded
	case errors.Is(err, errShuttingDown):
		return closedShutdown
	case errors.Is(err, errAccessLost):
		return closedAccess
	case errors.Is(err, rfb.ErrProtocol):
		return closedProtocol
	case errors.Is(err, biz.ErrTooManyViewers):
		return closedFull
	default:
		// The worker or its runner is gone while the run is not over yet.
		slog.WarnContext(viewer.ctx, "live preview interrupted", "test_run_id", id, "error", err)
		return closedLost
	}
}

// previewViewer is the browser at the other end of a WebSocket.
type previewViewer struct {
	// ctx ends when the viewer leaves or must leave.
	ctx    context.Context
	leave  context.CancelCauseFunc
	conn   *websocket.Conn
	active sync.WaitGroup
	// input is where the messages of the viewer go. They wait for listen.
	input chan previewInput
	// silent is closed when the viewer can send nothing any more.
	silent chan struct{}
}

type previewInput struct {
	screen io.Writer
	filter *rfb.Filter
}

// newPreviewViewer starts to attend conn. The caller calls stop.
func newPreviewViewer(ctx context.Context, conn *websocket.Conn) *previewViewer {
	v := &previewViewer{conn: conn, input: make(chan previewInput, 1), silent: make(chan struct{})}
	v.ctx, v.leave = context.WithCancelCause(ctx)
	conn.SetReadLimit(maxViewerMessage)
	alive := func(string) error { return conn.SetReadDeadline(time.Now().Add(pongTimeout)) }
	_ = alive("") // It fails on a closed connection, as reading does.
	conn.SetPongHandler(alive)
	v.active.Go(v.read)
	v.active.Go(v.ping)
	return v
}

// sayGoodbye tells the viewer why the preview ends and waits until that has
// arrived: closing the connection at once could discard it.
func (v *previewViewer) sayGoodbye(closing previewClosing) {
	v.leave(errViewerLeft)
	message := websocket.FormatCloseMessage(closing.code, closing.reason)
	if v.conn.WriteControl(websocket.CloseMessage, message, time.Now().Add(goodbyeTimeout)) != nil {
		return // The viewer is gone already.
	}
	select {
	case <-v.silent:
	case <-time.After(goodbyeTimeout):
	}
}

// stop ends the goroutines of the viewer.
func (v *previewViewer) stop() {
	v.leave(errViewerLeft)
	_ = v.conn.SetReadDeadline(time.Now()) // Wakes up read.
	v.active.Wait()
}

func (v *previewViewer) ping() {
	tick := time.NewTicker(pingInterval)
	defer tick.Stop()
	for {
		select {
		case <-v.ctx.Done():
			return
		case <-tick.C:
			_ = v.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(pingInterval)) // read notices.
		}
	}
}

// listen lets what the viewer sends from now on, and has sent, go to screen
// through filter.
func (v *previewViewer) listen(screen io.Writer, filter *rfb.Filter) {
	v.input <- previewInput{screen, filter}
}

// read takes what the viewer sends until the viewer leaves, also when nobody
// wants it any more: that is how a goodbye gets its answer.
func (v *previewViewer) read() {
	defer close(v.silent)
	var to previewInput
	buffer := make([]byte, 4<<10)
	for {
		_, message, err := v.conn.NextReader()
		if err != nil {
			v.leave(errViewerLeft)
			return
		}
		if to.screen == nil {
			select {
			case <-v.ctx.Done():
			case to = <-v.input:
			}
		}
		for err == nil {
			var n int
			n, err = message.Read(buffer) // NextReader repeats an error of the connection.
			if v.ctx.Err() == nil {
				v.pass(to, buffer[:n])
			}
		}
	}
}

// pass sends what to.filter admits of data to the screen.
func (v *previewViewer) pass(to previewInput, data []byte) {
	passed, refused := to.filter.Pass(data)
	if len(passed) > 0 {
		_, _ = to.screen.Write(passed) // When the screen is gone, copyFrom tells.
	}
	if refused != nil {
		v.leave(refused)
	}
}

// copyFrom sends what it reads from screen to the viewer, and returns why it
// ended. A viewer who does not take it in time has to leave.
func (v *previewViewer) copyFrom(screen io.Reader) error {
	buffer := make([]byte, previewChunk)
	for {
		n, err := screen.Read(buffer)
		if n > 0 {
			_ = v.conn.SetWriteDeadline(time.Now().Add(writeStallTimeout))
			if err := v.conn.WriteMessage(websocket.BinaryMessage, buffer[:n]); err != nil {
				return errViewerLeft
			}
		}
		if err != nil {
			return err
		}
	}
}
