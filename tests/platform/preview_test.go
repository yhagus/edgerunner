package platform_test

import (
	"image/color"
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

var (
	red  = color.RGBA{255, 0, 0, 255}
	blue = color.RGBA{0, 0, 255, 255}
	// keyPress and click are what a viewer must not get through.
	keyPress = []byte{4, 1, 0, 0, 0, 0, 0, 'a'}
	click    = []byte{5, 1, 0, 30, 0, 40}
)

func paint(c string) fake.Step { return fake.Step{Screen: &fake.Screen{Color: c}} }

// previewStage is a platform whose API and worker are two processes.
type previewStage struct {
	environment
	stack       *support.Stack
	api, worker *support.Server
}

func newPreviewStage(t *testing.T) previewStage {
	t.Helper()
	stack := support.NewStack(t, nil)
	p := previewStage{stack: stack, worker: stack.Start(t, "worker"), api: stack.Start(t, "api")}
	p.environment = newTracker(t, p.api).environment(t, "dev")
	return p
}

func (p previewStage) path(run testRun) string { return testRunsPath(p.project) + "/" + run.ID }

func (p previewStage) awaitPreview(t *testing.T, run testRun, state string) testRun {
	t.Helper()
	return p.awaitRun(t, run.ID, func(r testRun) bool { return r.Preview == state })
}

func TestLivePreviewShowsTheBrowserToWatch(t *testing.T) {
	t.Parallel()
	p := newPreviewStage(t)
	test := protocol.Progress{Kind: "test_end", ID: "a", Title: "works", File: "tests/browser/a.spec.ts", Line: 1, Status: "passed", Final: true}
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}), {WaitFor: "launched"}, paint("#ff0000"), {WaitFor: "seen"},
		{Screen: &fake.Screen{Color: "#0000ff", X: 100, Y: 100, Width: 50, Height: 50}}, {WaitFor: "over"}, reported(test),
	}})
	run := p.launch(t, map[string]any{"mode": "ui_live", "slowMotionMs": 250})
	if run.Preview != "starting" || run.SlowMotionMs != 250 {
		t.Errorf("run = %+v", run)
	}
	events := p.watchRun(t, p.stack, p.account, run.ID)

	// The viewers are there before the browser is.
	var screens []*support.Screen
	opened := make(chan *support.Preview, 3)
	accounts := []support.Account{p.member(t, p.api.SignIn(t, biz.RoleViewer)), p.api.SignIn(t, biz.RoleQAEngineer), p.api.SignIn(t, biz.RoleAdmin)}
	for _, account := range accounts {
		opened <- p.api.OpenPreview(t, p.path(run), account)
	}
	if got := p.run(t, run.ID); got.Preview != "starting" {
		t.Errorf("preview before the browser = %q", got.Preview)
	}
	p.stack.SignalRunner(t, "launched")
	for range accounts {
		screens = append(screens, support.WatchScreen(t, <-opened))
	}
	for _, s := range screens {
		s.Await(t, "red", support.Shows(120, 120, red))
	}
	if got := p.run(t, run.ID); got.Preview != "live" {
		t.Errorf("preview with a browser = %q", got.Preview)
	}

	// Whatever their role, they only watch.
	for _, s := range screens {
		for _, message := range [][]byte{keyPress, click} {
			if err := s.Send(message); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.stack.SignalRunner(t, "seen")
	for _, s := range screens {
		s.Await(t, "blue", support.Shows(120, 120, blue))
	}
	if input, err := fake.ReadInput(p.stack.Env["RUNNER_FAKE_DIR"]); err != nil || len(input) > 0 {
		t.Errorf("the browser got %+v, %v", input, err)
	}

	p.stack.SignalRunner(t, "over")
	for _, s := range screens {
		support.WantClosed(t, s.AwaitEnd(t), websocket.CloseNormalClosure, "ended")
	}
	if run = p.awaitRun(t, run.ID, finished); run.Status != "passed" || run.Preview != "ended" {
		t.Errorf("run = %+v", run)
	}
	var states []string
	for {
		event, ok := events.next()
		if !ok {
			break
		}
		if event.Type == "preview" {
			states = append(states, event.Data)
		}
	}
	if got := strings.Join(states, " "); got != `{"state":"live"} {"state":"ended"}` {
		t.Errorf("preview events = %s", got)
	}
	for _, request := range p.stack.RunnerRequests(t) {
		if request.Env["RUNNER_SLOW_MOTION"] != "250" {
			t.Errorf("environment = %v", request.Env)
		}
	}
	// Who comes too late learns that.
	_, err := p.api.OpenPreview(t, p.path(run), p.account).Read(make([]byte, 1))
	support.WantClosed(t, err, websocket.CloseNormalClosure, "ended")
	wantNothingLeft(t, p.stack, p.worker)
}

func TestLivePreviewEndsWithTheRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		end    func(t *testing.T, p previewStage, run testRun, account support.Account)
		script []fake.Step
		code   int
		reason string
	}{
		"cancelled": {func(t *testing.T, p previewStage, run testRun, _ support.Account) {
			p.api.Do(t, "POST", p.path(run)+"/cancel", p.account.AccessToken, nil).Want(t, 200, nil)
		}, []fake.Step{{Hang: fake.HangUntilCancelled}}, websocket.CloseNormalClosure, "ended"},
		"crash of the runner": {func(t *testing.T, p previewStage, _ testRun, _ support.Account) {
			p.stack.SignalRunner(t, "crash")
		}, []fake.Step{{WaitFor: "crash"}, {Crash: true}}, websocket.CloseNormalClosure, "ended"},
		"shutdown of the worker": {func(t *testing.T, p previewStage, _ testRun, _ support.Account) {
			p.worker.Stop(t)
		}, []fake.Step{{Hang: fake.HangForever}}, websocket.CloseNormalClosure, "ended"},
		"shutdown of the API": {func(t *testing.T, p previewStage, _ testRun, _ support.Account) {
			p.api.Stop(t)
		}, []fake.Step{{Hang: fake.HangForever}}, websocket.CloseGoingAway, "shutdown"},
		"deactivated user": {func(t *testing.T, p previewStage, _ testRun, account support.Account) {
			p.api.Do(t, "POST", "/api/v1/users/"+account.ID+"/deactivate", p.api.SignIn(t, biz.RoleAdmin).AccessToken, nil).Want(t, 200, nil)
		}, []fake.Step{{Hang: fake.HangForever}}, websocket.ClosePolicyViolation, "access_lost"},
		"crash of the worker": {func(t *testing.T, p previewStage, _ testRun, _ support.Account) {
			p.worker.Kill(t)
		}, []fake.Step{{Hang: fake.HangForever}}, websocket.CloseInternalServerErr, "lost"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPreviewStage(t)
			p.stack.ScriptRunner(t, fake.Script{Playwright: append([]fake.Step{paint("#ff0000")}, c.script...)})
			account := p.member(t, p.api.NewAccount(t, biz.RoleViewer))
			run := p.launch(t, map[string]any{"mode": "ui_live"})
			screen := support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), account))
			screen.Await(t, "red", support.Shows(1, 1, red))
			c.end(t, p, run, account)
			support.WantClosed(t, screen.AwaitEnd(t), c.code, c.reason)
		})
	}
}

