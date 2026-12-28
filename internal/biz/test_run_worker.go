package biz

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"edgerunner/internal/redact"
)

const (
	// testRunRecordTimeout bounds storing one change of a run, also during a
	// shutdown.
	testRunRecordTimeout = 5 * time.Second
	// recordAttempts is how often the end of a run is stored or announced.
	recordAttempts = 3
	// destroyTimeout bounds removing a runner.
	destroyTimeout = 30 * time.Second
	// saveTimeout bounds storing the Test Artifacts of a run.
	saveTimeout = 20 * time.Minute
	// recoverInterval is how often runs without a worker are looked for.
	recoverInterval = 20 * time.Second
	// requeueAfter is how long a run waits before it is queued again, in case
	// Redis lost it.
	requeueAfter = time.Minute
	// maxFailureDetail is how much of the output a failure quotes.
	maxFailureDetail = 4 << 10
)

// testRunOverhead is how much longer than its timeout a run may take after it
// got a slot, to start the runner and to store what it left.
const testRunOverhead = saveTimeout + 10*time.Minute

// TestRunJob names Test Runs for a JobRecorder. Their outcomes are the final
// statuses.
const TestRunJob = "test_run"

// RunWorkspaces makes the Workspaces of Test Runs. The ID of a run is that of
// its Workspace, so that another process can remove what a crash left.
type RunWorkspaces interface {
	// PrepareRun creates a Workspace without product code. assetsDir holds
	// uncommitted QA Assets, or is empty for the latest ones of the Project.
	PrepareRun(ctx context.Context, id, projectID, assetsDir string) (Workspace, error)
	// Remove deletes the Workspace with that ID. A missing one is no error.
	Remove(workspace Workspace) error
}

// EnvironmentReader reads Target Environments, as TargetEnvironmentRepo does.
type EnvironmentReader interface {
	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
}

// TestRunWorker executes Test Runs, each at most once: PostgreSQL lets one
// worker start a run, and a run whose worker is gone ends as an error.
type TestRunWorker struct {
	Repo         TestRunRepo
	Environments EnvironmentReader
	Secrets      EnvironmentSecretUsecase
	Runners      *LimitedRunners
	Workspaces   RunWorkspaces
	Artifacts    *ArtifactStore
	Events       LiveEvents
	Leases       Leases
	Queue        TestRunQueue
	Screens      Screens
	Takeovers    Takeovers
	// AuthStates are read for a run and saved from its browser, on
	// AuthStateRequests.
	AuthStates        BrowserAuthStateUsecase
	AuthStateRequests AuthStateRequests
	Access            AccessChecker
	Users             ProjectAccessReader
	Limits            ArtifactLimits
	Logger            *slog.Logger
	Jobs              JobRecorder // Optional.
}

// Execute runs the queued run with the ID. It first waits for a runner, for
// any length of time, while the run stays queued. A run whose owner may not
// launch it any more is cancelled then. The end of ctx stops the
// worker: a run that has started then ends as an error, because its tests may
// have changed the Target Environment already. An error means that nothing has
// happened and that it should be tried again.
func (w TestRunWorker) Execute(ctx context.Context, id string) error {
	reservation, err := w.reserve(ctx, id)
	if errors.Is(err, NotFound) || errors.Is(err, errNotQueued) {
		return nil
	}
	if err != nil {
		return err
	}
	if reservation != nil {
		defer reservation.Release(ctx)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, reservation.Settings.RunTimeout+testRunOverhead)
		defer cancel()
	}
	lease, err := w.Leases.Acquire(ctx, testRunKey(id), id)
	if _, held := errors.AsType[*LeaseHeldError](err); held {
		return nil // Delivered twice. Recover takes care when the holder is dead.
	}
	if err != nil {
		return err
	}
	defer w.release(ctx, lease)
	run, err := w.Repo.TestRun(ctx, "", id)
	switch {
	case errors.Is(err, NotFound):
		return nil // Its Project was deleted.
	case err != nil:
		return err
	case run.Status == TestRunRunning: // The worker that had it crashed.
		return w.abandon(ctx, run)
	case run.Status.Finished(), reservation == nil:
		return nil
	}
	if err := checkLauncher(ctx, w.Users, run); errors.Is(err, Forbidden) {
		_, err = w.conclude(ctx, run, TestRunQueued, endedBy(TestRunCancelled, RunLauncherNotPermitted))
		return err
	} else if err != nil {
		return err
	}
	environment, err := w.environment(ctx, run)
	if errors.Is(err, NotFound) {
		_, err = w.conclude(ctx, run, TestRunQueued, TestRunEnd{Status: TestRunError, Failure: TestRunFailure{Code: RunEnvironmentDeleted}})
		return err
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	started, err := w.Repo.StartTestRun(ctx, id, environment, now)
	if err != nil || !started { // Cancelled a moment ago.
		return err
	}
	run.Status, run.Environment, run.StartedAt = TestRunRunning, environment, &now
	w.run(ctx, lease, run, execution{reservation: reservation, stopped: endedBy(TestRunError, RunWorkerStopped)})
	return nil
}

