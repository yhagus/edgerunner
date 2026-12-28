package platform_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// configuration returns the request that launches the configuration of a run
// again, made from what a reader of the run sees, as Run again does.
func configuration(run testRun) map[string]any {
	body := map[string]any{"targetEnvironmentId": run.Environment.ID, "mode": run.Mode, "files": run.Files, "tags": run.Tags, "retries": run.Retries,
		"slowMotionMs": run.SlowMotionMs, "capture": map[string]string{"trace": run.Capture.Trace, "video": run.Capture.Video, "screenshots": run.Capture.Screenshots}}
	if run.AuthState != nil {
		body["authStateId"] = run.AuthState.ID
	}
	overrides := []branchOverride{}
	for _, ref := range run.Refs {
		if ref.Source == "override" {
			overrides = append(overrides, branchOverride{RepositoryID: ref.RepositoryID, Ref: ref.Ref})
		}
	}
	body["branchOverrides"] = overrides
	return body
}

func (e environment) rerun(t *testing.T, run testRun, by support.Account) support.Response {
	t.Helper()
	return e.srv.Do(t, "POST", testRunsPath(e.project), by.AccessToken, configuration(run))
}

// countRuns returns how many Test Runs the Project has.
func (e environment) countRuns(t *testing.T) int {
	t.Helper()
	var page struct{ Total int }
	e.srv.Do(t, "GET", testRunsPath(e.project), e.account.AccessToken, nil).Want(t, 200, &page)
	return page.Total
}

// newRerunStage is newTakeoverStage with Tracked Repositories on this machine.
func newRerunStage(t *testing.T) previewStage {
	t.Helper()
	stack := support.NewStack(t, localRemotes)
	p := previewStage{stack: stack, worker: stack.Start(t, "worker"), api: stack.Start(t, "api")}
	p.environment = newTracker(t, p.api).environment(t, "dev")
	return p
}

func TestMemberRunsTheTestsOfAColleagueAgain(t *testing.T) {
	t.Parallel()
	p := newRerunStage(t)
	p.keepSession()
	p.stack.ScriptRunner(t, fake.Script{AuthState: json.RawMessage(signedInState), Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	const file = "tests/browser/shop.spec.ts"
	p.createAsset(t, file)
	repository := p.register(t, "Shop front", support.NewRemote(t).URL, "").ID
	owner, colleague := p.account, p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))
	var state authState
	first := p.launchLive(t)
	p.save(t, first, owner, map[string]any{"label": "QA user"}).Want(t, http.StatusCreated, &state)
	p.api.Do(t, "POST", p.path(first)+"/cancel", owner.AccessToken, nil).Want(t, http.StatusOK, nil)
	p.awaitRun(t, first.ID, finished) // Two browsers at once are allowed.

	preset := p.preset(t, "Shop", map[string]any{"mode": "ui_live", "files": []string{file}, "tags": []string{"@smoke"}, "retries": 2, "slowMotionMs": 300,
		"authStateId": state.ID, "capture": map[string]string{"trace": "on_failure", "video": "off", "screenshots": "on"}})
	var source testRun
	p.api.Do(t, "POST", presetsPath(p.project)+"/"+preset.ID+"/launch", owner.AccessToken,
		map[string]any{"branchOverrides": []branchOverride{{RepositoryID: repository, Ref: "feature/shop"}}}).Want(t, http.StatusCreated, &source)
	source = p.awaitPreview(t, source, "live")

	var again testRun
	p.rerun(t, p.as(colleague).run(t, source.ID), colleague).Want(t, http.StatusCreated, &again)
	if again.ID == source.ID || again.LaunchedBy == nil || again.LaunchedBy.ID != colleague.ID || !again.CanControl {
		t.Errorf("run = %+v, want a new one that belongs to the requester", again)
	}
	if again.RunPresetID != "" || again.RunPresetName != "" || again.ChatThreadID != "" || again.AuthState == nil || again.AuthState.ID != state.ID {
		t.Errorf("run = %+v, want the same Browser Auth State and no origin", again)
	}
	if got, want := configuration(again), configuration(source); !reflect.DeepEqual(got, want) {
		t.Errorf("configuration = %v, want %v", got, want)
	}

	// Everybody controls their own run, and only that.
	again = p.awaitPreview(t, again, "live")
	p.wantCanControl(t, again.ID, colleague, true)
	p.wantCanControl(t, again.ID, owner, false)
	p.wantCanControl(t, source.ID, colleague, false)
	held := p.claim(t, source, owner, "")
	p.wantNoControl(t, again.ID, owner, held.TakeoverID, http.StatusForbidden, "AUTH_FORBIDDEN")
	p.wantNoControl(t, source.ID, colleague, held.TakeoverID, http.StatusForbidden, "AUTH_FORBIDDEN")
	if takeover := p.takeover(t, again, colleague); takeover.Holder != nil {
		t.Errorf("takeover of the new run = %+v, want none", takeover)
	}
	p.release(t, source, owner, held.TakeoverID)
	p.api.Do(t, "POST", p.path(again)+"/cancel", colleague.AccessToken, nil).Want(t, http.StatusOK, nil)
	p.awaitRun(t, again.ID, finished)
	now := p.run(t, source.ID)
	if now.Status != "running" || now.LaunchedBy.ID != owner.ID || now.RunPresetID != preset.ID || !reflect.DeepEqual(configuration(now), configuration(source)) {
		t.Errorf("source after the rerun = %+v, want it to go on as %+v", now, source)
	}
	p.api.Do(t, "POST", p.path(source)+"/cancel", owner.AccessToken, nil).Want(t, http.StatusOK, nil)
	p.awaitRun(t, source.ID, finished)
}

