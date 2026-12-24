package platform_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// People need readable results, so they see a secret that is an ordinary word.
// The model does not.
func TestAgentNeverReadsShortSecrets(t *testing.T) {
	t.Parallel()
	const file = "tests/api/admin.spec.ts"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	for key, value := range map[string]string{"QA_USER": "admin", "QA_PIN": "42"} {
		c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken, map[string]string{"key": key, "value": value}).Want(t, 201, nil)
	}
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "greets admin", File: file, Line: 42, Status: "failed", Final: true, Error: `Received: "admin", PIN 42`}),
	}})
	stack.ScriptRunner(t, fake.Script{Match: "tests/ui", Playwright: []fake.Step{{Stderr: "no page for admin"}, {Exit: 1}}})
	stack.ScriptRunner(t, fake.Script{Match: "Test it", Turn: []fake.Step{
		writeStep(file, "test()"), writeStep("tests/ui/a.spec.ts", "test()"),
		platformTool("run_playwright_api", map[string]any{"files": []string{file}}),
		platformTool("run_playwright_ui", map[string]any{"files": []string{"tests/ui/a.spec.ts"}}),
	}})
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Test it")
	said := outputs(turn)[2:]
	if turn.Status != "completed" || len(said) != 2 {
		t.Fatalf("turn = %+v", turn)
	}
	runs := c.runsOf(t, thread.ID)
	wantOutput(t, "the failed test", said[0], runs[1].ID+": failed", "FAILED tests/api/[REDACTED].spec.ts:42 greets [REDACTED]\nReceived: \"[REDACTED]\", PIN [REDACTED]")
	wantOutput(t, "the failed run", said[1], runs[0].ID+": failed", "no page for [REDACTED]")
	if results, _ := c.target().results(t, runs[1].ID, ""); len(results) != 1 || results[0].Error != `Received: "admin", PIN 42` {
		t.Errorf("results for people = %+v", results)
	}
}

// What a person types is known to be secret only after the browser had it. The
// run forgets it all the same when it ends.
func TestRunForgetsWhatWasTypedIntoIt(t *testing.T) {
	t.Parallel()
	const typed, session = "typed-pass-phrase", "fake-session-cookie"
	p := newTakeoverStage(t)
	p.stack.KeepSecret(typed, session)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		paint("#ff0000"), {WaitFor: "typed"},
		{Stdout: "sent " + typed + " got " + session},
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "greets " + typed, File: "tests/browser/" + typed + ".spec.ts", Line: 1, Status: "failed", Error: "cookie " + session}),
		{Stderr: "gave up on " + typed}, {Exit: 1},
	}})
	run := p.launchLive(t)
	tab := p.api.OpenPreview(t, p.path(run), p.account)
	screen := support.WatchScreen(t, tab)
	held := p.claim(t, run, p.account, tab.ViewerID)
	p.awaitControl(t, screen)
	p.stack.SignalRunner(t, "typed") // An action that is under way goes on.
	for _, key := range typed {
		send(t, screen, keyEvent(byte(key), true), keyEvent(byte(key), false))
	}
	p.awaitInput(t, "the text", contains(fake.Input{Key: 't'}, fake.Input{Key: 'h'}))
	p.release(t, run, p.account, held.TakeoverID)
	run = p.awaitRun(t, run.ID, finished)
	if run.Failure == nil || !strings.Contains(run.Failure.Detail, "gave up on [REDACTED]") {
		t.Errorf("run = %+v, %+v", run, run.Failure)
	}
	results, _ := p.results(t, run.ID, "")
	if len(results) != 1 || results[0].Title != "greets [REDACTED]" || results[0].File != "tests/browser/[REDACTED].spec.ts" || results[0].Error != "cookie [REDACTED]" {
		t.Errorf("results = %+v", results)
	}
	artifacts := p.artifacts(t, run.ID)
	if len(artifacts) != 1 || artifacts[0].Name != "run.log" {
		t.Fatalf("artifacts = %+v", artifacts)
	}
	log := p.api.Do(t, "GET", artifactPath(artifacts[0].ID, "run.log"), p.account.AccessToken, nil)
	if want := "sent [REDACTED] got [REDACTED]\ngave up on [REDACTED]\n"; string(log.Body) != want {
		t.Errorf("run.log = %q, want %q", log.Body, want)
	}
}