// reserve waits for a runner for a queued run. It returns nil for a run that
// has started.
func (w TestRunWorker) reserve(ctx context.Context, id string) (*RunnerReservation, error) {
	run, err := w.Repo.TestRun(ctx, "", id)
	if err != nil || run.Status != TestRunQueued {
		return nil, err
	}
	return w.Runners.Reserve(ctx, RunnerRequest{Since: run.CreatedAt, Waiting: func(ctx context.Context) error {
		run, err := w.Repo.TestRun(ctx, "", id)
		if err != nil {
			return err
		}
		if run.Status != TestRunQueued {
			return errNotQueued
		}
		if run.WaitingSince != nil {
			return nil
		}
		since := time.Now().UTC()
		if err := w.Repo.SetTestRunWaiting(ctx, id, since); err != nil {
			return err
		}
		if err := w.Events.Publish(ctx, testRunKey(id), eventRunWaiting, runWaitingEvent{Since: since}); err != nil {
			w.Logger.WarnContext(ctx, "waiting test run not announced", "test_run_id", id, "error", err) // The API tells it.
		}
		return nil
	}})
}

// environment reads the Target Environment again: its addresses and its
// secrets belong together.
func (w TestRunWorker) environment(ctx context.Context, run TestRun) (TargetEnvironment, error) {
	if run.Environment.ID == "" {
		return TargetEnvironment{}, NotFound
	}
	environments, err := w.Environments.TargetEnvironments(ctx, run.ProjectID, run.Environment.ID)
	if err != nil {
		return TargetEnvironment{}, err
	}
	return environments[0], nil
}

func (w TestRunWorker) release(ctx context.Context, lease Lease) {
	if err := lease.Release(ctx); err != nil {
		w.Logger.WarnContext(ctx, "lease of a test run not released", "error", err) // It ends by itself.
	}
}

// execution is what differs between a run from the queue and one by an agent.
type execution struct {
	reservation *RunnerReservation
	// assetsDir holds the QA Assets of an agent turn, or is empty.
	assetsDir string
	// stopped is how the run ends when its ctx does.
	stopped TestRunEnd
	// previewed is called when the live preview changes its state, or is nil.
	previewed func(state PreviewState)
	// controlled is called when somebody gets or loses control of the browser,
	// or the automation stops or goes on, or is nil.
	controlled func(event takeoverEvent)
	// prepared is called before the runner starts, or is nil.
	prepared func(hide *redact.Redactor, secrets map[string]Secret)
	// explorations are what the browser of an exploratory run does.
	explorations <-chan Exploration
	// control decides who uses the browser. Nil makes one.
	control *browserControl
	// agentLog is what an agent did in the run, or nil.
	agentLog *agentLog
}

// run executes a run that is running and records its end. It holds the
// run's lease.
func (w TestRunWorker) run(ctx context.Context, lease Lease, run TestRun, how execution) {
	started := time.Now()
	end := w.execute(ctx, lease, run, how)
	if _, err := w.conclude(ctx, run, TestRunRunning, end); err != nil {
		// Recover tries again once the lease is free.
		w.Logger.ErrorContext(ctx, "end of a test run not recorded", "test_run_id", run.ID, "error", err)
	}
	if w.Jobs != nil {
		w.Jobs.RecordJob(ctx, TestRunJob, string(end.Status), time.Since(started))
	}
}

// errTestRunGone stops a run that was deleted with its Project, or that
// another process ended.
var errTestRunGone = errors.New("the test run is gone")

