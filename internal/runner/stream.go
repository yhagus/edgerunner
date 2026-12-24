package runner

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"time"

	"edgerunner/internal/biz"
)

// Bounds of what one event carries.
const (
	maxEventText  = 64 << 10
	maxEventInput = 16 << 10
	maxEventName  = 256
	// maxServers is how many MCP servers TurnStarted lists.
	maxServers = 200
)

// turnStream turns the stream-json output of Claude Code into events. The
// output is untrusted. Lines of an unknown type are ignored, because every
// version of the CLI adds some.
type turnStream struct {
	event func(biz.TurnEvent)

	// block is the number of the latest passage of text.
	block int
	// streamed is the ID of the message whose text arrived in deltas, so the
	// complete message that follows does not repeat it.
	streamed string
	// apiError is the error of the latest answer of the model.
	apiError string
	// result is the last line, nil until it came.
	result *resultLine
	// calls counts the answers of the model that began. answered adds up the
	// tokens of those before the latest, which has the ID answering and used
	// latest so far.
	calls            int64
	answered, latest tokenUsage
	answering        string
	// unreadable counts malformed lines.
	unreadable int
}

type streamLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	// ParentToolUseID is set on what a subagent does.
	ParentToolUseID string          `json:"parent_tool_use_id"`
	Message         json.RawMessage `json:"message"`
	Event           json.RawMessage `json:"event"`
	Error           string          `json:"error"`

	// Of system lines.
	Model      string      `json:"model"`
	MCPServers []mcpStatus `json:"mcp_servers"`
	ToolUseID  string      `json:"tool_use_id"`
}

type mcpStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// tokenUsage counts tokens. Within an answer the counts only grow.
type tokenUsage struct {
	Input         float64 `json:"input_tokens"`
	Output        float64 `json:"output_tokens"`
	CacheCreation float64 `json:"cache_creation_input_tokens"`
	CacheRead     float64 `json:"cache_read_input_tokens"`
}

func (u tokenUsage) plus(v tokenUsage) tokenUsage {
	return tokenUsage{u.Input + v.Input, u.Output + v.Output, u.CacheCreation + v.CacheCreation, u.CacheRead + v.CacheRead}
}

// atLeast returns the higher of each count.
func (u tokenUsage) atLeast(v tokenUsage) tokenUsage {
	return tokenUsage{max(u.Input, v.Input), max(u.Output, v.Output), max(u.CacheCreation, v.CacheCreation), max(u.CacheRead, v.CacheRead)}
}

type streamMessage struct {
	ID    string     `json:"id"`
	Usage tokenUsage `json:"usage"`
	// Content is a text or a list of blocks.
	Content json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
	// Of tool_use blocks.
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
	// Of tool_result blocks.
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

type apiEvent struct {
	Type         string        `json:"type"`
	Message      streamMessage `json:"message"`
	ContentBlock contentBlock  `json:"content_block"`
	Delta        contentBlock  `json:"delta"`
	// Usage is that of a message_delta, for the whole message so far.
	Usage tokenUsage `json:"usage"`
}

type resultLine struct {
	Subtype        string   `json:"subtype"`
	IsError        bool     `json:"is_error"`
	Result         string   `json:"result"`
	Errors         []string `json:"errors"`
	APIErrorStatus int      `json:"api_error_status"`
	NumTurns       float64  `json:"num_turns"`
	DurationAPIMS  float64  `json:"duration_api_ms"`
	TotalCostUSD   float64  `json:"total_cost_usd"`
	// Usage lacks the latest answer when the turn was interrupted or ran out of
	// budget.
	Usage tokenUsage `json:"usage"`
	// TurnUsage is that of this turn by model, with every answer.
	TurnUsage map[string]struct {
		Input         float64 `json:"inputTokens"`
		Output        float64 `json:"outputTokens"`
		CacheCreation float64 `json:"cacheCreationInputTokens"`
		CacheRead     float64 `json:"cacheReadInputTokens"`
	} `json:"model_usage_since_last_result"`
	// ModelUsage adds up the session, like TotalCostUSD.
	ModelUsage map[string]struct {
		CostBasis string `json:"costBasis"`
	} `json:"modelUsage"`
}

// line reads one line of output.
func (s *turnStream) line(data []byte) {
	if len(bytes.TrimSpace(data)) == 0 {
		return
	}
	var line streamLine
	if json.Unmarshal(data, &line) != nil || line.Type == "" {
		s.unreadable++
		return
	}
	if line.ParentToolUseID != "" {
		return
	}
	ok := true
	switch line.Type {
	case "system":
		s.system(line, data)
	case "stream_event":
		ok = s.apiEvent(line.Event)
	case "assistant":
		if s.apiError = line.Error; line.Error == "" {
			ok = s.assistant(line.Message)
		} // Else the message is the CLI's own text about the error.
	case "user":
		ok = s.toolResults(line.Message)
	case "result":
		var result resultLine
		if ok = json.Unmarshal(data, &result) == nil; ok {
			s.result = &result
		}
	}
	if !ok {
		s.unreadable++
	}
}

func (s *turnStream) system(line streamLine, data []byte) {
	switch line.Subtype {
	case "init":
		started := biz.TurnStarted{Model: name(line.Model), Servers: map[string]string{}}
		for _, server := range line.MCPServers[:min(len(line.MCPServers), maxServers)] {
			started.Servers[name(server.Name)] = name(server.Status)
		}
		s.event(started)
	case "api_retry":
		s.event(biz.TurnNotice{Kind: biz.NoticeRetry, Message: name(line.Error)})
	case "permission_denied":
		// Here message is a text, unlike in other lines.
		var denied struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &denied) // An empty message is still a notice.
		message, _ := clean(denied.Message, maxEventText)
		s.event(biz.TurnNotice{Kind: biz.NoticeToolDenied, Message: message, ToolCallID: name(line.ToolUseID)})
	}
}

