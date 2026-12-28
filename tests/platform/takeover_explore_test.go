package platform_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// A person signs in while an agent explores. The agent waits, and looks again
// before it does anything.
func TestAgentWaitsWhileAPersonHasControl(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		paint("#ff0000"),
		view(protocol.Answer{Title: "Login"}), {WaitFor: "signed in"}, view(protocol.Answer{Title: "Shop"}), view(protocol.Answer{Title: "Cart"}),
		{WaitFor: "slow page"},
		view(protocol.Answer{Title: "Card 4111", Snapshot: "card-4111-1111", Notes: []string{"card-4111-1111 is short"},
			Steps: []protocol.StepResult{{Error: "card-4111-1111 is in the way", Locator: "getByText('card-4111-1111')"}}}),
		view(protocol.Answer{Title: "Paid", Notes: []string{"GET /check?card=card-41 answered 400"}}), view(protocol.Answer{Title: "Paid, seen again"}),
	}})
	click := func(ref string) fake.Step {
		return explore(steps(map[string]any{"action": "click", "ref": ref}))
	}
	closing := steps(map[string]any{"action": "click", "ref": "e5"})
	closing["close"] = true
	stack.ScriptRunner(t, fake.Script{Match: "Buy", Turn: []fake.Step{
		explore(map[string]any{}), {WaitFor: "claimed"}, click("e1"), click("e2"), click("e3"), explore(closing), explore(map[string]any{"close": true}),
	}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Buy")
	said := func(n int) []string {
		t.Helper()
		var list []string
		c.await(t, turn, func(turn chatTurn) bool {
			list = nil
			for _, output := range outputs(turn) {
				if output != "" {
					list = append(list, output)
				}
			}
			return len(list) >= n
		})
		return list
	}
	said(1)
	run := c.runsOf(t, thread.ID)[0]
	p := previewStage{environment: c.target(), stack: stack, api: c.srv}
	events := p.watchRun(t, stack, c.account, run.ID)

	held := p.claim(t, run, c.account, "")
	awaitTakeover(t, events, "paused", "") // The agent does nothing right now.
	stack.SignalRunner(t, "claimed")
	stack.SignalRunner(t, "signed in")
	time.Sleep(500 * time.Millisecond)
	if commands, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"]); err != nil || len(commands) != 1 {
		t.Errorf("commands during the takeover = %+v, %v", commands, err)
	}
	p.release(t, run, c.account, held.TakeoverID)
	awaitTakeover(t, events, "running", "released")
	answers := said(3)
	wantOutput(t, "the call that waited", answers[1], "A person used the browser since your last look, so none of your steps was done", "Title: Shop")
	wantOutput(t, "the next call", answers[2], "1. click e2: done", "Title: Cart")
	if strings.Contains(answers[2], "person") {
		t.Errorf("the agent is told again: %s", answers[2])
	}

	// Now somebody comes in the middle of a step.
	for asked := 0; asked < 4; time.Sleep(20 * time.Millisecond) { // The last one waits for the slow page.
		commands, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"])
		if err != nil {
			t.Fatal(err)
		}
		asked = len(commands)
	}
	held = p.claim(t, run, c.account, "")
	awaitTakeover(t, events, "pausing", "")
	stack.SignalRunner(t, "slow page")
	awaitTakeover(t, events, "paused", "")
	time.Sleep(500 * time.Millisecond)
	if answers = said(3); len(answers) != 3 {
		t.Errorf("the agent got an answer while the person had control: %s", answers[3])
	}
	p.release(t, run, c.account, held.TakeoverID)
	awaitTakeover(t, events, "running", "released")
	answers = said(6)
	// It gets the page after the release, and nothing from before that.
	wantOutput(t, "the call that was interrupted", answers[3], "A person used the browser during these steps", "Title: Paid", "1. click e3: FAILED: The error is not shown")
	if strings.Contains(answers[3], "card-") || strings.Contains(answers[3], "4111") {
		t.Errorf("the agent sees what the person did: %s", answers[3])
	}
	wantOutput(t, "the next call", answers[4], "1. click e5: done", "Title: Paid, seen again", "The browser is closed.")
	wantOutput(t, "closing again", answers[5], "No browser is open.")

	turn = c.await(t, turn, chatTurn.ended)
	commands, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"])
	if err != nil || len(commands) != 7 || len(commands[1].Steps) != 0 || len(commands[2].Steps) != 1 || len(commands[4].Steps) != 0 || len(commands[5].Steps) != 1 || !commands[6].Close {
		t.Errorf("commands = %+v, %v", commands, err)
	}
	if ended := c.runsOf(t, thread.ID)[0]; turn.Status != "completed" || ended.PausedMs < 500 {
		t.Errorf("turn = %+v, run = %+v", turn, ended)
	}
	c.srv.Do(t, "GET", testRunsPath(c.project)+"/"+run.ID+"/takeover", c.account.AccessToken, nil).Want(t, http.StatusOK, nil)
}

