package platform_test

import (
	"reflect"
	"slices"
	"strconv"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// runPreset is a Run Preset as the API returns it.
type runPreset struct {
	ID, ProjectID, Name, Description           string
	TargetEnvironmentID, TargetEnvironmentName string
	Mode                                       string
	Files, Tags                                []string
	Retries, SlowMotionMs                      int
	Capture                                    capture
	AuthState                                  *struct{ ID, Label string }
}

type capture struct{ Trace, Video, Screenshots string }

func presetsPath(p project) string { return "/api/v1/projects/" + p.ID + "/run-presets" }

// preset creates a Run Preset on the environment. fields adds to its body.
func (e environment) preset(t *testing.T, name string, fields map[string]any) runPreset {
	t.Helper()
	body := map[string]any{"name": name, "targetEnvironmentId": e.id, "mode": "api_only"}
	for key, value := range fields {
		body[key] = value
	}
	var p runPreset
	e.srv.Do(t, "POST", presetsPath(e.project), e.account.AccessToken, body).Want(t, 201, &p)
	return p
}

// runnerVariables returns the environment that Playwright got for a run.
func runnerVariables(t *testing.T, stack *support.Stack, runID string) map[string]string {
	t.Helper()
	for _, request := range stack.RunnerRequests(t) {
		if request.Labels["test_run"] == runID {
			return request.Env
		}
	}
	t.Fatalf("no runner was asked to execute run %s", runID)
	return nil
}

func TestRunPresetLifecycle(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	viewer := tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	path := presetsPath(tr.project)

	created := dev.preset(t, " Nightly ", map[string]any{"description": "All of it", "mode": "ui_headless", "tags": []string{"@regression"},
		"files": []string{"tests/browser/a.spec.ts"}, "retries": 2, "slowMotionMs": 300, "capture": map[string]string{"trace": "on", "video": "on_failure"}})
	want := runPreset{ID: created.ID, ProjectID: tr.project.ID, Name: "Nightly", Description: "All of it", TargetEnvironmentID: dev.id, TargetEnvironmentName: "dev", Mode: "ui_headless",
		Files: []string{"tests/browser/a.spec.ts"}, Tags: []string{"@regression"}, Retries: 2, SlowMotionMs: 300, Capture: capture{"on", "on_failure", "project_default"}}
	wantPreset(t, created, want)

	var changed runPreset
	tr.srv.Do(t, "PATCH", path+"/"+created.ID, tr.account.AccessToken, map[string]any{"targetEnvironmentId": stg.id, "files": []string{}, "retries": 0,
		"capture": map[string]string{"screenshots": "off"}}).Want(t, 200, &changed)
	want.TargetEnvironmentID, want.TargetEnvironmentName, want.Files, want.Retries, want.Capture = stg.id, "stg", []string{}, 0, capture{"project_default", "project_default", "off"}
	wantPreset(t, changed, want)

	other := dev.preset(t, "API", nil)
	var list []runPreset
	tr.srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &list)
	if len(list) != 2 || list[0].ID != other.ID {
		t.Errorf("presets = %+v, want API and Nightly", list)
	}
	tr.srv.Do(t, "GET", path+"/"+created.ID, viewer.AccessToken, nil).Want(t, 200, &changed)
	wantPreset(t, changed, want)

	// Names are unique, and values are checked before they are stored.
	tr.srv.Do(t, "PATCH", path+"/"+other.ID, tr.account.AccessToken, map[string]string{"name": "Nightly"}).WantError(t, 409, "RUN_PRESET_NAME_TAKEN")
	elsewhere := createProject(t, tr.srv, tr.account, "elsewhere")
	foreign := createEnvironment(t, tr.srv, tr.account, elsewhere, environmentInput("dev")).ID
	for field, value := range map[string]any{"name": "", "targetEnvironmentId": foreign, "mode": "exploratory", "files": []string{"../x"}, "tags": []string{"smoke"},
		"retries": 9, "slowMotionMs": 9000, "capture": map[string]string{"video": "sometimes"}} {
		body := map[string]any{"name": "New", "targetEnvironmentId": dev.id, "mode": "ui_live"}
		body[field] = value
		tr.srv.Do(t, "POST", path, tr.account.AccessToken, body).WantError(t, 400, "VALIDATION_FAILED")
		tr.srv.Do(t, "PATCH", path+"/"+other.ID, tr.account.AccessToken, map[string]any{field: value}).WantError(t, 400, "VALIDATION_FAILED")
	}

	// Another Project knows nothing of it, and a viewer only reads.
	for method, suffix := range map[string]string{"GET": "", "PATCH": "", "DELETE": "", "POST": "/launch"} {
		tr.srv.Do(t, method, presetsPath(elsewhere)+"/"+created.ID+suffix, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
		if method != "GET" {
			tr.srv.Do(t, method, path+"/"+created.ID+suffix, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
		}
	}
	tr.srv.Do(t, "POST", path, viewer.AccessToken, map[string]any{"name": "x", "targetEnvironmentId": dev.id, "mode": "api_only"}).WantError(t, 403, "AUTH_FORBIDDEN")

	since := support.AuditClock()
	tr.srv.Do(t, "DELETE", path+"/"+created.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	tr.srv.Do(t, "GET", path+"/"+created.ID, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	if !slices.ContainsFunc(stack.State.AuditEvents(t, since), func(e support.AuditEvent) bool {
		return e.Action == "run_preset.delete" && e.Target == created.ID && e.Actor == tr.account.ID
	}) {
		t.Error("the deletion is not in the audit trail")
	}
}

func wantPreset(t *testing.T, got, want runPreset) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("preset = %+v, want %+v", got, want)
	}
}

func TestRunPresetLaunch(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	preset := dev.preset(t, "UAT", map[string]any{"mode": "ui_headless", "files": []string{"tests/browser/availability.spec.ts"}, "tags": []string{"@uat"}, "retries": 1,
		"slowMotionMs": 400, "capture": map[string]string{"trace": "on", "video": "off", "screenshots": "on_failure"}})
	path := presetsPath(dev.project) + "/" + preset.ID
	launch := func(body any) testRun {
		t.Helper()
		var run testRun
		dev.srv.Do(t, "POST", path+"/launch", dev.account.AccessToken, body).Want(t, 201, &run)
		return run
	}

	run := launch(nil)
	if run.Mode != "ui_headless" || run.SlowMotionMs != 0 || run.Retries != 1 || !slices.Equal(run.Files, preset.Files) || !slices.Equal(run.Tags, preset.Tags) ||
		run.Environment.ID != dev.id || run.RunPresetID != preset.ID || run.RunPresetName != "UAT" || run.ScheduledRunID != "" || run.LaunchedBy.ID != dev.account.ID || run.Capture != preset.Capture {
		t.Errorf("launched run = %+v", run)
	}
	// "Run & Watch Live"
	live := launch(map[string]string{"mode": "ui_live"})
	if live.Mode != "ui_live" || live.SlowMotionMs != 400 || live.RunPresetID != preset.ID {
		t.Errorf("live run = %+v", live)
	}
	dev.srv.Do(t, "POST", path+"/launch", dev.account.AccessToken, map[string]string{"mode": "exploratory"}).WantError(t, 400, "VALIDATION_FAILED")
	dev.awaitRun(t, run.ID, finished)
	dev.awaitRun(t, live.ID, finished)
	env := runnerVariables(t, stack, run.ID)
	if env["RUNNER_TRACE"] != "on" || env["RUNNER_VIDEO"] != "off" || env["RUNNER_SCREENSHOT"] != "only-on-failure" {
		t.Errorf("Playwright got %v", env)
	}
	if env := runnerVariables(t, stack, live.ID); env["RUNNER_MODE"] != "ui_live" || env["RUNNER_SLOW_MOTION"] != "400" {
		t.Errorf("Playwright got %v", env)
	}
	// A run without a preset leaves the capture to the Project.
	plain := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	if _, set := runnerVariables(t, stack, plain.ID)["RUNNER_TRACE"]; set || plain.RunPresetID != "" || plain.Capture.Trace != "project_default" {
		t.Errorf("run without a preset = %+v", plain)
	}

	count := func(want int) {
		t.Helper()
		var page struct{ Total int }
		dev.srv.Do(t, "GET", testRunsPath(dev.project)+"?runPresetId="+preset.ID, dev.account.AccessToken, nil).Want(t, 200, &page)
		if page.Total != want {
			t.Errorf("%d runs of the preset, want %d", page.Total, want)
		}
	}
	count(2)
	dev.srv.Do(t, "DELETE", path, dev.account.AccessToken, nil).Want(t, 204, nil)
	if got := dev.run(t, run.ID); got.RunPresetID != "" || got.RunPresetName != "UAT" || got.Status != "passed" {
		t.Errorf("run after its preset was deleted = %+v", got)
	}
	count(0)
}

// A preset outlives its Target Environment, but cannot be launched until it has
// another one.
func TestRunPresetWithoutEnvironment(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	preset := dev.preset(t, "Smoke", nil)
	path := presetsPath(tr.project) + "/" + preset.ID
	tr.srv.Do(t, "DELETE", environmentsPath(tr.project)+"/"+dev.id, tr.account.AccessToken, nil).Want(t, 204, nil)
	var got runPreset
	tr.srv.Do(t, "GET", path, tr.account.AccessToken, nil).Want(t, 200, &got)
	if got.TargetEnvironmentID != "" || got.TargetEnvironmentName != "" {
		t.Errorf("environment = %q %q, want none", got.TargetEnvironmentID, got.TargetEnvironmentName)
	}
	tr.srv.Do(t, "POST", path+"/launch", tr.account.AccessToken, nil).WantError(t, 409, "RUN_PRESET_ENVIRONMENT_MISSING")
	tr.srv.Do(t, "PATCH", path, tr.account.AccessToken, map[string]string{"targetEnvironmentId": stg.id}).Want(t, 200, nil)
	tr.srv.Do(t, "POST", path+"/launch", tr.account.AccessToken, nil).Want(t, 201, nil)
}

func TestRunPresetLimit(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	for i := range 100 {
		dev.preset(t, "Preset "+strconv.Itoa(i), nil)
	}
	dev.srv.Do(t, "POST", presetsPath(dev.project), dev.account.AccessToken, map[string]string{"name": "One more", "targetEnvironmentId": dev.id, "mode": "api_only"}).
		WantError(t, 409, "RUN_PRESET_LIMIT_REACHED")
}
