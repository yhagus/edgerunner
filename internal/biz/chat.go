package biz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ChatThread is a private conversation of a user with the agent in a Project.
// Threads from before they were private can have turns of other users.
type ChatThread struct {
	CreatedAt time.Time
	// UpdatedAt is the latest change of the thread or of its turns.
	UpdatedAt     time.Time
	ID, ProjectID string
	// Title is empty until a user names the thread or sends its first prompt.
	Title string
	// EnvironmentID and Overrides are what the next turn uses unless its
	// request says otherwise. EnvironmentID is empty after the environment was
	// deleted. Overrides are refs by Tracked Repository ID, and may name
	// repositories that were deleted.
	EnvironmentID string
	Overrides     map[string]string
	// Creator is the only user who can reach the thread. Nobody can when the ID
	// is empty, because the account was deleted.
	Creator UserRef
	// Conversation is the state of the Claude Code session.
	Conversation ChatConversation
	// Active is the queued or running turn, without its activity, or nil.
	Active *ChatTurn
}

// ChatConversation is what the next turn of a Chat Thread continues from.
type ChatConversation struct {
	SessionID string
	// TranscriptID is the artifact that holds the session's transcript, empty
	// before the first turn that left one.
	TranscriptID string
	// SavedTurn is the number of the turn that left it.
	SavedTurn int
	// CostUSD is the running total of the session in that transcript.
	CostUSD float64
}

// ChatThreadPatch lists the changes to a Chat Thread; nil fields stay as they
// are.
type ChatThreadPatch struct {
	Title, EnvironmentID *string
	Overrides            *map[string]string
}

// ChatThreadCursor is a position in the threads of a Project, which are
// ordered by their latest activity. The zero value is the start.
type ChatThreadCursor struct {
	UpdatedAt time.Time
	ID        string
}

// ChatTurnStatus says how far a turn is.
type ChatTurnStatus string

// The statuses of a turn. The first two are active.
const (
	ChatTurnQueued    ChatTurnStatus = "queued"
	ChatTurnRunning   ChatTurnStatus = "running"
	ChatTurnCompleted ChatTurnStatus = "completed"
	ChatTurnFailed    ChatTurnStatus = "failed"
	ChatTurnCancelled ChatTurnStatus = "cancelled"
	ChatTurnTimedOut  ChatTurnStatus = "timed_out"
)

// Active reports whether the turn has not ended.
func (s ChatTurnStatus) Active() bool { return s == ChatTurnQueued || s == ChatTurnRunning }

// ChatTurn is one prompt in a Chat Thread and what the agent did about it.
type ChatTurn struct {
	CreatedAt          time.Time
	StartedAt, EndedAt *time.Time
	// WaitingSince is when the queued turn began to wait for a free runner, or
	// nil when it did not have to.
	WaitingSince *time.Time
	ID, ThreadID string
	ProjectID    string
	// Number counts the turns of the thread from 1.
	Number int
	Status ChatTurnStatus
	// Failure is set when the turn failed or timed out.
	Failure     *ChatTurnFailure
	User        UserRef
	Prompt      string
	Attachments []ChatAttachment
	// EnvironmentID is empty after the environment was deleted.
	EnvironmentID, EnvironmentName string
	// Repositories pins the code of the turn.
	Repositories []ChatRepository
	// AuthProfileID is for the user who sent the turn only: a personal Auth
	// Profile is nobody else's business. It is empty after the profile was
	// deleted.
	AuthProfileID string
	Model         string
	// SlowMotion is how long a browser that the agent drives waits before each
	// action, for the viewers.
	SlowMotion time.Duration
	Activity   ChatActivity
	// Usage is zero until the turn ended. See UsageRepo for what outlives it.
	Usage  TurnUsage
	Assets ChatAssets
	// WorkspaceID and AssetsCommit say where the turn works and what it
	// started from.
	WorkspaceID, AssetsCommit string
}

// ChatRepository is a Tracked Repository as a turn sees it.
type ChatRepository struct {
	RepositoryRef
	// Folder is the name the agent knows the repository by and uses in
	// citations. It is empty until the turn runs.
	Folder string
}

