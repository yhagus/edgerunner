package biz

import (
	"context"
	"time"
)

// Reported tells whether Claude Code reported anything that u counts. If not,
// the zero tokens and cost only mean that they are unknown.
func (u TurnUsage) Reported() bool {
	return u.CostKnown || u.ModelCalls > 0 || u.InputTokens > 0 || u.OutputTokens > 0
}

// UsageGrouping says what a usage report adds up by.
type UsageGrouping string

// The groupings.
const (
	UsageByProject    UsageGrouping = "project"
	UsageByUser       UsageGrouping = "user"
	UsageByChatThread UsageGrouping = "chat_thread"
)

// UsageFilter selects the turns of a report. Empty fields match every turn.
type UsageFilter struct {
	// From and To bound the end of a turn; To itself is not included.
	From, To                           *time.Time
	ProjectIDs, UserIDs, ChatThreadIDs []string
	// SharedWith leaves only the Projects that this user owns or is a member
	// of, and so none that was deleted.
	SharedWith string
	// ThreadsOf is the user whose own Chat Threads the report may tell apart, in
	// the Projects that they own or are a member of. ChatThreadIDs matches no
	// other thread, and UsageByChatThread adds up the others by Project. Empty
	// tells no thread apart.
	ThreadsOf string
}

// UsageTotals adds up Chat Thread turns. A turn counts once a worker started
// it, however it ended.
type UsageTotals struct {
	Turns int64
	// Unreported counts the turns whose tokens are unknown, because Claude Code
	// did not get to report them. They add nothing to the tokens.
	Unreported                           int64
	InputTokens, OutputTokens            int64
	CacheCreationTokens, CacheReadTokens int64
	ModelCalls                           int64
	// CostUSD is the estimated cost of the turns where it is known, or nil when
	// there is none. UnknownCost counts the others.
	CostUSD     *float64
	UnknownCost int64
	// Duration is how long the turns took, and ModelDuration how much of it was
	// spent waiting for the model.
	Duration, ModelDuration time.Duration
}

// UsageGroup is the usage of one Project, user or Chat Thread.
type UsageGroup struct {
	// ID is empty for turns whose user was deleted before they started, and for
	// the Chat Threads of a Project that UsageFilter.ThreadsOf leaves out.
	ID string
	// Name is the current name or title. It is empty when Deleted.
	Name    string
	Deleted bool
	// ProjectID is set for a Chat Thread.
	ProjectID string
	UsageTotals
}

// UsageReport is a page of groups, the most tokens first.
type UsageReport struct {
	Groups []UsageGroup
	// Count is the number of all groups, and Totals adds them up.
	Count  int
	Totals UsageTotals
}

// UsageRepo reads what turns consumed. FinishChatTurn records it apart from
// the turns, so that it outlives them.
type UsageRepo interface {
	Usage(ctx context.Context, by UsageGrouping, filter UsageFilter, offset, limit int) (UsageReport, error)
}
