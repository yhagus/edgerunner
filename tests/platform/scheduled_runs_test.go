package platform_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// scheduledRun is a Scheduled Run as the API returns it.
type scheduledRun struct {
	ID, ProjectID, Name        string
	RunPresetID, RunPresetName string
	Cron, TimeZone             string
	Enabled                    bool
	Suspension                 *struct{ Code, Message string }
	Owner                      *userRef
	NextRunAt                  *time.Time
	LastRun                    *struct {
		ID, Status string
		FinishedAt *time.Time
	}
	LastDue *struct {
		DueAt                  time.Time
		Outcome, Code, Message string
	}
	HasWebhook bool
	Webhook    *struct {
		Kind         string
		HeaderNames  []string
		LastDelivery *webhookDelivery
	}
}

type webhookDelivery struct {
	TestRunID, Status, FailureCode, FailureMessage string
	DueCode, DueMessage                            string
	Attempts, ResponseStatus                       int
	NextAttemptAt                                  *time.Time
}

func schedulesPath(p project) string { return "/api/v1/projects/" + p.ID + "/scheduled-runs" }

// schedule creates a Scheduled Run of the preset. fields adds to its body.
func (e environment) schedule(t *testing.T, preset runPreset, name string, fields map[string]any) scheduledRun {
	t.Helper()
	body := map[string]any{"name": name, "runPresetId": preset.ID, "cron": "0 2 * * *", "timeZone": "Asia/Jakarta"}
	for key, value := range fields {
		body[key] = value
	}
	var s scheduledRun
	e.srv.Do(t, "POST", schedulesPath(e.project), e.account.AccessToken, body).Want(t, 201, &s)
	return s
}

func (e environment) scheduled(t *testing.T, id string) scheduledRun {
	t.Helper()
	var s scheduledRun
	e.srv.Do(t, "GET", schedulesPath(e.project)+"/"+id, e.account.AccessToken, nil).Want(t, 200, &s)
	return s
}

// awaitSchedule polls the schedule until done accepts it.
func (e environment) awaitSchedule(t *testing.T, id string, done func(scheduledRun) bool) scheduledRun {
	t.Helper()
	return support.Await(t, testRunTimeout, func() scheduledRun { return e.scheduled(t, id) }, done,
		func(s scheduledRun) string {
			return fmt.Sprintf("schedule stays %+v %+v\n%s", s, s.LastDue, e.srv.Logs())
		})
}

// makeDue moves the next time of the schedule to at.
func makeDue(t *testing.T, db *sql.DB, id string, at time.Time) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), "UPDATE scheduled_runs SET next_run_at = $2 WHERE id = $1", id, at); err != nil {
		t.Fatal(err)
	}
}

