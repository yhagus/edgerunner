package protocol

// Kinds of Progress.
const (
	ProgressBegin   = "begin"
	ProgressTest    = "test"
	ProgressTestEnd = "test_end"
)

// Progress is one JSON line from the platform's Playwright reporter. The
// reporter runs in the image next to the tests and writes to the Unix socket
// at ProgressSocket, from where the daemon passes the lines on.
type Progress struct {
	Kind string `json:"kind"`
	// Total is the number of tests, for ProgressBegin.
	Total int `json:"total,omitempty"`

	// The rest describes one attempt at a test.
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
	// File is relative to AssetsDir.
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Attempt int    `json:"attempt,omitempty"`

	// Status is passed, failed or skipped, and flaky for the last attempt of
	// a test that failed before. A test that was expected to fail and did has
	// passed.
	Status string `json:"status,omitempty"`
	// Final is set on the last attempt.
	Final      bool    `json:"final,omitempty"`
	DurationMS float64 `json:"durationMs,omitempty"`
	Error      string  `json:"error,omitempty"`
}

// Sockets of the daemon for programs it runs.
const (
	// ProgressSocket is where it listens for the reporter.
	ProgressSocket = "/run/runnerd/progress.sock"
	// ExploreSocket is where it hands the steps of an exploratory run to the
	// browser. See Command and Answer.
	ExploreSocket = "/run/runnerd/explore.sock"
)

// Environment variables of the Playwright process beside the Environment
// Secrets, which cannot have these names.
const (
	// VariableMode holds a biz.PlaywrightMode. ModeLive and ModeExploratory
	// have a screen, and ModeAPI gets no browser.
	VariableMode    = "RUNNER_MODE"
	ModeLive        = "ui_live"
	ModeExploratory = "exploratory"
	ModeAPI         = "api_only"
	// VariableSlowMotion is how many milliseconds a browser waits before each
	// action.
	VariableSlowMotion = "RUNNER_SLOW_MOTION"
	// VariableTrace, VariableVideo and VariableScreenshot hold a mode of
	// Playwright. Without one, the configuration in the QA Assets decides.
	VariableTrace      = "RUNNER_TRACE"
	VariableVideo      = "RUNNER_VIDEO"
	VariableScreenshot = "RUNNER_SCREENSHOT"
	VariableWebBaseURL = "WEB_BASE_URL"
	VariableAPIBaseURL = "API_BASE_URL"
)
