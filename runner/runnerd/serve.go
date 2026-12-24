//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/runner/protocol"
)

// serve is the daemon. It ends with the connection to the control plane, and
// the container ends with it.
func serve() error {
	if os.Getpid() != 1 {
		// killAll would hit processes of others.
		return errors.New("the daemon must be the main process of a container")
	}
	if err := giveUpPrivileges(); err != nil {
		return err
	}
	unix.Umask(0o022)
	d := &daemon{processes: newProcesses()}
	if _, err := os.Stdout.WriteString(protocol.ReadyLine); err != nil {
		return err
	}
	return protocol.Serve(context.Background(), protocol.NewConn(os.Stdin, os.Stdout, func() error { return nil }), d)
}

// daemon implements protocol.RunnerServiceServer.
type daemon struct {
	protocol.UnimplementedRunnerServiceServer
	processes *processes
	busy      atomic.Bool
	// takeover is that of the live run that is going on, or nil.
	takeover atomic.Pointer[takeover]
	// sessions are those of the latest run.
	sessions sessions
}

// Describe implements protocol.RunnerServiceServer.
func (d *daemon) Describe(context.Context, *protocol.DescribeRequest) (*protocol.DescribeResponse, error) {
	return &protocol.DescribeResponse{Version: protocol.Version}, nil
}

// Run implements protocol.RunnerServiceServer.
func (d *daemon) Run(stream protocol.RunnerService_RunServer) (err error) {
	if d.busy.Swap(true) {
		return status.Error(codes.ResourceExhausted, "a program is running")
	}
	defer d.busy.Store(false)
	// No run finds anything that an earlier one left outside the Workspace.
	if err := emptyMemory(); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.processes.killAll(), emptyMemory()) }()
	_, _ = d.sessions.take() // Those of an earlier run.
	start, err := receiveStart(stream)
	if err != nil {
		return err
	}
	r := &execution{daemon: d, stream: stream, start: start}
	code, err := r.run()
	if err != nil {
		return err
	}
	for _, name := range start.GetCollect() {
		if err := r.collect(name); err != nil {
			return err
		}
	}
	return r.send(&protocol.RunResponse{Message: &protocol.RunResponse_Exited{Exited: &protocol.Exited{Code: int32(code)}}})
}