// apiEvent reads an event of the model's answer. Only text arrives this way;
// tool calls are taken from the complete message.
func (s *turnStream) apiEvent(data []byte) bool {
	var event apiEvent
	if json.Unmarshal(data, &event) != nil {
		return false
	}
	switch event.Type {
	case "message_start":
		s.streamed = event.Message.ID
		s.use(event.Message)
	case "message_delta":
		s.latest = s.latest.atLeast(event.Usage)
	case "content_block_start":
		if event.ContentBlock.Type == "text" {
			s.block++
			s.text(event.ContentBlock.Text)
		}
	case "content_block_delta":
		if event.Delta.Type == "text_delta" {
			s.text(event.Delta.Text)
		}
	}
	return true
}

// use counts the tokens of an answer, of which m is the beginning or a part.
func (s *turnStream) use(m streamMessage) {
	if s.calls == 0 || m.ID != s.answering {
		s.calls++
		s.answered, s.latest, s.answering = s.answered.plus(s.latest), tokenUsage{}, m.ID
	}
	s.latest = s.latest.atLeast(m.Usage)
}

// text reports a piece of the current passage, in several events when it is
// long.
func (s *turnStream) text(text string) {
	text, _ = clean(text, maxLine)
	for len(text) > 0 {
		piece, _ := clean(text, maxEventText)
		if piece == "" {
			return
		}
		s.event(biz.TextDelta{Block: max(s.block, 1), Text: piece})
		text = text[len(piece):]
	}
}

func (s *turnStream) assistant(data []byte) bool {
	message, blocks, ok := readMessage(data)
	if ok {
		s.use(message)
	}
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if message.ID == "" || message.ID != s.streamed {
				s.block++
				s.text(block.Text)
			}
		case "tool_use":
			call := biz.ToolCall{ID: name(block.ID), Name: name(block.Name)}
			if len(block.Input) > maxEventInput {
				call.Truncated = true
			} else {
				call.Input = cleanJSON(block.Input)
			}
			s.event(call)
		}
	}
	return ok
}

func (s *turnStream) toolResults(data []byte) bool {
	_, blocks, ok := readMessage(data)
	for _, block := range blocks {
		if block.Type != "tool_result" {
			continue
		}
		output, cut := clean(blockText(block.Content), maxEventText)
		s.event(biz.ToolResult{ID: name(block.ToolUseID), Output: output, Truncated: cut, Failed: block.IsError})
	}
	return ok
}

// readMessage returns a message with its content as blocks.
func readMessage(data []byte) (streamMessage, []contentBlock, bool) {
	var message streamMessage
	if json.Unmarshal(data, &message) != nil {
		return streamMessage{}, nil, false
	}
	blocks, ok := readBlocks(message.Content)
	return message, blocks, ok
}

// readBlocks reads content that is a text or a list of blocks.
func readBlocks(content json.RawMessage) ([]contentBlock, bool) {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []contentBlock{{Type: "text", Text: text}}, true
	}
	var blocks []contentBlock
	return blocks, json.Unmarshal(content, &blocks) == nil
}

