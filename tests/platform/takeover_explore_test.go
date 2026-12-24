package platform_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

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
		{WaitFor: "slow page"}, view(protocol.Answer{Title: "Paid"}), view(protocol.Answer{Title: "Paid, seen again"}),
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
	for commands := 0; commands < 4; time.Sleep(20 * time.Millisecond) {
		list, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"])
		if err != nil {
			t.Fatal(err)
		}
		commands = len(list)
		if commands == 3 {
			break
		}
	}
	time.Sleep(200 * time.Millisecond) // The third call has begun, and waits for the slow page.
	held = p.claim(t, run, c.account, "")
	awaitTakeover(t, events, "pausing", "")
	stack.SignalRunner(t, "slow page")
	awaitTakeover(t, events, "paused", "")
	p.release(t, run, c.account, held.TakeoverID)
	awaitTakeover(t, events, "running", "released")
	answers = said(6)
	wantOutput(t, "the call that was interrupted", answers[3], "A person used the browser during these steps", "Title: Paid")
	wantOutput(t, "the call that would close", answers[4], "none of your steps was done", "Title: Paid, seen again", "the browser is open")
	wantOutput(t, "closing", answers[5], "The browser is closed.")

	turn = c.await(t, turn, chatTurn.ended)
	commands, err := fake.ReadCommands(stack.Env["RUNNER_FAKE_DIR"])
	if err != nil || len(commands) != 7 || len(commands[1].Steps) != 0 || len(commands[2].Steps) != 1 || len(commands[4].Steps) != 0 || !commands[6].Close {
		t.Errorf("commands = %+v, %v", commands, err)
	}
	if ended := c.runsOf(t, thread.ID)[0]; turn.Status != "completed" || ended.PausedMs < 500 {
		t.Errorf("turn = %+v, run = %+v", turn, ended)
	}
	c.srv.Do(t, "GET", testRunsPath(c.project)+"/"+run.ID+"/takeover", c.account.AccessToken, nil).Want(t, http.StatusOK, nil)
}
