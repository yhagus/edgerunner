package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

const (
	// interruptGrace is how long an interrupted program gets to save its
	// state before the runner is destroyed.
	interruptGrace = 10 * time.Second
	// maxOutput is the most a program may write in one run.
	maxOutput = 256 << 20
	// maxCollected is the most that comes back in files. A transcript over it
	// is lost.
	maxCollected = 64 << 20
)

// program is one run of a program in a runner.
type program struct {
	start *protocol.Start
	files []file
	// timeout is the longest the program may run.
	timeout time.Duration
	// output gets what the program writes and progress a line of the
	// reporter, from one goroutine. They must not keep the slice.
	output   func(data []byte, stderr bool)
	progress func(line []byte)
	// messenger exchanges tool messages with the program, or is nil.
	messenger messenger
}

// messenger is the control plane's end of a conversation with a program.
type messenger interface {
	// serve starts the conversation, which has send for its messages. stop ends
	// it and waits for what goes on.
	serve(ctx context.Context, send func([]byte)) (stop func())
	// handle takes a message of the program. It must not keep the slice.
	handle(message []byte)
}

// file is a file for a program to read, relative to protocol.RunDir.
type file struct {
	path string
	data []byte
}

// ending is how a program ended.
type ending struct {
	// interrupted is why it did not end by itself: biz.RunCancelled,
	// biz.RunTimedOut or empty.
	interrupted biz.RunOutcome
	// exitCode is -1 when the program had to be killed.
	exitCode int
	// files are the collected files by path.
	files map[string][]byte
	// took is the time from start to end.
	took time.Duration
}

// run runs p to its end. It returns an error when the runner failed, which
// also destroys it: nobody knows what still runs in there.
func (r *runner) run(ctx context.Context, p program) (_ ending, err error) {
	if err := r.acquire(); err != nil {
		return ending{}, err
	}
	defer r.release()
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	// The stream outlives ctx, so that an interrupted program can finish.
	streamCtx, abort := context.WithCancel(context.WithoutCancel(ctx))
	defer abort()
	defer context.AfterFunc(r.alive, abort)()
	stream, err := r.client.Run(streamCtx)
	if err != nil {
		return ending{}, r.lost(err)
	}
	sender := &sender{stream: stream}
	defer context.AfterFunc(ctx, func() {
		kill := time.AfterFunc(interruptGrace, abort)
		context.AfterFunc(streamCtx, func() { kill.Stop() })
		if !sender.interrupt() {
			abort() // It has not started, so there is nothing to save.
		}
	})()
	if p.messenger != nil {
		defer p.messenger.serve(ctx, sender.tool)()
	}

	end := ending{exitCode: -1}
	if err = sender.start(ctx, p); err == nil {
		err = receive(stream, p, &end)
	}
	end.took = time.Since(started)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		end.interrupted = biz.RunTimedOut
	case ctx.Err() != nil:
		end.interrupted = biz.RunCancelled
	}
	if err == nil {
		return end, nil
	}
	killed := end.interrupted != "" && r.alive.Err() == nil && !errors.Is(err, errProtocol)
	err = r.lost(err)
	if killed {
		return end, nil
	}
	return end, err
}

// lost destroys the runner after a failure.
func (r *runner) lost(cause error) error {
	r.logger.Warn("runner failed", "error", cause)
	r.end()
	return fmt.Errorf("%w: %w", biz.ErrRunnerLost, cause)
}

// errProtocol reports a daemon that does what the protocol forbids.
var errProtocol = errors.New("protocol violation")

// receive passes on what the daemon sends until the program is gone.
func receive(stream protocol.RunnerService_RunClient, p program, end *ending) error {
	output, collected := 0, 0
	for {
		message, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: no exit reported", errProtocol)
		}
		if err != nil {
			return err
		}
		switch m := message.GetMessage().(type) {
		case *protocol.RunResponse_Stdout:
			output += len(m.Stdout)
			p.output(m.Stdout, false)
		case *protocol.RunResponse_Stderr:
			output += len(m.Stderr)
			p.output(m.Stderr, true)
		case *protocol.RunResponse_Progress:
			output += len(m.Progress)
			if p.progress != nil {
				p.progress(m.Progress)
			}
		case *protocol.RunResponse_Tool:
			output += len(m.Tool)
			if p.messenger != nil {
				p.messenger.handle(m.Tool)
			}
		case *protocol.RunResponse_File:
			if collected += len(m.File.GetData()); collected > maxCollected {
				end.files = nil // The rest must be read to learn how the run ended.
				continue
			}
			if err := end.collect(p.start.GetCollect(), m.File); err != nil {
				return err
			}
		case *protocol.RunResponse_Exited:
			end.exitCode = int(m.Exited.GetCode())
			// The daemon is ready for the next run once it ended the stream.
			if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
				return fmt.Errorf("%w: the run goes on after its end (%v)", errProtocol, err)
			}
			return nil
		default:
			// A message of a newer daemon.
		}
		if output > maxOutput {
			return fmt.Errorf("%w: more than %d bytes of output", errProtocol, maxOutput)
		}
	}
}

// collect adds a chunk of a file the control plane asked for.
func (e *ending) collect(asked []string, chunk *protocol.FileChunk) error {
	if !slices.Contains(asked, chunk.GetPath()) {
		return fmt.Errorf("%w: a file nobody asked for", errProtocol)
	}
	if e.files == nil {
		e.files = map[string][]byte{}
	}
	e.files[chunk.GetPath()] = append(e.files[chunk.GetPath()], chunk.GetData()...)
	return nil
}

// sender sends the messages of one run. gRPC allows one Send at a time.
type sender struct {
	mu       sync.Mutex
	stream   protocol.RunnerService_RunClient
	launched bool
}

func (s *sender) send(m *protocol.RunRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stream.Send(m)
}

// start starts p, unless ctx ends first.
func (s *sender) start(ctx context.Context, p program) error {
	if err := s.send(&protocol.RunRequest{Message: &protocol.RunRequest_Start{Start: p.start}}); err != nil {
		return s.reason(err)
	}
	for _, f := range p.files {
		for first := true; first || len(f.data) > 0; first = false {
			if err := ctx.Err(); err != nil {
				return err
			}
			n := min(len(f.data), protocol.MaxChunk)
			chunk := &protocol.FileChunk{Path: f.path, Data: f.data[:n]}
			if err := s.send(&protocol.RunRequest{Message: &protocol.RunRequest_File{File: chunk}}); err != nil {
				return s.reason(err)
			}
			f.data = f.data[n:]
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.launched = true
	return s.reason(s.stream.Send(&protocol.RunRequest{Message: &protocol.RunRequest_Launch{Launch: &protocol.Launch{}}}))
}

// reason returns why Send failed: gRPC reports only an end of file there.
func (s *sender) reason(err error) error {
	if !errors.Is(err, io.EOF) {
		return err
	}
	if _, cause := s.stream.Recv(); cause != nil && !errors.Is(cause, io.EOF) {
		return cause
	}
	return err
}

// interrupt asks the program to stop. It returns false before the launch.
func (s *sender) interrupt() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.launched {
		return false
	}
	_ = s.stream.Send(&protocol.RunRequest{Message: &protocol.RunRequest_Interrupt{Interrupt: &protocol.Interrupt{}}}) // Recv reports a broken stream.
	return true
}

// tool sends a tool message.
func (s *sender) tool(message []byte) {
	_ = s.send(&protocol.RunRequest{Message: &protocol.RunRequest_Tool{Tool: message}}) // Recv reports a broken stream.
}
