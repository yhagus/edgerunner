package platform_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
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

// testRunTimeout is ample for a scripted run on a busy machine.
const testRunTimeout = 60 * time.Second

// userRef is a user as the API mentions one.
type userRef struct{ ID, Name string }

// testRun is a Test Run as the API returns it.
type testRun struct {
	ID, ProjectID, Mode, Status, AssetsCommit, ChatThreadID string
	Preview                                                 string
	SlowMotionMs                                            int
	Environment                                             struct{ ID, Name, WebBaseURL, APIBaseURL string }
	Failure                                                 *struct{ Code, Message, Detail string }
	Files, Tags                                             []string
	Retries                                                 int
	Refs                                                    []struct{ RepositoryID, RepositoryName, Ref, Source, Status, Commit string }
	LaunchedBy                                              *userRef
	CanControl                                              bool
	Counts                                                  testCounts
	DurationMS                                              float64
	CreatedAt                                               time.Time
	StartedAt, CancelRequestedAt, FinishedAt                *time.Time
	WaitingForRunnerSince                                   *time.Time
	OmittedArtifacts                                        []struct {
		Name, Reason string
		Size         float64
	}
	OmittedArtifactCount             int
	ResultsTruncated                 bool
	Capture                          capture
	RunPresetID, RunPresetName       string
	ScheduledRunID, ScheduledRunName string
	TimeLimitAt                      *time.Time
	PausedMs                         float64
	AuthState                        *struct{ ID, Label string }
}

type testCounts struct{ Total, Passed, Failed, Skipped, Flaky int }

func (r testRun) failureCode() string {
	if r.Failure == nil {
		return ""
	}
	return r.Failure.Code
}

type testResult struct {
	ID, Title, File, Status, Error string
	Line, Attempts                 int
	DurationMS                     float64
}

type testArtifact struct {
	ID, Kind, Name, ContentType string
	Size                        float64
	ExpiresAt                   *time.Time
}

func testRunsPath(p project) string { return "/api/v1/projects/" + p.ID + "/test-runs" }

// launch starts a run on the environment. selection adds to its body.
func (e environment) launch(t *testing.T, selection map[string]any) testRun {
	t.Helper()
	body := map[string]any{"targetEnvironmentId": e.id, "mode": "api_only"}
	for key, value := range selection {
		body[key] = value
	}
	var run testRun
	e.srv.Do(t, "POST", testRunsPath(e.project), e.account.AccessToken, body).Want(t, 201, &run)
	return run
}

func (e environment) run(t *testing.T, id string) testRun {
	t.Helper()
	var run testRun
	e.srv.Do(t, "GET", testRunsPath(e.project)+"/"+id, e.account.AccessToken, nil).Want(t, 200, &run)
	return run
}

// awaitRun polls the run until done accepts it.
func (e environment) awaitRun(t *testing.T, id string, done func(testRun) bool) testRun {
	t.Helper()
	return support.Await(t, testRunTimeout, func() testRun { return e.run(t, id) }, done,
		func(run testRun) string { return fmt.Sprintf("run stays %+v\n%s", run, e.srv.Logs()) })
}

func finished(r testRun) bool { return r.FinishedAt != nil }

func (e environment) results(t *testing.T, id, query string) (results []testResult, total int) {
	t.Helper()
	var page struct {
		Items []testResult
		Total int
	}
	e.srv.Do(t, "GET", testRunsPath(e.project)+"/"+id+"/results"+query, e.account.AccessToken, nil).Want(t, 200, &page)
	return page.Items, page.Total
}

func (e environment) artifacts(t *testing.T, id string) []testArtifact {
	t.Helper()
	var list []testArtifact
	e.srv.Do(t, "GET", testRunsPath(e.project)+"/"+id+"/artifacts", e.account.AccessToken, nil).Want(t, 200, &list)
	return list
}

