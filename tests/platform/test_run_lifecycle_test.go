package platform_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// watchRun opens the event stream of the run through a signed link, as a
// browser does.
func (e environment) watchRun(t *testing.T, stack *support.Stack, by support.Account, id string) *viewer {
	t.Helper()
	var link struct{ URL string }
	e.srv.Do(t, "POST", testRunsPath(e.project)+"/"+id+"/event-links", by.AccessToken, nil).Want(t, 201, &link)
	stack.KeepSecret(tokenOf(link.URL))
	res := openStream(t, e.srv.URL+link.URL, "")
	if res.StatusCode != 200 {
		t.Fatalf("stream = %d", res.StatusCode)
	}
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	return &viewer{Response: res, lines: lines}
}

func TestTestRunStreamsItsProgress(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	dev.createSecret(t, "QA_PASSWORD", "live-secret-value").Want(t, 201, nil)
	stack.KeepSecret("live-secret-value")
	test := protocol.Progress{ID: "a", Title: "types live-secret-value", File: "tests/api/a.spec.ts", Line: 3}
	begun, ended := test, test
	begun.Kind, ended.Kind, ended.Status, ended.Final, ended.DurationMS = "test", "test_end", "passed", true, 7
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}), reported(begun), {Stdout: "says live-secret-value"}, {Stderr: "oops"},
		{WaitFor: "watched"}, reported(ended),
	}})
	viewerAccount := dev.member(t, dev.srv.SignIn(t, biz.RoleViewer))
	run := dev.launch(t, nil)
	watching := dev.watchRun(t, stack, viewerAccount, run.ID)

	events := watching.take(t, 3)
	want := [][2]string{
		{"run_started", ""}, {"tests_found", `{"total":1}`},
		{"test_started", `{"id":"a","title":"types [REDACTED]","file":"tests/api/a.spec.ts","line":3,"attempt":0}`},
	}
	for i, e := range events {
		if e.Type != want[i][0] || want[i][1] != "" && e.Data != want[i][1] {
			t.Errorf("event %d = %s %s, want %s %s", i, e.Type, e.Data, want[i][0], want[i][1])
		}
	}
	// Lines may arrive together or one by one.
	var lines []string
	for len(lines) < 2 {
		var batch struct {
			Lines []struct {
				Text   string
				Stderr bool
			}
			Skipped int
		}
		e := watching.take(t, 1)[0]
		if err := json.Unmarshal([]byte(e.Data), &batch); err != nil || e.Type != "log" || batch.Skipped != 0 {
			t.Fatalf("event = %+v, %v, want a log", e, err)
		}
		for _, line := range batch.Lines {
			lines = append(lines, strconv.FormatBool(line.Stderr)+" "+line.Text)
		}
	}
	if !slices.Equal(lines, []string{"false says [REDACTED]", "true oops"}) {
		t.Errorf("log = %q", lines)
	}
	// The API has what the stream showed.
	if results, _ := dev.results(t, run.ID, ""); len(results) != 1 || results[0].Status != "running" {
		t.Errorf("results during the run = %+v", results)
	}
	if got := dev.run(t, run.ID); got.Status != "running" || got.Counts.Total != 1 || got.StartedAt == nil {
		t.Errorf("run = %+v", got)
	}
	stack.SignalRunner(t, "watched")
	events = watching.take(t, 3)
	if e := events[0]; e.Type != "test_finished" || !strings.Contains(e.Data, `"status":"passed","final":true,"durationMs":7,"error":"","counts":{"total":1,"passed":1,`) {
		t.Errorf("event = %+v", e)
	}
	if events[1].Type != "artifacts_saving" {
		t.Errorf("event = %+v", events[1])
	}
	var last struct {
		Status  string
		Failure any
		Counts  testCounts
	}
	if err := json.Unmarshal([]byte(events[2].Data), &last); err != nil || events[2].Type != "run_finished" || last.Status != "passed" || last.Failure != nil || last.Counts.Passed != 1 {
		t.Errorf("last event = %+v, %v", events[2], err)
	}
	watching.wantEnd(t)
	if got := dev.run(t, run.ID); got.Status != "passed" || got.Failure != nil {
		t.Errorf("run = %+v when its last event arrives", got)
	}

	// Later viewers get the end too, also when Redis has forgotten the run.
	live := &data.LiveEvents{Redis: openRedis(t, stack, stack.Env["REDIS_ADDR"])}
	if err := live.Publish(t.Context(), "test-run:"+run.ID, "log", 1); !errors.Is(err, biz.ErrSubjectFinished) {
		t.Errorf("Publish after the end = %v", err)
	}
	forget(t, stack, "live:test-run:"+run.ID)
	if again := dev.watchRun(t, stack, viewerAccount, run.ID).take(t, 1); again[0].Type != "run_finished" {
		t.Errorf("later viewer gets %+v", again)
	}
}

