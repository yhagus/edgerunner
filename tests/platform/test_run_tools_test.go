package platform_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// runsOf returns the Test Runs that the agent of the thread launched, latest
// first.
func (c chatStage) runsOf(t *testing.T, thread string) []testRun {
	t.Helper()
	var page struct{ Items []testRun }
	c.srv.Do(t, "GET", testRunsPath(c.project)+"?chatThreadId="+thread, c.account.AccessToken, nil).Want(t, 200, &page)
	return page.Items
}

// awaitRunOf waits for a run of the thread that found its tests.
func (c chatStage) awaitRunOf(t *testing.T, thread string) testRun {
	t.Helper()
	for deadline := time.Now().Add(testRunTimeout); ; time.Sleep(50 * time.Millisecond) {
		if runs := c.runsOf(t, thread); len(runs) > 0 && runs[0].Counts.Total > 0 {
			return runs[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no Test Run started\n%s", c.srv.Logs())
		}
	}
}

// assetsOf returns the directory that the runner with the label sees as the
// QA Assets.
func assetsOf(t *testing.T, stack *support.Stack, label, value string) string {
	t.Helper()
	requests := stack.RunnerRequests(t)
	i := slices.IndexFunc(requests, func(r fake.Request) bool { return r.Labels[label] == value })
	if i < 0 {
		t.Fatalf("no runner with %s %s", label, value)
	}
	j := slices.IndexFunc(requests[i].Mounts, func(m fake.Mount) bool { return m.Target == protocol.AssetsDir })
	return requests[i].Mounts[j].Source
}

func platformTool(name string, input map[string]any) fake.Step {
	return fake.Step{Tool: &fake.Tool{Name: name, Input: input}}
}

func TestAgentRunsItsUncommittedTestSpecs(t *testing.T) {
	t.Parallel()
	const secret, file = "tool-secret-value-7", "tests/api/new.spec.ts"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.KeepSecret(secret)
	c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken,
		map[string]string{"key": "QA_PASSWORD", "value": secret}).Want(t, 201, nil)
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 2}), {WaitFor: "changed"},
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "works", File: file, Line: 1, Status: "passed", Final: true}),
		reported(protocol.Progress{Kind: "test_end", ID: "b", Title: "logs in", File: file, Line: 7, Status: "failed", Final: true, Error: "expected " + secret}),
	}})
	stack.ScriptRunner(t, fake.Script{Match: "Test the login", Turn: []fake.Step{
		writeStep(file, "test('as written')"),
		platformTool("run_playwright_api", map[string]any{"files": []string{file}, "retries": 1}),
		platformTool("run_playwright_ui", map[string]any{}),
		platformTool("run_playwright_api", map[string]any{"files": []string{"tests/api/gone.spec.ts"}}),
		platformTool("run_playwright_api", map[string]any{"files": []string{"../secrets"}}),
		platformTool("run_playwright_api", map[string]any{"tags": []string{"smoke"}}),
		platformTool("run_playwright_api", map[string]any{"command": "sh"}),
		{Text: "Done."},
	}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Test the login")

	// What happens to the files of the turn does not reach the run.
	run := c.awaitRunOf(t, thread.ID)
	written, copied := filepath.Join(assetsOf(t, stack, "chat_turn", turn.ID), file), filepath.Join(assetsOf(t, stack, "test_run", run.ID), file)
	if err := os.WriteFile(written, []byte("test('changed later')"), 0o644); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(copied); err != nil || string(content) != "test('as written')" {
		t.Errorf("the run tests %q, %v", content, err)
	}
	stack.SignalRunner(t, "changed")

	turn = c.await(t, turn, chatTurn.ended)
	if turn.Status != "completed" || len(turn.Items) != 8 {
		t.Fatalf("turn = %+v", turn)
	}
	calls := turn.Items[1:] // The first one wrote the Test Spec.
	answer := calls[0].Tool
	for _, want := range []string{run.ID + ": failed", "2 tests: 1 passed, 1 failed", "TESTS_FAILED", "FAILED " + file + ":7 logs in\nexpected [REDACTED]"} {
		if !strings.Contains(answer.Output, want) {
			t.Errorf("answer lacks %q:\n%s", want, answer.Output)
		}
	}
	for i, want := range []string{"passed after", "TEST_SPEC_NOT_FOUND", "files.0", "tags", "unknown field"} {
		if tool := calls[i+1].Tool; !strings.Contains(tool.Output, want) {
			t.Errorf("call %d = %+v, want %q", i+2, tool, want)
		}
	}

	runs := c.runsOf(t, thread.ID)
	if len(runs) != 3 || runs[2].ID != run.ID || runs[1].Mode != "ui_headless" {
		t.Fatalf("runs of the thread = %+v, want 3", runs)
	}
	if run = runs[2]; run.Status != "failed" || run.Mode != "api_only" || run.AssetsCommit != "" || run.LaunchedBy == nil || run.LaunchedBy.UserID != c.account.ID {
		t.Errorf("run = %+v", run)
	}
	for _, request := range stack.RunnerRequests(t) {
		if isRun := request.Labels["test_run"] != ""; (request.Env["QA_PASSWORD"] == secret) != isRun {
			t.Errorf("runner %v has the Environment Secret: %t", request.Labels, !isRun)
		}
	}
	c.wantNothingLeft(t, thread.ID)

	// The history of the runs survives the conversation.
	c.srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	var kept testRun
	c.srv.Do(t, "GET", testRunsPath(c.project)+"/"+run.ID, c.account.AccessToken, nil).Want(t, 200, &kept)
	if kept.Status != "failed" || kept.ChatThreadID != "" {
		t.Errorf("run after its thread was deleted = %+v", kept)
	}
}

func TestCancelledTurnCancelsItsTestRun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {Hang: fake.HangForever}}})
	stack.ScriptRunner(t, fake.Script{Match: "Wait", Turn: []fake.Step{platformTool("run_playwright_ui", map[string]any{})}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Wait")
	run := c.awaitRunOf(t, thread.ID)
	c.srv.Do(t, "POST", c.threads()+"/"+thread.ID+"/cancel", c.account.AccessToken, nil).Want(t, 200, nil)
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "cancelled" {
		t.Errorf("turn = %+v", turn)
	}
	if run = c.runsOf(t, thread.ID)[0]; run.Status != "cancelled" || run.failureCode() != "CANCELLED" {
		t.Errorf("run = %+v with %+v", run, run.Failure)
	}
	c.wantNothingLeft(t, thread.ID)
}

// A role may allow prompts and not Test Runs.
func TestAgentNeedsThePermissionToRunTests(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Try", Turn: []fake.Step{platformTool("run_playwright_api", map[string]any{})}})
	grants := slices.DeleteFunc(slices.Clone(biz.SystemRoles()[1].Permissions), func(p string) bool { return p == "test_runs:create" })
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, grants...)
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Try")
	if len(turn.Items) != 1 || !strings.Contains(turn.Items[0].Tool.Output, "may not start Test Runs") {
		t.Errorf("turn = %+v", turn)
	}
	if runs := c.runsOf(t, thread.ID); len(runs) != 0 {
		t.Errorf("runs = %+v, want none", runs)
	}
}
