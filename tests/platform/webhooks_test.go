package platform_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// localReceivers lets the servers of a stack send webhooks to a receiver in the
// test.
var localReceivers = map[string]string{"WEBHOOK_ALLOW_LOCAL_RECEIVERS": "true", "WEB_APP_URL": "https://qa.acme.test"}

// receiver records the messages it gets and answers with the given statuses in
// turn, then with 200.
type receiver struct {
	*httptest.Server
	mu       sync.Mutex
	statuses []int
	messages []receivedMessage
}

type receivedMessage struct {
	path   string
	header http.Header
	body   string
}

func newReceiver(t *testing.T, statuses ...int) *receiver {
	t.Helper()
	r := &receiver{statuses: statuses}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.messages = append(r.messages, receivedMessage{req.URL.RequestURI(), req.Header, string(body)})
		if len(r.statuses) > 0 {
			w.WriteHeader(r.statuses[0])
			r.statuses = r.statuses[1:]
			_, _ = w.Write([]byte("answer-with-secret-details"))
		}
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) received() []receivedMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.messages)
}

// failingSchedule returns a schedule whose runs fail, with a webhook.
func failingSchedule(t *testing.T, stack *support.Stack, dev environment, name string, webhook map[string]any) scheduledRun {
	t.Helper()
	file := "tests/api/" + strings.ToLower(name) + ".spec.ts"
	title := `pays <!channel> <@123> @here [x](https://evil.test) *now* "quoted" ` + "\n" + `with webhook-env-secret`
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 2}),
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: title, File: file, Line: 7, Status: "failed", Final: true, Error: "error-detail"}),
		reported(protocol.Progress{Kind: "test_end", ID: "b", Title: "fine", File: file, Line: 9, Status: "passed", Final: true}),
	}})
	// The file has to exist, or the run fails before Playwright starts.
	dev.srv.Do(t, "POST", "/api/v1/projects/"+dev.project.ID+"/qa-assets/file", dev.account.AccessToken, map[string]string{"path": file, "content": "// " + name}).Want(t, 201, nil)
	preset := dev.preset(t, name, map[string]any{"files": []string{file}})
	return dev.schedule(t, preset, name, map[string]any{"webhook": webhook})
}

// retryNow makes the next attempt of the schedule's delivery due.
func retryNow(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), "UPDATE webhook_deliveries SET next_attempt_at = now() WHERE scheduled_run_id = $1 AND status = 'pending'", id); err != nil {
		t.Fatal(err)
	}
}

func deliveredOr(status string) func(scheduledRun) bool {
	return func(s scheduledRun) bool {
		return s.Webhook != nil && s.Webhook.LastDelivery != nil && s.Webhook.LastDelivery.Status == status
	}
}

