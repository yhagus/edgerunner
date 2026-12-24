package runner

import (
	"context"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

// Pause implements biz.Runner.
func (r *runner) Pause(ctx context.Context, changed func(paused bool)) error {
	if r.alive.Err() != nil {
		return biz.ErrRunnerLost
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.alive, cancel)()
	stream, err := r.client.Pause(ctx, &protocol.PauseRequest{})
	for err == nil {
		var state *protocol.PauseResponse
		if state, err = stream.Recv(); err == nil {
			changed(state.GetPaused())
		}
	}
	if errors.Is(err, io.EOF) || ctx.Err() != nil {
		return nil // The run ended, or the caller wants it to go on.
	}
	return fmt.Errorf("pause the automation: %w", err)
}

// Sessions implements biz.Runner.
func (r *runner) Sessions(ctx context.Context) ([][]byte, error) {
	if r.alive.Err() != nil {
		return nil, biz.ErrRunnerLost
	}
	stream, err := r.client.TakeSessions(ctx, &protocol.TakeSessionsRequest{})
	var states [][]byte
	for err == nil {
		var session *protocol.TakeSessionsResponse
		if session, err = stream.Recv(); err == nil {
			states = append(states, session.GetState())
		}
	}
	if errors.Is(err, io.EOF) {
		return states, nil
	}
	return states, fmt.Errorf("take the sessions of a browser: %w", err)
}

// AuthState implements biz.Runner.
func (r *runner) AuthState(ctx context.Context) ([]byte, error) {
	if r.alive.Err() != nil {
		return nil, biz.ErrRunnerLost
	}
	reply, err := r.client.CaptureAuthState(ctx, &protocol.CaptureAuthStateRequest{})
	switch status.Code(err) {
	case codes.OK:
		return reply.GetState(), nil
	case codes.NotFound:
		return nil, biz.BrowserNotOpen
	case codes.ResourceExhausted:
		return nil, biz.BrowserAuthStateTooLarge
	default:
		return nil, fmt.Errorf("capture the state of a browser: %w", err)
	}
}
