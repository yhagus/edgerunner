package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
)

func TestTurnToleratesUnknownOutput(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.script(t, fake.Script{Turn: []fake.Step{
		{Stdout: "npm warn something"},
		{Stdout: `{"type":"hologram","message":{"content":[{"type":"text","text":"ignored"}]}}`},
		{Stdout: `{"type":"system","subtype":"ui_invalidate"}`},
		{Stdout: `{"type":"assistant","message":{"content":42}}`},
		{Stdout: `{"type":"assistant","parent_tool_use_id":"toolu_9","message":{"content":[{"type":"text","text":"of a subagent"}]}}`},
		{Stdout: `{"type":"assistant","text":"` + strings.Repeat("x", 9<<20) + `"}`},
		{Text: "Still here"},
	}})
	var seen events
	result, err := l.create(t, newWorkspace(t)).Turn(t.Context(), newTurn("noise"), seen.add)
	if err != nil || result.Outcome != biz.RunCompleted {
		t.Fatalf("outcome = %q, %v", result.Outcome, err)
	}
	if seen.text() != "Still here" || result.Unreadable != 3 {
		t.Errorf("text = %q, unreadable = %d, want 3", seen.text(), result.Unreadable)
	}
}

func TestTurnEventsAreBoundedAndClean(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	huge := strings.Repeat("ä", 1<<20)
	l.script(t, fake.Script{Turn: []fake.Step{
		{Text: "a\x00b" + huge},
		{Tool: &fake.Tool{Name: "Read", Input: map[string]any{"path": "a\x00b"}, Output: &huge}},
		{Tool: &fake.Tool{Name: "Grep", Input: map[string]any{"pattern": huge}, Output: new("none")}},
		{Stdout: `{"type":"system","subtype":"permission_denied","tool_use_id":"toolu_1","message":"No."}`},
		{Stdout: `{"type":"system","subtype":"api_retry","error":"overloaded"}`},
	}})
	var seen events
	if _, err := l.create(t, newWorkspace(t)).Turn(t.Context(), newTurn("big"), seen.add); err != nil {
		t.Fatal(err)
	}
	if got := seen.text(); got != "ab"+huge {
		t.Errorf("text of %d bytes, want all %d of it without NUL", len(got), len(huge)+2)
	}
	var calls []biz.ToolCall
	var results []biz.ToolResult
	var notices []biz.TurnNotice
	for _, event := range seen {
		encoded, err := json.Marshal(event)
		if err != nil || len(encoded) > 100<<10 || !utf8.Valid(encoded) || strings.Contains(string(encoded), `\u0000`) {
			t.Errorf("%T of %d bytes, %v", event, len(encoded), err)
		}
		switch e := event.(type) {
		case biz.ToolCall:
			calls = append(calls, e)
		case biz.ToolResult:
			results = append(results, e)
		case biz.TurnNotice:
			notices = append(notices, e)
		}
	}
	if len(calls) != 2 || string(calls[0].Input) != `{"path":"ab"}` || !calls[1].Truncated || calls[1].Input != nil {
		t.Errorf("calls = %+v", calls)
	}
	if len(results) != 2 || !results[0].Truncated || results[1] != (biz.ToolResult{ID: "toolu_2", Output: "none"}) {
		t.Errorf("results = %d, want the first cut and the second whole", len(results))
	}
	if want := []biz.TurnNotice{{Kind: biz.NoticeToolDenied, Message: "No.", ToolCallID: "toolu_1"}, {Kind: biz.NoticeRetry, Message: "overloaded"}}; !slices.Equal(notices, want) {
		t.Errorf("notices = %+v, want %+v", notices, want)
	}
}

// hostileDaemon answers Run with a function.
type hostileDaemon struct {
	protocol.UnimplementedRunnerServiceServer
	version int32
	run     func(protocol.RunnerService_RunServer) error
}

func (d hostileDaemon) Describe(context.Context, *protocol.DescribeRequest) (*protocol.DescribeResponse, error) {
	return &protocol.DescribeResponse{Version: d.version}, nil
}

func (d hostileDaemon) Run(stream protocol.RunnerService_RunServer) error { return d.run(stream) }

