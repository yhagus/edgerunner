package platform_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// What a login left in the browser of the tests below.
const (
	sessionCookie = "s%3Asession-cookie-4711.signed"
	storedToken   = "stored-token-0815-abcdef"
	databaseToken = "database-token-1234-abcdef"
	signedInState = `{"cookies":[{"name":"sid","value":"` + sessionCookie + `","domain":"dev.acme.test","path":"/","expires":-1,"httpOnly":true,"secure":true,"sameSite":"Lax"},` +
		`{"name":"theme","value":"dark","domain":"dev.acme.test","path":"/","expires":-1,"httpOnly":false,"secure":false,"sameSite":"Lax"}],` +
		`"origins":[{"origin":"https://dev.acme.test","localStorage":[{"name":"auth","value":"{\"token\":\"` + storedToken + `\",\"language\":\"en\"}"}],` +
		`"indexedDB":[{"name":"db","version":1,"stores":[{"records":[{"value":{"refresh":"` + databaseToken + `"}}]}]}]}]}`
)

type authState struct {
	ID, TargetEnvironmentID, Label string
	Cookies, Origins               int
	CapturedBy                     *userRef
	CapturedAt                     string
}

func (e environment) authStatesPath() string {
	return environmentsPath(e.project) + "/" + e.id + "/auth-states"
}

func (e environment) authStates(t *testing.T, by support.Account) []authState {
	t.Helper()
	var states []authState
	e.srv.Do(t, "GET", e.authStatesPath(), by.AccessToken, nil).Want(t, http.StatusOK, &states)
	return states
}

func (p previewStage) save(t *testing.T, run testRun, by support.Account, body map[string]any) support.Response {
	t.Helper()
	return p.api.Do(t, "POST", p.path(run)+"/auth-states", by.AccessToken, body)
}

// createAsset adds an empty Test Spec to the QA Assets.
func (p previewStage) createAsset(t *testing.T, path string) {
	t.Helper()
	p.api.Do(t, "POST", "/api/v1/projects/"+p.project.ID+"/qa-assets/file", p.account.AccessToken, map[string]string{"path": path, "content": "//"}).Want(t, 201, nil)
}

// keepSession makes the log checks cover the session above.
func (p previewStage) keepSession() {
	p.stack.KeepSecret(sessionCookie, "session-cookie-4711", storedToken, databaseToken)
}

