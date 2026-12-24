package platform_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

func explore(input map[string]any) fake.Step { return platformTool("browser_explore", input) }

func steps(list ...map[string]any) map[string]any { return map[string]any{"steps": list} }

func view(answer protocol.Answer) fake.Step { return fake.Step{Answer: &answer} }

// outputs returns what the tools of the turn answered, in order.
func outputs(turn chatTurn) []string {
	var list []string
	for _, item := range turn.Items {
		if item.Tool != nil {
			list = append(list, item.Tool.Output)
		}
	}
	return list
}

func wantOutput(t *testing.T, what, output string, want ...string) {
	t.Helper()
	for _, part := range want {
		if !strings.Contains(output, part) {
			t.Errorf("%s lacks %q:\n%s", what, part, output)
		}
	}
}

func TestAgentExploresTheTargetEnvironment(t *testing.T) {
	t.Parallel()
	const secret = "explored-secret-4711"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.KeepSecret(secret)
	for key, value := range map[string]string{"QA_PASSWORD": secret, "QA_PIN": "123"} {
		c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken,
			map[string]string{"key": key, "value": value}).Want(t, 201, nil)
	}
	const start = "https://dev.acme.test/"
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}),
		reported(protocol.Progress{Kind: "test", ID: "a", Title: "explores the Target Environment"}),
		paint("#ff0000"),
		view(protocol.Answer{URL: start, Title: "Shop", Tabs: []protocol.Tab{{URL: start}}, Snapshot: "- textbox \"Password\" [ref=e4]",
			Notes: []string{"Console error: oh\nno"}}),
		{WaitFor: "watched"},
		view(protocol.Answer{URL: start + "?p=" + secret, Title: "Hello " + secret, Tabs: []protocol.Tab{{URL: start}, {URL: start + "help"}}, Active: 1,
			Steps:    []protocol.StepResult{{Locator: "getByLabel('Password')"}, {Error: "Timeout, value is " + secret}},
			Snapshot: "- text: " + secret + "\n" + strings.Repeat("- text: long\n", 5000)}),
		view(protocol.Answer{Title: "Hello 123", Snapshot: `- textbox "PIN 123" [ref=e123]: "123"`}),
	}})
	fill := map[string]any{"action": "fill", "ref": "e4", "secret": "QA_PASSWORD"}
	stack.ScriptRunner(t, fake.Script{Match: "Explore the shop", Turn: []fake.Step{
		explore(map[string]any{}),
		explore(steps(fill, map[string]any{"action": "click", "ref": "f1e2"}, map[string]any{"action": "open", "url": "help"})),
		explore(steps(map[string]any{"action": "fill", "ref": "e4", "secret": "QA_PIN"})),
		explore(steps(map[string]any{"action": "fill", "ref": "e4", "secret": "QA_OTHER"})),
		{Text: "Seen it."},
	}})
	thread := c.thread(t)
	events := c.watch(t, thread.ID, c.account, "")
	var turn chatTurn
	c.post(t, thread.ID, c.account, "Explore the shop", map[string]any{"slowMotionMs": 500}).Want(t, http.StatusCreated, &turn)

	// The thread says what to watch.
	run := previewedRun(t, events, turn.ID, "starting")
	if live := previewedRun(t, events, turn.ID, "live"); live != run {
		t.Errorf("live is %s, starting was %s", live, run)
	}
	path := testRunsPath(c.project) + "/" + run
	screen := support.WatchScreen(t, c.srv.OpenPreview(t, path, c.account))
	screen.Await(t, "red", support.Shows(1, 1, red))
	stack.SignalRunner(t, "watched")
	support.WantClosed(t, screen.AwaitEnd(t), websocket.CloseNormalClosure, "ended")
	if ended := previewedRun(t, events, turn.ID, "ended"); ended != run {
		t.Errorf("ended is %s, starting was %s", ended, run)
	}

	turn = c.await(t, turn, chatTurn.ended)
	said := outputs(turn)
	if turn.Status != "completed" || len(said) != 4 {
		t.Fatalf("turn = %+v", turn)
	}
	wantOutput(t, "the first look", said[0], "Test Run "+run, "Page: "+start, "Title: Shop", "Note: Console error: oh no", `- textbox "Password" [ref=e4]`)
	wantOutput(t, "the second look", said[1], "1. fill getByLabel('Password'): done", "2. click f1e2: FAILED: Timeout, value is [REDACTED]",
		"The 1 steps after it were not done", "Page: "+start+"?p=[REDACTED]", "Title: Hello [REDACTED]", "Tab 1 (shown): "+start+"help", "- text: [REDACTED]", "only the first 30000 of 65019 bytes")
	wantOutput(t, "a short secret", said[2], "1. fill e4: done", "Hello [REDACTED]", `- textbox "PIN [REDACTED]" [ref=e123]: "[REDACTED]"`)
	wantOutput(t, "an unknown secret", said[3], "steps.0: the Target Environment has no Environment Secret QA_OTHER")
	if len(said[1]) > 40_000 {
		t.Errorf("the agent got %d bytes", len(said[1]))
	}

	commands, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"])
	want := []protocol.Command{
		{ID: 1, Steps: []protocol.Step{{Action: "open", URL: start}}},
		{ID: 2, Steps: []protocol.Step{{Action: "fill", Ref: "e4", Secret: "QA_PASSWORD"}, {Action: "click", Ref: "f1e2"}, {Action: "open", URL: start + "help"}}},
		{ID: 3, Steps: []protocol.Step{{Action: "fill", Ref: "e4", Secret: "QA_PIN"}}},
		{ID: 4, Close: true}, // The agent forgot to.
	}
	if err != nil || !reflect.DeepEqual(commands, want) {
		t.Errorf("commands = %+v, %v, want %+v", commands, err, want)
	}
	requests := stack.RunnerRequests(t)
	i := slices.IndexFunc(requests, func(r fake.Request) bool { return r.Labels["test_run"] == run })
	if env := requests[i].Env; env["RUNNER_MODE"] != "exploratory" || env["RUNNER_SLOW_MOTION"] != "500" || env["QA_PASSWORD"] != secret {
		t.Errorf("environment = %v", env)
	}
	runs := c.runsOf(t, thread.ID)
	if len(runs) != 1 || runs[0].ID != run || runs[0].Mode != "exploratory" || runs[0].Preview != "ended" || runs[0].FinishedAt == nil {
		t.Errorf("runs of the thread = %+v", runs)
	}
	c.wantNothingLeft(t, thread.ID)
}

