//go:build contract

package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

const authToken = "auth-token-that-only-the-cli-may-see"

// llm is an LLM endpoint that follows a script.
type llm struct {
	// url is its address for a runner, and rule what allows it.
	url  string
	rule protocol.Destination

	// decide returns the reply to the nth request, counted from 0, instead of
	// replies. It may block. Set it before the first request.
	decide func(n int, body string) reply

	mu       sync.Mutex
	answered int
	replies  []reply
	requests []request
}

// request is what Claude Code sent.
type request struct {
	header http.Header
	body   string
}

// reply is one answer of the model: a text, or calls of tools.
type reply struct {
	text  string
	calls []call
	// hang is called instead of an answer. The request then stays open until
	// the client gives up.
	hang func()
	// stall is called in the middle of the answer. The rest never comes.
	stall func()
}

type call struct {
	tool  string
	input map[string]any
}

func say(text string) reply                       { return reply{text: text} }
func use(tool string, input map[string]any) reply { return reply{calls: []call{{tool, input}}} }

// newLLM starts an endpoint that gives one reply per request, and says
// "Done." after the last.
func newLLM(t *testing.T, replies ...reply) *llm {
	t.Helper()
	l := &llm{replies: replies}
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(l)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	hostPort, rule := onHost(t, listener.Addr())
	l.url, l.rule = "http://"+hostPort, rule
	return l
}

// ServeHTTP implements http.Handler.
func (l *llm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	l.mu.Lock()
	l.requests = append(l.requests, request{header: r.Header.Clone(), body: string(body)})
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		l.mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	next := say("Done.")
	if len(l.replies) > 0 {
		next, l.replies = l.replies[0], l.replies[1:]
	}
	n := l.answered
	l.answered++
	l.mu.Unlock()
	if l.decide != nil {
		next = l.decide(n, string(body))
	}
	if next.hang != nil {
		next.hang()
		<-r.Context().Done()
		return
	}
	var asked struct{ Model string }
	_ = json.Unmarshal(body, &asked)
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(kind string, fields map[string]any) {
		fields["type"] = kind
		data, _ := json.Marshal(fields)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
	}
	event("message_start", map[string]any{"message": map[string]any{"id": "msg_" + uuid.NewString(), "type": "message", "role": "assistant",
		"model": asked.Model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 10, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0}}})
	stop := "end_turn"
	if next.calls == nil {
		event("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
		event("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "text_delta", "text": next.text}})
		if next.stall != nil {
			_ = http.NewResponseController(w).Flush() // The client is there: it just asked.
			next.stall()
			<-r.Context().Done()
			return
		}
		event("content_block_stop", map[string]any{"index": 0})
	}
	for i, c := range next.calls {
		stop = "tool_use"
		input, _ := json.Marshal(c.input)
		event("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "tool_use", "id": "toolu_" + uuid.NewString()[:8], "name": c.tool, "input": map[string]any{}}})
		event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(input)}})
		event("content_block_stop", map[string]any{"index": i})
	}
	event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 5}})
	event("message_stop", map[string]any{})
}

// received returns the requests so far.
func (l *llm) received() []request {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]request(nil), l.requests...)
}

// bodies returns all that was sent, as one text.
func (l *llm) bodies() string {
	var all strings.Builder
	for _, r := range l.received() {
		all.WriteString(r.body + "\n")
	}
	return all.String()
}

// turn returns the first turn of a conversation with the endpoint.
func (l *llm) turn(prompt string) biz.AgentTurn {
	return biz.AgentTurn{Prompt: prompt, SessionID: uuid.NewString(), Timeout: 2 * time.Minute,
		Auth: biz.ResolvedAuthProfile{BaseURL: l.url, Model: "claude-sonnet-4-5", Token: biz.NewSecret(authToken)}}
}

// outcome is a turn with what it reported.
type outcome struct {
	biz.TurnResult
	started biz.TurnStarted
	// calls are the calls of tools in order.
	calls []biz.ToolResult
}

// prompt runs a turn that must complete.
func prompt(t *testing.T, r biz.Runner, turn biz.AgentTurn) outcome {
	t.Helper()
	var out outcome
	var err error
	out.TurnResult, err = r.Turn(t.Context(), turn, func(event biz.TurnEvent) {
		switch e := event.(type) {
		case biz.TurnStarted:
			out.started = e
		case biz.ToolResult:
			out.calls = append(out.calls, e)
		}
	})
	if err != nil || out.Outcome != biz.RunCompleted {
		t.Fatalf("turn: %q (%s %s), %v", out.Outcome, out.Failure, out.Detail, err)
	}
	return out
}