func TestBrowserAuthStateSignsTestRunsIn(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.keepSession()
	leak := "cookie s:session-cookie-4711.signed token " + storedToken + " database " + databaseToken
	p.stack.ScriptRunner(t, fake.Script{Match: "login.spec.ts", AuthState: json.RawMessage(signedInState), Playwright: []fake.Step{
		paint("#ff0000"), {WaitFor: "saved"}, {Stdout: leak}, {Write: &fake.File{Path: "test-results/note.txt", Content: leak + " typed-pass-phrase"}},
	}})
	p.stack.ScriptRunner(t, fake.Script{Match: "shop.spec.ts", Playwright: []fake.Step{{Stdout: leak}}})
	p.createAsset(t, "tests/browser/login.spec.ts")
	p.createAsset(t, "tests/browser/shop.spec.ts")
	run := p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live", "files": []string{"tests/browser/login.spec.ts"}}), "live")
	by := p.api.SignIn(t, biz.RoleQAEngineer)
	tab := p.api.OpenPreview(t, p.path(run), by)
	screen := support.WatchScreen(t, tab)
	held := p.claim(t, run, by, tab.ViewerID)
	p.awaitControl(t, screen)
	for _, key := range "typed-pass-phrase" {
		send(t, screen, keyEvent(byte(key), true), keyEvent(byte(key), false))
	}
	p.awaitInput(t, "the password", contains(fake.Input{Key: 'p'}, fake.Input{Key: 'e'}))

	// Only the holder can save what they signed in to.
	elsewhere := p.api.SignIn(t, biz.RoleQAEngineer)
	p.save(t, run, elsewhere, map[string]any{"label": "theirs"}).WantError(t, 409, "TAKEOVER_HELD")
	p.save(t, run, elsewhere, map[string]any{"label": "theirs", "takeoverId": held.TakeoverID}).WantError(t, 409, "TAKEOVER_LOST")
	other := p.member(t, p.api.SignIn(t, biz.RoleAdmin))
	var saved authState
	p.save(t, run, by, map[string]any{"label": "QA user", "takeoverId": held.TakeoverID}).Want(t, http.StatusCreated, &saved)
	if saved.ID == "" || saved.TargetEnvironmentID != p.id || saved.Label != "QA user" || saved.Cookies != 2 || saved.Origins != 1 || saved.CapturedBy == nil || saved.CapturedBy.ID != by.ID {
		t.Errorf("saved = %+v", saved)
	}
	p.save(t, run, by, map[string]any{"label": "QA user", "takeoverId": held.TakeoverID}).WantError(t, 409, "BROWSER_AUTH_STATE_LABEL_TAKEN")
	p.release(t, run, by, held.TakeoverID)
	// Without a takeover, any session of the Test Run Owner can save, and nobody
	// else. The ID stays.
	p.save(t, run, other, map[string]any{"label": "QA user", "replace": true}).WantError(t, 403, "AUTH_FORBIDDEN")
	var replaced authState
	p.save(t, run, elsewhere, map[string]any{"label": "QA user", "replace": true}).Want(t, http.StatusCreated, &replaced)
	if replaced.ID != saved.ID || replaced.CapturedBy.ID != by.ID || replaced.CapturedAt == saved.CapturedAt {
		t.Errorf("replaced = %+v, saved = %+v", replaced, saved)
	}
	p.stack.SignalRunner(t, "saved")
	p.awaitRun(t, run.ID, finished)

	viewerAccount := p.member(t, p.api.SignIn(t, biz.RoleViewer))
	listed := p.api.Do(t, "GET", p.authStatesPath(), viewerAccount.AccessToken, nil)
	if states := p.authStates(t, viewerAccount); len(states) != 1 || states[0].ID != saved.ID || strings.Contains(string(listed.Body), "session-cookie") {
		t.Errorf("states = %s", listed.Body)
	}
	db := p.stack.OpenDB(t)
	var ciphertext []byte
	var clear bool
	if err := db.QueryRowContext(t.Context(), `SELECT state_ciphertext, position($1::bytea IN state_ciphertext) > 0 FROM browser_auth_states`, []byte("cookie")).Scan(&ciphertext, &clear); err != nil || clear || len(ciphertext) < len(signedInState) {
		t.Errorf("stored %d bytes, readable %t, %v", len(ciphertext), clear, err)
	}

	for _, mode := range []string{"ui_headless", "ui_live", "api_only"} {
		signedIn := p.launch(t, map[string]any{"mode": mode, "authStateId": saved.ID, "files": []string{"tests/browser/shop.spec.ts"}})
		if signedIn.AuthState == nil || signedIn.AuthState.ID != saved.ID || signedIn.AuthState.Label != "QA user" {
			t.Errorf("%s run = %+v", mode, signedIn)
		}
		if signedIn = p.awaitRun(t, signedIn.ID, finished); signedIn.Status == "error" {
			t.Errorf("%s run = %+v, %+v", mode, signedIn, signedIn.Failure)
		}
		requests := p.stack.RunnerRequests(t)
		i := slices.IndexFunc(requests, func(r fake.Request) bool { return r.Labels["test_run"] == signedIn.ID })
		var got, want any
		if err := json.Unmarshal([]byte(requests[i].Files[protocol.AuthStateFile]), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(signedInState), &want); err != nil {
			t.Fatal(err)
		}
		if equal, _ := json.Marshal(got); string(equal) != mustJSON(t, want) || requests[i].Env["RUNNER_AUTH_STATE"] != "/run/runner/auth-state.json" {
			t.Errorf("%s run got %v in %v", mode, requests[i].Files, requests[i].Env)
		}
		p.wantNoSession(t, signedIn)
	}
	// Nor does the run that it was saved from show it, or what was typed.
	p.wantNoSession(t, run)
	if first := p.run(t, run.ID); first.AuthState != nil {
		t.Errorf("run without a state = %+v", first)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// wantNoSession looks for the session in the artifacts of a run.
func (p previewStage) wantNoSession(t *testing.T, run testRun) {
	t.Helper()
	var artifacts []testArtifact
	p.api.Do(t, "GET", p.path(run)+"/artifacts", p.account.AccessToken, nil).Want(t, 200, &artifacts)
	if len(artifacts) == 0 {
		t.Error("no artifacts")
	}
	for _, a := range artifacts {
		content := string(p.api.Do(t, "GET", "/api/v1/artifacts/"+a.ID+"/files/"+a.Name, p.account.AccessToken, nil).Body)
		if !strings.Contains(content, "[REDACTED]") {
			t.Errorf("%s = %s", a.Name, content)
		}
		for _, secret := range []string{"session-cookie-4711", storedToken, databaseToken, "typed-pass-phrase"} {
			if strings.Contains(content, secret) {
				t.Errorf("%s contains %s", a.Name, secret)
			}
		}
	}
}

func TestBrowserAuthStateBelongsToItsEnvironment(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{Match: "live.spec.ts", Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	p.createAsset(t, "tests/browser/live.spec.ts")
	run := p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live", "files": []string{"tests/browser/live.spec.ts"}}), "live")
	by, onlooker := p.api.SignIn(t, biz.RoleQAEngineer), p.member(t, p.api.SignIn(t, biz.RoleViewer))
	for _, body := range []map[string]any{{"label": ""}, {"label": " x"}, {"label": strings.Repeat("x", 101)}, {"label": "a\nb"}, {}} {
		p.save(t, run, by, body).WantError(t, 400, "VALIDATION_FAILED")
	}
	p.save(t, run, onlooker, map[string]any{"label": "mine"}).WantError(t, 403, "AUTH_FORBIDDEN")
	var b, a authState
	p.save(t, run, by, map[string]any{"label": "b"}).Want(t, 201, &b)
	p.save(t, run, by, map[string]any{"label": "a user"}).Want(t, 201, &a)
	if states := p.authStates(t, onlooker); len(states) != 2 || states[0].Label != "a user" || states[1].Label != "b" {
		t.Errorf("states = %+v", states)
	}

	staging := p.tracker.environment(t, "stg")
	if states := staging.authStates(t, by); len(states) != 0 {
		t.Errorf("states of another environment = %+v", states)
	}
	launch := func(e environment, id string) support.Response {
		return e.srv.Do(t, "POST", testRunsPath(e.project), by.AccessToken, map[string]any{"targetEnvironmentId": e.id, "mode": "api_only", "authStateId": id})
	}
	for _, res := range []support.Response{launch(staging, a.ID), launch(p.environment, uuid.NewString()), launch(p.environment, "nonsense")} {
		res.WantError(t, 400, "VALIDATION_FAILED")
		if !strings.Contains(string(res.Body), `"authStateId"`) {
			t.Errorf("problem = %s", res.Body)
		}
	}
	elsewhere := createProject(t, p.api, p.account, "elsewhere")
	p.api.Do(t, "GET", environmentsPath(elsewhere)+"/"+p.id+"/auth-states", by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.api.Do(t, "DELETE", environmentsPath(elsewhere)+"/"+p.id+"/auth-states/"+a.ID, by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.api.Do(t, "DELETE", staging.authStatesPath()+"/"+a.ID, by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.api.Do(t, "DELETE", p.authStatesPath()+"/"+a.ID, onlooker.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	// A run does not silently go without the state it was launched with.
	p.worker.Stop(t)
	var waiting testRun
	launch(p.environment, a.ID).Want(t, 201, &waiting)
	p.api.Do(t, "DELETE", p.authStatesPath()+"/"+a.ID, by.AccessToken, nil).Want(t, 204, nil)
	p.api.Do(t, "DELETE", p.authStatesPath()+"/"+a.ID, by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.stack.Start(t, "worker")
	waiting = p.awaitRun(t, waiting.ID, finished)
	if waiting.Status != "error" || waiting.failureCode() != "BROWSER_AUTH_STATE_DELETED" || waiting.AuthState == nil || waiting.AuthState.ID != "" || waiting.AuthState.Label != "a user" {
		t.Errorf("run = %+v, %+v", waiting, waiting.Failure)
	}

	p.api.Do(t, "DELETE", environmentsPath(p.project)+"/"+p.id, p.account.AccessToken, nil).Want(t, 204, nil)
	var left int
	if err := p.stack.OpenDB(t).QueryRowContext(t.Context(), "SELECT count(*) FROM browser_auth_states").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d states outlive their environment, %v", left, err)
	}
}

func TestBrowserAuthStateNeedsASession(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	long, err := json.Marshal(map[string]any{"cookies": []any{}, "origins": []any{map[string]any{"origin": "https://dev.acme.test",
		"localStorage": []any{map[string]string{"name": "cache", "value": strings.Repeat("x", protocol.MaxAuthState)}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for spec, c := range map[string]struct{ state, code string }{
		"closed.spec.ts": {"null", "BROWSER_NOT_OPEN"},
		"empty.spec.ts":  {`{"cookies":[],"origins":[]}`, "BROWSER_AUTH_STATE_EMPTY"},
		"large.spec.ts":  {string(long), "BROWSER_AUTH_STATE_TOO_LARGE"},
	} {
		p.stack.ScriptRunner(t, fake.Script{Match: spec, AuthState: json.RawMessage(c.state), Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
		p.createAsset(t, "tests/browser/"+spec)
		run := p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live", "files": []string{"tests/browser/" + spec}}), "live")
		p.save(t, run, p.account, map[string]any{"label": "x"}).WantError(t, 409, c.code)
		p.api.Do(t, "POST", p.path(run)+"/cancel", p.account.AccessToken, nil).Want(t, 200, nil)
		run = p.awaitRun(t, run.ID, finished)
		p.save(t, run, p.account, map[string]any{"label": "x"}).WantError(t, 409, "TEST_RUN_NOT_LIVE")
	}
	if states := p.authStates(t, p.account); len(states) != 0 {
		t.Errorf("states = %+v", states)
	}
}
