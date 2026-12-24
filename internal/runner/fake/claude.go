package fake

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"edgerunner/internal/runner/protocol"
)

// What a fake turn reports, unless a Step.Result has its own usage. The first
// answer of the model uses all the tokens.
const (
	turnCost         = 0.01
	turnInputTokens  = 100
	turnOutputTokens = 20
)

// transcriptLine is a line of the fake's session file.
type transcriptLine struct {
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
	// TotalCost adds up the session, as Claude Code does.
	TotalCost float64 `json:"totalCost"`
}

// claude plays a turn.
func (p *process) claude(start *protocol.Start, steps []Step) (int, error) {
	args := start.GetArgs()
	resumed, session := true, argument(args, "--resume")
	if session == "" {
		resumed, session = false, argument(args, "--session-id")
	}
	transcript := path.Join("claude", "projects", start.GetEnv()["CLAUDE_CODE_PROJECT_DIR_NAME"], session+".jsonl")
	previous, found := p.files[transcript]
	if resumed != found {
		return 1, p.line(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "session_id": session,
			"errors": []string{"No conversation found with session ID: " + session}})
	}
	var last transcriptLine
	if lines := strings.Split(strings.TrimSpace(string(previous)), "\n"); found {
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
			return 0, fmt.Errorf("transcript: %w", err)
		}
	}
	err := p.line(map[string]any{"type": "system", "subtype": "init", "session_id": session, "model": argument(args, "--model"),
		"mcp_servers": p.servers()})
	if err != nil {
		return 0, err
	}

	p.usage = map[string]any{"input_tokens": turnInputTokens, "output_tokens": turnOutputTokens}
	for _, step := range steps {
		if scripted, ok := step.Result["usage"].(map[string]any); ok {
			p.usage = scripted
		}
	}
	answer, result, stopped := "", map[string]any(nil), error(nil)
	for i, step := range steps {
		answer += step.Text
		if result, stopped = p.turnStep(i, step); result != nil || stopped != nil {
			break
		}
	}
	if stopped != nil && !errors.Is(stopped, errInterrupted) && !errors.Is(stopped, errExited) {
		return 0, stopped
	}
	interrupted := errors.Is(stopped, errInterrupted)
	total, usage, byModel := last.TotalCost, p.usage, map[string]any{}
	if !interrupted || p.messages > 0 { // Else the model never answered.
		total += turnCost
		byModel[argument(args, "--model")] = map[string]any{"costBasis": "list", "inputTokens": p.usage["input_tokens"], "outputTokens": p.usage["output_tokens"],
			"cacheCreationInputTokens": p.usage["cache_creation_input_tokens"], "cacheReadInputTokens": p.usage["cache_read_input_tokens"]}
	}
	line, err := json.Marshal(transcriptLine{Prompt: string(start.GetStdin()), Answer: answer, TotalCost: total})
	if err != nil {
		return 0, err
	}
	p.files[transcript] = append(slices.Clone(previous), append(line, '\n')...)
	if errors.Is(stopped, errExited) {
		return steps[slices.IndexFunc(steps, func(s Step) bool { return s.Exit != 0 })].Exit, nil
	}
	if interrupted && p.messages < 2 {
		usage = noTokens // Claude Code leaves the answer that was cut off out.
	}
	end := map[string]any{"type": "result", "subtype": "success", "is_error": false, "session_id": session, "result": answer,
		"num_turns": 1, "duration_api_ms": 1, "total_cost_usd": total, "usage": usage, "modelUsage": byModel, "model_usage_since_last_result": byModel}
	if interrupted {
		// It counts the interruption as a turn.
		maps.Copy(end, map[string]any{"subtype": "error_during_execution", "is_error": true, "num_turns": p.messages + 1, "errors": []string{"[ede_diagnostic] result_type=user"}})
		return exitInterrupted, p.line(end)
	}
	maps.Copy(end, result)
	code := 0
	if end["is_error"] == true {
		code = 1
	}
	return code, p.line(end)
}

// noTokens is the usage of an answer that says nothing about it.
var noTokens = map[string]any{"input_tokens": 0, "output_tokens": 0}