// A rerun is a launch: what the first launcher was allowed to use counts for
// nothing, and everything is looked up again.
func TestRerunNeedsThePermissionsOfTheRequester(t *testing.T) {
	t.Parallel()
	p := newRerunStage(t)
	p.keepSession()
	p.stack.ScriptRunner(t, fake.Script{AuthState: json.RawMessage(signedInState), Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	owner := p.account
	colleague := p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))
	repository := p.register(t, "Shop front", support.NewRemote(t).URL, "").ID
	live := p.launchLive(t)
	var state authState
	p.save(t, live, owner, map[string]any{"label": "QA user"}).Want(t, http.StatusCreated, &state)
	p.api.Do(t, "POST", p.path(live)+"/cancel", owner.AccessToken, nil).Want(t, http.StatusOK, nil)
	p.awaitRun(t, live.ID, finished)
	launch := func(fields map[string]any) testRun {
		t.Helper()
		run := p.launch(t, fields)
		p.api.Do(t, "POST", p.path(run)+"/cancel", owner.AccessToken, nil).Want(t, http.StatusOK, nil)
		return p.awaitRun(t, run.ID, finished)
	}
	signedIn := launch(map[string]any{"authStateId": state.ID})
	plain := launch(nil)
	overridden := launch(map[string]any{"branchOverrides": []branchOverride{{RepositoryID: repository, Ref: "main"}}})

	runs := p.countRuns(t)
	denied := func(what string, got support.Response, status int, code string) {
		t.Helper()
		if got.Status != status || !strings.Contains(string(got.Body), code) {
			t.Errorf("%s = %d %s, want %d %s", what, got.Status, got.Body, status, code)
		}
		if now := p.countRuns(t); now != runs {
			t.Errorf("%s left %d new runs", what, now-runs)
			runs = now
		}
	}
	denied("a viewer", p.rerun(t, plain, p.member(t, p.api.SignIn(t, biz.RoleViewer))), 403, "AUTH_FORBIDDEN")
	denied("an administrator on the outside", p.rerun(t, plain, p.api.NewAccount(t, biz.RoleAdmin)), 403, "AUTH_FORBIDDEN")
	denied("an outsider", p.rerun(t, plain, p.api.NewAccount(t, biz.RoleQAEngineer)), 404, "NOT_FOUND")

	// Without the permission to use Browser Auth States, only that is refused.
	p.stack.State.ReplaceGrants(t, biz.RoleQAEngineer, slices.DeleteFunc(slices.Clone(qaEngineerGrants), func(grant string) bool { return grant == "browser_auth_states:read" })...)
	denied("a Browser Auth State without its permission", p.rerun(t, signedIn, colleague), 403, "AUTH_FORBIDDEN")
	var allowed testRun
	p.rerun(t, plain, colleague).Want(t, http.StatusCreated, &allowed)
	p.api.Do(t, "POST", p.path(allowed)+"/cancel", colleague.AccessToken, nil).Want(t, http.StatusOK, nil)
	runs++
	p.stack.State.ReplaceGrants(t, biz.RoleQAEngineer, qaEngineerGrants...)

	// What the source used must still be there.
	p.api.Do(t, "DELETE", p.authStatesPath()+"/"+state.ID, owner.AccessToken, nil).Want(t, http.StatusNoContent, nil)
	denied("a deleted Browser Auth State", p.rerun(t, signedIn, colleague), 400, "authStateId")
	p.api.Do(t, "DELETE", p.tracker.path+"/"+repository, owner.AccessToken, nil).Want(t, http.StatusNoContent, nil)
	denied("a deleted Tracked Repository", p.rerun(t, overridden, colleague), 404, "NOT_FOUND")
	p.api.Do(t, "DELETE", environmentsPath(p.project)+"/"+p.id, owner.AccessToken, nil).Want(t, http.StatusNoContent, nil)
	denied("a deleted Target Environment", p.rerun(t, plain, colleague), 404, "NOT_FOUND")
}

// A run of the agent runs again without the agent and its conversation.
func TestRerunOfAnAgentRunLeavesTheChatThread(t *testing.T) {
	t.Parallel()
	const file = "tests/api/new.spec.ts"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "works", File: file, Line: 1, Status: "passed", Final: true}), writeStep("report.json", "{}")}})
	stack.ScriptRunner(t, fake.Script{Match: "Test it", Turn: []fake.Step{
		{Write: &fake.File{Path: file, Content: "// test\n"}}, platformTool("run_playwright_api", map[string]any{"files": []string{file}, "retries": 1}),
	}})
	thread := c.thread(t)
	c.ask(t, thread.ID, c.account, "Test it")
	source := c.runsOf(t, thread.ID)[0]
	dev, colleague := c.target(), c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))

	seen := dev.as(colleague).run(t, source.ID)
	var again testRun
	dev.rerun(t, seen, colleague).Want(t, http.StatusCreated, &again)
	again = dev.as(colleague).awaitRun(t, again.ID, finished)
	if again.Status != "passed" || again.LaunchedBy.ID != colleague.ID || again.ChatThreadID != "" || !reflect.DeepEqual(again.Files, source.Files) || again.Retries != 1 {
		t.Errorf("run = %+v, %+v", again, again.Failure)
	}
	if ofThread := c.runsOf(t, thread.ID); len(ofThread) != 1 || !reflect.DeepEqual(ofThread[0], source) {
		t.Errorf("runs of the thread = %+v, want only the unchanged %+v", ofThread, source)
	}
	// Nor can a request put it there.
	body := configuration(source)
	body["chatThreadId"] = thread.ID
	wantFieldError(t, c.srv.Do(t, "POST", testRunsPath(c.project), colleague.AccessToken, body), "chatThreadId")
}
