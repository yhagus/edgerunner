package runner

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
)

func TestPlaywrightRun(t *testing.T) {
	t.Parallel()
	const secret = "environment-secret-value"
	l := newLab(t)
	l.script(t, fake.Script{Match: "login.spec.ts", Playwright: []fake.Step{
		{Progress: &protocol.Progress{Kind: "begin", Total: 2}},
		{Progress: &protocol.Progress{Kind: "test", ID: "a", Title: "signs in", File: "tests/browser/login.spec.ts", Line: 3}},
		{Stdout: "a log line"},
		{Progress: &protocol.Progress{Kind: "test_end", ID: "a", Status: "failed", Error: "timeout"}},
		{Progress: &protocol.Progress{Kind: "test_end", ID: "a", Attempt: 1, Status: "flaky", Final: true, DurationMS: 1500}},
		{Progress: &protocol.Progress{Kind: "test_end", ID: "b", Status: "failed", Final: true}},
		{Progress: &protocol.Progress{Kind: "test_end", ID: "c", Status: "exploded", Final: true}},
		{Write: &fake.File{Path: "report/index.html", Content: "<html>"}},
	}})
	workspace := newWorkspace(t)
	run := biz.PlaywrightRun{Mode: biz.PlaywrightAPI, Files: []string{"tests/browser/login.spec.ts"}, Grep: "--config=/etc/evil", Retries: 1,
		APIBaseURL: "https://api.dev.test", Secrets: map[string]biz.Secret{"QA_PASSWORD": biz.NewSecret(secret), "PATH": biz.NewSecret("/evil")},
		Timeout: time.Minute}
	var seen []biz.PlaywrightEvent
	result, err := l.create(t, workspace).Playwright(t.Context(), run, func(e biz.PlaywrightEvent) { seen = append(seen, e) })
	if err != nil {
		t.Fatal(err)
	}

	signIn := biz.PlaywrightTest{ID: "a", Title: "signs in", File: "tests/browser/login.spec.ts", Line: 3}
	want := []biz.PlaywrightEvent{
		biz.TestsFound{Total: 2},
		biz.TestStarted{Test: signIn},
		biz.RunLog{Text: "a log line"},
		biz.TestFinished{Test: biz.PlaywrightTest{ID: "a"}, Status: biz.TestFailed, Error: "timeout"},
		biz.TestFinished{Test: biz.PlaywrightTest{ID: "a", Attempt: 1}, Status: biz.TestFlaky, Final: true, Duration: 1500 * time.Millisecond},
		biz.TestFinished{Test: biz.PlaywrightTest{ID: "b"}, Status: biz.TestFailed, Final: true},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("events = %+v, want %+v", seen, want)
	}
	if result.Outcome != biz.RunFailed || result.Flaky != 1 || result.Failed != 1 || result.Passed != 0 || result.Unreadable != 1 || result.ExitCode != 1 {
		t.Errorf("result = %+v", result)
	}
	if content, err := os.ReadFile(filepath.Join(workspace.ArtifactsDir, "report/index.html")); err != nil || string(content) != "<html>" {
		t.Errorf("report = %q, %v", content, err)
	}

	request := l.requests(t)[0]
	if request.Program != fake.ProgramPlaywright || !slices.Contains(request.Args, "--grep=--config=/etc/evil") ||
		request.Args[len(request.Args)-1] != `/qa/tests/browser/login\.spec\.ts$` {
		t.Errorf("arguments = %q", request.Args)
	}
	if e := request.Env; e["QA_PASSWORD"] != secret || e["API_BASE_URL"] != "https://api.dev.test" || e["RUNNER_MODE"] != "api_only" || e["PATH"] == "/evil" {
		t.Errorf("environment = %v", e)
	}
	if strings.Contains(strings.Join(request.Args, " ")+l.logs.String(), secret) {
		t.Error("the Environment Secret is in the arguments or the log")
	}
}

func TestPlaywrightWithoutAScript(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	result, err := l.create(t, newWorkspace(t)).Playwright(t.Context(), biz.PlaywrightRun{Timeout: time.Minute}, func(biz.PlaywrightEvent) {})
	if err != nil || result.Outcome != biz.RunCompleted || result.Passed != 1 {
		t.Errorf("result = %+v, %v, want one passed test", result, err)
	}
}