func TestScheduledRunLifecycle(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	viewer := tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	nightly, smoke := dev.preset(t, "Nightly", nil), dev.preset(t, "Smoke", nil)
	path := schedulesPath(tr.project)

	s := dev.schedule(t, nightly, " Every night ", nil)
	if s.Name != "Every night" || s.RunPresetID != nightly.ID || s.RunPresetName != "Nightly" || !s.Enabled || s.Owner == nil || s.Owner.ID != tr.account.ID ||
		s.LastRun != nil || s.LastDue != nil || s.HasWebhook || s.Webhook != nil {
		t.Errorf("new schedule = %+v", s)
	}
	if next := s.NextRunAt; next == nil || next.UTC().Hour() != 19 || time.Until(*next) <= 0 || time.Until(*next) > 24*time.Hour {
		t.Errorf("next run = %v, want the next 02:00 in Jakarta", s.NextRunAt)
	}
	patch := func(fields map[string]any) scheduledRun {
		t.Helper()
		var changed scheduledRun
		tr.srv.Do(t, "PATCH", path+"/"+s.ID, tr.account.AccessToken, fields).Want(t, 200, &changed)
		return changed
	}
	if got := patch(map[string]any{"timeZone": "UTC", "runPresetId": smoke.ID}); got.NextRunAt.UTC().Hour() != 2 || got.RunPresetName != "Smoke" || got.Cron != "0 2 * * *" {
		t.Errorf("changed schedule = %+v", got)
	}
	if got := patch(map[string]any{"enabled": false}); got.Enabled || got.NextRunAt != nil {
		t.Errorf("disabled schedule = %+v", got)
	}
	if got := patch(map[string]any{"enabled": true}); !got.Enabled || got.NextRunAt == nil {
		t.Errorf("enabled schedule = %+v", got)
	}

	dev.schedule(t, smoke, "Another", map[string]any{"enabled": false})
	var list []scheduledRun
	tr.srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &list)
	if len(list) != 2 || list[0].Name != "Another" || list[1].ID != s.ID {
		t.Errorf("schedules = %+v", list)
	}
	tr.srv.Do(t, "PATCH", path+"/"+s.ID, tr.account.AccessToken, map[string]any{"name": "Another"}).WantError(t, 409, "SCHEDULED_RUN_NAME_TAKEN")
	elsewhere := createProject(t, tr.srv, tr.account, "elsewhere")
	other := environment{tracker: tracker{srv: tr.srv, account: tr.account, project: elsewhere}}
	other.id = createEnvironment(t, tr.srv, tr.account, elsewhere, environmentInput("dev")).ID
	foreign := other.preset(t, "Foreign", nil)
	for field, value := range map[string]any{"name": "", "cron": "* * * *", "timeZone": "Mars/Olympus", "runPresetId": foreign.ID} {
		body := map[string]any{"name": "New", "runPresetId": smoke.ID, "cron": "0 0 * * *", "timeZone": "UTC"}
		body[field] = value
		tr.srv.Do(t, "POST", path, tr.account.AccessToken, body).WantError(t, 400, "VALIDATION_FAILED")
		tr.srv.Do(t, "PATCH", path+"/"+s.ID, tr.account.AccessToken, map[string]any{field: value}).WantError(t, 400, "VALIDATION_FAILED")
	}

	// Another Project knows nothing of it, and a viewer only reads.
	hook := map[string]any{"kind": "generic", "url": "https://hooks.acme.test/x"}
	for _, op := range []struct {
		method, suffix string
		body           any
	}{{"GET", "", nil}, {"PATCH", "", map[string]any{"enabled": false}}, {"DELETE", "", nil}, {"PUT", "/webhook", hook}, {"DELETE", "/webhook", nil}} {
		tr.srv.Do(t, op.method, schedulesPath(elsewhere)+"/"+s.ID+op.suffix, tr.account.AccessToken, op.body).WantError(t, 404, "NOT_FOUND")
		if op.method != "GET" {
			tr.srv.Do(t, op.method, path+"/"+s.ID+op.suffix, viewer.AccessToken, op.body).WantError(t, 403, "AUTH_FORBIDDEN")
		}
	}

	tr.srv.Do(t, "DELETE", presetsPath(tr.project)+"/"+smoke.ID, tr.account.AccessToken, nil).WantError(t, 409, "RUN_PRESET_IN_USE")
	tr.srv.Do(t, "DELETE", path+"/"+s.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	tr.srv.Do(t, "GET", path+"/"+s.ID, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	// The Project takes its presets and schedules along.
	tr.srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
}

func TestDueScheduleLaunchesOneRun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	file := "tests/browser/availability.spec.ts"
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{{WaitFor: "go on"},
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "opens", File: file, Line: 4, Status: "passed", Final: true})}})
	preset := dev.preset(t, "Nightly", map[string]any{"mode": "ui_live", "slowMotionMs": 500, "files": []string{file}, "capture": map[string]string{"video": "off"}})
	s := dev.schedule(t, preset, "Every hour", map[string]any{"cron": "0 * * * *"})

	// 72 times were missed.
	due := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	makeDue(t, db, s.ID, due)
	got := dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil })
	if got.LastDue.Outcome != "launched" || got.LastDue.Code != "" || !got.LastDue.DueAt.Equal(due) || time.Until(*got.NextRunAt) <= 0 || got.LastRun == nil {
		t.Fatalf("schedule = %+v %+v", got, got.LastDue)
	}
	run := dev.awaitRun(t, got.LastRun.ID, func(r testRun) bool { return r.Status == "running" })
	if run.Mode != "ui_headless" || run.SlowMotionMs != 0 || run.Capture != (capture{"on", "on", "on"}) || run.ScheduledRunID != s.ID || run.ScheduledRunName != "Every hour" ||
		run.RunPresetID != preset.ID || run.LaunchedBy.ID != dev.account.ID || !slices.Equal(run.Files, []string{file}) {
		t.Errorf("scheduled run = %+v", run)
	}

	// The next time comes while the run is still going on.
	makeDue(t, db, s.ID, time.Now().Add(-time.Second))
	got = dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue.Outcome == "skipped" })
	if got.LastDue.Code != "PREVIOUS_RUN_ACTIVE" || got.LastDue.Message == "" || got.LastRun.ID != run.ID {
		t.Errorf("schedule = %+v", got.LastDue)
	}
	stack.SignalRunner(t, "go on")
	dev.awaitRun(t, run.ID, finished)
	if got := dev.scheduled(t, s.ID); got.LastRun.Status != "passed" || got.LastRun.FinishedAt == nil {
		t.Errorf("last run = %+v", got.LastRun)
	}
	var page struct{ Total int }
	runs := testRunsPath(dev.project) + "?scheduledRunId=" + s.ID
	dev.srv.Do(t, "GET", runs, dev.account.AccessToken, nil).Want(t, 200, &page)
	if page.Total != 1 {
		t.Errorf("%d runs, want 1 for all the missed times", page.Total)
	}

	dev.srv.Do(t, "DELETE", schedulesPath(dev.project)+"/"+s.ID, dev.account.AccessToken, nil).Want(t, 204, nil)
	if got := dev.run(t, run.ID); got.ScheduledRunID != "" || got.ScheduledRunName != "Every hour" {
		t.Errorf("run after its schedule was deleted = %+v", got)
	}
}