// ChatTurnFailure says why a turn failed. Message is shown to users.
type ChatTurnFailure struct {
	Code    ChatFailureCode
	Message string
}

// ChatFailureCode identifies the reason of a failed turn.
type ChatFailureCode string

// The reasons that do not come from Claude Code; see turnFailures for the
// others.
const (
	ChatTimedOut               ChatFailureCode = "TIMED_OUT"
	ChatInterrupted            ChatFailureCode = "INTERRUPTED"
	ChatRunnerUnavailable      ChatFailureCode = "RUNNER_UNAVAILABLE"
	ChatRunnerLost             ChatFailureCode = "RUNNER_LOST"
	ChatNotAllowed             ChatFailureCode = "NOT_ALLOWED"
	ChatAuthProfileUnavailable ChatFailureCode = "AUTH_PROFILE_UNAVAILABLE"
	ChatModelNotAllowed        ChatFailureCode = "MODEL_NOT_ALLOWED"
	ChatEnvironmentGone        ChatFailureCode = "TARGET_ENVIRONMENT_UNAVAILABLE"
	ChatRepositoryUnavailable  ChatFailureCode = "REPOSITORY_UNAVAILABLE"
	ChatRepositoryTooLarge     ChatFailureCode = "REPOSITORY_TOO_LARGE"
	ChatConversationLost       ChatFailureCode = "CONVERSATION_LOST"
	ChatInternal               ChatFailureCode = "INTERNAL"
)

// chatFailureMessages explain the codes to a user. What Claude Code or a
// gateway said is never passed on: it could name the endpoint of a personal
// Auth Profile.
var chatFailureMessages = map[ChatFailureCode]string{
	ChatTimedOut:               "The turn took too long and was stopped. Ask for less at a time.",
	ChatInterrupted:            "The server that ran this turn stopped. Send the prompt again.",
	ChatRunnerUnavailable:      "No runner could be started. Try again, and ask an administrator if it keeps happening.",
	ChatRunnerLost:             "The runner stopped unexpectedly. Send the prompt again.",
	ChatNotAllowed:             "The user who sent this turn may no longer prompt the agent.",
	ChatAuthProfileUnavailable: "The Auth Profile was deleted or is no longer available. Choose another one.",
	ChatModelNotAllowed:        "The Auth Profile no longer offers this model. Choose another one.",
	ChatEnvironmentGone:        "The Target Environment was deleted. Choose another one.",
	ChatRepositoryUnavailable:  "The chosen commit of a Tracked Repository is gone. Sync the repositories and send the prompt again.",
	ChatRepositoryTooLarge:     "A Tracked Repository is too large for the agent.",
	ChatConversationLost:       "The earlier conversation could not be continued. Start a new Chat Thread.",
	ChatInternal:               "The turn failed inside the platform. See the server logs.",
	"MAX_TURNS":                "The agent reached the limit of steps for one turn. Send another prompt to go on.",
	"MAX_BUDGET":               "The agent reached the cost limit of one turn. Send another prompt to go on.",
	"AUTHENTICATION_FAILED":    "The endpoint refused the token of the Auth Profile. Update the token or choose another profile.",
	"MODEL_NOT_FOUND":          "The endpoint does not offer this model. Choose another one.",
	"RATE_LIMITED":             "The endpoint limits how much it can be used. Wait a moment, or choose another Auth Profile.",
	"API_ERROR":                "The endpoint of the Auth Profile failed. Try again, and check the profile if it keeps happening.",
	"CRASHED":                  "Claude Code stopped without a result. Send the prompt again.",
	"ERROR":                    "Claude Code reported an error. Send the prompt again.",
}

// newChatFailure explains code.
func newChatFailure(code ChatFailureCode) *ChatTurnFailure {
	return &ChatTurnFailure{Code: code, Message: chatFailureMessages[code]}
}

// turnFailure translates what Claude Code failed with.
func turnFailure(reason TurnFailure) *ChatTurnFailure {
	if reason == TurnSessionLost {
		return newChatFailure(ChatConversationLost)
	}
	code := ChatFailureCode(strings.ToUpper(string(reason)))
	if _, known := chatFailureMessages[code]; !known {
		code = ChatInternal
	}
	return newChatFailure(code)
}

