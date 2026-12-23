package runner

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"edgerunner/internal/biz"
)

const (
	// maxToolCalls is how many Platform MCP tools one turn runs at once.
	maxToolCalls = 8
	// maxToolOutput bounds an answer. Claude Code moves results over 50,000
	// characters to a file that the agent may not read.
	maxToolOutput = 40_000
)

// mcpVersions are the protocol versions with a handshake, the preferred one
// first. Clients of later versions fall back to it when server/discover is
// an unknown method.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Error codes of JSON-RPC.
const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcUnknownMethod  = -32601
	rpcInvalidParams  = -32602
)

// toolServer is the Platform MCP server of one turn. It keeps no state
// between messages but the running calls, so the client may restart.
type toolServer struct {
	tools  []biz.AgentTool
	logger *slog.Logger

	ctx   context.Context
	send  func(message []byte)
	calls sync.WaitGroup

	mu sync.Mutex
	// running holds the cancel function of each call by its JSON-RPC ID.
	running map[string]context.CancelFunc
}

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcResponse struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError"`
}

// serve starts answering through send. The returned function cancels the
// calls that still run and waits for them.
func (s *toolServer) serve(ctx context.Context, send func([]byte)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	s.ctx, s.send, s.running = ctx, send, map[string]context.CancelFunc{}
	return func() {
		cancel()
		s.calls.Wait()
	}
}

// handle answers one message of the client. Tool calls are answered later.
func (s *toolServer) handle(message []byte) {
	var request rpcRequest
	if err := json.Unmarshal(message, &request); err != nil {
		s.fail(nil, rpcParseError, "malformed message")
		return
	}
	if len(request.ID) == 0 {
		s.notified(request)
		return
	}
	switch request.Method {
	case "initialize":
		s.initialize(request)
	case "ping":
		s.answer(request.ID, struct{}{})
	case "tools/list":
		list := make([]mcpTool, len(s.tools))
		for i, tool := range s.tools {
			list[i] = mcpTool{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema}
		}
		s.answer(request.ID, map[string]any{"tools": list})
	case "tools/call":
		s.call(request)
	default:
		s.fail(request.ID, rpcUnknownMethod, "unknown method")
	}
}

func (s *toolServer) initialize(request rpcRequest) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(request.Params, &params) // An unknown version gets ours.
	version := params.ProtocolVersion
	if !slices.Contains(mcpVersions, version) {
		version = mcpVersions[0]
	}
	s.answer(request.ID, map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": struct{}{}},
		"serverInfo":      map[string]string{"name": biz.PlatformMCPServer, "version": "1"},
	})
}

// notified handles a message that expects no answer.
func (s *toolServer) notified(request rpcRequest) {
	if request.Method != "notifications/cancelled" {
		return
	}
	var params struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(request.Params, &params) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.running[string(params.RequestID)]; cancel != nil {
		cancel()
	}
}

// call starts a tool.
func (s *toolServer) call(request rpcRequest) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(request.Params, &params); err != nil {
		s.fail(request.ID, rpcInvalidParams, "malformed parameters")
		return
	}
	i := slices.IndexFunc(s.tools, func(t biz.AgentTool) bool { return t.Name == params.Name })
	if i < 0 {
		s.fail(request.ID, rpcInvalidParams, "unknown tool")
		return
	}
	if len(params.Arguments) == 0 || string(params.Arguments) == "null" {
		params.Arguments = json.RawMessage("{}")
	}
	if params.Arguments[0] != '{' {
		s.fail(request.ID, rpcInvalidParams, "the arguments must be an object")
		return
	}
	id := string(request.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.running) >= maxToolCalls {
		s.answer(request.ID, toolFailure("Too many tools are running. Wait for their results first."))
		return
	}
	if s.running[id] != nil {
		s.fail(request.ID, rpcInvalidRequest, "the ID is in use")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.running[id] = cancel
	s.calls.Go(func() {
		defer cancel()
		result := s.execute(ctx, s.tools[i], params.Arguments)
		s.mu.Lock()
		delete(s.running, id)
		s.mu.Unlock()
		if ctx.Err() == nil { // A cancelled call gets no answer.
			s.answer(request.ID, result)
		}
	})
}

// execute runs tool and turns its outcome into an answer for the agent. A
// panic must not take the server down with it: tools parse repositories that
// others write.
func (s *toolServer) execute(ctx context.Context, tool biz.AgentTool, input json.RawMessage) (result mcpCallResult) {
	defer func() {
		if cause := recover(); cause != nil {
			s.logger.Error("platform tool panicked", "tool", tool.Name, "cause", cause)
			result = toolFailure("The tool failed.")
		}
	}()
	text, err := tool.Run(ctx, input)
	if refused, ok := errors.AsType[*biz.ToolError](err); ok {
		return toolFailure(refused.Message)
	}
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Error("platform tool failed", "tool", tool.Name, "error", err)
		}
		return toolFailure("The tool failed.")
	}
	text, truncated := clean(text, maxToolOutput)
	if truncated {
		text += "\n[truncated]"
	}
	return mcpCallResult{Content: []mcpContent{{Type: "text", Text: text}}}
}

func toolFailure(message string) mcpCallResult {
	message, _ = clean(message, maxToolOutput)
	return mcpCallResult{Content: []mcpContent{{Type: "text", Text: message}}, IsError: true}
}

func (s *toolServer) answer(id json.RawMessage, result any) {
	s.respond(rpcResponse{ID: id, Result: result})
}

func (s *toolServer) fail(id json.RawMessage, code int, message string) {
	s.respond(rpcResponse{ID: id, Error: &rpcError{Code: code, Message: message}})
}

func (s *toolServer) respond(response rpcResponse) {
	response.Version = "2.0"
	message, err := json.Marshal(response)
	if err != nil {
		s.logger.Error("platform tool answer lost", "error", err)
		return
	}
	s.send(message)
}