func TestFailedScheduledRunsAreReported(t *testing.T) {
	t.Parallel()
	const envSecret, headerSecret, pathSecret = "webhook-env-secret", "Bearer webhook-header-secret", "webhook-path-secret"
	stack := support.NewStack(t, localReceivers)
	stack.KeepSecret(envSecret, headerSecret, pathSecret, "answer-with-secret-details")
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	dev.createSecret(t, "QA_PASSWORD", envSecret).Want(t, 201, nil)
	viewer := dev.member(t, dev.srv.SignIn(t, biz.RoleViewer))
	receivers := map[string]*receiver{}
	schedules := map[string]scheduledRun{}
	for _, kind := range []string{"generic", "slack", "discord"} {
		receivers[kind] = newReceiver(t)
		schedules[kind] = failingSchedule(t, stack, dev, kind, map[string]any{"kind": kind, "url": receivers[kind].URL + "/" + pathSecret + "?key=" + pathSecret,
			"headers": []map[string]string{{"name": "Authorization", "value": headerSecret}}})
		if s := schedules[kind]; !s.HasWebhook || s.Webhook == nil || s.Webhook.Kind != kind || !slices.Equal(s.Webhook.HeaderNames, []string{"Authorization"}) || s.Webhook.LastDelivery != nil {
			t.Errorf("schedule = %+v %+v", s, s.Webhook)
		}
		makeDue(t, db, schedules[kind].ID, time.Now())
	}
	bodies := map[string]string{}
	for kind, s := range schedules {
		done := dev.awaitSchedule(t, s.ID, deliveredOr("delivered"))
		if d := done.Webhook.LastDelivery; d.TestRunID != done.LastRun.ID || d.Attempts != 1 || d.ResponseStatus != 200 || d.FailureCode != "" || d.NextAttemptAt != nil {
			t.Errorf("delivery = %+v", d)
		}
		messages := receivers[kind].received()
		if len(messages) != 1 || messages[0].path != "/"+pathSecret+"?key="+pathSecret || messages[0].header.Get("Authorization") != headerSecret {
			t.Fatalf("%s receiver got %+v", kind, messages)
		}
		bodies[kind] = messages[0].body
		hidden := []string{envSecret, headerSecret, pathSecret, "error-detail"}
		if kind != "generic" {
			hidden = append(hidden, "@here", "@123")
		}
		for _, text := range hidden {
			if strings.Contains(messages[0].body, text) {
				t.Errorf("message to %s contains %q: %s", kind, text, messages[0].body)
			}
		}
		if link := "https://qa.acme.test/projects/" + dev.project.ID + "/test-runs/" + done.LastRun.ID; !strings.Contains(messages[0].body, link) {
			t.Errorf("message to %s has no link to the run: %s", kind, messages[0].body)
		}
	}

	var generic struct {
		Event, DeliveryID                             string
		Project, ScheduledRun, RunPreset, Environment struct{ ID, Name string }
		TestRun                                       struct {
			ID, Status, Mode, Reason, Message string
			Counts                            testCounts
		}
		FailedTests []struct {
			Title, File string
			Line        int
		}
		FailedTestCount int
	}
	if err := json.Unmarshal([]byte(bodies["generic"]), &generic); err != nil {
		t.Fatal(err)
	}
	if generic.Event != "scheduled_run.failed" || generic.DeliveryID != generic.TestRun.ID || generic.Project.Name != "Rights" || generic.ScheduledRun.ID != schedules["generic"].ID ||
		generic.RunPreset.Name != "generic" || generic.Environment.ID != dev.id || generic.TestRun.Status != "failed" || generic.TestRun.Mode != "api_only" ||
		generic.TestRun.Reason != "TESTS_FAILED" || generic.TestRun.Counts != (testCounts{2, 1, 1, 0, 0}) || generic.FailedTestCount != 1 || generic.FailedTests[0].Line != 7 {
		t.Errorf("message = %+v", generic)
	}

	var slack struct {
		Text   string
		Blocks []struct{ Text struct{ Type, Text string } }
	}
	if err := json.Unmarshal([]byte(bodies["slack"]), &slack); err != nil || len(slack.Blocks) != 3 {
		t.Fatalf("message to Slack = %s, %v", bodies["slack"], err)
	}
	if summary := slack.Blocks[1].Text; summary.Type != "plain_text" || !strings.Contains(summary.Text, "Tests: 1 failed, 1 passed") ||
		!strings.Contains(summary.Text, "pays &lt;!channel&gt; &lt;@\u200b123&gt; @\u200bhere") || slack.Text != "Scheduled Run failed: slack" {
		t.Errorf("message to Slack = %+v", slack)
	}
	var discord struct {
		Embeds           []struct{ Title, URL, Description string }
		Allowed_mentions struct{ Parse []string }
	}
	if err := json.Unmarshal([]byte(bodies["discord"]), &discord); err != nil || len(discord.Embeds) != 1 {
		t.Fatalf("message to Discord = %s, %v", bodies["discord"], err)
	}
	if d := discord.Embeds[0].Description; !strings.Contains(d, `\[x\]`) || !strings.Contains(d, `\*now\*`) || discord.Allowed_mentions.Parse == nil || len(discord.Allowed_mentions.Parse) > 0 {
		t.Errorf("message to Discord = %+v", discord)
	}

	// Nothing but the existence of a webhook is for viewers, and no response has
	// a secret.
	seen := dev.srv.Do(t, "GET", schedulesPath(dev.project), viewer.AccessToken, nil)
	var fields []map[string]any
	seen.Want(t, 200, &fields)
	for _, s := range fields {
		if s["hasWebhook"] != true || s["webhook"] != nil {
			t.Errorf("a viewer sees %v", s)
		}
	}
	mine := dev.srv.Do(t, "GET", schedulesPath(dev.project), dev.account.AccessToken, nil)
	for _, secret := range []string{headerSecret, pathSecret, receivers["slack"].Listener.Addr().String()} {
		if strings.Contains(string(mine.Body)+string(seen.Body), secret) {
			t.Errorf("a response contains %q", secret)
		}
		var stored int
		if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM scheduled_runs WHERE position($1::bytea IN webhook_url) > 0 OR position($1::bytea IN webhook_headers) > 0", []byte(secret)).Scan(&stored); err != nil || stored > 0 {
			t.Errorf("%d schedules store %q in clear text, %v", stored, secret, err)
		}
	}
}