// forget removes the keys that start with prefix from the stack's Redis.
func forget(t *testing.T, stack *support.Stack, prefix string) {
	t.Helper()
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: stack.Env["REDIS_ADDR"], DB: db})
	defer client.Close()
	keys, err := client.Keys(t.Context(), prefix+"*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("no keys %s*: %v", prefix, err)
	}
	if err := client.Del(t.Context(), keys...).Err(); err != nil {
		t.Fatal(err)
	}
}

// TestTestRunFailures covers the ways a run ends without passing that need no
// outside help.
func TestTestRunFailures(t *testing.T) {
	t.Parallel()
	const secret = "failure-secret-value"
	stack := support.NewStack(t, map[string]string{"RUNNER_RUN_TIMEOUT": "3s", "RUNNER_MAX_CONCURRENT": "8"})
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	dev.createSecret(t, "QA_PASSWORD", secret).Want(t, 201, nil)
	stack.KeepSecret(secret)
	begin, started := reported(protocol.Progress{Kind: "begin", Total: 1}), reported(protocol.Progress{Kind: "test", ID: "a", Title: "a test"})
	t.Cleanup(func() { wantNothingLeft(t, stack, dev.srv) }) // After the parallel subtests.
	for name, tc := range map[string]struct {
		steps        []fake.Step
		status, code string
		detail       string
	}{
		"compile error": {[]fake.Step{{Stderr: "SyntaxError near " + secret}, {Exit: 1}}, "failed", "PLAYWRIGHT_FAILED", "SyntaxError near [REDACTED]"},
		"no tests":      {[]fake.Step{reported(protocol.Progress{Kind: "begin"}), {Stderr: "Error: No tests found"}, {Exit: 1}}, "failed", "NO_TESTS_FOUND", "Error: No tests found"},
		"empty run":     {[]fake.Step{{Stdout: "nothing to do"}}, "failed", "NO_TESTS_FOUND", "nothing to do"},
		"crash":         {[]fake.Step{begin, started, {Stdout: "before"}, {WaitFor: "crash"}, {Crash: true}}, "error", "RUNNER_LOST", ""},
		"timeout":       {[]fake.Step{begin, started, writeStep("report.json", "{}"), {Hang: fake.HangUntilCancelled}}, "timed_out", "TIMED_OUT", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tag := "@" + strings.ReplaceAll(name, " ", "-")
			stack.ScriptRunner(t, fake.Script{Match: tag, Playwright: tc.steps})
			launched := dev.launch(t, map[string]any{"tags": []string{tag}})
			if name == "crash" {
				dev.awaitRun(t, launched.ID, func(r testRun) bool { return r.Counts.Total == 1 })
				stack.SignalRunner(t, "crash")
			}
			run := dev.awaitRun(t, launched.ID, finished)
			if run.Status != tc.status || run.failureCode() != tc.code {
				t.Fatalf("run = %+v with %+v, want %s %s", run, run.Failure, tc.status, tc.code)
			}
			if run.Failure.Detail != tc.detail || run.Failure.Message == "" {
				t.Errorf("failure = %+v, want detail %q", run.Failure, tc.detail)
			}
			if name != "crash" && name != "timeout" {
				return
			}
			if results, _ := dev.results(t, run.ID, "?status=interrupted"); len(results) != 1 {
				t.Errorf("interrupted tests = %+v, want one", results)
			}
			// What the run left until then is kept.
			if artifacts := dev.artifacts(t, run.ID); len(artifacts) != 1 {
				t.Errorf("artifacts = %+v, want one", artifacts)
			}
		})
	}
	t.Run("missing Test Spec", func(t *testing.T) {
		t.Parallel()
		launched := dev.launch(t, map[string]any{"files": []string{"tests/api/availability.spec.ts", "tests/api/gone.spec.ts"}})
		run := dev.awaitRun(t, launched.ID, finished)
		if run.Status != "failed" || run.failureCode() != "TEST_SPEC_NOT_FOUND" || run.Failure.Detail != "tests/api/gone.spec.ts" {
			t.Errorf("run = %+v with %+v", run, run.Failure)
		}
	})
}

