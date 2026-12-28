package platform_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type usageTotals struct {
	Turns, UnreportedTurns, InputTokens, OutputTokens, CacheCreationTokens, CacheReadTokens, TotalTokens, ModelCalls, UnknownCostTurns int
	Cost                                                                                                                               *struct{ Usd float64 }
	DurationMs                                                                                                                         float64
}

type usageReport struct {
	Items []struct {
		ID, Name, ProjectID string
		Deleted             bool
		Totals              usageTotals
	}
	Totals usageTotals
	Total  int
}

func usage(t *testing.T, srv *support.Server, by support.Account, query url.Values) usageReport {
	t.Helper()
	var report usageReport
	srv.Do(t, "GET", "/api/v1/usage?"+query.Encode(), by.AccessToken, nil).Want(t, 200, &report)
	return report
}

// near tells whether a cost is usd but for rounding.
func (u usageTotals) near(usd float64) bool {
	return u.Cost != nil && u.Cost.Usd > usd-1e-9 && u.Cost.Usd < usd+1e-9
}

func TestUsageOutlivesWhatItIsAbout(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	c := newChatStage(t, stack, srv)
	other := c
	other.project = createProject(t, srv, c.account, "other")
	other.environment = createEnvironment(t, srv, other.account, other.project, environmentInput("dev")).ID
	admin, colleague := srv.SignIn(t, biz.RoleAdmin), c.member(t, srv.NewAccount(t, biz.RoleQAEngineer))

	stack.ScriptRunner(t, fake.Script{Match: "With cache", Turn: []fake.Step{{Text: "Reading"}, {WaitFor: "time-passed"}, {Result: map[string]any{"num_turns": 3,
		"usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "cache_creation_input_tokens": 1000, "cache_read_input_tokens": 2_000_000_000}}}}})
	stack.ScriptRunner(t, fake.Script{Match: "Without a price", Turn: []fake.Step{{Result: map[string]any{"subtype": "error_max_turns", "is_error": true,
		"modelUsage": map[string]any{"claude-sonnet": map[string]any{"costBasis": "unknown"}}}}}})
	stack.ScriptRunner(t, fake.Script{Match: "Break", Turn: []fake.Step{{Crash: true}}})

	thread := c.thread(t)
	// Fake turns can end within a millisecond, which counts as none.
	timed := c.send(t, thread.ID, c.account, "With cache")
	c.await(t, timed, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	time.Sleep(5 * time.Millisecond)
	stack.SignalRunner(t, "time-passed")
	c.await(t, timed, chatTurn.ended)
	first := c.await(t, c.sendAs(t, thread.ID, colleague, "Plain", nil), chatTurn.ended)
	between := time.Now()
	c.await(t, c.sendAs(t, thread.ID, colleague, "Without a price", nil), chatTurn.ended)
	lonely := other.thread(t)
	other.ask(t, lonely.ID, c.account, "Break")

	report := usage(t, srv, c.account, nil)
	// The fake agent uses 100 and 20 tokens for 0.01 USD by default.
	want := usageTotals{Turns: 4, UnreportedTurns: 1, InputTokens: 210, OutputTokens: 45, CacheCreationTokens: 1000, CacheReadTokens: 2_000_000_000,
		TotalTokens: 2_000_001_255, ModelCalls: 5, UnknownCostTurns: 2}
	got := report.Totals
	if !got.near(0.02) || got.DurationMs <= 0 {
		t.Errorf("cost %+v in %vms, want 0.02 USD and a duration", got.Cost, got.DurationMs)
	}
	if got.Cost, got.DurationMs = nil, 0; got != want {
		t.Errorf("totals = %+v, want %+v", got, want)
	}
	if len(report.Items) != 2 || report.Total != 2 || report.Items[0].ID != c.project.ID || report.Items[0].Name != c.project.Name || report.Items[0].Totals.Turns != 3 {
		t.Fatalf("usage by Project = %+v", report)
	}
	// Nothing is known about the crashed turn, which is not the same as zero.
	if crashed := report.Items[1].Totals; crashed.Cost != nil || crashed.Turns != 1 || crashed.UnreportedTurns != 1 {
		t.Errorf("usage of a crashed turn = %+v, want an unknown cost", crashed)
	}

	// Filters combine, and page through the groups.
	query := url.Values{"groupBy": {"user"}, "projectIds": {c.project.ID}, "from": {between.Add(-time.Hour).Format(time.RFC3339Nano)}, "to": {between.UTC().Format(time.RFC3339Nano)}}
	byUser := usage(t, srv, admin, query)
	if len(byUser.Items) != 2 || byUser.Items[0].ID != c.account.ID || byUser.Items[1].ID != colleague.ID || !byUser.Items[1].Totals.near(0.01) || byUser.Totals.Turns != 2 {
		t.Errorf("usage by user until %v = %+v, want one turn each", between, byUser)
	}
	query.Set("limit", "1")
	query.Set("page", "2")
	if page := usage(t, srv, admin, query); len(page.Items) != 1 || page.Items[0].ID != colleague.ID || page.Total != 2 || page.Totals.Turns != 2 {
		t.Errorf("second page = %+v", page)
	}
	for name, value := range map[string]string{"groupBy": "model", "from": "yesterday", "userIds": "me"} {
		srv.Do(t, "GET", "/api/v1/usage?"+url.Values{name: {value}}.Encode(), admin.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	}

	// A viewer sees a turn in a thread of their own, from when they had another
	// role, but not what it cost.
	viewer := c.member(t, srv.SignIn(t, biz.RoleViewer))
	srv.Share(t, other.project.ID, viewer, admin)
	var seen chatTurn
	stack.State.SetChatThreadCreator(t, thread.ID, viewer.ID)
	srv.Do(t, "GET", c.threads()+"/"+thread.ID+"/turns/"+first.ID, viewer.AccessToken, nil).Want(t, 200, &seen)
	if seen.Usage.CostUsd != 0 || seen.Usage.CostKnown || seen.Usage.InputTokens != 100 {
		t.Errorf("usage for a viewer = %+v, want tokens and no cost", seen.Usage)
	}
	stack.State.SetChatThreadCreator(t, thread.ID, c.account.ID)

	srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", "/api/v1/projects/"+c.project.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", "/api/v1/users/"+colleague.ID, admin.AccessToken, nil).Want(t, 204, nil)
	for by, id := range map[string]string{"project": c.project.ID, "user": colleague.ID} {
		report := usage(t, srv, admin, url.Values{"groupBy": {by}})
		if report.Totals.TotalTokens != want.TotalTokens || report.Totals.Turns != want.Turns {
			t.Errorf("totals by %s after the deletion = %+v", by, report.Totals)
		}
		found := false
		for _, item := range report.Items {
			if item.Deleted != (item.ID == id) || item.Deleted != (item.Name == "") {
				t.Errorf("%s %s has the name %q, deleted = %t", by, item.ID, item.Name, item.Deleted)
			}
			if item.ID == id {
				found = true
			}
		}
		if !found {
			t.Errorf("usage by %s lacks the deleted %s: %+v", by, id, report.Items)
		}
	}

	// A deleted thread is nobody's any more: its Project keeps what it used.
	report = usage(t, srv, admin, url.Values{"groupBy": {"chat_thread"}})
	if len(report.Items) != 2 || report.Items[0].ProjectID != c.project.ID || report.Items[0].Totals.Turns != 3 || report.Items[1].ProjectID != other.project.ID ||
		report.Totals.TotalTokens != want.TotalTokens {
		t.Errorf("usage by Chat Thread after the deletion = %+v, want one group per Project", report)
	}
	for _, item := range report.Items {
		if item.ID != "" || item.Name != "" || item.Deleted {
			t.Errorf("group of the threads of others = %+v", item)
		}
	}

	// It takes the permission to read Chat Threads to tell one's own apart.
	stack.State.SetChatThreadCreator(t, lonely.ID, viewer.ID)
	byThread := url.Values{"groupBy": {"chat_thread"}, "chatThreadIds": {lonely.ID}}
	if report = usage(t, srv, c.account, byThread); len(report.Items) != 0 {
		t.Errorf("usage of the thread of somebody else = %+v, want none", report)
	}
	stack.State.ReplaceGrants(t, biz.RoleViewer, "usage:read", "chat_threads:read")
	if report = usage(t, srv, viewer, byThread); len(report.Items) != 1 || report.Items[0].ID != lonely.ID {
		t.Errorf("usage of one's own thread = %+v", report)
	}
	stack.State.ReplaceGrants(t, biz.RoleViewer, "usage:read")
	if report = usage(t, srv, viewer, byThread); len(report.Items) != 0 || report.Totals.Turns != 0 {
		t.Errorf("usage by Chat Thread without chat_threads:read = %+v, want none", report)
	}
}

// The turn of a deleted Project is stopped, and its usage kept.
func TestUsageOfATurnThatIsDeletedWhileItRuns(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Keep going", Turn: []fake.Step{{Text: "Working"}, {Hang: fake.HangUntilCancelled}}})
	turn := c.send(t, c.thread(t).ID, c.account, "Keep going")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	c.srv.Do(t, "DELETE", "/api/v1/projects/"+c.project.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	// Nobody is a member of a Project that is gone.
	if report := usage(t, c.srv, c.account, nil); len(report.Items) != 0 {
		t.Errorf("usage for the former owner = %+v, want none", report)
	}
	admin := c.srv.SignIn(t, biz.RoleAdmin)
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		report := usage(t, c.srv, admin, url.Values{"projectIds": {c.project.ID}})
		if len(report.Items) == 1 {
			if totals := report.Items[0].Totals; totals.Turns != 1 || totals.TotalTokens != 120 || !totals.near(0.01) || totals.DurationMs <= 0 {
				t.Errorf("usage = %+v, want that of the answer that was cut off", totals)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no usage was recorded\n%s", strings.TrimSpace(c.srv.Logs()))
		}
	}
}

// A worker that seemed dead may still report what its turn used, after another
// one ended the turn.
func TestLateUsageReportCountsOnce(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	turn := biz.ChatTurn{ID: unknownID, ThreadID: unknownID, ProjectID: unknownID, User: biz.UserRef{ID: unknownID}, Model: "claude-sonnet"}
	for _, used := range []biz.TurnUsage{{Duration: time.Second}, {InputTokens: 7, ModelCalls: 1, Duration: 2 * time.Second}, {Duration: time.Minute}} {
		if _, err := store.FinishChatTurn(t.Context(), turn, biz.ChatTurnEnd{Status: biz.ChatTurnFailed, Usage: used, At: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	report, err := store.Usage(t.Context(), biz.UsageByUser, biz.UsageFilter{}, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := biz.UsageTotals{Turns: 1, InputTokens: 7, ModelCalls: 1, UnknownCost: 1, Duration: 2 * time.Second}
	if report.Totals != want {
		t.Errorf("totals = %+v, want %+v", report.Totals, want)
	}
}