// message returns the next answer of the model.
func (p *process) message(id string, content ...any) map[string]any {
	usage := noTokens
	if p.messages++; p.messages == 1 {
		usage = p.usage
	}
	return map[string]any{"id": id, "role": "assistant", "content": append([]any{}, content...), "usage": usage}
}

// turnStep does one step of a turn. A result ends the turn.
func (p *process) turnStep(i int, step Step) (map[string]any, error) {
	switch {
	case step.Text != "":
		return nil, p.answer(i, step.Text)
	case step.Tool != nil && step.Tool.Output != nil:
		return nil, p.tool(step.Tool.Name, step.Tool.Input, func() (string, bool, error) { return *step.Tool.Output, false, nil })
	case step.Tool != nil:
		return nil, p.tool("mcp__platform__"+step.Tool.Name, step.Tool.Input, func() (string, bool, error) { return p.callPlatform(*step.Tool) })
	case step.Write != nil:
		input := map[string]any{"file_path": path.Join(protocol.AssetsDir, step.Write.Path), "content": step.Write.Content}
		return nil, p.tool("Write", input, func() (string, bool, error) {
			return "File written.", false, p.change(protocol.AssetsDir, step)
		})
	case step.Delete != "":
		return nil, p.change(protocol.AssetsDir, step)
	case step.Result != nil:
		return step.Result, nil
	case step.Exit != 0:
		return nil, errExited
	default:
		return nil, p.common(step)
	}
}

// answer streams text the way Claude Code does: as deltas and then again as a
// complete message.
func (p *process) answer(i int, text string) error {
	id := fmt.Sprintf("msg_%d", i)
	block := map[string]any{"type": "text", "text": text}
	message := p.message(id)
	for _, event := range []map[string]any{
		{"type": "message_start", "message": message},
		{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}},
		{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}},
	} {
		if err := p.line(map[string]any{"type": "stream_event", "event": event}); err != nil {
			return err
		}
	}
	message["content"] = []any{block}
	return p.line(map[string]any{"type": "assistant", "message": message})
}

// tool reports a tool call, does it and reports the result.
func (p *process) tool(name string, input map[string]any, do func() (string, bool, error)) error {
	if input == nil {
		input = map[string]any{}
	}
	p.calls++
	id := fmt.Sprintf("toolu_%d", p.calls)
	use := map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}
	err := p.line(map[string]any{"type": "assistant", "message": p.message("msg_"+id, use)})
	if err != nil {
		return err
	}
	output, failed, err := do()
	if err != nil {
		return err
	}
	outcome := map[string]any{"type": "tool_result", "tool_use_id": id, "content": output, "is_error": failed}
	return p.line(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{outcome}}})
}

// callPlatform calls a tool of the Platform MCP server in the control plane.
func (p *process) callPlatform(tool Tool) (output string, failed bool, err error) {
	if tool.Input == nil {
		tool.Input = map[string]any{}
	}
	request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": p.calls, "method": "tools/call",
		"params": map[string]any{"name": tool.Name, "arguments": tool.Input}})
	if err != nil {
		return "", false, err
	}
	if err := p.send(&protocol.RunResponse{Message: &protocol.RunResponse_Tool{Tool: request}}); err != nil {
		return "", false, err
	}
	var message []byte
	select {
	case message = <-p.answers:
	case <-p.interrupted:
		return "", false, errInterrupted
	case <-p.stream.Context().Done():
		return "", false, p.stream.Context().Err()
	}
	var response struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(message, &response); err != nil {
		return "", false, err
	}
	if response.Error != nil {
		return response.Error.Message, true, nil
	}
	for _, content := range response.Result.Content {
		output += content.Text
	}
	return output, response.Result.IsError, nil
}

// servers returns the state of the configured MCP servers.
func (p *process) servers() []map[string]string {
	var config struct {
		Servers map[string]any `json:"mcpServers"`
	}
	_ = json.Unmarshal(p.files["mcp.json"], &config) // The real CLI would report no servers either.
	var out []map[string]string
	for _, name := range slices.Sorted(maps.Keys(config.Servers)) {
		out = append(out, map[string]string{"name": name, "status": "connected"})
	}
	return out
}

func (p *process) line(value map[string]any) error {
	line, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return p.stdout(string(line))
}

// argument returns the value after the named flag.
func argument(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}