// ChatAssetsStatus says whether the QA Asset files that a turn changed were
// committed.
type ChatAssetsStatus string

// The outcomes. The status is empty for a turn that has not ended.
const (
	ChatAssetsUnchanged ChatAssetsStatus = "unchanged"
	ChatAssetsCommitted ChatAssetsStatus = "committed"
	// ChatAssetsOverLimit and ChatAssetsFailed mean nothing was committed.
	ChatAssetsOverLimit ChatAssetsStatus = "limit_reached"
	ChatAssetsFailed    ChatAssetsStatus = "failed"
)

// ChatAssets reports what became of the QA Asset files of a turn.
type ChatAssets struct {
	Status   ChatAssetsStatus
	CommitID string
	// Conflicts and Skipped are cut to maxReportedAssets; the totals count all.
	Conflicts                    []AssetConflict
	Skipped                      []SkippedAsset
	ConflictsTotal, SkippedTotal int
	// WorkspaceID names the Workspace that keeps files that were not
	// committed, until it is cleaned up.
	WorkspaceID string
}

// ChatTurnEnd is the outcome of a turn.
type ChatTurnEnd struct {
	Status   ChatTurnStatus
	Failure  *ChatTurnFailure
	Usage    TurnUsage
	Activity ChatActivity
	Assets   ChatAssets
	// Conversation replaces that of the thread; nil keeps it.
	Conversation *ChatConversation
	At           time.Time
}

// ChatThreadBusyError rejects a second active turn. It matches
// ChatThreadBusy.
type ChatThreadBusyError struct{ Turn ChatTurn }

func (e *ChatThreadBusyError) Error() string { return string(ChatThreadBusy) }

// Unwrap returns the failure code.
func (e *ChatThreadBusyError) Unwrap() error { return ChatThreadBusy }

// Reason says who is busy.
func (e *ChatThreadBusyError) Reason() string {
	if e.Turn.Status == ChatTurnQueued {
		return e.Turn.User.Name + " sent a prompt that waits for a runner"
	}
	return e.Turn.User.Name + " is running a turn"
}

// ChatRepo stores Chat Threads and their turns for the users who created them.
// A thread of another Project or creator is NotFound, the same as one that does
// not exist, and so is every thread whose creator is gone. What is about a turn
// takes the thread that ChatThread returned.
type ChatRepo interface {
	LoadChatAttachments(ctx context.Context, turnID string, files []ChatAttachment) error
	// ChatThreads returns up to limit threads of the creator in the Project after
	// the cursor, the latest activity first. It returns NotFound for an unknown
	// Project.
	ChatThreads(ctx context.Context, projectID, creatorID string, after ChatThreadCursor, limit int) ([]ChatThread, error)
	ChatThread(ctx context.Context, projectID, creatorID, id string) (ChatThread, error)
	InsertChatThread(ctx context.Context, t ChatThread) error
	UpdateChatThread(ctx context.Context, projectID, creatorID, id string, patch ChatThreadPatch, now time.Time) error
	// DeleteChatThread returns a *ChatThreadBusyError while a turn is active.
	DeleteChatThread(ctx context.Context, projectID, creatorID, id string) error

	// InsertChatTurn stores a queued turn as the next one of its thread and
	// applies patch to the thread, whose title only fills an empty one. It
	// returns the turn's number, or a *ChatThreadBusyError. The user of the turn
	// must be the creator of the thread.
	InsertChatTurn(ctx context.Context, turn ChatTurn, patch ChatThreadPatch) (number int, err error)
	// DeleteQueuedChatTurn takes back a turn that no worker started.
	DeleteQueuedChatTurn(ctx context.Context, id string) error
	// CancelQueuedChatTurn cancels a turn unless a worker started it.
	CancelQueuedChatTurn(ctx context.Context, id string, now time.Time) (cancelled bool, err error)
	// ChatTurns returns the newest turns of a thread with a number below
	// before, or all when before is 0. It returns up to limit, fewer when their
	// activity is large, and at least one if there is any.
	ChatTurns(ctx context.Context, thread ChatThread, before, limit int) ([]ChatTurn, error)
	ChatTurn(ctx context.Context, thread ChatThread, id string) (ChatTurn, error)
	// TrackedRepositories is TrackedRepositoryRepo.TrackedRepositories.
	TrackedRepositories(ctx context.Context, projectID, id string) ([]TrackedRepository, error)
}