func TestTestRunCanBeCancelled(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}), {Stdout: "up to here"}, {Hang: fake.HangUntilCancelled}}})
	cancel := func(id string) support.Response {
		return dev.srv.Do(t, "POST", testRunsPath(dev.project)+"/"+id+"/cancel", dev.account.AccessToken, nil)
	}
	first := dev.launch(t, nil)
	dev.awaitRun(t, first.ID, func(r testRun) bool { return r.Counts.Total == 1 })
	second := dev.launch(t, nil) // It waits, because one run at a time is allowed.

	var run testRun
	cancel(second.ID).Want(t, 200, &run)
	if run.Status != "cancelled" || run.failureCode() != "CANCELLED" || run.StartedAt != nil || run.DurationMS != 0 {
		t.Errorf("cancelled while queued = %+v", run)
	}
	if e := dev.watchRun(t, stack, dev.account, second.ID).take(t, 1); e[0].Type != "run_finished" {
		t.Errorf("event = %+v", e)
	}
	cancel(first.ID).Want(t, 200, &run)
	run = dev.awaitRun(t, first.ID, finished)
	if run.Status != "cancelled" || run.failureCode() != "CANCELLED" || len(dev.artifacts(t, first.ID)) != 1 {
		t.Errorf("cancelled while running = %+v", run)
	}
	cancel(first.ID).WantError(t, 409, "TEST_RUN_FINISHED")
	cancel(second.ID).WantError(t, 409, "TEST_RUN_FINISHED")
	if requests := stack.RunnerRequests(t); len(requests) != 1 {
		t.Errorf("%d runs started, want 1", len(requests))
	}
	wantNothingLeft(t, stack, dev.srv)
}

// TestTestRunSurvivesItsWorker covers a worker that is stopped and one that
// crashes: the run ends with a reason and is not started again, and runs that
// were waiting go on.
func TestTestRunSurvivesItsWorker(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Match: "@stuck", Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {Hang: fake.HangForever}}})
	stuck := map[string]any{"tags": []string{"@stuck"}}
	begun := func(r testRun) bool { return r.Counts.Total == 1 }

	stopping := stack.Start(t, "worker")
	first := dev.launch(t, stuck)
	dev.awaitRun(t, first.ID, begun)
	stopping.Stop(t)
	if run := dev.run(t, first.ID); run.Status != "error" || run.failureCode() != "WORKER_STOPPED" {
		t.Errorf("run of a stopped worker = %+v with %+v", run, run.Failure)
	}
	wantNothingLeft(t, stack, stopping)

	crashing := stack.Start(t, "worker")
	second, waiting := dev.launch(t, stuck), dev.launch(t, nil)
	dev.awaitRun(t, second.ID, begun)
	crashing.Kill(t)
	next := stack.Start(t, "worker")
	if run := dev.awaitRun(t, second.ID, finished); run.Status != "error" || run.failureCode() != "WORKER_LOST" {
		t.Errorf("run of a crashed worker = %+v with %+v", run, run.Failure)
	}
	if run := dev.awaitRun(t, waiting.ID, finished); run.Status != "passed" {
		t.Errorf("waiting run = %+v with %+v", run, run.Failure)
	}
	if requests := stack.RunnerRequests(t); len(requests) != 3 {
		t.Errorf("%d runs started, want 3", len(requests))
	}
	wantNothingLeft(t, stack, next)
}

