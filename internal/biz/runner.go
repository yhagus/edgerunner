package biz

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Failures of a runner that a caller may want to tell apart.
var (
	// ErrRunnerBusy rejects a second turn or run at the same time.
	ErrRunnerBusy = errors.New("the runner is busy")
	// ErrRunnerLost reports that the runner ended: it crashed, broke the
	// protocol, was idle for too long or was destroyed.
	ErrRunnerLost = errors.New("the runner is gone")
	// ErrRunnerUnavailable reports that no runner could be started.
	ErrRunnerUnavailable = errors.New("no runner could be started")
)

// RunnerExecutor starts the isolated, ephemeral runners that agent turns and
// Test Runs happen in. It is the only way to one. The caller has checked the
// user's permission.
type RunnerExecutor interface {
	// Create starts a runner on a Workspace. The caller destroys the runner,
	// and removes the Workspace after that. It returns ErrRunnerUnavailable.
	Create(ctx context.Context, spec RunnerSpec) (Runner, error)
}

// Runner is one running container. It does one turn or run at a time. Methods
// may be called from several goroutines.
//
// What a runner reports is untrusted: it comes from a model, from product
// code and from test code. Texts are valid UTF-8 without NUL and are bounded,
// but still need escaping wherever they are shown, and they may repeat
// Environment Secrets that a test printed.
type Runner interface {
	// ID names the runner in logs.
	ID() string
	// Turn runs Claude Code for one prompt and calls event for everything that
	// happens, in order and from one goroutine. A slow event function slows
	// the agent down.
	//
	// The end of ctx cancels the turn. A cancelled, timed out or failed turn
	// is a result, not an error, and still has the transcript when Claude Code
	// ended in good order. An error means the runner failed: ErrRunnerBusy, or
	// ErrRunnerLost with whatever is known of the turn.
	Turn(ctx context.Context, turn AgentTurn, event func(TurnEvent)) (TurnResult, error)
	// Playwright executes Test Specs without an agent. Cancellation, results
	// and errors work as for Turn. Playwright leaves its files in the
	// Workspace's artifacts directory.
	Playwright(ctx context.Context, run PlaywrightRun, event func(PlaywrightEvent)) (PlaywrightResult, error)
	// Display connects one more viewer to the screen of the live Playwright run
	// that is going on, and waits until there is one. The connection speaks RFB,
	// the protocol of VNC, and gives full control: pass on input only after
	// deciding whose. It ends with the screen or with ctx; the caller closes it.
	Display(ctx context.Context) (io.ReadWriteCloser, error)
	// Pause keeps the live Playwright run that is going on from beginning another
	// action, until ctx or the run ends. It calls changed whenever the automation
	// came to a halt or goes on, which can take as long as the action that is
	// under way. While it stands still, no timeout of a test counts, but that
	// of the run does. The automation has not gone on yet when Pause returns.
	Pause(ctx context.Context, changed func(paused bool)) error
	// AuthState returns the cookies and the storage of the browser context that
	// the live run opened last, as Playwright's storageState does. They are a
	// credential. It returns BrowserNotOpen or BrowserAuthStateTooLarge.
	AuthState(ctx context.Context) ([]byte, error)
	// Sessions returns states like that of AuthState, to hide what is in them:
	// one for every browser context of the latest live run that is open, or that
	// was closed since the first call of Pause. It returns each once, also after
	// Playwright returned, and none of a run that was never paused. With an error
	// it returns those that it has.
	Sessions(ctx context.Context) ([][]byte, error)
	// Done is closed when the runner is gone, for whatever reason.
	Done() <-chan struct{}
	// Destroy removes the runner with everything it does and waits until it is
	// gone. Destroying it again does nothing.
	Destroy(ctx context.Context) error
}

// RunnerSpec describes a runner. What it can see is fixed for its life.
type RunnerSpec struct {
	Workspace Workspace
	Limits    RunnerLimits
	// IdleTimeout destroys the runner after it did nothing for this long;
	// 0 never does.
	IdleTimeout time.Duration
	// Labels are shown on the container for operators, such as the ID of the
	// Chat Thread. They hold no secrets.
	Labels map[string]string
	// Reservation is the slot of the runner, see LimitedRunners. Executors
	// below that ignore it.
	Reservation *RunnerReservation
}