// execute does the work of a run and returns how it ended. Nothing of it is
// left but the Test Artifacts.
func (w TestRunWorker) execute(ctx context.Context, lease Lease, run TestRun, how execution) TestRunEnd {
	work, stop := context.WithCancelCause(lease.Work())
	defer stop(nil)
	logger := w.Logger.With("test_run_id", run.ID)
	// interrupted returns the end of a run that something ended from outside.
	interrupted := func() (TestRunEnd, bool) {
		switch cause := context.Cause(work); {
		case cause == nil:
			return TestRunEnd{}, false
		case errors.Is(cause, ErrStopRequested):
			return endedBy(TestRunCancelled, RunCancelledByUser), true
		case errors.Is(cause, ErrLeaseLost), errors.Is(cause, errTestRunGone):
			return endedBy(TestRunError, RunWorkerLost), true
		default:
			return how.stopped, true
		}
	}
	secrets, err := w.Secrets.ForPlaywright(work, run.ProjectID, run.Environment.ID)
	hide := newRedactor(slices.Collect(maps.Values(secrets))...)
	failed := func(message string, err error, code TestRunFailureCode) TestRunEnd {
		if end, ok := interrupted(); ok {
			return end
		}
		logger.ErrorContext(ctx, message, "error", hide.String(err.Error()))
		return endedBy(TestRunError, code)
	}
	if errors.Is(err, NotFound) {
		return endedBy(TestRunError, RunEnvironmentDeleted)
	}
	if err != nil {
		return failed("environment secrets not read", err, RunInternal)
	}

	authState, err := w.authState(work, run, hide)
	if errors.Is(err, NotFound) {
		return endedBy(TestRunError, RunAuthStateDeleted)
	}
	if err != nil {
		return failed("browser auth state not read", err, RunInternal)
	}

	if how.control == nil {
		how.control = newBrowserControl()
	}
	if how.prepared != nil {
		how.prepared(hide, secrets)
	}

	progress := w.startProgress(lease.Held(), run, hide, func() { stop(errTestRunGone) })
	defer progress.stop()
	defer func() {
		if err := w.Workspaces.Remove(Workspace{ID: run.ID}); err != nil {
			logger.ErrorContext(ctx, "workspace not removed", "error", err) // A periodic job deletes it.
		}
	}()
	workspace, err := w.Workspaces.PrepareRun(work, run.ID, run.ProjectID, how.assetsDir)
	if err != nil {
		return failed("workspace not prepared", err, RunInternal)
	}
	if err := w.Repo.SetTestRunAssets(work, run.ID, workspace.AssetsCommit); err != nil {
		return failed("commit of the QA Assets not recorded", err, RunInternal)
	}
	missing, err := missingFiles(workspace.AssetsDir, run.Selection.Files)
	if err != nil {
		return failed("QA Assets not readable", err, RunInternal)
	}
	if len(missing) > 0 {
		end := endedBy(TestRunFailed, RunTestSpecNotFound)
		end.Failure.Detail = strings.Join(missing, "\n")
		return end
	}

	result, err := w.playwright(ctx, lease, work, workspace, run, how, playwrightSecrets{hide, secrets, authState}, progress.handle)
	progress.stop()
	progress.hideAgain(ctx)
	end, stopped := interrupted()
	switch {
	case err == nil && (result.Outcome != RunCancelled || !stopped):
		end = progress.judge(result)
	case stopped:
	case errors.Is(err, ErrRunnerUnavailable):
		end = failed("no runner for a test run", err, RunRunnerUnavailable)
	default:
		end = failed("runner of a test run lost", err, RunRunnerLost)
	}
	if ctx.Err() == nil && lease.Held().Err() == nil && !errors.Is(context.Cause(work), errTestRunGone) {
		end.Omitted = w.saveArtifacts(ctx, lease, run, workspace, hide, progress, how)
	}
	return end
}

func endedBy(status TestRunStatus, code TestRunFailureCode) TestRunEnd {
	return TestRunEnd{Status: status, Failure: TestRunFailure{Code: code}}
}

// authState returns the Browser Auth State of the run, if it has one, and
// hides what is in it. It returns NotFound when that was deleted meanwhile:
// without it the run would test something else.
func (w TestRunWorker) authState(ctx context.Context, run TestRun, hide *redact.Redactor) (Secret, error) {
	if run.AuthStateLabel == "" {
		return Secret{}, nil
	}
	if run.Selection.AuthStateID == "" {
		return Secret{}, NotFound
	}
	state, hidden, err := w.AuthStates.ForPlaywright(ctx, run.ProjectID, run.Environment.ID, run.Selection.AuthStateID)
	hide.ExtendTokens(hidden...)
	return state, err
}