func TestWebhookIsTriedAgain(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localReceivers)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	hook := func(r *receiver) map[string]any { return map[string]any{"kind": "generic", "url": r.URL} }
	flaky, wrong, moved, gone := newReceiver(t, 503), newReceiver(t, 404), newReceiver(t, 302), newReceiver(t)
	gone.Close()
	retried := failingSchedule(t, stack, dev, "retried", hook(flaky))
	rejected := failingSchedule(t, stack, dev, "rejected", hook(wrong))
	redirected := failingSchedule(t, stack, dev, "redirected", hook(moved))
	unreachable := failingSchedule(t, stack, dev, "unreachable", hook(gone))
	for _, s := range []scheduledRun{retried, rejected, redirected, unreachable} {
		makeDue(t, db, s.ID, time.Now())
	}

	attempted := func(s scheduledRun) bool {
		return s.Webhook.LastDelivery != nil && s.Webhook.LastDelivery.FailureCode != ""
	}
	got := dev.awaitSchedule(t, retried.ID, attempted).Webhook.LastDelivery
	if got.Status != "pending" || got.FailureCode != "RECEIVER_FAILED" || got.ResponseStatus != 503 || got.NextAttemptAt == nil || time.Until(*got.NextAttemptAt) < 30*time.Second {
		t.Errorf("delivery after a failed attempt = %+v", got)
	}
	retryNow(t, db, retried.ID)
	got = dev.awaitSchedule(t, retried.ID, deliveredOr("delivered")).Webhook.LastDelivery
	if messages := flaky.received(); got.Attempts != 2 || got.FailureCode != "" || len(messages) != 2 || messages[0].body != messages[1].body {
		t.Errorf("delivery after the second attempt = %+v, %d messages", got, len(messages))
	}
	for s, want := range map[*scheduledRun]webhookDelivery{&rejected: {FailureCode: "REJECTED", ResponseStatus: 404}, &redirected: {FailureCode: "REDIRECTED", ResponseStatus: 302}} {
		got := dev.awaitSchedule(t, s.ID, deliveredOr("failed")).Webhook.LastDelivery
		if got.FailureCode != want.FailureCode || got.ResponseStatus != want.ResponseStatus || got.Attempts != 1 || got.FailureMessage == "" {
			t.Errorf("delivery = %+v, want %+v", got, want)
		}
	}

	// The attempts end.
	dev.awaitSchedule(t, unreachable.ID, attempted)
	if _, err := db.ExecContext(t.Context(), "UPDATE webhook_deliveries SET attempts = 4 WHERE scheduled_run_id = $1", unreachable.ID); err != nil {
		t.Fatal(err)
	}
	retryNow(t, db, unreachable.ID)
	if got := dev.awaitSchedule(t, unreachable.ID, deliveredOr("failed")).Webhook.LastDelivery; got.Attempts != 5 || got.FailureCode != "UNREACHABLE" {
		t.Errorf("last attempt = %+v", got)
	}

	// Without a webhook there is no message, and none for a run that passes or is
	// cancelled.
	path := schedulesPath(dev.project) + "/" + unreachable.ID
	var changed scheduledRun
	dev.srv.Do(t, "DELETE", path+"/webhook", dev.account.AccessToken, nil).Want(t, 200, &changed)
	if changed.HasWebhook || changed.Webhook != nil {
		t.Errorf("schedule without its webhook = %+v", changed)
	}
	quiet := newReceiver(t)
	passing := dev.schedule(t, dev.preset(t, "passing", nil), "passing", map[string]any{"webhook": hook(quiet)})
	stack.ScriptRunner(t, fake.Script{Match: "@slow", Playwright: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	cancelled := dev.schedule(t, dev.preset(t, "cancelled", map[string]any{"tags": []string{"@slow"}}), "cancelled", map[string]any{"webhook": hook(quiet)})
	for _, s := range []scheduledRun{unreachable, passing, cancelled} {
		makeDue(t, db, s.ID, time.Now())
	}
	hanging := dev.awaitSchedule(t, cancelled.ID, func(s scheduledRun) bool { return s.LastRun != nil && s.LastRun.Status == "running" }).LastRun.ID
	dev.srv.Do(t, "POST", testRunsPath(dev.project)+"/"+hanging+"/cancel", dev.account.AccessToken, nil).Want(t, 200, nil)
	first := unreachable.ID
	for _, s := range []scheduledRun{unreachable, passing, cancelled} {
		dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool {
			return s.LastRun != nil && s.LastRun.FinishedAt != nil && (s.ID != first || s.LastRun.ID != got.TestRunID)
		})
	}
	var deliveries int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM webhook_deliveries WHERE scheduled_run_id IN ($1, $2, $3)", unreachable.ID, passing.ID, cancelled.ID).Scan(&deliveries); err != nil || deliveries != 0 {
		t.Errorf("%d deliveries, %v; want none", deliveries, err)
	}
}

