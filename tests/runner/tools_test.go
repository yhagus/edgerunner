package runner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
)

// callTool runs a turn that makes one call and returns what the agent read.
func callTool(t *testing.T, l lab, tool biz.AgentTool, call fake.Tool) biz.ToolResult {
	t.Helper()
	l.script(t, fake.Script{Turn: []fake.Step{{Tool: &call}, {Text: "Done"}}})
	turn := newTurn("use the tool")
	turn.Tools = []biz.AgentTool{tool}
	var seen events
	if result, err := l.create(t, newWorkspace(t)).Turn(t.Context(), turn, seen.add); err != nil || result.Text != "Done" {
		t.Fatalf("turn: %q, %v", result.Text, err)
	}
	for _, event := range seen {
		if result, ok := event.(biz.ToolResult); ok {
			return result
		}
	}
	t.Fatal("no tool result")
	return biz.ToolResult{}
}

func TestPlatformToolCalls(t *testing.T) {
	t.Parallel()
	echo := func(_ context.Context, input json.RawMessage) (string, error) { return "got " + string(input), nil }
	fail := func(err error) func(context.Context, json.RawMessage) (string, error) {
		return func(context.Context, json.RawMessage) (string, error) { return "", err }
	}
	for name, tc := range map[string]struct {
		run    func(context.Context, json.RawMessage) (string, error)
		call   fake.Tool
		want   string
		failed bool
	}{
		"answer":           {echo, fake.Tool{Name: "tool", Input: map[string]any{"a": 1}}, `got {"a":1}`, false},
		"no input":         {echo, fake.Tool{Name: "tool"}, "got {}", false},
		"mistake":          {fail(&biz.ToolError{Message: "No such branch"}), fake.Tool{Name: "tool"}, "No such branch", true},
		"internal failure": {fail(errors.New("dial tcp 10.0.0.1")), fake.Tool{Name: "tool"}, "The tool failed.", true},
		"panic":            {func(context.Context, json.RawMessage) (string, error) { panic("bad object") }, fake.Tool{Name: "tool"}, "The tool failed.", true},
		"unknown tool":     {echo, fake.Tool{Name: "other"}, "unknown tool", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			got := callTool(t, l, biz.AgentTool{Name: "tool", Run: tc.run}, tc.call)
			if got.Output != tc.want || got.Failed != tc.failed {
				t.Errorf("the agent read %q, failed %v, want %q, %v", got.Output, got.Failed, tc.want, tc.failed)
			}
			if name == "internal failure" && !strings.Contains(l.logs.String(), "dial tcp 10.0.0.1") {
				t.Error("the cause is not in the log")
			}
		})
	}
}

func TestPlatformToolOutputIsBounded(t *testing.T) {
	t.Parallel()
	got := callTool(t, newLab(t), biz.AgentTool{Name: "tool", Run: func(context.Context, json.RawMessage) (string, error) {
		return strings.Repeat("ä", 100_000), nil
	}}, fake.Tool{Name: "tool"})
	if len(got.Output) > 50_000 || !strings.HasSuffix(got.Output, "ä\n[truncated]") {
		t.Errorf("the agent read %d bytes ending in %q", len(got.Output), got.Output[max(0, len(got.Output)-20):])
	}
}

func TestCancelledTurnEndsItsToolCall(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.script(t, fake.Script{Turn: []fake.Step{{Tool: &fake.Tool{Name: "wait"}}}})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := false
	turn := newTurn("wait")
	turn.Tools = []biz.AgentTool{{Name: "wait", Run: func(ctx context.Context, _ json.RawMessage) (string, error) {
		cancel()
		<-ctx.Done()
		ended = true // Turn waits for the call, so this is no race.
		return "", ctx.Err()
	}}}
	result, err := l.create(t, newWorkspace(t)).Turn(ctx, turn, (&events{}).add)
	if err != nil || result.Outcome != biz.RunCancelled || !ended {
		t.Errorf("outcome = %q, %v, tool ended = %v", result.Outcome, err, ended)
	}
}