// playwrightSecrets is what the tests of a run get, and what hides it.
type playwrightSecrets struct {
	hide        *redact.Redactor
	environment map[string]Secret
	authState   Secret
}

// playwright runs the tests in a runner of their own. The runner is gone when
// it returns.
func (w TestRunWorker) playwright(ctx context.Context, lease Lease, work context.Context, workspace Workspace, run TestRun, how execution,
	secrets playwrightSecrets, event func(PlaywrightEvent)) (PlaywrightResult, error) {
	runner, err := w.Runners.Create(work, RunnerSpec{Reservation: how.reservation, Workspace: workspace, Labels: map[string]string{"test_run": run.ID}})
	if err != nil {
		return PlaywrightResult{}, err
	}
	destroy := func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), destroyTimeout)
		defer cancel()
		if err := runner.Destroy(ctx); err != nil {
			w.Logger.ErrorContext(ctx, "runner of a test run not removed", "test_run_id", run.ID, "runner", runner.ID(), "error", err)
		}
	}
	defer destroy()
	// A cancelled run gets time to write its reports. A process that shuts
	// down or lost its lease has none.
	defer context.AfterFunc(ctx, destroy)()
	defer context.AfterFunc(lease.Held(), destroy)()
	if run.Selection.Mode.HasScreen() {
		defer w.showScreen(ctx, run, runner, how.control, secrets.hide, how.previewed)()
		defer w.steer(ctx, work, run, runner, how, secrets.hide)()
	}
	timeout := how.reservation.Settings.RunTimeout
	if err := w.Repo.SetTestRunTimeLimit(work, run.ID, time.Now().UTC().Add(timeout)); err != nil {
		w.Logger.WarnContext(ctx, "time limit of a test run not recorded", "test_run_id", run.ID, "error", err)
	}
	return runner.Playwright(work, PlaywrightRun{Mode: run.Selection.Mode, Files: run.Selection.Files, Grep: tagPattern(run.Selection.Tags),
		Retries: run.Selection.Retries, WebBaseURL: withSlash(run.Environment.WebBaseURL), APIBaseURL: withSlash(run.Environment.APIBaseURL),
		SlowMotion: run.Selection.SlowMotion, Capture: run.Selection.Capture, Explorations: how.explorations, Secrets: secrets.environment, AuthState: secrets.authState, Timeout: timeout}, event)
}

// tagPattern returns the regular expression that finds one of tags as a whole
// word. Playwright matches it against the titles and tags of a test.
func tagPattern(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	quoted := make([]string, len(tags))
	for i, tag := range tags {
		quoted[i] = regexp.QuoteMeta(tag)
	}
	return `(?:^|\s)(?:` + strings.Join(quoted, "|") + `)(?=\s|$)`
}

// withSlash ends a base URL with a slash: without it, ./login replaces the
// last part of its path.
func withSlash(baseURL string) string { return strings.TrimSuffix(baseURL, "/") + "/" }

// missingFiles returns the files that are not regular files in dir.
func missingFiles(dir string, files []string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return slices.DeleteFunc(slices.Clone(files), func(name string) bool {
		info, err := root.Lstat(name)
		return err == nil && info.Mode().Type()&fs.ModeType == 0
	}), nil
}

