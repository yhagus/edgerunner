package fake

import (
	"context"
	"encoding/json"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/runner/protocol"
)

// brake stops the script of a live run for an Interactive Takeover.
type brake struct {
	// gone is done when the run ends.
	gone  context.Context
	state json.RawMessage
	// unknown makes TakeSessions fail.
	unknown bool

	mu sync.Mutex
	// holds counts the calls of Pause.
	holds  int
	paused bool
	// used is set once there was a call of Pause.
	used bool
	// changed is closed and replaced with every change.
	changed chan struct{}
}

// startBrake lets others pause the run until stop.
func (d *daemon) startBrake(script Script) (stop func()) {
	state := script.AuthState
	if state == nil {
		state = json.RawMessage(DefaultAuthState)
	}
	gone, leave := context.WithCancel(context.Background())
	b := &brake{gone: gone, state: state, unknown: script.SessionUnknown, changed: make(chan struct{})}
	d.setBrake(b)
	return func() {
		d.setBrake(nil)
		d.keepSession(b)
		leave()
	}
}

func (d *daemon) setBrake(b *brake) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.brake = b
}

func (d *daemon) currentBrake() *brake {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.brake
}

func (b *brake) change(change func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change()
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *brake) look() (held, paused bool, changed <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.holds > 0, b.paused, b.changed
}

// rest is where the script stands still while somebody holds it.
func (p *process) rest() error {
	b := p.currentBrake()
	if b == nil {
		return nil
	}
	for {
		held, paused, changed := b.look()
		if held != paused {
			b.change(func() { b.paused = held })
			continue
		}
		if !held {
			return nil
		}
		select {
		case <-p.interrupted:
			b.change(func() { b.paused = false })
			return errInterrupted
		case <-p.stream.Context().Done():
			return p.stream.Context().Err()
		case <-changed:
		}
	}
}

// Pause implements protocol.RunnerServiceServer.
func (d *daemon) Pause(_ *protocol.PauseRequest, stream protocol.RunnerService_PauseServer) error {
	b := d.currentBrake()
	if b == nil {
		return status.Error(codes.FailedPrecondition, "there is no live run")
	}
	b.change(func() { b.holds, b.used = b.holds+1, true })
	defer b.change(func() { b.holds-- })
	reported := false
	for {
		_, paused, changed := b.look()
		if paused != reported {
			if err := stream.Send(&protocol.PauseResponse{Paused: paused}); err != nil {
				return err
			}
			reported = paused
		}
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-b.gone.Done():
			return nil
		case <-changed:
		}
	}
}

// CaptureAuthState implements protocol.RunnerServiceServer.
func (d *daemon) CaptureAuthState(context.Context, *protocol.CaptureAuthStateRequest) (*protocol.CaptureAuthStateResponse, error) {
	b := d.currentBrake()
	switch {
	case b == nil, string(b.state) == "null":
		return nil, status.Error(codes.NotFound, "no browser is open")
	case len(b.state) > protocol.MaxAuthState:
		return nil, status.Error(codes.ResourceExhausted, "the state is too large")
	}
	return &protocol.CaptureAuthStateResponse{State: b.state}, nil
}

// keepSession notes the session of a run that is over.
func (d *daemon) keepSession(b *brake) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.session, d.sessionUnknown = b.session(), b.unknown
}

// session returns the state of the browser if a person had control.
func (b *brake) session() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.used || string(b.state) == "null" || len(b.state) > protocol.MaxAuthState {
		return nil
	}
	return b.state
}

// TakeSessions implements protocol.RunnerServiceServer.
func (d *daemon) TakeSessions(_ *protocol.TakeSessionsRequest, stream protocol.RunnerService_TakeSessionsServer) error {
	var state []byte
	var unknown bool
	if b := d.currentBrake(); b != nil {
		state, unknown = b.session(), b.unknown
	} else {
		d.mu.Lock()
		state, d.session = d.session, nil
		unknown = d.sessionUnknown
		d.mu.Unlock()
	}
	if unknown {
		return status.Error(codes.Unavailable, "the browser does not answer")
	}
	if state == nil {
		return nil
	}
	return stream.Send(&protocol.TakeSessionsResponse{State: state})
}