// ChatTurnQueue hands turns to workers.
type ChatTurnQueue interface {
	// EnqueueTurn queues a turn. Queueing it again changes nothing.
	EnqueueTurn(ctx context.Context, turnID string) error
}

// ChatSubject names the live events of a Chat Thread.
func ChatSubject(threadID string) string { return "chat-thread:" + threadID }

// chatTurnLease names the lease a worker holds while it runs a turn of the
// thread. Its owner is the ID of the turn.
func chatTurnLease(threadID string) string { return "chat-turn:" + threadID }

// The types of live events of a Chat Thread. Events of the last four carry a
// seq that counts them within the turn, see ChatActivity.
const (
	// chatEventThread asks viewers to load the thread again.
	chatEventThread = "thread"
	// chatEventTurn tells that the status of a turn changed. Viewers load the
	// turn for the rest.
	chatEventTurn = "turn"
	// chatEventPreview tells which Test Run the agent started to watch live, and
	// when that is over.
	chatEventPreview = "preview"
	// chatEventDeleted is the final event.
	chatEventDeleted    = "deleted"
	chatEventText       = "text"
	chatEventToolCall   = "tool_call"
	chatEventToolResult = "tool_result"
	chatEventNotice     = "notice"
)

type chatThreadEvent struct {
	ThreadID string `json:"threadId"`
}

type chatTurnEvent struct {
	TurnID string         `json:"turnId"`
	Number int            `json:"number"`
	Status ChatTurnStatus `json:"status"`
	User   UserRef        `json:"user"`
	// WaitingSince is null unless the turn had to wait for a runner.
	WaitingSince *time.Time `json:"waitingForRunnerSince"`
}

type chatPreviewEvent struct {
	TurnID    string       `json:"turnId"`
	TestRunID string       `json:"testRunId"`
	State     PreviewState `json:"state"`
}

// chatTakeoverEvent repeats the eventTakeover of a Test Run that the agent
// started, for viewers who follow only the thread.
type chatTakeoverEvent struct {
	TurnID    string `json:"turnId"`
	TestRunID string `json:"testRunId"`
	takeoverEvent
}

func newChatTurnEvent(turn ChatTurn) chatTurnEvent {
	return chatTurnEvent{TurnID: turn.ID, Number: turn.Number, Status: turn.Status, User: turn.User,
		WaitingSince: turn.WaitingSince}
}

// maxChatTitle is the length of a title taken from a prompt, in characters.
const maxChatTitle = 80

// firstLine returns the first line of text that is not blank, cut to limit
// characters.
func firstLine(text string, limit int) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if characters := []rune(line); len(characters) > limit {
		return strings.TrimSpace(string(characters[:limit-1])) + "…"
	}
	return line
}

// unresolvedReason explains why a turn cannot use the ref of a repository.
func unresolvedReason(ref RepositoryRef) string {
	if ref.Status == RefNotSynced {
		return "Not synced yet"
	}
	return fmt.Sprintf("Has no branch, tag or commit %q", ref.Ref)
}

// Reasons returns for each repository, by name, why its ref has no commit.
func (e *UnresolvedRefsError) Reasons() map[string]string {
	reasons := make(map[string]string, len(e.Refs))
	for _, ref := range e.Refs {
		reasons[ref.RepositoryName] = unresolvedReason(ref)
	}
	return reasons
}

// knownOverrides returns the overrides whose repository still exists.
func knownOverrides(overrides map[string]string, repositories []TrackedRepository) map[string]string {
	known := map[string]string{}
	for id, ref := range overrides {
		if slices.ContainsFunc(repositories, func(r TrackedRepository) bool { return r.ID == id }) {
			known[id] = ref
		}
	}
	return known
}
