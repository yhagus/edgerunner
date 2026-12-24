package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"edgerunner/internal/redact"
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

// ProfileReader reads the current permissions of a user, as UserRepo does.
type ProfileReader interface {
	Profile(ctx context.Context, userID string) (Profile, error)
}

// ForTurn is a TurnTools: it makes run_playwright_ui, run_playwright_api and
// browser_explore. Each call of the first two is a Test Run of the Project, linked to the Chat Thread, in a
// runner of its own, because that of the turn is busy. It tests a copy of what
// the agent has written so far, although that is not committed yet.
//
// A call returns when the run has ended. The end of the turn cancels the run.
// Of several calls at once, some may wait for a runner until others ended.
func (uc TestRunUsecase) ForTurn(scope TurnScope) []AgentTool {
	schema := objectSchema(map[string]toolProperty{
		"files": {"type": "array", "items": map[string]any{"type": "string"},
			"description": "Paths of Test Specs relative to the working directory, such as tests/api/login.spec.ts. Default: all."},
		"tags": {"type": "array", "items": map[string]any{"type": "string", "pattern": testTag.String()},
			"description": "Only tests with one of these tags, such as @smoke."},
		"retries": {"type": "integer", "minimum": 0, "maximum": maxToolRetries, "description": "How often a failed test is tried again. Default: 0."},
	})
	browser := &browserGuard{}
	tool := func(name, description string, mode PlaywrightMode) AgentTool {
		return AgentTool{Name: name, InputSchema: schema,
			Description: description + " Runs what is in the working directory now, waits for the end and returns the result." +
				" The tests get the Environment Secrets as environment variables; their values appear as [REDACTED] in the result.",
			Run: func(ctx context.Context, input json.RawMessage) (string, error) {
				done, ok := browser.run()
				if !ok {
					return "", &ToolError{Message: "A browser is open. Close it first: call browser_explore with close set to true."}
				}
				defer done()
				return uc.runForAgent(ctx, scope, mode, input)
			}}
	}
	return []AgentTool{
		tool("run_playwright_ui", "Run browser Test Specs with headless Playwright against the Target Environment.", PlaywrightHeadless),
		tool("run_playwright_api", "Run API-only Test Specs, without a browser, against the API of the Target Environment.", PlaywrightAPI),
		uc.exploreTool(scope, browser),
	}
}

type playwrightInput struct {
	Files   []string `json:"files"`
	Tags    []string `json:"tags"`
	Retries int      `json:"retries"`
}

func (uc TestRunUsecase) runForAgent(ctx context.Context, scope TurnScope, mode PlaywrightMode, input json.RawMessage) (string, error) {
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
	run, hide, err := uc.runForTurn(ctx, scope, TestSelection{Mode: mode, Files: in.Files, Tags: in.Tags, Retries: in.Retries})
	if err != nil {
		return "", explainRun(err)
	}
	failed, count, err := uc.Repo.TestRunResults(ctx, run.ID, TestFailed, 0, maxToolFailures)
	if err != nil {
		return "", err
	}
	return describeRun(run, failed, count, hide), nil
}

// explainRun is explain for what keeps an agent from starting a run.
func explainRun(err error) error {
	switch {
	case errors.Is(err, NotFound):
		return &ToolError{Message: "The Target Environment no longer exists."}
	case errors.Is(err, Forbidden):
		return &ToolError{Message: "The user who sent the prompt may not start Test Runs."}
	}
	return explain(err)
}

// runForTurn creates a run and executes it here instead of queuing it: the
// turn waits for the result, and a queued run could outlive it. hide removes
// the secrets of the run from what the agent reads.
func (uc TestRunUsecase) runForTurn(ctx context.Context, scope TurnScope, selection TestSelection) (_ TestRun, hide redact.Strict, err error) {
	run, err := uc.beginForTurn(ctx, ctx, scope, selection)
	if err != nil {
		return TestRun{}, hide, err
	}
	hide = scope.Hide.Strict() // For a run that ended before it had secrets.
	run.how.prepared = func(secrets *redact.Redactor, _ map[string]Secret) { hide = secrets.Strict() }
	run.execute(ctx)
	if err := ctx.Err(); err != nil {
		return TestRun{}, hide, err
	}
	ended, err := uc.Repo.TestRun(ctx, "", run.ID)
	return ended, hide, err
}

