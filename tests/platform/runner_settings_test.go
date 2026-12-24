package platform_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

const runnerSettingsPath = "/api/v1/runner-settings"

// runnerSettings are the guardrails as the API returns them.
type runnerSettings struct {
	MaxConcurrent, TurnTimeoutSeconds, RunTimeoutSeconds, IdleTimeoutSeconds, MaxPromptTurns int
	MaxPromptBudgetUsd                                                                       float64
	UpdatedAt                                                                                *time.Time
}

// guard changes guardrails as an administrator.
func guard(t *testing.T, srv *support.Server, changes map[string]any) runnerSettings {
	t.Helper()
	var updated runnerSettings
	srv.Do(t, "PATCH", runnerSettingsPath, srv.SignIn(t, biz.RoleAdmin).AccessToken, changes).Want(t, 200, &updated)
	return updated
}

func (c chatStage) target() environment { return environment{tracker: c.tracker, id: c.environment} }

func (turn chatTurn) waits() bool {
	return turn.Status == "queued" && turn.WaitingForRunnerSince != nil
}
func (r testRun) waits() bool { return r.Status == "queued" && r.WaitingForRunnerSince != nil }

func TestAdministratorsSetTheGuardrails(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_TURN_TIMEOUT": "20m", "RUNNER_MAX_PROMPT_BUDGET_USD": "2.5"})
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	read := func(srv *support.Server) runnerSettings {
		t.Helper()
		var settings runnerSettings
		srv.Do(t, "GET", runnerSettingsPath, engineer.AccessToken, nil).Want(t, 200, &settings)
		return settings
	}
	want := runnerSettings{MaxConcurrent: 2, TurnTimeoutSeconds: 1200, RunTimeoutSeconds: 1800, IdleTimeoutSeconds: 600, MaxPromptTurns: 50, MaxPromptBudgetUsd: 2.5}
	if got := read(srv); got != want {
		t.Errorf("settings before a change = %+v, want the configuration %+v", got, want)
	}

	srv.Do(t, "PATCH", runnerSettingsPath, engineer.AccessToken, map[string]any{"maxConcurrent": 9}).WantError(t, 403, "AUTH_FORBIDDEN")
	admin := srv.SignIn(t, biz.RoleAdmin)
	for field, value := range map[string]any{"maxConcurrent": 0, "turnTimeoutSeconds": 28801, "runTimeoutSeconds": 0, "idleTimeoutSeconds": 28801,
		"maxPromptTurns": 1001, "maxPromptBudgetUsd": -1} {
		srv.Do(t, "PATCH", runnerSettingsPath, admin.AccessToken, map[string]any{field: value}).WantError(t, 400, "VALIDATION_FAILED")
	}
	if got := read(srv); got != want {
		t.Errorf("settings after refused changes = %+v, want %+v", got, want)
	}

	since := support.AuditClock()
	guard(t, srv, map[string]any{"maxConcurrent": 5, "runTimeoutSeconds": 28800})
	got := guard(t, srv, map[string]any{"maxPromptBudgetUsd": 0})
	want.MaxConcurrent, want.RunTimeoutSeconds, want.MaxPromptBudgetUsd = 5, 28800, 0
	if got.UpdatedAt == nil {
		t.Error("changed settings have no updatedAt")
	}
	// Another process has them too, whatever its configuration says.
	stack.Env["RUNNER_MAX_CONCURRENT"] = "77"
	got = read(stack.Start(t, "api"))
	if got.UpdatedAt = nil; got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
	events := slices.DeleteFunc(stack.State.AuditEvents(t, since), func(e support.AuditEvent) bool { return e.Action != "runner_settings.update" })
	if len(events) != 2 || events[0].Outcome != "success" || events[0].Actor != admin.ID || !strings.Contains(events[0].Details, `"max_concurrent": 5`) {
		t.Errorf("audit events = %+v", events)
	}
}

