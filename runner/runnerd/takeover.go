//go:build linux

package main

import (
	"context"
	"encoding/json"
	"net"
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
	// closed is done when the run ends.
	closed context.Context
	end    context.CancelFunc

	mu sync.Mutex
	// clients are in the order in which they connected.
	clients []*browserProcess
	// holds counts the calls of Pause. freed makes them count for nothing.
	holds int
	freed bool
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
	// gone is closed when it disconnected.
	gone chan struct{}
}

func newTakeover() (*takeover, error) {
	listener, err := net.Listen("unix", protocol.TakeoverSocket)
	if err != nil {
		return nil, err
	}
	t := &takeover{listener: listener, changed: make(chan struct{}), captures: map[int]chan protocol.TakeoverReport{}}
	t.closed, t.end = context.WithCancel(context.Background())
	t.serving.Go(t.serve)
	return t, nil
}

// close ends everything. The clients must be gone, or it cuts them off.
func (t *takeover) close() {
	if t == nil {
		return
	}
	t.end()
	t.listener.Close()
	t.mu.Lock()
	for _, client := range t.clients {
		client.conn.Close()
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
	o.Pause = t.holds > 0 && !t.freed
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
	t.mu.Lock()
	defer t.mu.Unlock()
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
		report, err := t.ask(ctx, clients[i])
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

// ask has client capture its state. A client that is gone has none.
func (t *takeover) ask(ctx context.Context, client *browserProcess) (protocol.TakeoverReport, error) {
	answer := make(chan protocol.TakeoverReport, 1)
	t.mu.Lock()
	t.lastCapture++
	number := t.lastCapture
	t.captures[number] = answer
	t.order(client, protocol.TakeoverOrder{Capture: number, Limit: protocol.MaxAuthState})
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

// Pause implements protocol.RunnerServiceServer.
func (d *daemon) Pause(_ *protocol.PauseRequest, stream protocol.RunnerService_PauseServer) error {
	t := d.takeover.Load()
	if t == nil {
		return status.Error(codes.FailedPrecondition, "there is no live run")
	}
	t.change(func() { t.holds++ })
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
