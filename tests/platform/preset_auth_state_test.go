package platform_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// A Run Preset that signs in must never test the product signed out because
// its Browser Auth State is gone.
func TestRunPresetSignsIn(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.keepSession()
	p.stack.ScriptRunner(t, fake.Script{Match: "live.spec.ts", AuthState: json.RawMessage(signedInState), Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	p.createAsset(t, "tests/browser/live.spec.ts")
	live := p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live", "files": []string{"tests/browser/live.spec.ts"}}), "live")
	save := func(label string, replace bool) (state authState) {
		p.save(t, live, p.account, map[string]any{"label": label, "replace": replace}).Want(t, http.StatusCreated, &state)
		return state
	}
	state, path := save("QA user", false), presetsPath(p.project)
	staging := p.tracker.environment(t, "stg")
	db := p.stack.OpenDB(t)
	number, err := strconv.Atoi(p.stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	queue := data.NewTestRunQueue(p.stack.Env["REDIS_ADDR"], number)
	t.Cleanup(func() { queue.Close() })
	dispatcher, store := newDispatcher(t, p.stack, queue, nil)
	dispatcher.Presets.Runs.AuthStates.Repo = store

	preset := p.preset(t, "Nightly", map[string]any{"authStateId": state.ID})
	if preset.AuthState == nil || preset.AuthState.ID != state.ID || preset.AuthState.Label != "QA user" {
		t.Errorf("preset = %+v", preset)
	}
	change := func(fields map[string]any) support.Response {
		return p.api.Do(t, "PATCH", path+"/"+preset.ID, p.account.AccessToken, fields)
	}
	for name, res := range map[string]support.Response{
		"unknown state": p.api.Do(t, "POST", path, p.account.AccessToken, map[string]any{"name": "x", "targetEnvironmentId": p.id, "mode": "api_only", "authStateId": uuid.NewString()}),
		"state of another environment": p.api.Do(t, "POST", path, p.account.AccessToken,
			map[string]any{"name": "x", "targetEnvironmentId": staging.id, "mode": "api_only", "authStateId": state.ID}),
		"environment without the state": change(map[string]any{"targetEnvironmentId": staging.id}),
	} {
		if res.Status != 400 || !json.Valid(res.Body) {
			t.Errorf("%s = %d %s, want 400", name, res.Status, res.Body)
		}
	}
	var got runPreset
	change(map[string]any{"retries": 1}).Want(t, 200, &got)
	if got.AuthState == nil || got.AuthState.ID != state.ID || got.TargetEnvironmentID != p.id {
		t.Errorf("preset after another change = %+v", got)
	}

	launch := func() support.Response {
		return p.api.Do(t, "POST", path+"/"+preset.ID+"/launch", p.account.AccessToken, nil)
	}
	signedIn := func(run testRun) {
		t.Helper()
		if run.AuthState == nil || run.AuthState.ID != state.ID {
			t.Errorf("run = %+v", run)
		}
		p.awaitRun(t, run.ID, finished)
		for _, request := range p.stack.RunnerRequests(t) {
			if request.Labels["test_run"] == run.ID && request.Files[protocol.AuthStateFile] == "" {
				t.Errorf("run %s started signed out", run.ID)
			}
		}
	}
	var run testRun
	launch().Want(t, 201, &run)
	signedIn(run)
	s := p.schedule(t, preset, "Every night", nil)
	due := func(outcome, reason string) scheduledRun {
		t.Helper()
		at := time.Now().Add(-time.Second).UTC().Truncate(time.Millisecond)
		makeDue(t, db, s.ID, at)
		if err := dispatcher.Dispatch(t.Context()); err != nil { // Sooner than the worker.
			t.Error(err)
		}
		done := p.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil && s.LastDue.DueAt.Equal(at) })
		if done.LastDue.Outcome != outcome || done.LastDue.Code != reason || (reason != "") != (done.LastDue.Message != "") {
			t.Errorf("last due = %+v, want %s %s", done.LastDue, outcome, reason)
		}
		return done
	}
	signedIn(p.run(t, due("launched", "").LastRun.ID))

	// Replacing a state is how a login is renewed: everything uses the new one.
	if replaced := save("QA user", true); replaced.ID != state.ID {
		t.Errorf("replaced = %+v", replaced)
	}
	signedIn(p.run(t, due("launched", "").LastRun.ID))

	// Who may not use a state cannot have a preset or a schedule do it.
	p.stack.State.ReplaceGrants(t, biz.RoleViewer, "run_presets:update", "run_presets:read", "test_runs:create", "test_runs:read", "scheduled_runs:update")
	limited := p.member(t, p.api.SignIn(t, biz.RoleViewer))
	p.api.Do(t, "POST", path+"/"+preset.ID+"/launch", limited.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "POST", testRunsPath(p.project), limited.AccessToken, map[string]any{"targetEnvironmentId": p.id, "mode": "api_only", "authStateId": state.ID}).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "PATCH", path+"/"+preset.ID, limited.AccessToken, map[string]any{"authStateId": state.ID}).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "PATCH", path+"/"+preset.ID, limited.AccessToken, map[string]any{"description": "Still possible"}).Want(t, 200, nil)
	p.api.Do(t, "PATCH", schedulesPath(p.project)+"/"+s.ID, limited.AccessToken, map[string]any{"cron": "0 3 * * *"}).Want(t, 200, nil)
	due("failed", "OWNER_NOT_PERMITTED")
	p.api.Do(t, "PATCH", schedulesPath(p.project)+"/"+s.ID, p.account.AccessToken, map[string]any{"cron": "0 2 * * *"}).Want(t, 200, nil)

	// Without the state nothing runs, until somebody decides.
	p.api.Do(t, "DELETE", p.authStatesPath()+"/"+state.ID, p.account.AccessToken, nil).Want(t, 204, nil)
	launch().WantError(t, 409, "RUN_PRESET_AUTH_STATE_MISSING")
	before := p.scheduled(t, s.ID).LastRun.ID
	if after := due("failed", "AUTH_STATE_MISSING"); after.LastRun.ID != before || !after.Enabled {
		t.Errorf("schedule = %+v", after)
	}
	change(map[string]any{"description": "No decision"}).Want(t, 200, &got)
	if got.AuthState == nil || got.AuthState.ID != "" || got.AuthState.Label != "QA user" {
		t.Errorf("preset without its state = %+v", got)
	}
	change(map[string]any{"targetEnvironmentId": staging.id}).Want(t, 200, nil)
	launch().WantError(t, 409, "RUN_PRESET_AUTH_STATE_MISSING")
	next := save("Next user", false)
	change(map[string]any{"targetEnvironmentId": p.id, "authStateId": next.ID}).Want(t, 200, &got)
	if got.AuthState == nil || got.AuthState.ID != next.ID || got.AuthState.Label != "Next user" {
		t.Errorf("preset with another state = %+v", got)
	}
	state = next
	launch().Want(t, 201, &run)
	signedIn(run)
	change(map[string]any{"authStateId": ""}).Want(t, 200, &got)
	launch().Want(t, 201, &run)
	if got.AuthState != nil || run.AuthState != nil {
		t.Errorf("preset = %+v, run = %+v, want both without a state", got, run)
	}
	due("launched", "")
}