// blockText joins the texts of a tool result.
func blockText(content json.RawMessage) string {
	if len(content) == 0 {
		return ""
	}
	blocks, _ := readBlocks(content) // What cannot be read is left out.
	var texts []string
	for _, block := range blocks {
		if block.Type == "text" {
			texts = append(texts, block.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// name cleans an identifier or a short text.
func name(text string) string {
	text, _ = clean(text, maxEventName)
	return text
}

// cleanJSON returns input in a form that PostgreSQL stores as jsonb, or
// nothing when it is not an object.
func cleanJSON(input json.RawMessage) json.RawMessage {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber() // Large numbers keep their digits.
	if decoder.Decode(&object) != nil || object == nil {
		return nil
	}
	out, err := json.Marshal(cleanValue(object))
	if err != nil {
		return nil
	}
	return out
}

func cleanValue(value any) any {
	switch v := value.(type) {
	case string:
		text, _ := clean(v, len(v))
		return text
	case []any:
		for i := range v {
			v[i] = cleanValue(v[i])
		}
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			key, _ = clean(key, len(key))
			out[key] = cleanValue(item)
		}
		return out
	}
	return value
}

// finish turns the last line into the result of turn.
func (s *turnStream) finish(turn biz.AgentTurn, end ending, stderr string) biz.TurnResult {
	result := biz.TurnResult{Outcome: biz.RunFailed, Unreadable: s.unreadable, Usage: s.usage(turn, end)}
	if s.result == nil {
		result.Outcome = end.interrupted
		if end.interrupted == "" {
			result.Outcome, result.Failure, result.Detail = biz.RunFailed, biz.TurnCrashed, stderr
		}
		return result
	}
	r := s.result
	result.Text, _ = clean(r.Result, maxLine)
	switch {
	case r.Subtype == "success" && !r.IsError:
		result.Outcome = biz.RunCompleted
	case end.interrupted != "":
		result.Outcome = end.interrupted
	default:
		result.Failure = s.failure()
		result.Detail, _ = clean(strings.Join(r.Errors, "\n"), maxEventText)
		if result.Detail == "" {
			result.Detail, _ = clean(r.Result, maxEventText)
		}
	}
	return result
}

// usage takes the highest of three counts, because each can miss tokens: the
// answers themselves lack the end of one that the CLI cut off, usage in the last
// line lacks the latest answer, and the count by model may not exist in another
// version of the CLI. When the CLI was killed there is no last line, and the
// cost is unknown.
func (s *turnStream) usage(turn biz.AgentTurn, end ending) biz.TurnUsage {
	tokens, calls := s.answered.plus(s.latest), s.calls
	r := s.result
	if r != nil {
		var byModel tokenUsage
		for _, m := range r.TurnUsage {
			byModel = byModel.plus(tokenUsage(m))
		}
		tokens = tokens.atLeast(r.Usage).atLeast(byModel)
		if end.interrupted == "" { // Else the interruption counts too.
			calls = max(calls, count(r.NumTurns))
		}
	}
	usage := biz.TurnUsage{
		InputTokens: count(tokens.Input), OutputTokens: count(tokens.Output),
		CacheCreationTokens: count(tokens.CacheCreation), CacheReadTokens: count(tokens.CacheRead),
		ModelCalls: calls, Duration: end.took, SessionCostUSD: turn.SessionCostUSD,
	}
	if r == nil {
		return usage
	}
	usage.ModelDuration = min(time.Duration(count(r.DurationAPIMS))*time.Millisecond, end.took)
	usage.SessionCostUSD, usage.CostKnown = clampCost(r.TotalCostUSD), len(r.ModelUsage) > 0
	// The CLI adds up the whole session, unless it lost count.
	usage.CostUSD = usage.SessionCostUSD
	if usage.SessionCostUSD >= turn.SessionCostUSD {
		usage.CostUSD -= turn.SessionCostUSD
	}
	for _, model := range r.ModelUsage {
		usage.CostKnown = usage.CostKnown && model.CostBasis != "unknown"
	}
	return usage
}

// count limits a reported number to what a column can hold and sum up.
func count(n float64) int64 { return int64(min(max(n, 0), math.MaxInt32)) }

// maxCostUSD is far above what one session can cost.
const maxCostUSD = 1e6

func clampCost(usd float64) float64 { return min(max(usd, 0), maxCostUSD) }

// failure says why the turn failed.
func (s *turnStream) failure() biz.TurnFailure {
	r := s.result
	switch {
	case r.Subtype == "error_max_turns":
		return biz.TurnOutOfTurns
	case r.Subtype == "error_max_budget_usd":
		return biz.TurnOutOfBudget
	case strings.Contains(strings.Join(r.Errors, "\n"), "No conversation found"):
		return biz.TurnSessionLost
	case r.APIErrorStatus == 401, r.APIErrorStatus == 403, s.apiError == "authentication_failed":
		return biz.TurnRejected
	case s.apiError == "model_not_found":
		return biz.TurnModelUnknown
	case r.APIErrorStatus == 429, s.apiError == "rate_limit":
		return biz.TurnRateLimited
	case r.APIErrorStatus != 0, s.apiError != "", r.Subtype == "success":
		return biz.TurnAPIError
	default:
		return biz.TurnErrored
	}
}