func TestTestRunIsQueuedAgainAfterRedisLostIt(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	run := dev.launch(t, nil)
	forget(t, stack, "asynq:{test-runs}")
	if _, err := stack.OpenDB(t).ExecContext(t.Context(), "UPDATE test_runs SET created_at = created_at - interval '5 minutes'"); err != nil {
		t.Fatal(err)
	}
	stack.Start(t, "worker")
	if run = dev.awaitRun(t, run.ID, finished); run.Status != "passed" {
		t.Errorf("run = %+v", run)
	}
}

func TestTestRunRecordsRefsItCannotResolve(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	remote.Commit(t, "main", "index.html", "v1")
	feature := remote.Commit(t, "feature", "index.html", "v2")
	stack := support.NewStack(t, localRemotes)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	synced, broken := dev.register(t, "Frontend", remote.URL, ""), dev.register(t, "API", "file:///nowhere/at/all.git", "")
	dev.await(t, synced.ID, func(r trackedRepository) bool { return r.SyncStatus == "synced" })
	dev.mapBranch(t, synced.ID, "not-pushed")

	override := func(id, ref string) map[string]any {
		return map[string]any{"branchOverrides": []map[string]string{{"repositoryId": id, "ref": ref}}}
	}
	for _, tc := range []struct {
		selection                   map[string]any
		ref, source, status, commit string
	}{
		{nil, "not-pushed", "mapping", "missing", ""},
		{override(synced.ID, "feature"), "feature", "override", "resolved", feature},
	} {
		run := dev.awaitRun(t, dev.launch(t, tc.selection).ID, finished)
		if run.Status != "passed" || len(run.Refs) != 2 {
			t.Fatalf("run = %+v with %+v", run, run.Failure)
		}
		if r := run.Refs[0]; r.RepositoryID != broken.ID || r.Status != "not_synced" || r.Commit != "" {
			t.Errorf("ref of the repository without a sync = %+v", r)
		}
		if r := run.Refs[1]; r.RepositoryName != "Frontend" || r.Ref != tc.ref || r.Source != tc.source || r.Status != tc.status || r.Commit != tc.commit {
			t.Errorf("ref = %+v, want %+v", r, tc)
		}
	}
	body := override("01930000-0000-7000-8000-000000000009", "main")
	body["targetEnvironmentId"], body["mode"] = dev.id, "api_only"
	dev.srv.Do(t, "POST", testRunsPath(dev.project), dev.account.AccessToken, body).WantError(t, 404, "NOT_FOUND")
	// The same rules as in a Chat Thread.
	thread := map[string]any{"targetEnvironmentId": dev.id}
	for field, refs := range map[string][]string{"branchOverrides.0.ref": {"no spaces"}, "branchOverrides.1.repositoryId": {"main", "feature"}} {
		var overrides []map[string]string
		for _, ref := range refs {
			overrides = append(overrides, map[string]string{"repositoryId": synced.ID, "ref": ref})
		}
		body["branchOverrides"], thread["branchOverrides"] = overrides, overrides
		wantFieldError(t, dev.srv.Do(t, "POST", testRunsPath(dev.project), dev.account.AccessToken, body), field)
		wantFieldError(t, dev.srv.Do(t, "POST", "/api/v1/projects/"+dev.project.ID+"/chat-threads", dev.account.AccessToken, thread), field)
	}
}

