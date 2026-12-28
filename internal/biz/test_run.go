package biz

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// TestRun is one execution of Test Specs against a Target Environment.
type TestRun struct {
	ID, ProjectID string
	// Environment is what the Target Environment was when the run started. Its
	// ID is empty after it was deleted.
	Environment TargetEnvironment
	// LaunchedBy is the Test Run Owner, who alone controls the run: see
	// CheckControl. It never changes, but is zero after the account was deleted.
	LaunchedBy UserRef
	// ChatThreadID is the Chat Thread whose agent launched the run, or empty.
	ChatThreadID string
	// Preset and Schedule are zero for a run that was launched without them.
	Preset, Schedule RunSource
	Selection        TestSelection
	// AuthStateLabel is the label that the Browser Auth State had at the
	// launch. It is empty for a run without one.
	AuthStateLabel string
	// Refs are the refs of the Tracked Repositories at the launch. They are
	// recorded only: the run cannot see product code.
	Refs []RepositoryRef
	// AssetsCommit is empty before the start and for uncommitted QA Assets.
	AssetsCommit string
	Status       TestRunStatus
	Preview      PreviewState
	// Failure is empty for a run that passed or has not ended.
	Failure TestRunFailure
	Counts  TestCounts
	// ResultsTruncated tells that not every test has a TestResult.
	ResultsTruncated bool
	Omitted          OmittedArtifacts
	CreatedAt        time.Time
	// WaitingSince is when the queued run began to wait for a free runner, or
	// nil when it did not have to.
	WaitingSince *time.Time
	// StartedAt, CancelRequestedAt and FinishedAt are nil until then.
	StartedAt, CancelRequestedAt, FinishedAt *time.Time
	// TimeLimitAt is when the run is stopped if it still goes on, also during a
	// takeover. It is nil before the tests start.
	TimeLimitAt *time.Time
	// Paused is for how long the automation stood still for takeovers. It is part
	// of Duration.
	Paused time.Duration
}

// Duration is the time from the start to the end, or 0 before that.
func (r TestRun) Duration() time.Duration {
	if r.StartedAt == nil || r.FinishedAt == nil {
		return 0
	}
	return max(r.FinishedAt.Sub(*r.StartedAt), 0)
}

// TestSelection says which tests run and how.
type TestSelection struct {
	Mode PlaywrightMode
	// Files are paths of Test Specs in the QA Assets, and Tags start with @. A
	// test runs when it matches one of each. None means all.
	Files, Tags []string
	Retries     int
	// SlowMotion is how long a browser that can be watched waits before each
	// action.
	SlowMotion time.Duration
	Capture    CaptureSettings
	// AuthStateID is the Browser Auth State of the Target Environment that the
	// tests start with, or empty for none. In a TestRun it is also empty after
	// the state was deleted: see TestRun.AuthStateLabel.
	AuthStateID string
}

// CaptureSettings say what Playwright records during a run.
type CaptureSettings struct{ Trace, Video, Screenshots CaptureMode }

// CaptureMode says when Playwright keeps a recording.
type CaptureMode string

// The modes. An empty one means CaptureDefault.
const (
	// CaptureDefault leaves it to the Playwright configuration in the QA
	// Assets. Where that says nothing, it means CaptureOn.
	CaptureDefault   CaptureMode = "project_default"
	CaptureOn        CaptureMode = "on"
	CaptureOnFailure CaptureMode = "on_failure"
	CaptureOff       CaptureMode = "off"
)

// captureAll records everything.
var captureAll = CaptureSettings{Trace: CaptureOn, Video: CaptureOn, Screenshots: CaptureOn}

// complete returns s with CaptureDefault for each empty mode.
func (s CaptureSettings) complete() CaptureSettings {
	return CaptureSettings{Trace: cmp.Or(s.Trace, CaptureDefault), Video: cmp.Or(s.Video, CaptureDefault), Screenshots: cmp.Or(s.Screenshots, CaptureDefault)}
}

// RunSource is the Run Preset or Scheduled Run that a Test Run came from. Its
// ID is empty after it was deleted.
type RunSource struct{ ID, Name string }