func TestLivePreviewAccess(t *testing.T) {
	t.Parallel()
	p := newPreviewStage(t)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	p.api.Do(t, "POST", testRunsPath(p.project), p.account.AccessToken,
		map[string]any{"targetEnvironmentId": p.id, "mode": "ui_headless", "slowMotionMs": 100}).WantError(t, 400, "VALIDATION_FAILED")
	p.api.Do(t, "POST", testRunsPath(p.project), p.account.AccessToken,
		map[string]any{"targetEnvironmentId": p.id, "mode": "ui_live", "slowMotionMs": 60_000}).WantError(t, 400, "VALIDATION_FAILED")
	run, headless := p.launch(t, map[string]any{"mode": "ui_live"}), p.launch(t, map[string]any{"mode": "ui_headless"})
	p.awaitPreview(t, run, "live")
	viewer := p.member(t, p.api.SignIn(t, biz.RoleViewer))
	if headless.Preview != "none" {
		t.Errorf("preview of a headless run = %q", headless.Preview)
	}
	p.api.Do(t, "POST", p.path(headless)+"/preview-links", viewer.AccessToken, nil).WantError(t, 409, "TEST_RUN_HAS_NO_PREVIEW")
	p.api.Do(t, "GET", p.path(headless)+"/preview", viewer.AccessToken, nil).WantError(t, 409, "TEST_RUN_HAS_NO_PREVIEW")
	p.api.Do(t, "GET", p.path(run)+"/preview", viewer.AccessToken, nil).WantError(t, 400, "WEBSOCKET_REQUIRED")
	p.api.Do(t, "GET", p.path(run)+"/preview", "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	elsewhere := testRunsPath(createProject(t, p.api, p.account, "elsewhere")) + "/" + run.ID
	p.api.Do(t, "POST", elsewhere+"/preview-links", viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.api.Do(t, "GET", elsewhere+"/preview", viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	var link struct{ URL string }
	p.api.Do(t, "POST", p.path(run)+"/preview-links", viewer.AccessToken, nil).Want(t, 201, &link)
	p.stack.KeepSecret(tokenOf(link.URL))
	dial := func(url, origin string) int {
		t.Helper()
		header := http.Header{}
		if origin != "" {
			header.Set("Origin", origin)
		}
		conn, res, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(p.api.URL, "http")+url, header)
		if err == nil {
			conn.Close()
		}
		if res == nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	dashboard, _, _ := strings.Cut(p.stack.Env["CORS_ORIGINS"], ",")
	for origin, want := range map[string]int{"": 101, p.api.URL: 101, dashboard: 101, "https://evil.example": 403} {
		if got := dial(link.URL, origin); got != want {
			t.Errorf("a page of %q gets %d, want %d", origin, got, want)
		}
	}
	// The link is for one run only.
	if got := dial(strings.Replace(link.URL, run.ID, headless.ID, 1), ""); got != 401 && got != 403 {
		t.Errorf("the link opens another run: %d", got)
	}

	// A viewer who breaks the protocol is cut off, and only that one.
	good := support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), viewer))
	bad := support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), viewer))
	if err := bad.Send([]byte{99}); err != nil {
		t.Fatal(err)
	}
	support.WantClosed(t, bad.AwaitEnd(t), websocket.CloseProtocolError, "protocol")
	good.Await(t, "the grey screen", support.Shows(1, 1, color.RGBA{128, 128, 128, 255}))
}
