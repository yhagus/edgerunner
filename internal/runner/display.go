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

// Display implements biz.Runner.
func (r *runner) Display(ctx context.Context) (io.ReadWriteCloser, error) {
	if r.alive.Err() != nil {
		return nil, biz.ErrRunnerLost
	}
	ctx, cancel := context.WithCancel(ctx)
	unfollow := context.AfterFunc(r.alive, cancel)
	d := &display{leave: func() { unfollow(); cancel() }}
	var err error
	if d.stream, err = r.client.Display(ctx); err == nil {
		// The VNC server speaks first, so this waits for the screen.
		err = d.receive()
	}
	if err != nil {
		d.leave()
		return nil, fmt.Errorf("connect to the screen: %w", err)
	}
	return d, nil
}

// display is one viewer's connection to a screen.
type display struct {
	stream protocol.RunnerService_DisplayClient
	leave  func()
	// received is what Read has not returned yet.
	received []byte
}

// receive waits for the next chunk that is not empty.
func (d *display) receive() error {
	for len(d.received) == 0 {
		chunk, err := d.stream.Recv()
		if status.Code(err) == codes.Canceled {
			return io.EOF // The viewer left, or the runner.
		}
		if err != nil {
			return err
		}
		d.received = chunk.GetData()
	}
	return nil
}

// Read returns io.EOF when the screen is gone.
func (d *display) Read(p []byte) (int, error) {
	if err := d.receive(); err != nil {
		return 0, err
	}
	n := copy(p, d.received)
	d.received = d.received[n:]
	return n, nil
}

// Write must not be called from several goroutines at once.
func (d *display) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n := min(len(p), protocol.MaxChunk)
		if err := d.stream.Send(&protocol.DisplayChunk{Data: p[:n]}); err != nil {
			if errors.Is(err, io.EOF) { // Recv knows why.
				err = io.ErrClosedPipe
			}
			return written, err
		}
		written, p = written+n, p[n:]
	}
	return written, nil
}

// Close disconnects the viewer, which also ends Read and Write.
func (d *display) Close() error {
	d.leave()
	return nil
}