// TestRunStatus is the state of a Test Run.
type TestRunStatus string

// The states. All but the first two are final.
const (
	TestRunQueued  TestRunStatus = "queued"
	TestRunRunning TestRunStatus = "running"
	TestRunPassed  TestRunStatus = "passed"
	// TestRunFailed means that a test failed, or Playwright itself.
	TestRunFailed    TestRunStatus = "failed"
	TestRunCancelled TestRunStatus = "cancelled"
	TestRunTimedOut  TestRunStatus = "timed_out"
	// TestRunError means that the platform could not finish the run.
	TestRunError TestRunStatus = "error"
)

// failedTestRuns are the states that a failure webhook reports. Cancelling a
// run is a decision, not a failure.
var failedTestRuns = []TestRunStatus{TestRunFailed, TestRunTimedOut, TestRunError}

// Failed reports whether the run ended without passing, and not because a user
// cancelled it.
func (s TestRunStatus) Failed() bool { return slices.Contains(failedTestRuns, s) }

// Finished reports whether s is final.
func (s TestRunStatus) Finished() bool { return s != TestRunQueued && s != TestRunRunning }

// TestRunFailure says why a Test Run did not pass.
type TestRunFailure struct {
	Code TestRunFailureCode
	// Detail is what Playwright printed last, or names missing files. It holds
	// no Environment Secrets.
	Detail string
}

// TestRunFailureCode is the reason of a TestRunFailure.
type TestRunFailureCode string

// The reasons.
const (
	RunTestsFailed      TestRunFailureCode = "TESTS_FAILED"
	RunNoTestsFound     TestRunFailureCode = "NO_TESTS_FOUND"
	RunTestSpecNotFound TestRunFailureCode = "TEST_SPEC_NOT_FOUND"
	RunPlaywrightFailed TestRunFailureCode = "PLAYWRIGHT_FAILED"
	RunTimeLimitReached TestRunFailureCode = "TIMED_OUT"
	RunCancelledByUser  TestRunFailureCode = "CANCELLED"
	// RunLauncherNotPermitted ends a queued run whose owner may not launch it any
	// more.
	RunLauncherNotPermitted TestRunFailureCode = "LAUNCHER_NOT_PERMITTED"
	RunEnvironmentDeleted   TestRunFailureCode = "ENVIRONMENT_DELETED"
	RunAuthStateDeleted     TestRunFailureCode = "BROWSER_AUTH_STATE_DELETED"
	RunRunnerUnavailable    TestRunFailureCode = "RUNNER_UNAVAILABLE"
	RunRunnerLost           TestRunFailureCode = "RUNNER_LOST"
	RunWorkerStopped        TestRunFailureCode = "WORKER_STOPPED"
	RunWorkerLost           TestRunFailureCode = "WORKER_LOST"
	RunInternal             TestRunFailureCode = "INTERNAL"
)

var testRunFailureMessages = map[TestRunFailureCode]string{
	RunTestsFailed:          "At least one test failed.",
	RunNoTestsFound:         "No test matches the selection.",
	RunTestSpecNotFound:     "A selected Test Spec is not in the QA Assets.",
	RunPlaywrightFailed:     "Playwright stopped with an error, for example because a Test Spec does not compile.",
	RunTimeLimitReached:     "The run reached the time limit and was stopped.",
	RunCancelledByUser:      "The run was cancelled.",
	RunLauncherNotPermitted: "The user who launched the run may no longer launch Test Runs in the Project.",
	RunEnvironmentDeleted:   "The Target Environment was deleted before the run started.",
	RunAuthStateDeleted:     "The Browser Auth State was deleted before the run started.",
	RunRunnerUnavailable:    "No runner could be started. See the server logs.",
	RunRunnerLost:           "The runner stopped unexpectedly, for example because it ran out of memory.",
	RunWorkerStopped:        "The platform was shut down or updated during the run. Start it again.",
	RunWorkerLost:           "The platform lost track of the run, for example after a crash. Start it again.",
	RunInternal:             "The run failed inside the platform. See the server logs.",
}

// Message explains the code to a user.
func (c TestRunFailureCode) Message() string { return testRunFailureMessages[c] }