// wantNothingLeft requires that no runner and no Workspace of a run remains.
func wantNothingLeft(t *testing.T, stack *support.Stack, srv *support.Server) {
	t.Helper()
	left, err := os.ReadDir(filepath.Join(stack.Env["WORKSPACE_ROOT"], "executions"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Errorf("%d Workspaces are left", len(left))
	}
	logs := srv.Logs()
	if started, removed := strings.Count(logs, "runner started"), strings.Count(logs, "runner removed"); started != removed {
		t.Errorf("%d runners started and %d were removed", started, removed)
	}
}

// reported returns a script step in which the reporter sends p.
func reported(p protocol.Progress) fake.Step { return fake.Step{Progress: &p} }

func writeStep(name, content string) fake.Step {
	return fake.Step{Write: &fake.File{Path: name, Content: content}}
}

// reportPage returns the page of a Playwright HTML report whose results have
// the given title.
func reportPage(t *testing.T, title string) string {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	entry, err := w.Create("report.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(entry).Encode(map[string]string{"title": title}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return `<!DOCTYPE html><script>let report</script><template id="playwrightReportBase64">data:application/zip;base64,` +
		base64.StdEncoding.EncodeToString(data.Bytes()) + `</template>`
}

// embeddedReport returns the results in a report page.
func embeddedReport(t *testing.T, page []byte) string {
	t.Helper()
	_, rest, _ := strings.Cut(string(page), "base64,")
	encoded, _, _ := strings.Cut(rest, "<")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := r.Open("report.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestTestRunKeepsResultsAndArtifactsWithoutSecrets(t *testing.T) {
	t.Parallel()
	const secret, other = `S3cret "va/lue"&+`, "staging-only-value"
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	dev.createSecret(t, "QA_PASSWORD", secret).Want(t, 201, nil)
	stg.createSecret(t, "QA_PASSWORD", other).Want(t, 201, nil)
	inJSON, err := json.Marshal(secret)
	if err != nil {
		t.Fatal(err)
	}
	basic := base64.StdEncoding.EncodeToString([]byte("qa:" + secret))
	forbidden := []string{secret, other, url.QueryEscape(secret), url.PathEscape(secret), string(inJSON[1 : len(inJSON)-1]), basic[6:18], "va/lue"}
	stack.KeepSecret(forbidden...)

	file := "tests/api/availability.spec.ts"
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 4}),
		{Stdout: "logging in with " + secret}, {Stderr: "GET /login?p=" + url.QueryEscape(secret)}, {Stdout: "Authorization: Basic " + basic},
		reported(protocol.Progress{Kind: "test", ID: "a", Title: "accepts " + secret, File: file, Line: 3}),
		reported(protocol.Progress{Kind: "test_end", ID: "a", Title: "accepts " + secret, File: file, Line: 3, Status: "passed", Final: true, DurationMS: 12}),
		reported(protocol.Progress{Kind: "test", ID: "b", Title: "sometimes", File: file, Line: 9}),
		reported(protocol.Progress{Kind: "test_end", ID: "b", Title: "sometimes", File: file, Line: 9, Status: "failed", Error: "first try"}),
		reported(protocol.Progress{Kind: "test", ID: "b", Title: "sometimes", File: file, Line: 9, Attempt: 1}),
		reported(protocol.Progress{Kind: "test_end", ID: "b", Title: "sometimes", File: file, Line: 9, Attempt: 1, Status: "flaky", Final: true}),
		reported(protocol.Progress{Kind: "test", ID: "c", Title: "rejects", File: file, Line: 20}),
		reported(protocol.Progress{Kind: "test_end", ID: "c", Title: "rejects", File: file, Line: 20, Status: "failed", Final: true, Error: `expected {"p":` + string(inJSON) + `}`}),
		reported(protocol.Progress{Kind: "test_end", ID: "d", Title: "later", File: file, Line: 30, Status: "skipped", Final: true}),
		writeStep("report.json", `{"suites":[{"title":`+string(inJSON)+`}]}`),
		writeStep("report/index.html", reportPage(t, "accepts "+secret)),
		writeStep("report/data/0123.md", "attached "+secret),
		writeStep("report/trace/index.html", "the viewer of Playwright"),
		writeStep("test-results/accepts-S3cret-va-lue-/error-context.md", "- textbox: "+secret),
		writeStep("test-results/rejects/body.json", `{"p":`+string(inJSON)+`}`),
	}})
	launched := dev.launch(t, map[string]any{"files": []string{file}, "tags": []string{"@smoke", "@a.b"}, "retries": 1})
	if launched.Status != "queued" || launched.StartedAt != nil || launched.LaunchedBy == nil || launched.LaunchedBy.ID != dev.account.ID {
		t.Errorf("launched run = %+v", launched)
	}
	other1 := stg.launch(t, map[string]any{"mode": "ui_live"})

	run := dev.awaitRun(t, launched.ID, finished)
	if run.Status != "failed" || run.failureCode() != "TESTS_FAILED" || run.Counts != (testCounts{4, 1, 1, 1, 1}) || run.DurationMS <= 0 ||
		run.Environment.Name != "dev" || run.Environment.WebBaseURL != "https://dev.acme.test" || run.AssetsCommit == "" || run.OmittedArtifactCount != 0 {
		t.Errorf("run = %+v, %s", run, run.failureCode())
	}
	// A report preview uses full-run counts and excludes private source details.
	preview := dev.srv.Do(t, "GET", testRunsPath(dev.project)+"/"+run.ID+"/report-preview", dev.account.AccessToken, nil)
	var summary struct {
		Status           string
		Counts           testCounts
		ResultsTruncated bool
	}
	preview.Want(t, 200, &summary)
	if summary.Status != "failed" || summary.Counts != (testCounts{4, 1, 1, 1, 1}) {
		t.Errorf("report preview = %+v", summary)
	}
	for _, private := range []string{secret, file, "https://", "first try", "chatThreadId"} {
		if strings.Contains(string(preview.Body), private) {
			t.Errorf("preview contains private data %q", private)
		}
	}
	dev.srv.Do(t, "GET", testRunsPath(dev.project)+"/"+run.ID+"/report-preview", "", nil).Want(t, 401, nil)
	results, total := dev.results(t, run.ID, "")
	if total != 4 || len(results) != 4 {
		t.Fatalf("results = %+v, want 4", results)
	}
	if r := results[0]; r.Title != "accepts [REDACTED]" || r.File != file || r.Line != 3 || r.Status != "passed" || r.DurationMS != 12 || r.Attempts != 1 {
		t.Errorf("passed test = %+v", r)
	}
	if r := results[1]; r.Status != "flaky" || r.Attempts != 2 || r.Error != "first try" {
		t.Errorf("flaky test = %+v", r)
	}
	if r := results[2]; r.Error != `expected {"p":"[REDACTED]"}` {
		t.Errorf("failed test = %+v", r)
	}
	if failed, total := dev.results(t, run.ID, "?status=failed&limit=1"); total != 1 || failed[0].ID != "c" {
		t.Errorf("failed tests = %+v", failed)
	}

	contents := map[string]string{}
	kinds := map[string]string{}
	for _, a := range dev.artifacts(t, run.ID) {
		kinds[a.Name] = a.Kind
		if a.ExpiresAt == nil {
			t.Errorf("%s never expires", a.Name)
		}
		res := dev.srv.Do(t, "GET", artifactPath(a.ID, url.PathEscape(a.Name)), dev.account.AccessToken, nil)
		res.Want(t, 200, nil)
		contents[a.Name] = string(res.Body)
		if a.Name == "index.html" {
			contents["report data"] = embeddedReport(t, res.Body)
			attached := dev.srv.Do(t, "GET", artifactPath(a.ID, "data/0123.md"), dev.account.AccessToken, nil)
			attached.Want(t, 200, nil)
			contents["attached"] = string(attached.Body)
			dev.srv.Do(t, "GET", artifactPath(a.ID, "trace/index.html"), dev.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
		}
	}
	// The last characters of the Base64 hold two bits of the secret.
	want := map[string]string{
		"run.log":     "logging in with [REDACTED]\nGET /login?p=[REDACTED]\nAuthorization: Basic cWE6[REDACTED]s=\n",
		"report.json": `{"suites":[{"title":"[REDACTED]"}]}`,
		"report data": `{"title":"accepts [REDACTED]"}` + "\n",
		"attached":    "attached [REDACTED]",
		"test-results/accepts-[REDACTED]/error-context.md": "- textbox: [REDACTED]",
		"test-results/rejects/body.json":                   `{"p":"[REDACTED]"}`,
	}
	for name, content := range want {
		if contents[name] != content {
			t.Errorf("%s = %q, want %q", name, contents[name], content)
		}
	}
	for name, kind := range map[string]string{"run.log": "log", "report.json": "report", "index.html": "report", "test-results/rejects/body.json": "attachment"} {
		if kinds[name] != kind {
			t.Errorf("kind of %s = %q, want %s", name, kinds[name], kind)
		}
	}
	if len(kinds) != 5 {
		t.Errorf("artifacts = %v, want 5", kinds)
	}
	for name, content := range contents {
		for _, value := range forbidden {
			if strings.Contains(name+content, value) {
				t.Errorf("%s contains %q", name, value)
			}
		}
	}

	stg.awaitRun(t, other1.ID, finished)
	requests := stack.RunnerRequests(t)
	i := slices.IndexFunc(requests, func(r fake.Request) bool { return r.Labels["test_run"] == run.ID })
	j := slices.IndexFunc(requests, func(r fake.Request) bool { return r.Labels["test_run"] == other1.ID })
	if i < 0 || j < 0 || len(requests) != 2 {
		t.Fatalf("requests = %+v, want one for each run", requests)
	}
	if e := requests[i].Env; e["QA_PASSWORD"] != secret || e["RUNNER_MODE"] != "api_only" || e["WEB_BASE_URL"] != "https://dev.acme.test/" ||
		e["API_BASE_URL"] != "https://api.dev.acme.test/v1/" {
		t.Errorf("environment = %v", e)
	}
	if e := requests[j].Env; e["QA_PASSWORD"] != other || e["RUNNER_MODE"] != "ui_live" || e["API_BASE_URL"] != "https://api.stg.acme.test/v1/" {
		t.Errorf("environment of the other run = %v", e)
	}
	if args := strings.Join(requests[i].Args, " "); !strings.Contains(args, `--grep=(?:^|\s)(?:@smoke|@a\.b)(?=\s|$)`) || !strings.Contains(args, "--retries=1") {
		t.Errorf("arguments = %s", args)
	}
	for _, m := range requests[i].Mounts {
		if strings.HasPrefix(m.Target, "/repos") {
			t.Errorf("the run sees product code: %+v", m)
		}
	}
	wantNothingLeft(t, stack, dev.srv)
}

