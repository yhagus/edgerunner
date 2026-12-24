package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"edgerunner/internal/runner"
	"edgerunner/internal/runner/protocol"
)

// signalInterval is how often a waiting script looks for its signal.
const signalInterval = 5 * time.Millisecond

// Exit codes of a program that a signal ended.
const (
	exitInterrupted = 130
	exitKilled      = 137
)

// Launcher starts fake runners. It implements runner.Launcher.
type Launcher struct {
	// Dir is the directory shared with the tests.
	Dir    string
	Logger *slog.Logger
	// recorded numbers the files for the tests.
	recorded atomic.Int64
}

// Launch implements runner.Launcher.
func (l *Launcher) Launch(ctx context.Context, spec runner.ContainerSpec) (runner.Container, error) {
	if err := ctx.Err(); err != nil {
		return runner.Container{}, err
	}
	near, far := net.Pipe()
	alive, kill := context.WithCancel(context.WithoutCancel(ctx))
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		if err := protocol.Serve(alive, far, &daemon{launcher: l, spec: spec, kill: kill}); err != nil {
			l.Logger.Error("fake runner failed", "runner", spec.ID, "error", err)
		}
	}()
	return runner.Container{Conn: near, Remove: func(ctx context.Context) error {
		kill()
		select {
		case <-stopped:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}, nil
}

// daemon plays the daemon in one container.
type daemon struct {
	protocol.UnimplementedRunnerServiceServer
	launcher *Launcher
	spec     runner.ContainerSpec
	// kill ends the container.
	kill context.CancelFunc
	busy atomic.Bool

	mu sync.Mutex
	// screen is that of the live run that is going on, or nil.
	screen *screen
	// brake is that of the same run.
	brake *brake
	// session is that of the latest live run after its end, or nil.
	session []byte
	// sessionUnknown is the same of the script.
	sessionUnknown bool
}

// Describe implements protocol.RunnerServiceServer.
func (d *daemon) Describe(context.Context, *protocol.DescribeRequest) (*protocol.DescribeResponse, error) {
	return &protocol.DescribeResponse{Version: protocol.Version}, nil
}

// Run implements protocol.RunnerServiceServer.
func (d *daemon) Run(stream protocol.RunnerService_RunServer) error {
	if d.busy.Swap(true) {
		return status.Error(codes.ResourceExhausted, "busy")
	}
	defer d.busy.Store(false)
	start, files, err := receiveStart(stream)
	if err != nil {
		return err
	}
	program, text := ProgramClaude, string(start.GetStdin())
	if start.GetProgram() == protocol.Program_PROGRAM_PLAYWRIGHT {
		program, text = ProgramPlaywright, strings.ReplaceAll(strings.Join(start.GetArgs(), " "), `\`, "")
	}
	if err := d.record(program, start, files); err != nil {
		return err
	}
	script, err := findScript(d.launcher.Dir, program, text)
	if err != nil {
		return err
	}
	if mode := start.GetEnv()[protocol.VariableMode]; program == ProgramPlaywright && (mode == protocol.ModeLive || mode == protocol.ModeExploratory) {
		stop, err := d.startScreen(script.Playwright)
		if err != nil {
			return err
		}
		defer stop()
		defer d.startBrake(script)()
	}
	p := &process{daemon: d, stream: stream, files: files, interrupted: make(chan struct{}), answers: make(chan []byte, 1),
		exploring: program == ProgramPlaywright && start.GetEnv()[protocol.VariableMode] == protocol.ModeExploratory}
	go p.read() // It ends with the stream, right after this function.
	code, err := p.run(start, script)
	if err != nil {
		return err
	}
	for _, name := range start.GetCollect() {
		if data, ok := p.files[name]; ok {
			if err := p.sendFile(name, data); err != nil {
				return err
			}
		}
	}
	return p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Exited{Exited: &protocol.Exited{Code: int32(code)}}})
}

// receiveStart reads everything up to the launch.
func receiveStart(stream protocol.RunnerService_RunServer) (*protocol.Start, map[string][]byte, error) {
	var start *protocol.Start
	files := map[string][]byte{}
	for {
		request, err := stream.Recv()
		if err != nil {
			return nil, nil, err
		}
		switch m := request.GetMessage().(type) {
		case *protocol.RunRequest_Start:
			start = m.Start
		case *protocol.RunRequest_File:
			name := m.File.GetPath()
			if !filepath.IsLocal(name) {
				return nil, nil, status.Error(codes.InvalidArgument, "a file outside the run directory")
			}
			files[name] = append(files[name], m.File.GetData()...)
		case *protocol.RunRequest_Launch:
			if start == nil {
				return nil, nil, status.Error(codes.InvalidArgument, "launch without start")
			}
			return start, files, nil
		default:
			return nil, nil, status.Error(codes.InvalidArgument, "unexpected message before the launch")
		}
	}
}

// record tells the test what was requested.
func (d *daemon) record(program string, start *protocol.Start, files map[string][]byte) error {
	request := Request{RunnerID: d.spec.ID, Labels: d.spec.Labels, Program: program, Args: start.GetArgs(), Env: start.GetEnv(),
		Stdin: string(start.GetStdin()), Files: map[string]string{}}
	for _, m := range d.spec.Mounts {
		request.Mounts = append(request.Mounts, Mount{Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly})
	}
	for name, data := range files {
		request.Files[name] = string(data)
	}
	return writeJSON(filepath.Join(d.launcher.Dir, requestsDir), d.launcher.nextName(), request)
}

// nextName returns a file name that comes after all earlier ones. The time
// keeps the order when several servers share the directory.
func (l *Launcher) nextName() string {
	return fmt.Sprintf("%020d-%06d", time.Now().UnixNano(), l.recorded.Add(1))
}

// process plays one program.
type process struct {
	*daemon
	stream protocol.RunnerService_RunServer
	// files is the content of the run directory.
	files map[string][]byte
	// interrupted is closed by an interrupt.
	interrupted chan struct{}
	// answers gets the messages of the control plane: from the Platform MCP
	// server, or the steps of an exploratory run.
	answers chan []byte
	// exploring is set in an exploratory run.
	exploring bool
	// closed is set when it was told to end.
	closed bool

	sending sync.Mutex
	calls   int
	// messages counts the answers of the model in a turn, and usage is what the
	// first of them used.
	messages int
	usage    map[string]any
}

// read receives what the control plane sends while the program runs.
func (p *process) read() {
	interrupt := sync.OnceFunc(func() { close(p.interrupted) })
	for {
		request, err := p.stream.Recv()
		if err != nil {
			return
		}
		switch m := request.GetMessage().(type) {
		case *protocol.RunRequest_Interrupt:
			interrupt()
		case *protocol.RunRequest_Tool:
			if p.exploring {
				// Before a script that is busy answers it, so that a test can tell that
				// a call has begun.
				if err := writeJSON(filepath.Join(p.launcher.Dir, commandsDir), p.launcher.nextName(), json.RawMessage(m.Tool)); err != nil {
					p.kill()
					return
				}
			}
			select {
			case p.answers <- m.Tool:
			case <-p.stream.Context().Done():
				return
			}
		}
	}
}

func (p *process) send(m *protocol.RunResponse) error {
	p.sending.Lock()
	defer p.sending.Unlock()
	return p.stream.Send(m)
}

func (p *process) sendFile(name string, data []byte) error {
	for first := true; first || len(data) > 0; first = false {
		n := min(len(data), protocol.MaxChunk)
		chunk := &protocol.FileChunk{Path: name, Data: data[:n]}
		if err := p.send(&protocol.RunResponse{Message: &protocol.RunResponse_File{File: chunk}}); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

func (p *process) stdout(data string) error {
	for part := range slices.Chunk([]byte(data+"\n"), protocol.MaxChunk) {
		if err := p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Stdout{Stdout: part}}); err != nil {
			return err
		}
	}
	return nil
}

func (p *process) stderr(data string) error {
	for part := range slices.Chunk([]byte(data+"\n"), protocol.MaxChunk) {
		if err := p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Stderr{Stderr: part}}); err != nil {
			return err
		}
	}
	return nil
}

// Reasons that end a script early.
var (
	errInterrupted = errors.New("interrupted")
	errExited      = errors.New("exited")
)

// run follows script and returns the exit code of the program. An error ends
// the stream.
func (p *process) run(start *protocol.Start, script Script) (int, error) {
	if start.GetProgram() == protocol.Program_PROGRAM_PLAYWRIGHT {
		if p.exploring {
			return p.explore(script.Playwright)
		}
		code, err := p.playwright(script.Playwright)
		if err == nil && code != exitInterrupted && errors.Is(p.rest(), errInterrupted) { // Playwright closes the browser.
			code = exitInterrupted
		}
		return code, err
	}
	return p.claude(start, script.Turn)
}

func (p *process) playwright(steps []Step) (int, error) {
	code := 0
	for _, step := range steps {
		err := p.rest()
		switch {
		case err != nil:
		case step.Progress != nil:
			var line []byte
			if line, err = json.Marshal(step.Progress); err == nil {
				err = p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Progress{Progress: line}})
			}
			if step.Progress.Final && step.Progress.Status == "failed" {
				code = 1
			}
		case step.Write != nil, step.Delete != "":
			err = p.change(protocol.ArtifactsDir, step)
		case step.Answer != nil:
			err = p.answerNext(*step.Answer)
		case step.Screen != nil:
			err = p.paint(*step.Screen)
		case step.Exit != 0:
			return step.Exit, nil
		default:
			err = p.common(step)
		}
		switch {
		case errors.Is(err, errInterrupted):
			return exitInterrupted, nil
		case errors.Is(err, errClosed):
			return code, nil
		case err != nil:
			return 0, err
		}
	}
	return code, nil
}

// common does the steps that both programs share.
func (p *process) common(step Step) error {
	switch {
	case step.Stdout != "":
		return p.stdout(step.Stdout)
	case step.Stderr != "":
		return p.stderr(step.Stderr)
	case step.WaitFor != "":
		for !signalled(p.launcher.Dir, step.WaitFor) {
			if err := p.pause(signalInterval); err != nil {
				return err
			}
		}
		return nil
	case step.Hang == HangForever:
		<-p.stream.Context().Done()
		return p.stream.Context().Err()
	case step.Hang != "":
		select {
		case <-p.interrupted:
			return errInterrupted
		case <-p.stream.Context().Done():
			return p.stream.Context().Err()
		}
	case step.Crash:
		p.kill()
		return errors.New("crashed")
	default:
		return errors.New("a step of the script does nothing")
	}
}

// pause waits, unless the program is interrupted.
func (p *process) pause(d time.Duration) error {
	select {
	case <-p.interrupted:
		return errInterrupted
	case <-p.stream.Context().Done():
		return p.stream.Context().Err()
	case <-time.After(d):
		return nil
	}
}

// change writes or deletes a file in the directory mounted at target.
func (p *process) change(target string, step Step) error {
	i := slices.IndexFunc(p.spec.Mounts, func(m runner.Mount) bool { return m.Target == target })
	if i < 0 {
		return fmt.Errorf("nothing is mounted at %s", target)
	}
	root, err := os.OpenRoot(p.spec.Mounts[i].Source)
	if err != nil {
		return err
	}
	defer root.Close()
	if step.Delete != "" {
		return root.Remove(step.Delete)
	}
	if err := root.MkdirAll(path.Dir(step.Write.Path), 0o755); err != nil {
		return err
	}
	return root.WriteFile(step.Write.Path, []byte(step.Write.Content), 0o644)
}