// launcherFunc serves connections with a function.
type launcherFunc struct {
	serve   func(net.Conn)
	removed atomic.Bool
}

func (l *launcherFunc) Launch(context.Context, runner.ContainerSpec) (runner.Container, error) {
	near, far := net.Pipe()
	go l.serve(far)
	return runner.Container{Conn: near, Remove: func(context.Context) error {
		l.removed.Store(true)
		return far.Close()
	}}, nil
}

func TestUnusableDaemon(t *testing.T) {
	t.Parallel()
	for name, serve := range map[string]func(net.Conn){
		"other version": func(conn net.Conn) {
			_ = protocol.Serve(context.Background(), conn, hostileDaemon{version: protocol.Version + 1})
		},
		"exits at once": func(conn net.Conn) { conn.Close() },
		"other protocol": func(conn net.Conn) {
			go func() { _, _ = io.Copy(io.Discard, conn) }()
			_, _ = conn.Write([]byte(strings.Repeat("exec /entrypoint: no such file\n", 100)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			launcher := &launcherFunc{serve: serve}
			executor := runner.NewExecutor(launcher, slog.New(slog.DiscardHandler))
			if _, err := executor.Create(t.Context(), biz.RunnerSpec{Workspace: newWorkspace(t)}); !errors.Is(err, biz.ErrRunnerUnavailable) {
				t.Errorf("Create: %v, want %v", err, biz.ErrRunnerUnavailable)
			}
			if !launcher.removed.Load() {
				t.Error("the container is left behind")
			}
		})
	}
}

func TestDaemonThatBreaksTheProtocol(t *testing.T) {
	t.Parallel()
	file := func(path string) *protocol.RunResponse {
		return &protocol.RunResponse{Message: &protocol.RunResponse_File{File: &protocol.FileChunk{Path: path, Data: []byte("x")}}}
	}
	for name, run := range map[string]func(protocol.RunnerService_RunServer) error{
		"file nobody asked for": func(s protocol.RunnerService_RunServer) error { return s.Send(file("../../etc/passwd")) },
		"no exit":               func(protocol.RunnerService_RunServer) error { return nil },
		"endless output": func(s protocol.RunnerService_RunServer) error {
			for {
				if err := s.Send(&protocol.RunResponse{Message: &protocol.RunResponse_Stderr{Stderr: make([]byte, 2<<20)}}); err != nil {
					return err
				}
			}
		},
		"message over the limit": func(s protocol.RunnerService_RunServer) error {
			return s.Send(&protocol.RunResponse{Message: &protocol.RunResponse_Tool{Tool: make([]byte, 5<<20)}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			launcher := &launcherFunc{serve: func(conn net.Conn) {
				_ = protocol.Serve(context.Background(), conn, hostileDaemon{version: protocol.Version, run: run})
			}}
			executor := runner.NewExecutor(launcher, slog.New(slog.DiscardHandler))
			r, err := executor.Create(t.Context(), biz.RunnerSpec{Workspace: newWorkspace(t)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.Turn(t.Context(), newTurn("hello"), (&events{}).add); !errors.Is(err, biz.ErrRunnerLost) {
				t.Errorf("Turn: %v, want %v", err, biz.ErrRunnerLost)
			}
			<-r.Done()
			if !launcher.removed.Load() {
				t.Error("the container is left behind")
			}
		})
	}
}

func TestExecutorCloseDestroysRunners(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.script(t, fake.Script{Turn: []fake.Step{{Text: "Working"}, {Hang: fake.HangForever}}})
	r := l.create(t, newWorkspace(t))
	_, err := r.Turn(t.Context(), newTurn("work"), func(event biz.TurnEvent) {
		if _, ok := event.(biz.TextDelta); ok {
			if err := l.Close(t.Context()); err != nil {
				t.Error(err)
			}
		}
	})
	if !errors.Is(err, biz.ErrRunnerLost) {
		t.Errorf("Turn: %v, want %v", err, biz.ErrRunnerLost)
	}
	if _, err := l.Create(t.Context(), biz.RunnerSpec{Workspace: newWorkspace(t)}); !errors.Is(err, biz.ErrRunnerUnavailable) {
		t.Errorf("Create after Close: %v, want %v", err, biz.ErrRunnerUnavailable)
	}
}