func TestWebhookInput(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil) // Without the setting for tests.
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	s := dev.schedule(t, dev.preset(t, "API", nil), "Nightly", nil)
	path := schedulesPath(dev.project)
	good := "https://hooks.acme.test/services/T0/B0/xyz?sig=1"
	header := func(name, value string) []map[string]string {
		return []map[string]string{{"name": name, "value": value}}
	}
	for _, body := range []map[string]any{
		{"kind": "teams", "url": good}, {"kind": "slack"}, {"kind": "slack", "url": "http://hooks.acme.test/x"}, {"kind": "slack", "url": "http://127.0.0.1:8000/"},
		{"kind": "slack", "url": "https://localhost/x"}, {"kind": "slack", "url": "http://169.254.169.254/latest"}, {"kind": "slack", "url": "https://user:pw@hooks.acme.test/"},
		{"kind": "slack", "url": good + "#top"}, {"kind": "slack", "url": "file:///etc/passwd"}, {"kind": "slack", "url": "://"},
		{"kind": "generic", "url": good, "headers": header("Content-Type", "text/plain")}, {"kind": "generic", "url": good, "headers": header("X-A", "a\r\nX-B: b")},
		{"kind": "generic", "url": good, "headers": header("Host", "internal")}, {"kind": "generic", "url": good, "headers": append(header("X-A", "1"), header("x-a", "2")...)},
	} {
		res := dev.srv.Do(t, "PUT", path+"/"+s.ID+"/webhook", dev.account.AccessToken, body)
		res.WantError(t, 400, "VALIDATION_FAILED")
		if url, _ := body["url"].(string); len(url) > 3 && strings.Contains(string(res.Body), url) {
			t.Errorf("the error repeats the URL: %s", res.Body)
		}
		create := map[string]any{"name": "New", "runPresetId": s.RunPresetID, "cron": "0 0 * * *", "timeZone": "UTC", "webhook": body}
		dev.srv.Do(t, "POST", path, dev.account.AccessToken, create).WantError(t, 400, "VALIDATION_FAILED")
	}
	stack.KeepSecret("/services/T0/B0/xyz", "header-value-1")
	for _, url := range []string{good, "http://10.1.2.3:9000/hook", "http://mattermost.internal/hooks/1"} {
		var changed scheduledRun
		dev.srv.Do(t, "PUT", path+"/"+s.ID+"/webhook", dev.account.AccessToken, map[string]any{"kind": "slack", "url": url, "headers": header("X-Key", "header-value-1")}).Want(t, 200, &changed)
		if !changed.HasWebhook || changed.Webhook.Kind != "slack" || changed.NextRunAt == nil || changed.Owner.ID != dev.account.ID {
			t.Errorf("schedule = %+v", changed)
		}
	}
}