// RunnerLimits bounds what a container may use. Zero values select defaults.
type RunnerLimits struct {
	MemoryBytes int64
	CPUs        float64
	Processes   int64
}

// Workspace is the directory view of one execution on the control plane's
// disk: snapshots of Tracked Repositories to read, and directories for QA
// Assets and Test Artifacts to write to. After a runner used the writable
// directories, their content is untrusted: read it through os.Root.
type Workspace struct {
	ID string
	// AssetsDir holds the checked out QA Assets and ArtifactsDir what
	// Playwright leaves.
	AssetsDir, ArtifactsDir string
	// AssetsCommit is the commit in AssetsDir; empty when there was none.
	AssetsCommit string
	Repositories []WorkspaceRepository
	// UserID and GroupID own the writable directories. The runner works as
	// this user, which is never root, so that both sides can change them.
	UserID, GroupID int
}

// WorkspaceRepository is the snapshot of one Tracked Repository.
type WorkspaceRepository struct {
	RepositoryRef
	// Name is the folder of the repository below /repos in the runner. It
	// differs from RepositoryName, which may hold any characters.
	Name string
	// Dir is where the snapshot is. It is shared with other Workspaces and
	// must never be changed.
	Dir string
	// Omitted counts the files the snapshot lacks because they are too large
	// or have a name that the platform does not write.
	Omitted int
}

// SnapshotLimits bounds the snapshot of one Tracked Repository. Zero values
// select defaults.
type SnapshotLimits struct {
	// Bytes and Entries bound the whole snapshot. Entries counts files and
	// folders.
	Bytes   int64
	Entries int
	// FileBytes is the largest file a snapshot includes.
	FileBytes int64
}

// ErrRepositoryTooLarge reports a Tracked Repository over a SnapshotLimits.
var ErrRepositoryTooLarge = errors.New("the repository is too large for a snapshot")

// AgentTurn is one prompt to Claude Code. Resolve the profiles right before
// the turn and never store them.
type AgentTurn struct {
	Prompt      string
	Attachments []ChatAttachment
	// SessionID is a UUID that stays the same for all turns of a Chat Thread.
	SessionID string
	// Transcript is that of the thread's previous turn. Empty starts the
	// conversation.
	Transcript []byte
	// SessionCostUSD is that of the thread's previous turn.
	SessionCostUSD float64
	Auth           ResolvedAuthProfile
	Profile        ResolvedAgentProfile
	// Tools are the Platform MCP tools of this turn. They run in the control
	// plane, so each is bound to what the turn may see.
	Tools []AgentTool
	// Timeout is the longest the turn may take. It is required.
	Timeout time.Duration
	// MaxTurns bounds the calls to the model. MaxBudgetUSD does so by their
	// estimated cost. 0 sets no limit.
	MaxTurns     int
	MaxBudgetUSD float64
}

// AgentTool is a tool of the built-in Platform MCP server. The agent calls it
// as mcp__platform__<Name>.
type AgentTool struct {
	Name, Description string
	// InputSchema is a JSON Schema of an object.
	InputSchema json.RawMessage
	// Run does the work. The input is untrusted: it is a JSON object, but not
	// validated against the schema. ctx ends with the turn, or when the agent
	// gives up on the call, and Run must return soon after that, because the
	// turn waits for it. Calls may run at the same time.
	//
	// The agent reads the text, and a *ToolError as an answer that says what
	// was wrong. Other errors are logged, and the agent learns only that the
	// tool failed.
	Run func(ctx context.Context, input json.RawMessage) (string, error)
}

// ToolError is a failure the agent can act on. Its text goes to the model, so
// it holds no secrets and no internals.
type ToolError struct{ Message string }

func (e *ToolError) Error() string { return e.Message }

// TurnEvent is something that happened in a turn: one of the types below.
type TurnEvent interface{ turnEvent() }