func TestTestRunAccess(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	viewer := tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	path := testRunsPath(tr.project)
	launch := map[string]any{"targetEnvironmentId": dev.id, "mode": "api_only"}

	tr.srv.Do(t, "POST", path, viewer.AccessToken, launch).WantError(t, 403, "AUTH_FORBIDDEN")
	tr.srv.Do(t, "POST", path+"/"+run.ID+"/cancel", viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	var page struct {
		Items       []testRun
		Total, Page int
	}
	tr.srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &page)
	if page.Total != 1 || page.Page != 1 || page.Items[0].ID != run.ID {
		t.Errorf("runs = %+v", page)
	}
	elsewhere := testRunsPath(createProject(t, tr.srv, tr.account, "elsewhere"))
	for suffix, method := range map[string]string{"": "GET", "/results": "GET", "/artifacts": "GET", "/event-links": "POST"} {
		status := map[string]int{"GET": 200, "POST": 201}[method]
		tr.srv.Do(t, method, path+"/"+run.ID+suffix, viewer.AccessToken, nil).Want(t, status, nil)
		tr.srv.Do(t, method, elsewhere+"/"+run.ID+suffix, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	}
	tr.srv.Do(t, "GET", elsewhere+"/"+run.ID+"/events", viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "GET", path+"/not-a-uuid/events", viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "GET", path+"/"+run.ID+"/events", "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	tr.srv.Do(t, "POST", elsewhere+"/"+run.ID+"/cancel", tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	// An environment of another Project is unknown, and so are its secrets.
	tr.srv.Do(t, "POST", elsewhere, tr.account.AccessToken, launch).WantError(t, 404, "NOT_FOUND")

	for field, value := range map[string]any{"mode": "exploratory", "tags": []string{"smoke"}, "retries": 9, "files": []string{"../../etc/passwd"}} {
		body := map[string]any{"targetEnvironmentId": dev.id, "mode": "api_only"}
		body[field] = value
		tr.srv.Do(t, "POST", path, tr.account.AccessToken, body).WantError(t, 400, "VALIDATION_FAILED")
	}
	since := support.AuditClock()
	second := dev.launch(t, map[string]any{"mode": "ui_headless"})
	created := slices.ContainsFunc(stack.State.AuditEvents(t, since), func(e support.AuditEvent) bool {
		return e.Action == "test_run.create" && e.Target == second.ID && e.Actor == tr.account.ID
	})
	if !created {
		t.Error("the launch is not in the audit trail")
	}
	for query, want := range map[string]int{"?mode=ui_headless": 1, "?mode=ui_live": 0, "?targetEnvironmentId=" + dev.id: 2,
		"?chatThreadId=" + dev.id: 0, "?limit=1": 2, "?status=cancelled": 0} {
		tr.srv.Do(t, "GET", path+query, viewer.AccessToken, nil).Want(t, 200, &page)
		if page.Total != want {
			t.Errorf("%s = %d runs, want %d", query, page.Total, want)
		}
	}
	tr.srv.Do(t, "GET", path+"?status=unknown", viewer.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
}

func TestTestRunReportsOmittedArtifacts(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"ARTIFACT_RUN_MAX_FILES": "4", "ARTIFACT_RUN_MAX_MB": "1"})
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	dev.createSecret(t, "QA_PASSWORD", "omitted-secret").Want(t, 201, nil)
	stack.KeepSecret("omitted-secret")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "test_end", ID: "a", Status: "passed", Final: true}), {Stdout: "hello"},
		writeStep("test-results/.last-run.json", "{}"), // Playwright's own.
		writeStep("report.json", "{}"), writeStep("report/index.html", "page"), writeStep("report/data/large.md", strings.Repeat("x", 1<<20)),
		writeStep("a/one.png", "1"), writeStep("a/trace.zip", "PK\x03\x04 not really"), writeStep("b/omitted-secret.webm", "2"), writeStep("c/three.webm", "3"),
	}})
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	if run.Status != "passed" {
		t.Errorf("run = %+v with %+v, want the artifacts not to matter", run, run.Failure)
	}
	omitted := map[string]string{}
	for _, a := range run.OmittedArtifacts {
		omitted[a.Name] = a.Reason
	}
	want := map[string]string{"report/data/large.md": "limit_reached", "a/trace.zip": "not_redactable",
		"b/[REDACTED].webm": "limit_reached", "c/three.webm": "limit_reached"}
	if run.OmittedArtifactCount != len(want) || !maps.Equal(omitted, want) {
		t.Errorf("omitted %d: %v, want %v", run.OmittedArtifactCount, omitted, want)
	}
	var names []string
	for _, a := range dev.artifacts(t, run.ID) {
		names = append(names, a.Name)
	}
	if slices.Sort(names); !slices.Equal(names, []string{"a/one.png", "index.html", "report.json", "run.log"}) {
		t.Errorf("artifacts = %v", names)
	}
}

func TestTestRunIsDeletedWithItsProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "2"})
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Match: "@hangs", Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {Stdout: "output"}, {Hang: fake.HangUntilCancelled}}})
	stack.ScriptRunner(t, fake.Script{Match: "@logs", Playwright: []fake.Step{{Stdout: "output"}}})
	done := dev.awaitRun(t, dev.launch(t, map[string]any{"tags": []string{"@logs"}}).ID, finished)
	log := dev.artifacts(t, done.ID)[0]
	hanging := dev.launch(t, map[string]any{"tags": []string{"@hangs"}})
	dev.awaitRun(t, hanging.ID, func(r testRun) bool { return r.Counts.Total == 1 })
	watching := dev.watchRun(t, stack, dev.account, hanging.ID)

	dev.srv.Do(t, "DELETE", "/api/v1/projects/"+dev.project.ID, dev.account.AccessToken, nil).Want(t, 204, nil)
	dev.srv.Do(t, "GET", artifactPath(log.ID, "run.log"), dev.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	// The runner stops too, and viewers learn about it.
	for {
		e, ok := watching.next()
		if !ok {
			t.Fatal("the stream ended without a final event")
		}
		if e.Type == "run_finished" {
			break
		}
	}
	wantNothingLeft(t, stack, dev.srv)
	if deleted, err := stack.Artifacts(t).DeleteExpired(t.Context()); err != nil || deleted < 1 {
		t.Errorf("DeleteExpired = %d, %v, want the log to go", deleted, err)
	}
	if left := artifactRows(t, stack); left != 0 {
		t.Errorf("%d artifacts are left", left)
	}
}

func TestTestRunOutlivesItsEnvironment(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	run := dev.launch(t, nil)
	dev.srv.Do(t, "DELETE", environmentsPath(dev.project)+"/"+dev.id, dev.account.AccessToken, nil).Want(t, 204, nil)
	stack.Start(t, "worker")
	run = dev.awaitRun(t, run.ID, finished)
	if run.Status != "error" || run.failureCode() != "ENVIRONMENT_DELETED" || run.Environment.Name != "dev" || run.Environment.ID != "" {
		t.Errorf("run = %+v with %+v", run, run.Failure)
	}
}

// TestArtifactFilesHaveTheirOwnThrottle plays a video by seeking in it more
// often than the global limit allows.
func TestArtifactFilesHaveTheirOwnThrottle(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"THROTTLE_LIMIT": "20", "THROTTLE_TTL": "10m", "ARTIFACT_THROTTLE": "50/10m"})
	srv := stack.Start(t)
	viewer := srv.SignIn(t, biz.RoleViewer)
	video := put(t, stack.Artifacts(t), biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "video.webm", Owner: sharedRun(t, stack, srv, viewer)}, "0123456789")
	for range 50 {
		srv.Do(t, "GET", artifactPath(video.ID, video.Name), viewer.AccessToken, nil).Want(t, 200, nil)
	}
	srv.Do(t, "GET", artifactPath(video.ID, video.Name), viewer.AccessToken, nil).WantError(t, 429, "RATE_LIMITED")
	srv.Do(t, "GET", "/api/v1/projects", viewer.AccessToken, nil).Want(t, 200, nil)
}

// A run that changes at the same moment, again and again, is no fault of the
// server: the client can try once more.
func TestCancelGivesUpOnARunThatKeepsChanging(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	run := dev.launch(t, nil)
	_, err := stack.OpenDB(t).ExecContext(t.Context(), `
		CREATE FUNCTION too_late() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END';
		CREATE TRIGGER too_late BEFORE UPDATE ON test_runs FOR EACH ROW EXECUTE FUNCTION too_late()`)
	if err != nil {
		t.Fatal(err)
	}
	dev.srv.Do(t, "POST", testRunsPath(dev.project)+"/"+run.ID+"/cancel", dev.account.AccessToken, nil).WantError(t, 503, "SERVICE_UNAVAILABLE")
}