func TestTestRunReportPreviewUsesFullCounts(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "report")
	file := "tests/api/availability.spec.ts"
	steps := []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 100})}
	for i := range 100 {
		status := "passed"
		switch {
		case i >= 95:
			status = "skipped"
		case i >= 90:
			status = "flaky"
		case i >= 85:
			status = "failed"
		}
		id := fmt.Sprintf("test-%d", i)
		steps = append(steps, reported(protocol.Progress{Kind: "test_end", ID: id, Title: id, File: file, Status: status, Final: true}))
	}
	stack.ScriptRunner(t, fake.Script{Match: file, Playwright: steps})
	run := env.launch(t, map[string]any{"files": []string{file}})
	env.awaitRun(t, run.ID, finished)
	var preview struct {
		Counts testCounts
		Status string
	}
	env.srv.Do(t, "GET", testRunsPath(env.project)+"/"+run.ID+"/report-preview", env.account.AccessToken, nil).Want(t, 200, &preview)
	if preview.Counts != (testCounts{100, 85, 5, 5, 5}) {
		t.Errorf("preview counts = %+v", preview.Counts)
	}
}

func TestTestRunReportPreviewForEmptySkippedAndTruncated(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "report")
	for _, scenario := range []struct {
		tag                     string
		passed, failed, skipped int
		truncated               bool
	}{
		{"@empty-report", 0, 0, 0, false},
		{"@skipped-report", 0, 0, 2, false},
		{"@truncated-report", 5000, 1250, 0, true},
	} {
		total := scenario.passed + scenario.failed + scenario.skipped
		steps := []fake.Step{reported(protocol.Progress{Kind: "begin", Total: total})}
		for i := range total {
			status := "passed"
			if i >= scenario.passed+scenario.failed {
				status = "skipped"
			} else if i >= scenario.passed {
				status = "failed"
			}
			id := fmt.Sprintf("test-%d", i)
			steps = append(steps, reported(protocol.Progress{Kind: "test_end", ID: id, Title: id, Status: status, Final: true}))
		}
		stack.ScriptRunner(t, fake.Script{Match: scenario.tag, Playwright: steps})
		run := env.launch(t, map[string]any{"tags": []string{scenario.tag}})
		env.awaitRun(t, run.ID, finished)
		var preview struct {
			Counts           testCounts
			ResultsTruncated bool
		}
		env.srv.Do(t, "GET", testRunsPath(env.project)+"/"+run.ID+"/report-preview", env.account.AccessToken, nil).Want(t, 200, &preview)
		want := testCounts{total, scenario.passed, scenario.failed, scenario.skipped, 0}
		if preview.Counts != want || preview.ResultsTruncated != scenario.truncated {
			t.Errorf("%s preview = %+v, want counts %+v truncated %t", scenario.tag, preview, want, scenario.truncated)
		}
	}
}