// TurnStarted reports that Claude Code is ready.
type TurnStarted struct {
	Model string
	// Servers says by name how connecting to each MCP server went. The states
	// are Claude Code's own; "connected" is the good one.
	Servers map[string]string
}

// TextDelta is the next piece of the agent's answer. Pieces with the same
// Block belong to one passage; blocks count up from 1.
type TextDelta struct {
	Block int
	Text  string
}

// ToolCall reports that the agent calls a tool.
type ToolCall struct {
	ID, Name string
	// Input is a JSON object. When it is too large to report, Input is empty
	// and Truncated is set.
	Input     json.RawMessage
	Truncated bool
}

// ToolResult is the outcome of a ToolCall with the same ID.
type ToolResult struct {
	ID string
	// Output is what the agent read. Content other than text is left out.
	Output    string
	Truncated bool
	Failed    bool
}

// TurnNotice reports trouble that did not end the turn.
type TurnNotice struct {
	Kind TurnNoticeKind
	// Message is a text of Claude Code.
	Message string
	// ToolCallID is the refused call of a NoticeToolDenied.
	ToolCallID string
}

// TurnNoticeKind says what a TurnNotice is about.
type TurnNoticeKind string

// The kinds of notices.
const (
	// NoticeRetry means a request to the model failed and is repeated.
	NoticeRetry TurnNoticeKind = "retry"
	// NoticeToolDenied means the agent asked for something it may not do.
	NoticeToolDenied TurnNoticeKind = "tool_denied"
)

func (TurnStarted) turnEvent() {}
func (TextDelta) turnEvent()   {}
func (ToolCall) turnEvent()    {}
func (ToolResult) turnEvent()  {}
func (TurnNotice) turnEvent()  {}

// RunOutcome says how a turn or a Playwright run ended.
type RunOutcome string

// The outcomes.
const (
	// RunCompleted means the agent finished, or that all tests passed.
	RunCompleted RunOutcome = "completed"
	RunFailed    RunOutcome = "failed"
	RunCancelled RunOutcome = "cancelled"
	RunTimedOut  RunOutcome = "timed_out"
)

// TurnResult is the end of a turn.
type TurnResult struct {
	Outcome RunOutcome
	// Failure says why Outcome is RunFailed, and Detail what Claude Code said
	// about it.
	Failure TurnFailure
	Detail  string
	// Text is the agent's final answer.
	Text  string
	Usage TurnUsage
	// Transcript is what the next turn needs to continue the conversation. It
	// is empty when none could be saved, or when it is too large: then the
	// previous one is still the latest. It holds everything the agent saw, so treat it as sensitive.
	Transcript []byte
	// Unreadable counts the output lines that could not be understood.
	Unreadable int
}

// TurnUsage is what a turn consumed. The cost comes with the last words of
// Claude Code, so it is unknown when that was killed. The tokens are those of
// the answers until then.
type TurnUsage struct {
	InputTokens, OutputTokens            int64
	CacheCreationTokens, CacheReadTokens int64
	// ModelCalls counts the answers of the model in the main conversation.
	ModelCalls int64
	// CostUSD is Claude Code's estimate for this turn, not a bill. It is a
	// guess when CostKnown is false, because the model has no list price.
	CostUSD   float64
	CostKnown bool
	// SessionCostUSD is the estimate for the thread so far, for the next turn.
	SessionCostUSD float64
	// Duration is how long the turn took, and ModelDuration how much of it
	// was spent waiting for the model.
	Duration, ModelDuration time.Duration
}

// TurnFailure says why a turn failed.
type TurnFailure string