// noQueue is a TestRunQueue that keeps nothing, or fails.
type noQueue struct{ err error }

func (q noQueue) EnqueueTestRun(context.Context, string) error { return q.err }

// newDispatcher returns the use case of a worker of the stack.
func newDispatcher(t *testing.T, stack *support.Stack, queue biz.TestRunQueue, now func() time.Time) (biz.ScheduledRunUsecase, *data.Store) {
	t.Helper()
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	runs := biz.TestRunUsecase{Repo: store, Branches: biz.BranchMappingUsecase{Repo: store}, Queue: queue, Users: store, Logger: slog.New(slog.DiscardHandler)}
	return biz.ScheduledRunUsecase{Repo: store, Presets: biz.RunPresetUsecase{Repo: store, Runs: runs}, Users: store, Now: now}, store
}

func TestDueTimesAreDispatchedOnce(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev") // Without a worker of its own.
	preset := dev.preset(t, "API", nil)
	var schedules []scheduledRun
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		schedules = append(schedules, dev.schedule(t, preset, name, map[string]any{"cron": "*/5 * * * *", "timeZone": "UTC"}))
	}
	now := time.Now().UTC().Add(time.Hour)
	uc, store := newDispatcher(t, stack, noQueue{}, func() time.Time { return now })

	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if err := uc.Dispatch(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	count := func(id string) (n int) {
		t.Helper()
		if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM test_runs WHERE scheduled_run_id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, s := range schedules {
		if got := dev.scheduled(t, s.ID); count(s.ID) != 1 || got.LastDue == nil || got.LastDue.Outcome != "launched" || !got.NextRunAt.After(now) {
			t.Errorf("schedule %s has %d runs, %+v", s.Name, count(s.ID), got.LastDue)
		}
	}

	// A worker took the time and crashed, before or after it launched the run.
	for i, launched := range []bool{false, true} {
		s, err := store.ScheduledRuns(t.Context(), dev.project.ID, schedules[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE test_runs SET status = 'passed', finished_at = now() WHERE scheduled_run_id = $1", s[0].ID); err != nil {
			t.Fatal(err)
		}
		pending := biz.PendingRun{RunID: "01930000-0000-7000-8000-00000000000" + string(rune('0'+i)), DueAt: now, Since: now}
		if ok, err := store.TakeDueTime(t.Context(), s[0], pending, now.Add(time.Hour)); err != nil || !ok {
			t.Fatalf("TakeDueTime = %t, %v", ok, err)
		}
		if ok, err := store.TakeDueTime(t.Context(), s[0], pending, now.Add(time.Hour)); err != nil || ok {
			t.Errorf("the same time was taken twice, %v", err)
		}
		if launched {
			_, err := uc.Presets.Runs.Create(t.Context(), biz.NewTestRun{ID: pending.RunID, ProjectID: dev.project.ID, EnvironmentID: dev.id, LaunchedBy: dev.account.ID,
				Selection: biz.TestSelection{Mode: biz.PlaywrightAPI}, Schedule: biz.RunSource{ID: s[0].ID, Name: s[0].Name}})
			if err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if err := uc.Dispatch(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if got := dev.scheduled(t, s[0].ID); count(s[0].ID) != 2 || got.LastRun.ID != pending.RunID || got.LastDue.Outcome != "launched" {
			t.Errorf("after a crash there are %d runs, the last one %+v, %+v", count(s[0].ID), got.LastRun, got.LastDue)
		}
	}
}

// An outage delays a run and is visible, but loses nothing.
func TestDispatchDuringAnOutage(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	s := dev.schedule(t, dev.preset(t, "API", nil), "Nightly", nil)
	now := time.Now().UTC().Add(25 * time.Hour)
	uc, store := newDispatcher(t, stack, noQueue{errors.New("Redis is down")}, func() time.Time { return now })
	healthy := uc.Users
	uc.Users = brokenUsers{}
	if err := uc.Dispatch(t.Context()); err == nil {
		t.Error("Dispatch hides that a run could not be created")
	}
	if got := dev.scheduled(t, s.ID); got.LastDue == nil || got.LastDue.Outcome != "failed" || got.LastDue.Code != "INTERNAL" || got.LastRun != nil {
		t.Errorf("schedule during the outage = %+v", got.LastDue)
	}
	now = now.Add(time.Minute)
	uc.Users = healthy
	if err := uc.Dispatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := dev.scheduled(t, s.ID)
	if got.LastDue.Outcome != "launched" || got.LastRun == nil || got.LastRun.Status != "queued" {
		t.Errorf("schedule after the outage = %+v", got.LastDue)
	}
	// The run that Redis did not take waits for the recovery of Test Runs.
	if queued, err := store.UnfinishedTestRuns(t.Context(), biz.TestRunQueued, now); err != nil || len(queued) != 1 {
		t.Errorf("queued runs = %+v, %v", queued, err)
	}
}

type brokenUsers struct{ biz.ProjectAccessReader }

func (brokenUsers) Profile(context.Context, string) (biz.Profile, error) {
	return biz.Profile{}, errors.New("the database is down")
}

func TestScheduleActsForItsOwner(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	srv := stack.Start(t)
	dev := newTracker(t, srv).environment(t, "dev")
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, dev.project.ID, owner)
	path := schedulesPath(dev.project)
	preset := dev.preset(t, "API", nil)
	var s scheduledRun
	srv.Do(t, "POST", path, owner.AccessToken, map[string]any{"name": "Nightly", "runPresetId": preset.ID, "cron": "0 2 * * *", "timeZone": "UTC"}).Want(t, 201, &s)

	// expect makes the schedule due and waits for what comes of it.
	// Dispatch denied occurrences immediately. The successful occurrence still
	// has to reach the real worker through its periodic scheduler and queue.
	dispatcher, _ := newDispatcher(t, stack, noQueue{}, nil)
	expect := func(outcome, code string) scheduledRun {
		t.Helper()
		due := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
		makeDue(t, db, s.ID, due)
		if code != "" {
			if err := dispatcher.Dispatch(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		got := dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil && s.LastDue.DueAt.Equal(due) })
		if got.LastDue.Outcome != outcome || got.LastDue.Code != code || (code != "") != (got.LastDue.Message != "") || !got.Enabled {
			t.Errorf("due time = %+v, want %s %s", got.LastDue, outcome, code)
		}
		return got
	}
	srv.Do(t, "POST", "/api/v1/users/"+owner.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	expect("failed", "OWNER_DEACTIVATED")
	srv.Do(t, "POST", "/api/v1/users/"+owner.ID+"/reactivate", admin.AccessToken, nil).Want(t, 200, nil)
	srv.Unshare(t, dev.project.ID, owner)
	expect("failed", "OWNER_NOT_PERMITTED")
	srv.Share(t, dev.project.ID, owner)
	if _, err := db.ExecContext(t.Context(), "UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE name = 'viewer') WHERE user_id = $1", owner.ID); err != nil {
		t.Fatal(err)
	}
	expect("failed", "OWNER_NOT_PERMITTED")
	srv.Do(t, "DELETE", "/api/v1/users/"+owner.ID, admin.AccessToken, nil).Want(t, 204, nil)
	if got := expect("failed", "OWNER_DELETED"); got.Owner != nil || got.LastRun != nil {
		t.Errorf("schedule without an owner = %+v", got)
	}

	// Disabling it takes nothing over, any other change does.
	var changed scheduledRun
	srv.Do(t, "PATCH", path+"/"+s.ID, dev.account.AccessToken, map[string]any{"enabled": false}).Want(t, 200, &changed)
	if changed.Owner != nil {
		t.Errorf("owner after disabling = %+v", changed.Owner)
	}
	srv.Do(t, "PATCH", path+"/"+s.ID, dev.account.AccessToken, map[string]any{"enabled": true}).Want(t, 200, &changed)
	if changed.Owner == nil || changed.Owner.ID != dev.account.ID {
		t.Errorf("owner after enabling = %+v", changed.Owner)
	}
	got := expect("launched", "")
	if run := dev.awaitRun(t, got.LastRun.ID, finished); run.LaunchedBy.ID != dev.account.ID {
		t.Errorf("launched by %+v", run.LaunchedBy)
	}
	srv.Do(t, "DELETE", environmentsPath(dev.project)+"/"+dev.id, dev.account.AccessToken, nil).Want(t, 204, nil)
	expect("failed", "ENVIRONMENT_MISSING")

	// Who may not launch Test Runs cannot have a schedule do it.
	stack.State.ReplaceGrants(t, biz.RoleViewer, "scheduled_runs:create", "scheduled_runs:update", "scheduled_runs:read")
	limited := srv.SignIn(t, biz.RoleViewer)
	srv.Share(t, dev.project.ID, limited)
	srv.Do(t, "POST", path, limited.AccessToken, map[string]any{"name": "Mine", "runPresetId": preset.ID, "cron": "0 2 * * *", "timeZone": "UTC"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path+"/"+s.ID, limited.AccessToken, map[string]any{"cron": "* * * * *"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path+"/"+s.ID, limited.AccessToken, map[string]any{"enabled": false}).Want(t, 200, &changed)
	if changed.Enabled || changed.Owner.ID != dev.account.ID {
		t.Errorf("schedule = %+v", changed)
	}
	if !slices.ContainsFunc(stack.State.AuditEvents(t, time.Now().Add(-time.Hour)), func(e support.AuditEvent) bool {
		return e.Action == "test_run.create" && e.Actor == dev.account.ID && strings.Contains(e.Details, s.ID)
	}) {
		t.Error("the scheduled run is not in the audit trail of its owner")
	}
}
