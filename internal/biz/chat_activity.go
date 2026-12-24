package biz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"edgerunner/internal/redact"
)

// Bounds of what is kept, and shown live, of one turn.
const (
	// maxChatText is for all passages of the agent together, and maxChatTools
	// for the inputs and outputs of all tool calls.
	maxChatText  = 256 << 10
	maxChatTools = 256 << 10
	// maxChatToolText cuts one input or output.
	maxChatToolText = 8 << 10
	maxChatItems    = 1000
	// maxChatAnswer is for the last answer, which is kept even when the turn
	// showed too much.
	maxChatAnswer = 64 << 10
)

const (
	// chatTextInterval is how long text is collected before viewers get it.
	chatTextInterval = 100 * time.Millisecond
	// chatSaveInterval is how much a crash of the worker can lose.
	chatSaveInterval = 2 * time.Second
	// chatAliveInterval is how often a quiet turn saves all the same, to learn
	// whether it still exists: a deleted one must not keep its runner.
	chatAliveInterval = 10 * time.Second
	// chatSaveTimeout bounds one save.
	chatSaveTimeout = 10 * time.Second
)

// ChatActivity is what a turn showed, in order. It is the same for those who
// watched live and those who come later.
type ChatActivity struct {
	Items []ChatItem
	// Seq is the number of the last live event that Items include. The events
	// of a turn count up from 1.
	Seq int
	// Truncated is set when the turn showed too much to keep.
	Truncated bool
}

// ChatItemType says what a ChatItem is.
type ChatItemType string

// The types of items.
const (
	ChatItemText   ChatItemType = "text"
	ChatItemTool   ChatItemType = "tool"
	ChatItemNotice ChatItemType = "notice"
)

// Notices of the platform.
const (
	// noticeMCPUnavailable tells that an MCP server of the user did not connect.
	noticeMCPUnavailable TurnNoticeKind = "mcp_unavailable"
	// noticeNotSaved tells that the agent will not remember the turn. Its text
	// says so, and what the next turn continues.
	noticeNotSaved TurnNoticeKind = "conversation_not_saved"
)

// ChatItem is a passage of the agent's answer, a tool call or a notice.
type ChatItem struct {
	Type ChatItemType `json:"type"`
	// Text is the passage or the message of the notice.
	Text string `json:"text,omitempty"`
	// Tool is set on a tool call and Notice on a notice.
	Tool   ChatToolUse    `json:"tool,omitzero"`
	Notice TurnNoticeKind `json:"notice,omitempty"`
}

// ChatToolStatus says how a tool call went.
type ChatToolStatus string

// The statuses of a tool call.
const (
	ChatToolRunning   ChatToolStatus = "running"
	ChatToolSucceeded ChatToolStatus = "succeeded"
	ChatToolFailed    ChatToolStatus = "failed"
)

// ChatToolUse is a tool call with its outcome.
type ChatToolUse struct {
	Name string `json:"name"`
	// Input is a JSON object, or empty when it was too large.
	Input           string         `json:"input,omitempty"`
	InputTruncated  bool           `json:"inputTruncated,omitempty"`
	Status          ChatToolStatus `json:"status"`
	Output          string         `json:"output,omitempty"`
	OutputTruncated bool           `json:"outputTruncated,omitempty"`
}

// The live events of an activity. Item is an index in ChatActivity.Items.
type (
	// chatTextEvent adds Text to a passage, or starts it when Item is new.
	chatTextEvent struct {
		TurnID string `json:"turnId"`
		Seq    int    `json:"seq"`
		Item   int    `json:"item"`
		Text   string `json:"text"`
	}
	chatToolCallEvent struct {
		TurnID         string `json:"turnId"`
		Seq            int    `json:"seq"`
		Item           int    `json:"item"`
		Name           string `json:"name"`
		Input          string `json:"input"`
		InputTruncated bool   `json:"inputTruncated"`
	}
	chatToolResultEvent struct {
		TurnID          string         `json:"turnId"`
		Seq             int            `json:"seq"`
		Item            int            `json:"item"`
		Status          ChatToolStatus `json:"status"`
		Output          string         `json:"output"`
		OutputTruncated bool           `json:"outputTruncated"`
	}
	chatNoticeEvent struct {
		TurnID string         `json:"turnId"`
		Seq    int            `json:"seq"`
		Item   int            `json:"item"`
		Notice TurnNoticeKind `json:"notice"`
		Text   string         `json:"text"`
	}
)