// previewedRun reads the events of a thread up to the next preview event,
// requires its state and returns its Test Run.
func previewedRun(t *testing.T, events *viewer, turn, state string) string {
	t.Helper()
	for {
		event, ok := events.next()
		if !ok {
			t.Fatalf("the stream ended without a preview that is %s", state)
		}
		if event.Type != "preview" {
			continue
		}
		var data struct{ TurnID, TestRunID, State string }
		if err := json.Unmarshal([]byte(event.Data), &data); err != nil || data.TurnID != turn || data.State != state {
			t.Fatalf("event = %+v, %v, want %s", event, err, state)
		}
		return data.TestRunID
	}
}

func TestExploringRefusesWhatIsNotABrowserStep(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	cases := []struct {
		input map[string]any
		want  string
	}{
		{map[string]any{"close": true}, "No browser is open"},
		{map[string]any{"script": "process.exit()"}, "unknown field"},
		{steps(map[string]any{"action": "evaluate"}), "steps.0: unknown action"},
		{steps(map[string]any{"action": "click"}), "steps.0: ref is missing"},
		{steps(map[string]any{"action": "click", "ref": "css=body"}), "steps.0: ref must be"},
		{steps(map[string]any{"action": "fill", "ref": "e1"}), "either text or secret"},
		{steps(map[string]any{"action": "fill", "ref": "e1", "text": "x", "secret": "QA_PASSWORD"}), "either text or secret"},
		{steps(map[string]any{"action": "wait", "secret": "QA_PASSWORD"}), "only for fill"},
		{steps(map[string]any{"action": "wait", "milliseconds": 600_000}), "milliseconds must be"},
		{steps(map[string]any{"action": "open", "url": "https://evil.example/?code=x"}), "must be in the Target Environment"},
		{steps(map[string]any{"action": "open", "url": "//evil.example"}), "must be in the Target Environment"},
		{steps(map[string]any{"action": "open", "url": "file:///etc/passwd"}), "must be in the Target Environment"},
		{steps(map[string]any{"action": "open", "url": "https://user:pass@dev.acme.test/"}), "must be in the Target Environment"},
		{map[string]any{"slowMotionMs": -1}, "slowMotionMs"},
		{steps(slices.Repeat([]map[string]any{{"action": "back"}}, 21)...), "at most 20"},
	}
	var script []fake.Step
	for _, c := range cases {
		script = append(script, explore(c.input))
	}
	stack.ScriptRunner(t, fake.Script{Match: "Break out", Turn: script})
	thread := c.thread(t)
	said := outputs(c.ask(t, thread.ID, c.account, "Break out"))
	if len(said) != len(cases) {
		t.Fatalf("%d answers, want %d", len(said), len(cases))
	}
	for i, output := range said {
		if !strings.Contains(output, cases[i].want) {
			t.Errorf("%v: %q, want %q", cases[i].input, output, cases[i].want)
		}
	}
	if runs := c.runsOf(t, thread.ID); len(runs) != 0 {
		t.Errorf("runs = %+v, want none", runs)
	}
}