// TestCounts counts tests, not attempts at them.
type TestCounts struct {
	Total   int `json:"total"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
	Flaky   int `json:"flaky"`
}

// TestResult is the latest attempt at a test.
type TestResult struct {
	ID, Title, File string
	Line            int
	Status          TestStatus
	Attempts        int
	Duration        time.Duration
	// Error is that of the latest attempt that failed.
	Error string
	// Position counts the tests in the order in which they started.
	Position int
}

// States of a test beside the outcomes that Playwright reports.
const (
	TestRunning TestStatus = "running"
	// TestInterrupted means that the run ended first.
	TestInterrupted TestStatus = "interrupted"
)

// TestRunEnd is how a Test Run ended.
type TestRunEnd struct {
	Status  TestRunStatus
	Failure TestRunFailure
	Omitted OmittedArtifacts
	At      time.Time
}

// TestRunFilter selects Test Runs. Empty fields match every run.
type TestRunFilter struct {
	Status        TestRunStatus
	Mode          PlaywrightMode
	EnvironmentID string
	ChatThreadID  string
	PresetID      string
	ScheduleID    string
}

// ErrTestRunExists reports a second Test Run with the same ID.
var ErrTestRunExists = errors.New("a test run with this ID exists")

// TestRunRepo stores Test Runs.
type TestRunRepo interface {
	// InsertTestRun returns ErrTestRunExists for an ID in use, and NotFound when
	// something the run refers to is gone, such as its Target Environment.
	InsertTestRun(ctx context.Context, r TestRun) error
	// DeleteTestRun undoes InsertTestRun.
	DeleteTestRun(ctx context.Context, id string) error
	// TestRun returns the run with the ID, or NotFound. An empty projectID
	// stands for any Project.
	TestRun(ctx context.Context, projectID, id string) (TestRun, error)
	// TestRuns returns a page of a Project's runs, latest first, with the
	// number of all that match. It returns NotFound for an unknown Project.
	TestRuns(ctx context.Context, projectID string, filter TestRunFilter, offset, limit int) ([]TestRun, int, error)
	// UnfinishedTestRuns returns the runs of a non-final status that were
	// created before the given time.
	UnfinishedTestRuns(ctx context.Context, status TestRunStatus, createdBefore time.Time) ([]TestRun, error)

	// StartTestRun makes a queued run a running one. ok is false when it is no
	// longer queued, so that only one worker ever starts a run.
	StartTestRun(ctx context.Context, id string, environment TargetEnvironment, at time.Time) (ok bool, err error)
	SetTestRunAssets(ctx context.Context, id, commit string) error
	// SetTestRunWaiting records that a queued run waits for a runner.
	SetTestRunWaiting(ctx context.Context, id string, since time.Time) error
	// SetTestRunPreview changes the Preview of a running run. The end of a run
	// also ends its preview.
	SetTestRunPreview(ctx context.Context, id string, state PreviewState) error
	// SetTestRunTimeLimit records when a running run is stopped at the latest.
	SetTestRunTimeLimit(ctx context.Context, id string, at time.Time) error
	// AddTestRunPause adds to TestRun.Paused of a running run.
	AddTestRunPause(ctx context.Context, id string, paused time.Duration) error
	// SaveTestRunProgress stores the counts and the results that changed. ok is
	// false when the run is no longer running.
	SaveTestRunProgress(ctx context.Context, id string, counts TestCounts, truncated bool, results []TestResult) (ok bool, err error)
	// RequestTestRunCancel notes that a running run was asked to stop.
	RequestTestRunCancel(ctx context.Context, id string, at time.Time) error
	// FinishTestRun moves a run from one status to a final one and marks its
	// unfinished tests as interrupted. ok is false when the run has another
	// status or is gone, so that each run ends once.
	FinishTestRun(ctx context.Context, id string, from TestRunStatus, end TestRunEnd) (ok bool, err error)

	// TestRunResults returns a page of the run's tests in the order in which
	// they started, with the number of all that match status.
	TestRunResults(ctx context.Context, id string, status TestStatus, offset, limit int) ([]TestResult, int, error)
}

// TestRunQueue hands Test Runs to the workers.
type TestRunQueue interface {
	// EnqueueTestRun queues the run with the ID. Queuing it again while it
	// waits does nothing.
	EnqueueTestRun(ctx context.Context, id string) error
}

// testRunKey names a run in LiveEvents and Leases. The owner of its lease is
// the run's own ID, because nobody else ever holds it.
func testRunKey(id string) string { return "test-run:" + id }

// TestRunUsecase launches, cancels and shows Test Runs.
type TestRunUsecase struct {
	Repo      TestRunRepo
	Branches  BranchMappingUsecase
	Queue     TestRunQueue
	Leases    Leases
	Events    LiveEvents
	Takeovers Takeovers
	// AuthStates are chosen for runs, and AuthStateRequests save them.
	AuthStates        BrowserAuthStateUsecase
	AuthStateRequests AuthStateRequests
	Artifacts         *ArtifactStore
	Users             ProjectAccessReader
	Worker            TestRunWorker
	Audit             *Auditor
	Logger            *slog.Logger
}

// NewTestRun is what a user or an agent wants to run.
type NewTestRun struct {
	// ID is the ID of the run, for a caller that may repeat Create: it then gets
	// the run that exists. An empty one stands for a new ID.
	ID                       string
	ProjectID, EnvironmentID string
	Selection                TestSelection
	// BranchOverrides are refs to record by Tracked Repository ID. See
	// BranchMappingUsecase.Resolve.
	BranchOverrides map[string]string
	LaunchedBy      string
	ChatThreadID    string
	// Preset and Schedule say where the run comes from.
	Preset, Schedule RunSource
}

// Create queues a run. It returns NotFound when the Target Environment or an
// overridden Tracked Repository is not in the Project, UnknownBrowserAuthState
// when the environment lacks the chosen Browser Auth State, the error of
// checkLauncher, and Unavailable when the queue cannot be reached.
func (uc TestRunUsecase) Create(ctx context.Context, in NewTestRun) (_ TestRun, err error) {
	run := TestRun{Status: TestRunQueued}
	defer func() { uc.auditCreate(ctx, in, run.ID, err) }()
	resolved, err := uc.Branches.Record(ctx, in.ProjectID, in.EnvironmentID, in.BranchOverrides)
	if err != nil {
		return TestRun{}, err
	}
	if run, err = newTestRun(in, resolved.Environment, resolved.Repositories, TestRunQueued); err != nil {
		return TestRun{}, err
	}
	if err := checkLauncher(ctx, uc.Users, run); err != nil {
		return TestRun{}, err
	}
	if in.Selection.AuthStateID != "" {
		state, err := uc.AuthStates.Find(ctx, in.ProjectID, in.EnvironmentID, in.Selection.AuthStateID)
		if err != nil {
			return TestRun{}, err
		}
		run.AuthStateLabel = state.Label
	}
	err = uc.Repo.InsertTestRun(ctx, run)
	if in.ID != "" && errors.Is(err, ErrTestRunExists) {
		return uc.Repo.TestRun(ctx, run.ProjectID, run.ID)
	}
	if err != nil {
		return TestRun{}, err
	}
	err = uc.Queue.EnqueueTestRun(ctx, run.ID)
	if err != nil && in.ID != "" {
		// Undoing it could delete the run after a repeated call returned it.
		// Recover queues it.
		uc.Logger.WarnContext(ctx, "test run not queued yet", "test_run_id", run.ID, "error", err)
	} else if err != nil {
		uc.Logger.ErrorContext(ctx, "test run not queued", "test_run_id", run.ID, "error", err)
		// A worker that got the run after all finds nothing to do.
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), testRunRecordTimeout)
		defer cancel()
		return TestRun{}, errors.Join(Unavailable, uc.Repo.DeleteTestRun(undo, run.ID))
	}
	return uc.Repo.TestRun(ctx, run.ProjectID, run.ID)
}

// checkLauncher returns Forbidden unless the owner of the run may launch it in its
// Project now. That includes PermissionUseAuthState for one with a Browser Auth
// State.
func checkLauncher(ctx context.Context, users ProjectAccessReader, run TestRun) error {
	if run.LaunchedBy.ID == "" {
		return Forbidden
	}
	user, err := ProjectProfile(ctx, users, run.ProjectID, run.LaunchedBy.ID)
	if errors.Is(err, NotFound) {
		return Forbidden
	}
	if err != nil {
		return err
	}
	if !user.May(PermissionLaunchRun) || run.Selection.AuthStateID != "" && !user.May(PermissionUseAuthState) {
		return Forbidden
	}
	return nil
}

// newTestRun checks the selection of in and returns the run to store.
func newTestRun(in NewTestRun, environment TargetEnvironment, refs []RepositoryRef, status TestRunStatus) (TestRun, error) {
	if err := checkFiles(in.Selection.Files); err != nil {
		return TestRun{}, err
	}
	in.Selection.Capture = in.Selection.Capture.complete()
	if in.Selection.SlowMotion > 0 && !in.Selection.Mode.HasScreen() {
		return TestRun{}, &InvalidField{Code: InvalidTestRun, Field: "slowMotionMs", Reason: "Only for a mode with a live preview"}
	}
	if in.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return TestRun{}, err
		}
		in.ID = id.String()
	}
	run := TestRun{ID: in.ID, ProjectID: in.ProjectID, Environment: environment, LaunchedBy: UserRef{ID: in.LaunchedBy},
		ChatThreadID: in.ChatThreadID, Preset: in.Preset, Schedule: in.Schedule, Selection: in.Selection, Refs: refs, Status: status, Preview: PreviewNone, CreatedAt: time.Now().UTC()}
	if in.Selection.Mode.HasScreen() {
		run.Preview = PreviewStarting
	}
	if status == TestRunRunning {
		run.StartedAt = new(run.CreatedAt)
	}
	return run, nil
}

// checkFiles returns an *InvalidField when a selected path cannot be a Test
// Spec.
func checkFiles(files []string) error {
	for i, file := range files {
		if err := CheckAssetPath(file); err != nil {
			if invalid, ok := errors.AsType[*InvalidField](err); ok {
				invalid.Field = "files." + strconv.Itoa(i)
			}
			return err
		}
	}
	return nil
}

func (uc TestRunUsecase) auditCreate(ctx context.Context, in NewTestRun, id string, err error) {
	event := AuditEvent{Action: AuditTestRunCreate, TargetType: TargetTestRun, TargetID: id, AuditContext: AuditContext{ActorID: in.LaunchedBy},
		Details: map[string]any{"project_id": in.ProjectID, "environment_id": in.EnvironmentID, "mode": string(in.Selection.Mode)}}
	if in.ChatThreadID != "" {
		event.Details["chat_thread_id"] = in.ChatThreadID
	}
	if in.Selection.AuthStateID != "" {
		event.Details["auth_state_id"] = in.Selection.AuthStateID
	}
	if in.Preset.ID != "" {
		event.Details["run_preset_id"] = in.Preset.ID
	}
	if in.Schedule.ID != "" {
		event.Details["scheduled_run_id"] = in.Schedule.ID
	}
	uc.Audit.Result(ctx, event, err)
}

// Find returns a run of the Project, or NotFound.
func (uc TestRunUsecase) Find(ctx context.Context, projectID, id string) (TestRun, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(id) != nil {
		return TestRun{}, NotFound
	}
	return uc.Repo.TestRun(ctx, projectID, id)
}

// Results returns a page of the tests of a run, with the number of all that
// match status. An empty status matches every test.
func (uc TestRunUsecase) Results(ctx context.Context, projectID, id string, status TestStatus, offset, limit int) ([]TestResult, int, error) {
	if _, err := uc.Find(ctx, projectID, id); err != nil {
		return nil, 0, err
	}
	return uc.Repo.TestRunResults(ctx, id, status, offset, limit)
}

// StoredArtifacts returns the Test Artifacts of a run that have not expired and
// that user may read: see ArtifactStore.CheckReader.
func (uc TestRunUsecase) StoredArtifacts(ctx context.Context, user Profile, projectID, id string) ([]Artifact, error) {
	run, err := uc.Find(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	artifacts, err := uc.Artifacts.List(ctx, testRunOwner(id))
	if err != nil {
		return nil, err
	}
	refs, err := FindChatThreadRefs(ctx, uc.Artifacts.Repo, user, run.ChatThreadID)
	if err != nil {
		return nil, err
	}
	if refs.Visible(run.ChatThreadID) == "" {
		artifacts = withoutAgentLogs(artifacts)
	}
	return artifacts, nil
}

// withoutAgentLogs returns those of artifacts that are not part of a private
// conversation.
func withoutAgentLogs(artifacts []Artifact) []Artifact {
	return slices.DeleteFunc(artifacts, func(a Artifact) bool { return a.Kind == ArtifactAgentLog })
}

// Watch returns the subject of the live events of a run of the Project, or
// NotFound. It makes sure that the subject of a run that has ended has its
// final event, which got lost if Redis or a worker failed at that moment.
func (uc TestRunUsecase) Watch(ctx context.Context, projectID, id string) (subject string, err error) {
	run, err := uc.Find(ctx, projectID, id)
	if err != nil {
		return "", err
	}
	if run.Status.Finished() {
		if err := uc.Events.Finish(ctx, testRunKey(id), eventRunFinished, finishedEvent(run)); err != nil && !errors.Is(err, ErrSubjectFinished) {
			return "", err
		}
	}
	return testRunKey(id), nil
}

// cancelAttempts is how often Cancel looks at a run that changes its status
// at the same moment. It can do so twice.
const cancelAttempts = 3

// Cancel ends a queued run for its owner by, and asks a running one to stop.
// The run it returns may still be running. It returns Forbidden to anybody else,
// TestRunFinished for one that has ended, and Unavailable for one that keeps
// changing.
func (uc TestRunUsecase) Cancel(ctx context.Context, by Profile, projectID, id string) (_ TestRun, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditTestRunCancel, TargetTestRun, projectID, id), err)
	}()
	for range cancelAttempts {
		run, err := uc.findControlled(ctx, by, projectID, id, PermissionCancelRun)
		if err != nil {
			return TestRun{}, err
		}
		if run.Status.Finished() {
			return TestRun{}, TestRunFinished
		}
		stopped, err := uc.stop(ctx, run, RunCancelledByUser)
		if err != nil {
			return TestRun{}, err
		}
		if stopped {
			return uc.Find(ctx, projectID, id)
		}
	}
	return TestRun{}, Unavailable
}

// stop asks the worker of an unfinished run to cancel it, or ends the run itself
// when it has none, for the reason code. It returns false when the status of the
// run changed meanwhile.
func (uc TestRunUsecase) stop(ctx context.Context, run TestRun, code TestRunFailureCode) (bool, error) {
	if run.Status == TestRunRunning {
		err := uc.Leases.Stop(ctx, testRunKey(run.ID), run.ID)
		if err == nil {
			return true, uc.Repo.RequestTestRunCancel(ctx, run.ID, time.Now().UTC())
		}
		if !errors.Is(err, ErrLeaseNotHeld) {
			return false, err
		}
		// Its worker is gone, or finished the run just now.
	}
	return uc.Worker.conclude(ctx, run, run.Status, endedBy(TestRunCancelled, code))
}

// stopForLostAccess cancels a run whose owner was removed from its Project. If
// they have control of its browser, that ends first. A run that has ended, is
// being cancelled already or was deleted is no error.
func (uc TestRunUsecase) stopForLostAccess(ctx context.Context, id string) error {
	for range cancelAttempts {
		run, err := uc.Repo.TestRun(ctx, "", id)
		if errors.Is(err, NotFound) || err == nil && (run.Status.Finished() || run.CancelRequestedAt != nil) {
			return nil
		}
		if err != nil {
			return err
		}
		code := RunLauncherNotPermitted
		if run.Status == TestRunRunning {
			code = RunCancelledByUser
			if err := uc.endTakeover(ctx, id, TakeoverAccessLost); err != nil {
				uc.Logger.WarnContext(ctx, "control of a browser not ended", "test_run_id", id, "error", err) // It ends with the run.
			}
		}
		if stopped, err := uc.stop(ctx, run, code); err != nil || stopped {
			return err
		}
	}
	return Unavailable
}