// chatRecorder turns the events of a runner into the activity of a turn. It
// redacts and bounds them, publishes them live and saves them now and then.
type chatRecorder struct {
	turnID string
	redact *redact.Redactor
	// publish sends a live event.
	publish func(eventType string, data any)

	mu       sync.Mutex
	activity ChatActivity
	// saved is the seq that save stored last.
	saved int
	// block is the passage that text belongs to, and passage its item, -1 while
	// nothing of it was shown. text waits to be shown.
	block, passage int
	text           string
	// calls maps the IDs of running tool calls to their items.
	calls               map[string]int
	textLeft, toolsLeft int
}

func newChatRecorder(turnID string, hide *redact.Redactor, publish func(string, any)) *chatRecorder {
	return &chatRecorder{turnID: turnID, redact: hide, publish: publish, passage: -1, calls: map[string]int{},
		textLeft: maxChatText, toolsLeft: maxChatTools}
}

// errChatTurnGone ends the work on a turn that was ended or deleted elsewhere.
var errChatTurnGone = errors.New("the turn is no longer running")

// run shows collected text and saves the activity until ctx ends. It calls
// gone when save reports that the turn is no longer running.
func (r *chatRecorder) run(ctx context.Context, logger *slog.Logger, save func(context.Context, ChatActivity) (bool, error), gone func()) {
	tick := time.NewTicker(chatTextInterval)
	defer tick.Stop()
	saveAt, aliveAt := time.Now(), time.Now().Add(chatAliveInterval)
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			r.show()
			activity, changed := r.unsaved()
			if now.Before(saveAt) || !changed && now.Before(aliveAt) {
				continue
			}
			saveCtx, cancel := context.WithTimeout(ctx, chatSaveTimeout)
			running, err := save(saveCtx, activity)
			cancel()
			saveAt, aliveAt = time.Now().Add(chatSaveInterval), time.Now().Add(chatAliveInterval)
			switch {
			case err != nil && ctx.Err() == nil:
				logger.WarnContext(ctx, "activity of a chat turn not saved", "turn_id", r.turnID, "error", err)
			case err == nil && !running:
				gone()
				return
			case err == nil:
				r.mu.Lock()
				r.saved = activity.Seq
				r.mu.Unlock()
			}
		}
	}
}

// unsaved returns a copy of the activity and whether it changed since the
// last save.
func (r *chatRecorder) unsaved() (ChatActivity, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	activity := r.activity
	activity.Items = slices.Clone(activity.Items)
	return activity, activity.Seq != r.saved
}

// handle takes an event of the runner.
func (r *chatRecorder) handle(event TurnEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if delta, ok := event.(TextDelta); ok {
		if delta.Block != r.block {
			r.endPassage()
			r.block = delta.Block
		}
		r.text += delta.Text
		return
	}
	r.endPassage()
	switch e := event.(type) {
	case TurnStarted:
		for _, server := range slices.Sorted(maps.Keys(e.Servers)) {
			if state := e.Servers[server]; state == "failed" || state == "needs-auth" {
				r.notice(noticeMCPUnavailable, server)
			}
		}
	case ToolCall:
		r.toolCall(e)
	case ToolResult:
		r.toolResult(e)
	case TurnNotice:
		r.notice(e.Kind, e.Message)
	}
}

// show publishes the text collected so far, except for an end that could be
// the start of a secret.
func (r *chatRecorder) show() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.text == "" {
		return
	}
	safe, rest := r.redact.Split(r.text)
	r.text = rest
	r.addText(safe)
}

// endPassage publishes the rest of the current passage. What follows is a new
// one.
func (r *chatRecorder) endPassage() {
	r.addText(r.redact.String(r.text))
	r.text, r.passage = "", -1
}

// addText appends text to the current passage as far as there is room.
func (r *chatRecorder) addText(text string) {
	shown, cut := cutText(text, r.textLeft)
	r.activity.Truncated = r.activity.Truncated || cut
	if shown == "" {
		return
	}
	if r.passage < 0 {
		if r.passage = r.add(ChatItem{Type: ChatItemText}); r.passage < 0 {
			return
		}
	}
	r.textLeft -= len(shown)
	r.activity.Items[r.passage].Text += shown
	r.publish(chatEventText, chatTextEvent{r.turnID, r.next(), r.passage, shown})
}