// The creator of a Chat Thread learns who has control of the agent's browser
// without a stream of the run. That can only be themselves, for the run is theirs.
func TestThreadTellsWhoHasControlOfTheAgentsBrowser(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	projectOwner, admin := c.account, c.member(t, c.srv.SignIn(t, biz.RoleAdmin))
	c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), view(protocol.Answer{Title: "Login"})}})
	stack.ScriptRunner(t, fake.Script{Match: "Look", Turn: []fake.Step{explore(map[string]any{}), {WaitFor: "over"}}})
	thread := c.thread(t)
	events := c.watch(t, thread.ID, c.account, "")
	var turn chatTurn
	c.post(t, thread.ID, c.account, "Look", nil).Want(t, http.StatusCreated, &turn)
	previewedRun(t, events, turn.ID, "starting")
	run := testRun{ID: previewedRun(t, events, turn.ID, "live")}
	next := func(automation, reason string) takeoverView {
		t.Helper()
		for {
			event, ok := events.next()
			if !ok {
				t.Fatalf("the stream ended without a takeover that is %s", automation)
			}
			if event.Type != "takeover" {
				continue
			}
			var got struct {
				TurnID, TestRunID string
				takeoverView
			}
			if err := json.Unmarshal([]byte(event.Data), &got); err != nil || got.TurnID != turn.ID || got.TestRunID != run.ID || got.Automation != automation || got.reason() != reason {
				t.Fatalf("event = %s, %v, want %s %s", event.Data, err, automation, reason)
			}
			return got.takeoverView
		}
	}
	p := previewStage{environment: c.target(), stack: stack, api: c.srv}
	p.wantCanControl(t, run.ID, c.account, true)
	held := p.claim(t, run, c.account, "")
	for _, observer := range []support.Account{projectOwner, admin} {
		p.wantCanControl(t, run.ID, observer, false)
		p.wantNoControl(t, run.ID, observer, held.TakeoverID, http.StatusForbidden, "AUTH_FORBIDDEN")
		p.wantReadable(t, run.ID, observer)
	}
	if view := next("paused", ""); view.Holder == nil || view.Holder.User.ID != c.account.ID {
		t.Errorf("event = %+v", view)
	}
	p.release(t, run, c.account, held.TakeoverID)
	if view := next("running", "released"); view.Holder != nil || view.Ended.User.ID != c.account.ID {
		t.Errorf("event = %+v", view)
	}
	stack.SignalRunner(t, "over")
	if ended := c.await(t, turn, chatTurn.ended); ended.Status != "completed" {
		t.Errorf("turn = %+v, want the agent to end its own run", ended)
	}
	if got := p.awaitRun(t, run.ID, finished); got.LaunchedBy == nil || got.LaunchedBy.ID != c.account.ID || got.CancelRequestedAt != nil {
		t.Errorf("run = %+v, want it to belong to who prompted the agent", got)
	}
}