// conclude records the end of a run that has the status from, removes what it
// left and announces the end. It returns false when the run had ended before
// or was deleted.
func (w TestRunWorker) conclude(ctx context.Context, run TestRun, from TestRunStatus, end TestRunEnd) (bool, error) {
	ctx = context.WithoutCancel(ctx)
	end.At = time.Now().UTC()
	var ok bool
	err := retry(ctx, func(ctx context.Context) (err error) {
		ok, err = w.Repo.FinishTestRun(ctx, run.ID, from, end)
		return err
	})
	if err != nil {
		return false, err
	}
	if from == TestRunRunning {
		// The run's own worker has removed it already, unless it crashed.
		if err := w.Workspaces.Remove(Workspace{ID: run.ID}); err != nil {
			w.Logger.ErrorContext(ctx, "workspace not removed", "test_run_id", run.ID, "error", err)
		}
	}
	var ended TestRun
	err = retry(ctx, func(ctx context.Context) (err error) {
		ended, err = w.Repo.TestRun(ctx, "", run.ID)
		if errors.Is(err, NotFound) {
			ended = TestRun{}
			// The Project was deleted before the artifacts were stored.
			return w.Artifacts.DeleteOwned(ctx, testRunOwner(run.ID))
		}
		return err
	})
	if err != nil {
		w.Logger.ErrorContext(ctx, "test run not read after its end", "test_run_id", run.ID, "error", err)
		return ok, nil
	}
	if ended.ID == "" { // Nobody can open the stream of a deleted run, but some may have it open.
		ended = run
		ended.Status, ended.Failure, ended.FinishedAt = end.Status, end.Failure, &end.At
	} else if !ok {
		return false, nil
	}
	w.Logger.InfoContext(ctx, "test run ended", "test_run_id", run.ID, "status", string(end.Status), "reason", string(end.Failure.Code))
	err = retry(ctx, func(ctx context.Context) error {
		err := w.Events.Finish(ctx, testRunKey(run.ID), eventRunFinished, finishedEvent(ended))
		if errors.Is(err, ErrSubjectFinished) {
			return nil
		}
		return err
	})
	if err != nil {
		w.Logger.WarnContext(ctx, "end of a test run not announced", "test_run_id", run.ID, "error", err) // Watch does it.
	}
	return ok, nil
}

// retry calls do up to recordAttempts times until it succeeds.
func retry(ctx context.Context, do func(ctx context.Context) error) error {
	var err error
	for attempt := range recordAttempts {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
		}
		attemptCtx, cancel := context.WithTimeout(ctx, testRunRecordTimeout)
		err = do(attemptCtx)
		cancel()
		if err == nil {
			return nil
		}
	}
	return err
}

// abandon ends a running run whose worker is gone.
func (w TestRunWorker) abandon(ctx context.Context, run TestRun) error {
	end := endedBy(TestRunError, RunWorkerLost)
	if run.CancelRequestedAt != nil {
		end = endedBy(TestRunCancelled, RunCancelledByUser)
	}
	_, err := w.conclude(ctx, run, TestRunRunning, end)
	return err
}

// RecoverJob returns the periodic job that runs Recover.
func (w TestRunWorker) RecoverJob() PeriodicJob {
	return PeriodicJob{Name: "test_runs.recover", Every: recoverInterval, Run: w.Recover}
}

// Recover ends the runs whose worker is gone and queues those again that
// Redis may have lost.
func (w TestRunWorker) Recover(ctx context.Context) error {
	now := time.Now().UTC()
	running, err := w.Repo.UnfinishedTestRuns(ctx, TestRunRunning, now)
	if err != nil {
		return fmt.Errorf("list running test runs: %w", err)
	}
	var failed error
	for _, run := range running {
		owner, err := w.Leases.Owner(ctx, testRunKey(run.ID))
		if err != nil {
			return errors.Join(failed, err)
		}
		if owner == "" {
			failed = errors.Join(failed, w.abandon(ctx, run))
		}
	}
	queued, err := w.Repo.UnfinishedTestRuns(ctx, TestRunQueued, now.Add(-requeueAfter))
	if err != nil {
		return errors.Join(failed, fmt.Errorf("list queued test runs: %w", err))
	}
	for _, run := range queued {
		if err := w.Queue.EnqueueTestRun(ctx, run.ID); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

// judge returns how a run ended that Playwright finished, was too slow for,
// or that ended although it was not asked to.
func (p *testRunProgress) judge(result PlaywrightResult) TestRunEnd {
	switch {
	case result.Outcome == RunTimedOut:
		return endedBy(TestRunTimedOut, RunTimeLimitReached)
	case max(result.Failed, p.counts.Failed) > 0:
		return endedBy(TestRunFailed, RunTestsFailed)
	}
	finished := p.counts.Passed + p.counts.Skipped + p.counts.Flaky
	if result.Outcome == RunCompleted && finished > 0 {
		return TestRunEnd{Status: TestRunPassed}
	}
	end := endedBy(TestRunFailed, RunPlaywrightFailed)
	output := p.lastOutput()
	if finished == 0 && (result.Outcome == RunCompleted || strings.Contains(output, "No tests found")) {
		end.Failure.Code = RunNoTestsFound
	}
	end.Failure.Detail = cmp.Or(output, fmt.Sprintf("Playwright exited with code %d.", result.ExitCode))
	return end
}