// TestDueTimesWithoutARunAreReported covers a schedule that cannot launch
// anything: each reason is reported once, until a run could be launched again.
func TestDueTimesWithoutARunAreReported(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localReceivers)
	db := stack.OpenDB(t)
	srv := stack.Start(t)
	dev := newTracker(t, srv).environment(t, "dev")
	admin, owner := srv.SignIn(t, biz.RoleAdmin), dev.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	preset := dev.preset(t, "API", nil)
	hook := newReceiver(t)
	var s scheduledRun
	srv.Do(t, "POST", schedulesPath(dev.project), owner.AccessToken, map[string]any{"name": "Nightly", "runPresetId": preset.ID, "cron": "0 2 * * *", "timeZone": "UTC",
		"webhook": map[string]any{"kind": "generic", "url": hook.URL}}).Want(t, 201, &s)

	// expect makes the schedule due and waits until count messages were sent.
	// Dispatch denied occurrences immediately. The successful occurrence still
	// has to reach the real worker through its periodic scheduler and queue.
	dispatcher, _ := newDispatcher(t, stack, noQueue{}, nil)
	expect := func(code string, r *receiver, count int) scheduledRun {
		t.Helper()
		due := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
		makeDue(t, db, s.ID, due)
		if code != "" {
			if err := dispatcher.Dispatch(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		got := dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool {
			return s.LastDue != nil && s.LastDue.DueAt.Equal(due) && (count == 0 || deliveredOr("delivered")(s)) && (code != "" || finished(testRun{FinishedAt: s.LastRun.FinishedAt}))
		})
		if messages := r.received(); got.LastDue.Code != code || len(messages) != count {
			t.Fatalf("%d messages after %+v, want %d after %q", len(messages), got.LastDue, count, code)
		}
		return got
	}
	account := func(action string) {
		t.Helper()
		srv.Do(t, "POST", "/api/v1/users/"+owner.ID+"/"+action, admin.AccessToken, nil).Want(t, 200, nil)
	}
	account("deactivate")
	got := expect("OWNER_DEACTIVATED", hook, 1)
	if d := got.Webhook.LastDelivery; d.TestRunID != "" || d.DueCode != "OWNER_DEACTIVATED" || d.DueMessage != got.LastDue.Message {
		t.Errorf("delivery = %+v", d)
	}
	var message struct {
		Event, DeliveryID                             string
		Project, ScheduledRun, RunPreset, Environment struct{ ID, Name string }
		TestRun                                       any
		DueTime                                       struct {
			DueAt                time.Time
			Reason, Message, URL string
		}
	}
	if err := json.Unmarshal([]byte(hook.received()[0].body), &message); err != nil {
		t.Fatal(err)
	}
	if message.Event != "scheduled_run.not_launched" || message.DeliveryID == "" || message.TestRun != nil || message.ScheduledRun.ID != s.ID || message.RunPreset.Name != "API" ||
		message.Environment.ID != dev.id || message.Environment.Name != "dev" || message.Project.Name != "Rights" || !message.DueTime.DueAt.Equal(got.LastDue.DueAt) ||
		message.DueTime.Reason != "OWNER_DEACTIVATED" || message.DueTime.Message != got.LastDue.Message ||
		message.DueTime.URL != "https://qa.acme.test/projects/"+dev.project.ID+"/test-runs/schedules" {
		t.Errorf("message = %s", hook.received()[0].body)
	}
	expect("OWNER_DEACTIVATED", hook, 1) // Known already.
	account("reactivate")
	expect("", hook, 1)
	account("deactivate")
	expect("OWNER_DEACTIVATED", hook, 2) // Again, after it worked.

	// A new receiver knows nothing yet.
	next := newReceiver(t)
	srv.Do(t, "PUT", schedulesPath(dev.project)+"/"+s.ID+"/webhook", dev.account.AccessToken, map[string]any{"kind": "slack", "url": next.URL}).Want(t, 200, nil)
	expect("OWNER_DEACTIVATED", next, 1)
	account("reactivate")
	srv.Do(t, "DELETE", environmentsPath(dev.project)+"/"+dev.id, dev.account.AccessToken, nil).Want(t, 204, nil)
	expect("ENVIRONMENT_MISSING", next, 2)
	if body := next.received()[1].body; !strings.Contains(body, "The Target Environment of the Run Preset was deleted") || strings.Contains(body, "Tests: ") {
		t.Errorf("message to Slack = %s", body)
	}
}