// receiveStart reads everything up to the launch and writes the files.
func receiveStart(stream protocol.RunnerService_RunServer) (*protocol.Start, error) {
	root, err := os.OpenRoot(protocol.RunDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var start *protocol.Start
	for {
		request, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		switch m := request.GetMessage().(type) {
		case *protocol.RunRequest_Start:
			start = m.Start
		case *protocol.RunRequest_File:
			if err := appendFile(root, m.File); err != nil {
				return nil, err
			}
		case *protocol.RunRequest_Launch:
			if start == nil {
				return nil, status.Error(codes.InvalidArgument, "launch without start")
			}
			return start, nil
		default:
			return nil, status.Error(codes.InvalidArgument, "unexpected message before the launch")
		}
	}
}

func appendFile(root *os.Root, chunk *protocol.FileChunk) error {
	if err := root.MkdirAll(path.Dir(chunk.GetPath()), 0o700); err != nil {
		return err
	}
	file, err := root.OpenFile(chunk.GetPath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(chunk.GetData())
	return errors.Join(err, file.Close())
}

// execution is one program from launch to end.
type execution struct {
	*daemon
	stream protocol.RunnerService_RunServer
	start  *protocol.Start

	sending sync.Mutex
	// readers forward what the program writes, to its streams and to a socket.
	readers sync.WaitGroup
}

func (r *execution) send(m *protocol.RunResponse) error {
	r.sending.Lock()
	defer r.sending.Unlock()
	return r.stream.Send(m)
}

// run starts the program with its helpers, and returns its exit code after
// everything has ended and all output is sent.
func (r *execution) run() (int, error) {
	program, err := newProgram(r.start)
	if err != nil {
		return 0, err
	}
	messages, err := r.relay(program.messages, toolMessage)
	if err != nil {
		return 0, err
	}
	defer messages.close()
	progress, err := r.relay(program.progress, progressMessage)
	if err != nil {
		return 0, err
	}
	defer progress.close()
	if program.display {
		takeover, err := newTakeover(&r.sessions)
		if err != nil {
			return 0, err
		}
		r.takeover.Store(takeover)
		defer func() {
			r.takeover.Store(nil)
			takeover.close()
		}()
		if err := r.startDisplay(); err != nil {
			return 0, err
		}
		go func() { // It ends with the run at the latest.
			defer close(takeover.visible)
			awaitWindow(takeover.closed)
		}()
	}
	pid, ended, err := r.launch(program)
	if err != nil {
		return 0, err
	}
	go r.receive(pid, messages) // It ends with the stream, right after Run.
	var code int
	select {
	case status := <-ended:
		code = exitCode(status)
	case <-r.stream.Context().Done():
		return 0, r.stream.Context().Err()
	}
	// Whatever the program left running holds its streams open.
	if err := r.processes.killAll(); err != nil {
		return 0, err
	}
	messages.close()
	progress.close()
	r.readers.Wait()
	return code, nil
}

// relay passes on the lines that arrive at a socket, until its close. Without
// an address it returns nil, which is a socket that nobody uses.
func (r *execution) relay(address string, message func([]byte) *protocol.RunResponse) (*lineSocket, error) {
	if address == "" {
		return nil, nil
	}
	lines, err := listen(address)
	if err != nil {
		return nil, err
	}
	r.readers.Go(func() {
		lines.serve(func(line []byte) {
			_ = r.send(message(line)) // Recv reports a broken stream.
		})
	})
	return lines, nil
}

// launch starts the program and the goroutines for its streams.
func (r *execution) launch(p program) (pid int, ended <-chan syscall.WaitStatus, err error) {
	var near, far [3]*os.File
	defer func() {
		for _, f := range far {
			f.Close()
		}
	}()
	for i := range near {
		reader, writer, err := os.Pipe()
		if err != nil {
			return 0, nil, err
		}
		near[i], far[i] = reader, writer
		if i == 0 {
			near[i], far[i] = writer, reader
		}
	}
	pid, ended, err = r.processes.start(child{path: p.path, args: p.args, env: p.env, files: far})
	if err != nil {
		return 0, nil, err
	}
	go func() { // It ends when the program reads everything or is gone.
		defer near[0].Close()
		_, _ = near[0].Write(r.start.GetStdin())
	}()
	r.readers.Go(func() {
		r.forward(near[1], func(data []byte) *protocol.RunResponse {
			return &protocol.RunResponse{Message: &protocol.RunResponse_Stdout{Stdout: data}}
		})
	})
	r.readers.Go(func() {
		r.forward(near[2], func(data []byte) *protocol.RunResponse {
			return &protocol.RunResponse{Message: &protocol.RunResponse_Stderr{Stderr: data}}
		})
	})
	return pid, ended, nil
}

// forward sends what it reads from file, and closes it at its end. It reads
// on when the stream is broken, so that nothing blocks before it is killed.
func (r *execution) forward(file *os.File, message func([]byte) *protocol.RunResponse) {
	defer file.Close()
	buffer := make([]byte, protocol.MaxChunk)
	for {
		n, err := file.Read(buffer)
		if n > 0 {
			_ = r.send(message(buffer[:n]))
		}
		if err != nil {
			return
		}
	}
}

// receive handles what the control plane sends while the program runs.
func (r *execution) receive(pid int, messages *lineSocket) {
	for {
		request, err := r.stream.Recv()
		if err != nil {
			return
		}
		switch m := request.GetMessage().(type) {
		case *protocol.RunRequest_Interrupt:
			_ = unix.Kill(pid, unix.SIGINT) // It may have ended.
			r.takeover.Load().free()        // What is paused could not end in good order.
		case *protocol.RunRequest_Tool:
			messages.write(m.Tool)
		}
	}
}

// collect sends a file of the run directory, if it exists.
func (r *execution) collect(name string) error {
	root, err := os.OpenRoot(protocol.RunDir)
	if err != nil {
		return err
	}
	defer root.Close()
	// The program may have put anything there, such as a pipe that blocks.
	file, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return err
	}
	buffer := make([]byte, protocol.MaxChunk)
	for first := true; ; first = false {
		n, err := io.ReadFull(file, buffer)
		if n > 0 || first {
			chunk := &protocol.FileChunk{Path: name, Data: buffer[:n]}
			if err := r.send(&protocol.RunResponse{Message: &protocol.RunResponse_File{File: chunk}}); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// emptyMemory deletes everything in the writable directories that are not
// part of the Workspace. No program may run.
func emptyMemory() error {
	var errs []error
	for _, m := range memoryMounts {
		entries, err := os.ReadDir(m.target)
		errs = append(errs, err)
		for _, entry := range entries {
			errs = append(errs, removeAll(filepath.Join(m.target, entry.Name())))
		}
	}
	return errors.Join(errs...)
}

// removeAll deletes a tree, also when a program took away the permission to
// list a directory in it.
func removeAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			return os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}