// Turns and Test Runs of two workers share one slot.
func TestExcessWorkWaitsForARunner(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1", "RUNNER_RUN_TIMEOUT": "3s"})
	c := newChatStage(t, stack, stack.Start(t))
	stack.Start(t, "worker")
	stack.ScriptRunner(t, fake.Script{Match: "Occupy", Turn: []fake.Step{{Text: "Busy"}, {WaitFor: "free"}}})
	first, second := c.thread(t), c.thread(t)
	busy := c.send(t, first.ID, c.account, "Occupy it")
	busy = c.await(t, busy, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	if busy.WaitingForRunnerSince != nil {
		t.Errorf("the first turn waited since %v", busy.WaitingForRunnerSince)
	}

	run := c.target().launch(t, nil)
	c.target().awaitRun(t, run.ID, testRun.waits)
	watching := c.target().watchRun(t, stack, c.account, run.ID)
	if e := watching.take(t, 1)[0]; e.Type != "waiting_for_runner" || !strings.Contains(e.Data, `"since":"`) {
		t.Errorf("first event = %+v, want waiting_for_runner", e)
	}
	stream := c.watch(t, second.ID, c.account, "")
	unwanted := c.send(t, second.ID, c.account, "Never mind")
	c.await(t, unwanted, chatTurn.waits)
	c.srv.Do(t, "POST", c.threads()+"/"+second.ID+"/cancel", c.account.AccessToken, nil).Want(t, 200, &unwanted)
	if unwanted.Status != "cancelled" || unwanted.StartedAt != nil {
		t.Errorf("cancelled turn = %+v, want it to end without a start", unwanted)
	}
	announced := slices.ContainsFunc(stream.follow(t, unwanted.ID), func(e chatEvent) bool {
		return e.kind == "turn" && e.Status == "queued" && e.WaitingForRunnerSince != nil
	})
	if !announced {
		t.Error("the stream did not say that the turn waits for a runner")
	}
	next := c.send(t, second.ID, c.account, "Then this")
	c.await(t, next, chatTurn.waits)

	time.Sleep(4 * time.Second) // Longer than the run may take once it has a runner.
	if requests := stack.RunnerRequests(t); len(requests) != 1 {
		t.Fatalf("%d runners started, want 1", len(requests))
	}
	stack.SignalRunner(t, "free")
	if run = c.target().awaitRun(t, run.ID, finished); run.Status != "passed" {
		t.Errorf("run = %+v with %+v, want it passed", run, run.Failure)
	}
	if next = c.await(t, next, chatTurn.ended); next.Status != "completed" {
		t.Errorf("turn = %+v, want it completed", next)
	}
	if run.StartedAt.After(*next.StartedAt) {
		t.Errorf("the run started at %v, after the turn that was sent later, %v", run.StartedAt, next.StartedAt)
	}
	c.wantNothingLeft(t, first.ID)
}

// The agent tests its work although its own turn holds the only slot and
// others wait for it.
func TestAgentRunsTestsAtTheCeiling(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Test it", Turn: []fake.Step{{Text: "Starting"}, {WaitFor: "queued"},
		platformTool("run_playwright_api", map[string]any{}), platformTool("run_playwright_ui", map[string]any{})}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Test it")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	queued := c.target().launch(t, nil)
	c.target().awaitRun(t, queued.ID, testRun.waits)
	stack.SignalRunner(t, "queued")
	turn = c.await(t, turn, chatTurn.ended)
	if turn.Status != "completed" || len(turn.Items) != 3 {
		t.Fatalf("turn = %+v", turn)
	}
	for _, item := range turn.Items[1:] {
		if !strings.Contains(item.Tool.Output, "passed after") {
			t.Errorf("tool = %+v, want a run that passed", item.Tool)
		}
	}
	queued = c.target().awaitRun(t, queued.ID, finished)
	if queued.Status != "passed" || queued.StartedAt.Before(*turn.StartedAt) {
		t.Errorf("queued run = %+v", queued)
	}
}

func TestChangedGuardrailsApplyToTheNextRun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
	c := newChatStage(t, stack, stack.Start(t, "api"))
	stack.Start(t, "worker")
	stack.ScriptRunner(t, fake.Script{Match: "Before", Turn: []fake.Step{{Text: "Busy"}, {WaitFor: "free"}}})
	stack.ScriptRunner(t, fake.Script{Match: "After", Turn: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {Hang: fake.HangUntilCancelled}}})
	before := c.send(t, c.thread(t).ID, c.account, "Before")
	c.await(t, before, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	after := c.send(t, c.thread(t).ID, c.account, "After")
	c.await(t, after, chatTurn.waits)

	// The worker runs more at once than it was started for.
	guard(t, c.srv, map[string]any{"maxConcurrent": 3, "turnTimeoutSeconds": 2, "runTimeoutSeconds": 2, "maxPromptTurns": 7, "maxPromptBudgetUsd": 1.5})
	run := c.target().launch(t, nil)
	if after = c.await(t, after, chatTurn.ended); after.Status != "timed_out" {
		t.Errorf("turn after the change = %+v, want it timed out", after)
	}
	if run = c.target().awaitRun(t, run.ID, finished); run.Status != "timed_out" {
		t.Errorf("run after the change = %+v, want it timed out", run)
	}
	stack.SignalRunner(t, "free")
	if before = c.await(t, before, chatTurn.ended); before.Status != "completed" {
		t.Errorf("turn from before the change = %+v, want it to keep its timeout", before)
	}
	for _, request := range stack.RunnerRequests(t) {
		if request.Program != fake.ProgramClaude {
			continue
		}
		args, limits := strings.Join(request.Args, " "), "--max-turns 50"
		if request.Labels["chat_turn"] == after.ID {
			limits = "--max-turns 7 --max-budget-usd 1.5"
		}
		if !strings.Contains(args, limits) || strings.Contains(args, "budget") != strings.Contains(limits, "budget") {
			t.Errorf("arguments = %s, want %s", args, limits)
		}
	}
}