// The reasons for a failed turn.
const (
	TurnOutOfTurns  TurnFailure = "max_turns"
	TurnOutOfBudget TurnFailure = "max_budget"
	// TurnRejected means the endpoint refused the token of the Auth Profile.
	TurnRejected TurnFailure = "authentication_failed"
	// TurnModelUnknown means the endpoint does not offer the model.
	TurnModelUnknown TurnFailure = "model_not_found"
	TurnRateLimited  TurnFailure = "rate_limited"
	// TurnAPIError is any other failure of the endpoint.
	TurnAPIError TurnFailure = "api_error"
	// TurnSessionLost means Claude Code could not continue the transcript.
	TurnSessionLost TurnFailure = "session_not_found"
	// TurnCrashed means Claude Code ended without a result.
	TurnCrashed TurnFailure = "crashed"
	TurnErrored TurnFailure = "error"
)

// PlaywrightMode says how Test Specs run.
type PlaywrightMode string

// The modes of a Playwright run.
const (
	PlaywrightHeadless PlaywrightMode = "ui_headless"
	PlaywrightLive     PlaywrightMode = "ui_live"
	PlaywrightAPI      PlaywrightMode = "api_only"
	// PlaywrightExploratory has no Test Specs: an agent drives the browser.
	PlaywrightExploratory PlaywrightMode = "exploratory"
)

// HasScreen reports whether a browser of the mode can be watched.
func (m PlaywrightMode) HasScreen() bool { return m == PlaywrightLive || m == PlaywrightExploratory }

// PlaywrightRun selects Test Specs and the Target Environment they test.
type PlaywrightRun struct {
	Mode PlaywrightMode
	// Files are paths of Test Specs in the QA Assets. None means all.
	Files []string
	// Grep is a regular expression that the titles or tags must match. Empty
	// means all.
	Grep    string
	Retries int
	// SlowMotion is how long a browser with a screen waits before each action.
	SlowMotion time.Duration
	// Capture overrides what the QA Assets say about recordings.
	Capture CaptureSettings
	// Explorations are what the browser of an exploratory run does, one after
	// the other. The run ends when the channel is closed.
	Explorations           <-chan Exploration
	WebBaseURL, APIBaseURL string
	// Secrets are the Environment Secrets by variable name. Only the
	// Playwright process gets them.
	Secrets map[string]Secret
	// AuthState is a Browser Auth State that browsers and API requests start
	// with, or zero.
	AuthState Secret
	// Timeout is the longest the run may take. It is required.
	Timeout time.Duration
}

// PlaywrightEvent is progress of a run: one of the types below.
type PlaywrightEvent interface{ playwrightEvent() }

// TestsFound reports how many tests a run has.
type TestsFound struct{ Total int }

// TestStarted reports the start of an attempt at a test.
type TestStarted struct{ Test PlaywrightTest }

// TestFinished reports the end of an attempt at a test.
type TestFinished struct {
	Test     PlaywrightTest
	Status   TestStatus
	Duration time.Duration
	// Error is the first failure's message.
	Error string
	// Final is false when Playwright retries the test.
	Final bool
}

// RunLog is a line of output of Playwright or of the tests.
type RunLog struct {
	// Text has no line feed. The end of a very long line is missing.
	Text string
	// Stderr says which stream it came from.
	Stderr bool
}

// PlaywrightTest identifies a test.
type PlaywrightTest struct {
	ID, Title string
	// File is the path in the QA Assets.
	File string
	Line int
	// Attempt counts from 0; later ones are retries.
	Attempt int
}

func (TestsFound) playwrightEvent()   {}
func (TestStarted) playwrightEvent()  {}
func (TestFinished) playwrightEvent() {}
func (RunLog) playwrightEvent()       {}

// TestStatus is the outcome of a test.
type TestStatus string

// The outcomes of a test. A flaky test passed on a retry.
const (
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
	TestSkipped TestStatus = "skipped"
	TestFlaky   TestStatus = "flaky"
)

// PlaywrightResult is the end of a run.
type PlaywrightResult struct {
	Outcome RunOutcome
	// Passed, Failed, Skipped and Flaky count tests, not attempts. The runner
	// reported them, so test code can falsify them.
	Passed, Failed, Skipped, Flaky int
	// ExitCode is that of Playwright: 1 also stands for a run that did not
	// get to its tests.
	ExitCode int
	Duration time.Duration
	// Unreadable counts the progress lines that could not be understood.
	Unreadable int
}