// turnRun is a running run that waits for its execution.
type turnRun struct {
	TestRun
	worker TestRunWorker
	lease  Lease
	how    execution
}

// execute runs it to its end, or until ctx ends, and gives back its runner.
func (r turnRun) execute(ctx context.Context) {
	defer r.how.reservation.Release(ctx)
	defer r.worker.release(ctx, r.lease)
	r.worker.run(ctx, r.lease, r.TestRun, r.how)
}

// beginForTurn stores a running run for the caller to execute at once. Its
// lease ends with work.
func (uc TestRunUsecase) beginForTurn(ctx, work context.Context, scope TurnScope, selection TestSelection) (_ turnRun, err error) {
	in := NewTestRun{ProjectID: scope.ProjectID, EnvironmentID: scope.Environment.ID, Selection: selection,
		LaunchedBy: scope.User.ID, ChatThreadID: scope.ThreadID}
	var run TestRun
	defer func() { uc.auditCreate(ctx, in, run.ID, err) }()
	user, err := uc.Users.Profile(ctx, scope.User.ID)
	if errors.Is(err, NotFound) || err == nil && !slices.Contains(user.Permissions, "test_runs:create") {
		return turnRun{}, Forbidden
	}
	if err != nil {
		return turnRun{}, err
	}
	// Before there is a run: it starts when it is stored.
	reservation, err := uc.Worker.Runners.Reserve(ctx, RunnerRequest{Within: scope.Reservation})
	if err != nil {
		return turnRun{}, err
	}
	defer func() {
		if err != nil {
			reservation.Release(ctx)
		}
	}()
	// The environment as it is now, with the code that the agent sees.
	environments, err := uc.Worker.Environments.TargetEnvironments(ctx, in.ProjectID, in.EnvironmentID)
	if err != nil {
		return turnRun{}, err
	}
	refs := make([]RepositoryRef, len(scope.Workspace.Repositories))
	for i, repository := range scope.Workspace.Repositories {
		refs[i] = repository.RepositoryRef
	}
	if run, err = newTestRun(in, environments[0], refs, TestRunRunning); err != nil {
		return turnRun{}, err
	}
	// The lease comes first: a running run without one counts as lost.
	lease, err := uc.Leases.Acquire(work, testRunKey(run.ID), run.ID)
	if err != nil {
		return turnRun{}, err
	}
	if err := uc.Repo.InsertTestRun(ctx, run); err != nil {
		uc.Worker.release(ctx, lease)
		return turnRun{}, err
	}
	return turnRun{TestRun: run, worker: uc.Worker, lease: lease, how: execution{reservation: reservation,
		assetsDir: scope.Workspace.AssetsDir, stopped: endedBy(TestRunCancelled, RunCancelledByUser)}}, nil
}

// describeRun tells the agent how run ended. The stored texts still have the
// secrets that are too short to hide from people.
func describeRun(run TestRun, failed []TestResult, count int, hide redact.Strict) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Test Run %s: %s after %.1fs\n", run.ID, run.Status, run.Duration().Seconds())
	c := run.Counts
	fmt.Fprintf(&b, "%d tests: %d passed, %d failed, %d flaky, %d skipped\n", c.Total, c.Passed, c.Failed, c.Flaky, c.Skipped)
	if run.Failure.Code != "" {
		fmt.Fprintf(&b, "%s: %s\n", run.Failure.Code, run.Failure.Code.Message())
	}
	if run.Failure.Detail != "" {
		fmt.Fprintf(&b, "\n%s\n", hide.String(run.Failure.Detail))
	}
	for _, test := range failed {
		fmt.Fprintf(&b, "\nFAILED %s:%d %s\n%s\n", hide.String(test.File), test.Line, shorten(hide.String(test.Title), 200),
			cmp.Or(shorten(hide.String(test.Error), maxToolError), "No error message."))
	}
	if count > len(failed) {
		fmt.Fprintf(&b, "\n%d more tests failed.\n", count-len(failed))
	}
	return b.String()
}
