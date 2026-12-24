//go:build linux

package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/runner/protocol"
)

// captureTimeout is how long a browser may take to return its state.
const captureTimeout = 10 * time.Second

// takeover passes orders to the processes that have a browser. Playwright
// starts another process after a failed test, so there can be several.
type takeover struct {
	listener net.Listener
	serving  sync.WaitGroup
	sessions *sessions
	// closed is done when the run ends.
	closed context.Context
	end    context.CancelFunc
	// visible is closed once viewers may see the screen.
	visible chan struct{}

	mu sync.Mutex
	// clients are in the order in which they connected.
	clients []*browserProcess
	// holds counts the calls of Pause. freed makes them count for nothing.
	holds int
	freed bool
	// used is set once there was a call of Pause.
	used bool
	// changed is closed and replaced when a client pauses or goes on.
	changed chan struct{}
	// captures get the answers by their number.
	captures    map[int]chan protocol.TakeoverReport
	lastCapture int
}

// browserProcess is a connected process.
type browserProcess struct {
	conn   net.Conn
	paused bool
	// open says whether it has a browser context.
	open bool
	// gone is closed when it disconnected.
	gone chan struct{}
}

func newTakeover(sessions *sessions) (*takeover, error) {
	listener, err := net.Listen("unix", protocol.TakeoverSocket)
	if err != nil {
		return nil, err
	}
	t := &takeover{listener: listener, sessions: sessions, changed: make(chan struct{}), captures: map[int]chan protocol.TakeoverReport{}}
	t.closed, t.end = context.WithCancel(context.Background())
	t.visible = make(chan struct{})
	t.serving.Go(t.serve)
	return t, nil
}

// lastWords is how long close reads what clients sent before they ended.
const lastWords = 2 * time.Second

// close ends everything. The clients must be gone, or it cuts them off.
func (t *takeover) close() {
	if t == nil {
		return
	}
	t.end()
	t.listener.Close()
	t.mu.Lock()
	for _, client := range t.clients {
		_ = client.conn.SetReadDeadline(time.Now().Add(lastWords))
	}
	t.mu.Unlock()
	t.serving.Wait()
}

func (t *takeover) serve() {
	for {
		conn, err := t.listener.Accept()
		if err != nil {
			return
		}
		client := &browserProcess{conn: conn, gone: make(chan struct{})}
		t.mu.Lock()
		if t.closed.Err() != nil {
			t.mu.Unlock()
			conn.Close()
			return
		}
		t.clients = append(t.clients, client)
		t.order(client, protocol.TakeoverOrder{})
		t.mu.Unlock()
		t.serving.Go(func() {
			readLines(conn, func(line []byte) { t.receive(client, line) })
			t.remove(client)
		})
	}
}

// order sends o to client, with whether to pause. The caller holds t.mu.
func (t *takeover) order(client *browserProcess, o protocol.TakeoverOrder) {
	o.Pause, o.Used, o.Limit = t.holds > 0 && !t.freed, t.used, protocol.MaxAuthState
	line, err := json.Marshal(o)
	if err != nil {
		panic(err) // It consists of numbers.
	}
	_ = client.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := client.conn.Write(append(line, '\n')); err != nil {
		client.conn.Close() // remove follows.
	}
}

func (t *takeover) receive(client *browserProcess, line []byte) {
	var report protocol.TakeoverReport
	if json.Unmarshal(line, &report) != nil {
		return
	}
	if len(report.Session) > 0 && len(report.Session) <= protocol.MaxAuthState {
		t.sessions.add(report.Session)
	}
	if report.Missing {
		t.sessions.miss()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	client.open = report.Open
	t.setPaused(client, report.Paused)
	if answer := t.captures[report.Capture]; answer != nil {
		delete(t.captures, report.Capture)
		answer <- report // It has room.
	}
}

// setPaused is called with t.mu held.
func (t *takeover) setPaused(client *browserProcess, paused bool) {
	if client.paused != paused {
		client.paused = paused
		close(t.changed)
		t.changed = make(chan struct{})
	}
}

func (t *takeover) remove(client *browserProcess) {
	client.conn.Close()
	close(client.gone)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.setPaused(client, false)
	if t.used && client.open { // It was killed, and nobody knows its session.
		t.sessions.miss()
	}
	for i, other := range t.clients {
		if other == client {
			t.clients = append(t.clients[:i:i], t.clients[i+1:]...)
			return
		}
	}
}

// change applies change and tells all clients what to do now.
func (t *takeover) change(change func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change()
	for _, client := range t.clients {
		t.order(client, protocol.TakeoverOrder{})
	}
}

// free lets the automation go on for good.
func (t *takeover) free() {
	if t != nil {
		t.change(func() { t.freed = true })
	}
}

// paused reports whether the automation stands still, with a channel that is
// closed when that may have changed.
func (t *takeover) paused() (bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, client := range t.clients {
		if client.paused {
			return true, t.changed
		}
	}
	return false, t.changed
}

// capture returns the state of the browser that was opened last.
func (t *takeover) capture(ctx context.Context) ([]byte, error) {
	t.mu.Lock()
	clients := append([]*browserProcess(nil), t.clients...)
	t.mu.Unlock()
	for i := len(clients) - 1; i >= 0; i-- {
		report, err := t.ask(ctx, clients[i], protocol.TakeoverOrder{})
		switch {
		case err != nil:
			return nil, err
		case report.Error == protocol.CaptureTooLarge, len(report.State) > protocol.MaxAuthState:
			return nil, status.Error(codes.ResourceExhausted, "the state is too large")
		case report.Error != "":
			return nil, status.Error(codes.Internal, report.Error)
		case len(report.State) > 0:
			return report.State, nil
		}
	}
	return nil, status.Error(codes.NotFound, "no browser is open")
}

// ask has client answer order with a capture. The answer of a client that is
// gone is empty.
func (t *takeover) ask(ctx context.Context, client *browserProcess, order protocol.TakeoverOrder) (protocol.TakeoverReport, error) {
	answer := make(chan protocol.TakeoverReport, 1)
	t.mu.Lock()
	t.lastCapture++
	number := t.lastCapture
	t.captures[number] = answer
	order.Capture = number
	t.order(client, order)
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.captures, number)
	}()
	ctx, cancel := context.WithTimeout(ctx, captureTimeout)
	defer cancel()
	select {
	case report := <-answer:
		return report, nil
	case <-client.gone:
		return protocol.TakeoverReport{}, nil
	case <-ctx.Done():
		return protocol.TakeoverReport{}, status.Error(codes.DeadlineExceeded, "the browser does not answer")
	}
}