// With one runner for everything, the browser has the only one that the turn
// may have besides its own.
func TestOpenBrowserDoesNotBlockTestRuns(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Do both", Turn: []fake.Step{
		explore(map[string]any{}),
		platformTool("run_playwright_api", map[string]any{}),
		explore(map[string]any{"close": true}),
		platformTool("run_playwright_api", map[string]any{}),
		explore(steps(map[string]any{"action": "open", "url": "/other"})),
	}})
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Do both")
	said := outputs(turn)
	if turn.Status != "completed" || len(said) != 5 {
		t.Fatalf("turn = %+v", turn)
	}
	wantOutput(t, "opening", said[0], "the browser is open")
	wantOutput(t, "a run next to the browser", said[1], "A browser is open. Close it first")
	wantOutput(t, "closing", said[2], "The browser is closed.", ": passed after")
	wantOutput(t, "a run after the browser", said[3], ": passed after")
	wantOutput(t, "opening again", said[4], "the browser is open")
	if runs := c.runsOf(t, thread.ID); len(runs) != 3 || slices.ContainsFunc(runs, func(r testRun) bool { return r.Status != "passed" }) {
		t.Errorf("runs = %+v, want 3 that passed", runs)
	}
	c.wantNothingLeft(t, thread.ID)
}

func TestExploringStopsWithTheTurnOrTheRun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Wait", Turn: []fake.Step{explore(map[string]any{}), {Hang: fake.HangUntilCancelled}}})
	stack.ScriptRunner(t, fake.Script{Match: "Go on", Turn: []fake.Step{explore(map[string]any{}), {WaitFor: "run cancelled"}, explore(map[string]any{}), explore(map[string]any{})}})
	thread := c.thread(t)

	turn := c.send(t, thread.ID, c.account, "Wait")
	turn = c.await(t, turn, func(turn chatTurn) bool { return len(outputs(turn)) == 1 && outputs(turn)[0] != "" })
	c.srv.Do(t, "POST", c.threads()+"/"+thread.ID+"/cancel", c.account.AccessToken, nil).Want(t, 200, nil)
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "cancelled" {
		t.Errorf("turn = %+v", turn)
	}
	if run := c.runsOf(t, thread.ID)[0]; run.Status != "cancelled" || run.Preview != "ended" {
		t.Errorf("run = %+v", run)
	}

	turn = c.send(t, thread.ID, c.account, "Go on")
	c.await(t, turn, func(turn chatTurn) bool { return len(outputs(turn)) == 1 && outputs(turn)[0] != "" })
	path := testRunsPath(c.project) + "/" + c.runsOf(t, thread.ID)[0].ID
	c.srv.Do(t, "POST", path+"/cancel", c.account.AccessToken, nil).Want(t, 200, nil)
	for finished := false; !finished; {
		var run testRun
		c.srv.Do(t, "GET", path, c.account.AccessToken, nil).Want(t, 200, &run)
		finished = run.FinishedAt != nil
	}
	stack.SignalRunner(t, "run cancelled")
	said := outputs(c.await(t, turn, chatTurn.ended))
	if len(said) != 3 {
		t.Fatalf("answers = %q", said)
	}
	wantOutput(t, "the call after the end", said[1], "The browser is closed.", "cancelled", "CANCELLED")
	wantOutput(t, "the one after that", said[2], "the browser is open")
	c.wantNothingLeft(t, thread.ID)
}
