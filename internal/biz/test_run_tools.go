package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	// maxToolFailures is how many failed tests a tool describes.
	maxToolFailures = 20
	// maxToolError is how much of the error of one test it shows.
	maxToolError = 1200
	// maxToolRetries is the highest value of the retries input.
	maxToolRetries = 2
)

// testTag matches a tag as Playwright defines it.
var testTag = regexp.MustCompile(`^@[A-Za-z0-9_:./-]{1,60}$`)

// AgentRunScope is what the Test Runs of one agent turn belong to.
type AgentRunScope struct {
	ProjectID, EnvironmentID, ChatThreadID string
	// UserID is who sent the prompt.
	UserID string
	// AssetsDir is the AssetsDir of the turn's Workspace. The tools test what
	// the agent has written there, although it is not committed yet.
	AssetsDir string
	// RefOverrides are those of the Chat Thread, by Tracked Repository ID.
	RefOverrides map[string]string
}

// AgentTools returns the Platform MCP tools run_playwright_ui and
// run_playwright_api for one agent turn. Each call is a Test Run of the
// Project, linked to the Chat Thread, in a runner of its own, because that of
// the turn is busy. The caller has checked that the user may prompt the agent
// and holds test_runs:create: append the tools only then.
//
// The call returns when the run has ended. The end of the turn cancels it.
func (uc TestRunUsecase) AgentTools(scope AgentRunScope) []AgentTool {
	schema := objectSchema(map[string]toolProperty{
		"files": {"type": "array", "items": map[string]any{"type": "string"},
			"description": "Paths of Test Specs relative to the working directory, such as tests/api/login.spec.ts. Default: all."},
		"tags": {"type": "array", "items": map[string]any{"type": "string", "pattern": testTag.String()},
			"description": "Only tests with one of these tags, such as @smoke."},
		"retries": {"type": "integer", "minimum": 0, "maximum": maxToolRetries, "description": "How often a failed test is tried again. Default: 0."},
	})
	tool := func(name, description string, mode PlaywrightMode) AgentTool {
		return AgentTool{Name: name, InputSchema: schema,
			Description: description + " Runs what is in the working directory now, waits for the end and returns the result." +
				" The tests get the Environment Secrets as environment variables; their values appear as [REDACTED] in the result.",
			Run: func(ctx context.Context, input json.RawMessage) (string, error) {
				return uc.runForAgent(ctx, scope, mode, input)
			}}
	}
	return []AgentTool{
		tool("run_playwright_ui", "Run browser Test Specs with headless Playwright against the Target Environment.", PlaywrightHeadless),
		tool("run_playwright_api", "Run API-only Test Specs, without a browser, against the API of the Target Environment.", PlaywrightAPI),
	}
}

type playwrightInput struct {
	Files   []string `json:"files"`
	Tags    []string `json:"tags"`
	Retries int      `json:"retries"`
}

func (uc TestRunUsecase) runForAgent(ctx context.Context, scope AgentRunScope, mode PlaywrightMode, input json.RawMessage) (string, error) {
	var in playwrightInput
	if err := decodeToolInput(input, &in); err != nil {
		return "", err
	}
	if in.Retries < 0 || in.Retries > maxToolRetries {
		return "", &ToolError{Message: fmt.Sprintf("retries: must be from 0 to %d", maxToolRetries)}
	}
	for _, tag := range in.Tags {
		if !testTag.MatchString(tag) {
			return "", &ToolError{Message: "tags: each must start with @, such as @smoke"}
		}
	}
	run, err := uc.execute(ctx, NewTestRun{ProjectID: scope.ProjectID, EnvironmentID: scope.EnvironmentID, RefOverrides: scope.RefOverrides,
		LaunchedBy: scope.UserID, ChatThreadID: scope.ChatThreadID,
		Selection: TestSelection{Mode: mode, Files: in.Files, Tags: in.Tags, Retries: in.Retries}}, scope.AssetsDir)
	if errors.Is(err, NotFound) {
		return "", &ToolError{Message: "The Target Environment no longer exists."}
	}
	if err != nil {
		return "", explain(err)
	}
	failed, count, err := uc.Repo.TestRunResults(ctx, run.ID, TestFailed, 0, maxToolFailures)
	if err != nil {
		return "", err
	}
	return describeRun(run, failed, count), nil
}

// execute creates a run and executes it here instead of queuing it: only this
// process knows the QA Assets of the turn, and the turn waits for the result.
func (uc TestRunUsecase) execute(ctx context.Context, in NewTestRun, assetsDir string) (_ TestRun, err error) {
	var run TestRun
	defer func() { uc.auditCreate(ctx, in, run.ID, err) }()
	if run, err = uc.describe(ctx, in, TestRunRunning); err != nil {
		return TestRun{}, err
	}
	// The lease comes first: a running run without one counts as lost.
	lease, err := uc.Leases.Acquire(ctx, testRunKey(run.ID), run.ID)
	if err != nil {
		return TestRun{}, err
	}
	defer uc.Worker.release(ctx, lease)
	if err := uc.Repo.InsertTestRun(ctx, run); err != nil {
		return TestRun{}, err
	}
	uc.Worker.run(ctx, lease, run, execution{assetsDir: assetsDir,
		stopped: endedBy(TestRunCancelled, RunCancelledByUser)})
	if err := ctx.Err(); err != nil {
		return TestRun{}, err
	}
	return uc.Repo.TestRun(ctx, "", run.ID)
}

// describeRun tells the agent how run ended. Nothing in it is secret: the
// texts were redacted before they were stored.
func describeRun(run TestRun, failed []TestResult, count int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Test Run %s: %s after %.1fs\n", run.ID, run.Status, run.Duration().Seconds())
	c := run.Counts
	fmt.Fprintf(&b, "%d tests: %d passed, %d failed, %d flaky, %d skipped\n", c.Total, c.Passed, c.Failed, c.Flaky, c.Skipped)
	if run.Failure.Code != "" {
		fmt.Fprintf(&b, "%s: %s\n", run.Failure.Code, run.Failure.Code.Message())
	}
	if run.Failure.Detail != "" {
		fmt.Fprintf(&b, "\n%s\n", run.Failure.Detail)
	}
	for _, test := range failed {
		fmt.Fprintf(&b, "\nFAILED %s:%d %s\n%s\n", test.File, test.Line, shorten(test.Title, 200),
			cmp.Or(shorten(test.Error, maxToolError), "No error message."))
	}
	if count > len(failed) {
		fmt.Fprintf(&b, "\n%d more tests failed.\n", count-len(failed))
	}
	return b.String()
}