func TestPublicationDraftCanBeSavedAndResumed(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "draft")
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Release report", "summary": "Reviewed"}).Want(t, 200, nil)
	var draft struct {
		Title, Summary, Revision string
		Reviewed                 bool
	}
	env.srv.Do(t, "GET", path, env.account.AccessToken, nil).Want(t, 200, &draft)
	if draft.Title != "Release report" || draft.Summary != "Reviewed" {
		t.Fatalf("draft = %+v", draft)
	}
	if draft.Revision == "" || draft.Reviewed {
		t.Fatalf("new draft review state = %+v", draft)
	}
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, &draft)
	if !draft.Reviewed {
		t.Fatal("review not recorded")
	}
	oldRevision := draft.Revision
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Release report", "summary": "Reviewed"}).Want(t, 200, &draft)
	if !draft.Reviewed || draft.Revision != oldRevision {
		t.Fatalf("unchanged save lost review = %+v", draft)
	}
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Changed", "summary": "Reviewed"}).Want(t, 200, &draft)
	if draft.Reviewed || draft.Revision == oldRevision {
		t.Fatalf("edit retained review = %+v", draft)
	}
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": oldRevision}).Want(t, 409, nil)
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Release report", "summary": "Reviewed"}).Want(t, 200, &draft)
	if draft.Reviewed || draft.Revision == oldRevision {
		t.Fatalf("reverted edit restored old review = %+v", draft)
	}
	member := tr.member(t, env.srv.NewAccount(t, biz.RoleQAEngineer))
	var other struct{ Title, Summary string }
	env.srv.Do(t, "GET", path, member.AccessToken, nil).Want(t, 200, &other)
	if other.Title != "" || other.Summary != "" {
		t.Fatalf("another member saw draft: %+v", other)
	}
	env.srv.Do(t, "GET", path, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	env.srv.Do(t, "PUT", path, member.AccessToken, map[string]any{"title": "Private member draft"}).Want(t, 200, nil)
	env.srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID+"/members/"+member.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	env.srv.Do(t, "GET", path, member.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestPublicationTextReview(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "sensitive")
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct {
		Revision, Summary string
		Reviewed          bool
		TextIssues        []struct {
			Section string
			Blocked bool
		}
	}
	save := func(summary string) {
		t.Helper()
		env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"summary": summary}).Want(t, 200, &draft)
	}
	review := func(ack bool) {
		t.Helper()
		env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision, "acknowledgePersonalInformation": ack}).Want(t, 200, &draft)
	}
	save("Contact person@example.com")
	review(false)
	if draft.Reviewed || len(draft.TextIssues) != 1 || draft.TextIssues[0].Blocked {
		t.Fatalf("warning review = %+v", draft)
	}
	review(true)
	if !draft.Reviewed {
		t.Fatal("acknowledged warning was not reviewed")
	}
	save("contains xy")
	review(false)
	if !draft.Reviewed {
		t.Fatal("initial review was not recorded")
	}
	env.createSecret(t, "QA_SHORT", "xy").Want(t, 201, nil)
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 409, nil)
	draft.Reviewed = false
	draft.Summary = ""
	env.srv.Do(t, "GET", path, env.account.AccessToken, nil).Want(t, 200, &draft)
	if draft.Reviewed || draft.Summary != "" {
		t.Fatal("new secret did not invalidate review or was echoed")
	}
	review(true)
	if draft.Reviewed || len(draft.TextIssues) != 1 || !draft.TextIssues[0].Blocked {
		t.Fatalf("known secret review = %+v", draft)
	}
	save("No sensitive text")
	review(false)
	if !draft.Reviewed {
		t.Fatal("corrected text was not reviewed")
	}
}