// remember has every process report the sessions of its open browser contexts.
func (t *takeover) remember(ctx context.Context) error {
	t.mu.Lock()
	clients := append([]*browserProcess(nil), t.clients...)
	used := t.used
	t.mu.Unlock()
	if !used {
		return nil
	}
	var errs []error
	for _, client := range clients {
		_, err := t.ask(ctx, client, protocol.TakeoverOrder{All: true})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// maxSessions is how many sessions a daemon keeps. The oldest go first.
const maxSessions = 200

// sessions are states of browser contexts that nobody has taken yet. They are
// credentials.
type sessions struct {
	mu     sync.Mutex
	states [][]byte
	// incomplete is set when there were others.
	incomplete bool
}

func (s *sessions) add(state []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.states, func(known []byte) bool { return bytes.Equal(known, state) }) {
		return
	}
	if len(s.states) == maxSessions {
		s.states, s.incomplete = slices.Delete(s.states, 0, 1), true
	}
	s.states = append(s.states, bytes.Clone(state))
}

// miss notes that a state could not be read.
func (s *sessions) miss() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.incomplete = true
}

// take returns the states and forgets them. An error says that there were
// others.
func (s *sessions) take() ([][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	states, incomplete := s.states, s.incomplete
	s.states, s.incomplete = nil, false
	if incomplete {
		return states, status.Error(codes.DataLoss, "the session of a browser context could not be read")
	}
	return states, nil
}

// Pause implements protocol.RunnerServiceServer.
func (d *daemon) Pause(_ *protocol.PauseRequest, stream protocol.RunnerService_PauseServer) error {
	t := d.takeover.Load()
	if t == nil {
		return status.Error(codes.FailedPrecondition, "there is no live run")
	}
	t.change(func() { t.holds, t.used = t.holds+1, true })
	defer func() {
		t.change(func() { t.holds-- })
		// Where a person left the pointer, it would hover over the page.
		go parkPointer(t.closed)
	}()
	reported := false
	for {
		paused, changed := t.paused()
		if paused != reported {
			if err := stream.Send(&protocol.PauseResponse{Paused: paused}); err != nil {
				return err
			}
			reported = paused
		}
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-t.closed.Done():
			return nil
		case <-changed:
		}
	}
}

// CaptureAuthState implements protocol.RunnerServiceServer.
func (d *daemon) CaptureAuthState(ctx context.Context, _ *protocol.CaptureAuthStateRequest) (*protocol.CaptureAuthStateResponse, error) {
	t := d.takeover.Load()
	if t == nil {
		return nil, status.Error(codes.NotFound, "there is no live run")
	}
	state, err := t.capture(ctx)
	if err != nil {
		return nil, err
	}
	return &protocol.CaptureAuthStateResponse{State: state}, nil
}

// TakeSessions implements protocol.RunnerServiceServer.
func (d *daemon) TakeSessions(_ *protocol.TakeSessionsRequest, stream protocol.RunnerService_TakeSessionsServer) error {
	var missing error
	if t := d.takeover.Load(); t != nil {
		missing = t.remember(stream.Context()) // The others still count.
	}
	states, incomplete := d.sessions.take()
	for _, state := range states {
		if err := stream.Send(&protocol.TakeSessionsResponse{State: state}); err != nil {
			return err
		}
	}
	return cmp.Or(missing, incomplete)
}