// A time that is skipped because the previous run goes on is no trouble.
func TestSkippedDueTimeIsNotReported(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localReceivers)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	hook := newReceiver(t)
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{WaitFor: "go on"}}})
	s := dev.schedule(t, dev.preset(t, "Slow", nil), "Slow", map[string]any{"webhook": map[string]any{"kind": "generic", "url": hook.URL}})
	makeDue(t, db, s.ID, time.Now())
	dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil }) // Its run is there a moment earlier.
	makeDue(t, db, s.ID, time.Now())
	if got := dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue.Outcome == "skipped" }); got.Webhook.LastDelivery != nil {
		t.Errorf("delivery = %+v, want none", got.Webhook.LastDelivery)
	}
	stack.SignalRunner(t, "go on")
}

// TestOutageIsReportedWhenItsDueTimeIsGivenUp has a schedule that is due more
// often than launchPatience, so the next time ends the attempts at the one before.
func TestOutageIsReportedWhenItsDueTimeIsGivenUp(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localReceivers)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	s := dev.schedule(t, dev.preset(t, "API", nil), "Often", map[string]any{"cron": "*/10 * * * *", "webhook": map[string]any{"kind": "generic", "url": "http://127.0.0.1:1/"}})
	now := s.NextRunAt.Add(time.Second)
	uc, _ := newDispatcher(t, stack, noQueue{}, func() time.Time { return now })
	uc.Users = brokenUsers{}
	dispatch := func() scheduledRun {
		t.Helper()
		if err := uc.Dispatch(t.Context()); err == nil {
			t.Error("Dispatch hides that a run could not be created")
		}
		return dev.scheduled(t, s.ID)
	}
	if got := dispatch(); got.Webhook.LastDelivery != nil {
		t.Errorf("delivery = %+v while the time is tried again", got.Webhook.LastDelivery)
	}
	now = now.Add(10 * time.Minute)
	first := dispatch().Webhook.LastDelivery
	if first == nil || first.DueCode != "INTERNAL" || first.TestRunID != "" {
		t.Fatalf("delivery = %+v, want one about the outage", first)
	}
	now = now.Add(10 * time.Minute)
	if again := dispatch().Webhook.LastDelivery; again.Status != "pending" || !again.NextAttemptAt.Equal(*first.NextAttemptAt) {
		t.Errorf("delivery = %+v, want still %+v", again, first)
	}
}