// add appends an item and returns its index, or -1 when there are too many.
func (r *chatRecorder) add(item ChatItem) int {
	if len(r.activity.Items) >= maxChatItems {
		r.activity.Truncated = true
		return -1
	}
	r.activity.Items = append(r.activity.Items, item)
	return len(r.activity.Items) - 1
}

// next numbers the event of a change that is already in the activity.
func (r *chatRecorder) next() int {
	r.activity.Seq++
	return r.activity.Seq
}

func (r *chatRecorder) toolCall(call ToolCall) {
	tool := ChatToolUse{Name: call.Name, Input: r.redact.JSON(string(call.Input)), InputTruncated: call.Truncated, Status: ChatToolRunning}
	if len(tool.Input) > min(maxChatToolText, r.toolsLeft) { // Half an object is of no use.
		tool.Input, tool.InputTruncated = "", true
	}
	item := r.add(ChatItem{Type: ChatItemTool, Tool: tool})
	if item < 0 {
		return
	}
	r.toolsLeft -= len(tool.Input)
	r.calls[call.ID] = item
	r.publish(chatEventToolCall, chatToolCallEvent{r.turnID, r.next(), item, tool.Name, tool.Input, tool.InputTruncated})
}

func (r *chatRecorder) toolResult(result ToolResult) {
	item, known := r.calls[result.ID]
	if !known {
		return // Its call did not fit, or the output makes no sense.
	}
	delete(r.calls, result.ID)
	tool := &r.activity.Items[item].Tool
	tool.Status = ChatToolSucceeded
	if result.Failed {
		tool.Status = ChatToolFailed
	}
	output, cut := cutText(r.redact.String(result.Output), min(maxChatToolText, r.toolsLeft))
	r.toolsLeft -= len(output)
	tool.Output, tool.OutputTruncated = output, cut || result.Truncated
	r.publish(chatEventToolResult, chatToolResultEvent{r.turnID, r.next(), item, tool.Status, tool.Output, tool.OutputTruncated})
}

func (r *chatRecorder) notice(kind TurnNoticeKind, message string) {
	message, _ = cutText(r.redact.String(message), min(maxChatToolText, r.toolsLeft))
	item := r.add(ChatItem{Type: ChatItemNotice, Notice: kind, Text: message})
	if item < 0 {
		return
	}
	r.toolsLeft -= len(message)
	r.publish(chatEventNotice, chatNoticeEvent{r.turnID, r.next(), item, kind, message})
}

// notSaved says that the conversation of a turn was not saved, and that the
// next turn continues previous.
func notSaved(previous ChatConversation) ChatItem {
	next := "The next turn starts a new conversation."
	if previous.TranscriptID != "" {
		next = fmt.Sprintf("The next turn goes on after turn %d.", previous.SavedTurn)
	}
	return ChatItem{Type: ChatItemNotice, Notice: noticeNotSaved,
		Text: "The conversation of this turn could not be saved, so the agent will not remember it. " + next}
}

// finish ends the activity and returns it. answer is the last answer of the
// agent, which is added when it may be missing. last lists notices about the
// whole turn. Both are kept even when the turn showed too much.
func (r *chatRecorder) finish(answer string, last ...ChatItem) ChatActivity {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endPassage()
	if r.activity.Truncated && answer != "" {
		text, _ := cutText(r.redact.String(answer), maxChatAnswer)
		r.activity.Items = append(r.activity.Items, ChatItem{Type: ChatItemText, Text: text})
		r.publish(chatEventText, chatTextEvent{r.turnID, r.next(), len(r.activity.Items) - 1, text})
	}
	for _, item := range last {
		r.activity.Items = append(r.activity.Items, item)
		r.publish(chatEventNotice, chatNoticeEvent{r.turnID, r.next(), len(r.activity.Items) - 1, item.Notice, item.Text})
	}
	return r.activity
}

// cutText returns at most limit bytes of text without half a character, and
// whether something is missing.
func cutText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	limit = max(limit, 0)
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit], true
}