// Without the session of a person, nobody can say which files have it.
func TestRunKeepsNoTextsWhenTheSessionIsUnknown(t *testing.T) {
	t.Parallel()
	const session = "fake-session-cookie"
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{SessionUnknown: true, Playwright: []fake.Step{
		paint("#ff0000"), {WaitFor: "over"}, {Stdout: "got " + session},
		writeStep("report.json", session), writeStep("report/index.html", session), writeStep("report/data/shot.png", "1"),
		writeStep("test-results/a/trace.zip", session), writeStep("test-results/a/error-context.md", session), writeStep("test-results/a/state.json", session),
		writeStep("test-results/a/shot.png", "1"), writeStep("test-results/a/video.webm", "2"),
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "works", File: "tests/browser/a.spec.ts", Line: 1, Status: "passed", Final: true}),
	}})
	run := p.launchLive(t)
	tab := p.api.OpenPreview(t, p.path(run), p.account)
	held := p.claim(t, run, p.account, tab.ViewerID)
	p.awaitControl(t, support.WatchScreen(t, tab))
	p.release(t, run, p.account, held.TakeoverID)
	p.stack.SignalRunner(t, "over")
	run = p.awaitRun(t, run.ID, finished)
	if run.Status != "passed" {
		t.Errorf("run = %+v, %+v", run, run.Failure)
	}
	var stored, omitted []string
	for _, a := range p.artifacts(t, run.ID) {
		stored = append(stored, a.Name)
	}
	for _, a := range run.OmittedArtifacts {
		omitted = append(omitted, a.Name+" "+a.Reason)
	}
	slices.Sort(stored)
	slices.Sort(omitted)
	if want := []string{"test-results/a/shot.png", "test-results/a/video.webm"}; !slices.Equal(stored, want) {
		t.Errorf("stored = %q, want %q", stored, want)
	}
	if want := []string{"report.json session_unknown", "report/data/shot.png session_unknown", "report/index.html session_unknown", "run.log session_unknown",
		"test-results/a/error-context.md session_unknown", "test-results/a/state.json session_unknown", "test-results/a/trace.zip session_unknown"}; !slices.Equal(omitted, want) || run.OmittedArtifactCount != len(want) {
		t.Errorf("omitted %d = %q, want %q", run.OmittedArtifactCount, omitted, want)
	}
}

// A browser that the agent left open occupies a runner.
func TestIdleBrowserIsClosed(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_IDLE_TIMEOUT": "2s"})
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "explores", Status: "passed", Final: true}), paint("#ff0000"), view(protocol.Answer{Title: "Shop"}),
	}})
	stack.ScriptRunner(t, fake.Script{Match: "Dawdle", Turn: []fake.Step{
		explore(map[string]any{}), {WaitFor: "closed"},
		explore(steps(map[string]any{"action": "back"})), explore(map[string]any{}),
	}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Dawdle")
	c.await(t, turn, func(turn chatTurn) bool { return len(outputs(turn)) == 1 && outputs(turn)[0] != "" })
	p := previewStage{environment: c.target(), stack: stack, api: c.srv}
	run := c.runsOf(t, thread.ID)[0]

	// A person who has control uses it, whatever the agent does.
	held := p.claim(t, run, c.account, "")
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		c.srv.Do(t, "PUT", p.path(run)+"/takeover", c.account.AccessToken, map[string]string{"takeoverId": held.TakeoverID}).Want(t, 200, nil)
	}
	if got := p.run(t, run.ID); got.FinishedAt != nil {
		t.Fatalf("the browser was closed while a person had control: %+v", got)
	}
	p.release(t, run, c.account, held.TakeoverID)
	if run = p.awaitRun(t, run.ID, finished); run.Status != "passed" {
		t.Errorf("run = %+v, %+v", run, run.Failure)
	}
	stack.SignalRunner(t, "closed")
	said := outputs(c.await(t, turn, chatTurn.ended))
	if len(said) != 3 {
		t.Fatalf("answers = %q", said)
	}
	wantOutput(t, "the call after that", said[1], "The browser is closed. Nobody had used it for 2s.", "Test Run "+run.ID)
	wantOutput(t, "the one after that", said[2], "the browser is open")
}

func TestExplorationHasATranscript(t *testing.T) {
	t.Parallel()
	const secret = "explored-secret-4711"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.KeepSecret(secret)
	c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken, map[string]string{"key": "QA_PASSWORD", "value": secret}).Want(t, 201, nil)
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		paint("#ff0000"), view(protocol.Answer{Title: "Login", Snapshot: `- textbox "Password" [ref=e4]`}),
		view(protocol.Answer{Title: "Hello " + secret, Steps: []protocol.StepResult{{Locator: "getByLabel('Password')"}, {Locator: "getByLabel('Name')"}, {Error: "Timeout"}}}),
	}})
	stack.ScriptRunner(t, fake.Script{Match: "Explore", Turn: []fake.Step{
		explore(map[string]any{}),
		explore(map[string]any{"close": true, "steps": []map[string]any{
			{"action": "fill", "ref": "e4", "secret": "QA_PASSWORD"}, {"action": "fill", "ref": "e5", "text": "Ana"}, {"action": "press", "key": "Enter"},
		}}),
	}})
	thread := c.thread(t)
	c.ask(t, thread.ID, c.account, "Explore")
	run := c.runsOf(t, thread.ID)[0]
	for _, a := range c.target().artifacts(t, run.ID) {
		if a.Kind != "agent_log" {
			continue
		}
		content := string(c.srv.Do(t, "GET", artifactPath(a.ID, a.Name), c.account.AccessToken, nil).Body)
		wantOutput(t, a.Name, content, "=== Call 1", "a look at the page", "Title: Login", `- textbox "Password" [ref=e4]`,
			"=== Call 2", "1. fill e4 with the Environment Secret QA_PASSWORD", `2. fill e5 with "Ana"`, "3. press Enter",
			"1. fill getByLabel('Password'): done", "3. press: FAILED: Timeout", "Title: Hello [REDACTED]")
		if strings.Contains(content, secret) {
			t.Errorf("the transcript has the secret:\n%s", content)
		}
		return
	}
	t.Error("the run has no transcript of the agent")
}
