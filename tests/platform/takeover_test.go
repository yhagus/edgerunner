package platform_test

import (
	"encoding/binary"
	"encoding/json"
	"image/color"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// takeoverView is who controls a browser, as the API and the events tell it.
type takeoverView struct {
	Holder     *struct{ User userRef }
	Automation string
	Ended      *struct {
		Reason string
		User   userRef
	}

	TimeLimitAt *time.Time
	PausedMs    float64
}

func (v takeoverView) reason() string {
	if v.Ended == nil {
		return ""
	}
	return v.Ended.Reason
}

type heldTakeover struct {
	TakeoverID string
	Takeover   takeoverView
	ExpiresAt  time.Time
}

// newTakeoverStage is a previewStage where control ends quickly.
func newTakeoverStage(t *testing.T) previewStage {
	t.Helper()
	stack := support.NewStack(t, map[string]string{"TAKEOVER_LOCK_TTL": "3s", "TAKEOVER_RECONNECT_GRACE": "1s"})
	p := previewStage{stack: stack, worker: stack.Start(t, "worker"), api: stack.Start(t, "api")}
	p.environment = newTracker(t, p.api).environment(t, "dev")
	return p
}

// launchLive starts a live run and waits for its browser.
func (p previewStage) launchLive(t *testing.T) testRun {
	t.Helper()
	return p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live"}), "live")
}

func (p previewStage) claim(t *testing.T, run testRun, by support.Account, viewerID string) heldTakeover {
	t.Helper()
	var held heldTakeover
	p.api.Do(t, "POST", p.path(run)+"/takeover", by.AccessToken, map[string]string{"viewerId": viewerID}).Want(t, http.StatusOK, &held)
	return held
}

func (p previewStage) release(t *testing.T, run testRun, by support.Account, takeoverID string) {
	t.Helper()
	p.api.Do(t, "POST", p.path(run)+"/takeover/release", by.AccessToken, map[string]string{"takeoverId": takeoverID}).Want(t, http.StatusNoContent, nil)
}

func (p previewStage) takeover(t *testing.T, run testRun, by support.Account) takeoverView {
	t.Helper()
	var view takeoverView
	p.api.Do(t, "GET", p.path(run)+"/takeover", by.AccessToken, nil).Want(t, http.StatusOK, &view)
	return view
}

// awaitTakeover reads events up to the next one about a takeover, which must
// tell this.
func awaitTakeover(t *testing.T, events *viewer, automation, reason string) takeoverView {
	t.Helper()
	for {
		event, ok := events.next()
		if !ok {
			t.Fatalf("the stream ended without a takeover event %s %s", automation, reason)
		}
		if event.Type != "takeover" {
			continue
		}
		var view takeoverView
		if err := json.Unmarshal([]byte(event.Data), &view); err != nil {
			t.Fatal(err)
		}
		if view.Automation != automation || view.reason() != reason || (view.Holder == nil) != (reason != "") {
			t.Fatalf("event = %s, want %s %s", event.Data, automation, reason)
		}
		return view
	}
}

func keyEvent(key byte, down bool) []byte {
	message := []byte{4, 0, 0, 0, 0, 0, 0, key}
	if down {
		message[1] = 1
	}
	return message
}

func pointerEvent(buttons byte, x, y uint16) []byte {
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16([]byte{5, buttons}, x), y)
}

func send(t *testing.T, screen *support.Screen, messages ...[]byte) {
	t.Helper()
	for _, message := range messages {
		if err := screen.Send(message); err != nil {
			t.Fatal(err)
		}
	}
}

func (p previewStage) input(t *testing.T) []fake.Input {
	t.Helper()
	input, err := fake.ReadInput(p.stack.Env["RUNNER_FAKE_DIR"])
	if err != nil {
		t.Fatal(err)
	}
	for i := range input {
		input[i].RunnerID = ""
	}
	return input
}

// awaitInput waits until the browser got something that is as wanted.
func (p previewStage) awaitInput(t *testing.T, what string, wanted func([]fake.Input) bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !wanted(p.input(t)); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the browser never got %s, but %+v", what, p.input(t))
		}
	}
}

// awaitControl waits until what screen sends reaches the browser. The claim is
// answered a moment before the preview, in another process, knows of it.
func (p previewStage) awaitControl(t *testing.T, screen *support.Screen) {
	t.Helper()
	probe := fake.Input{X: 7, Y: 7}
	for deadline := time.Now().Add(20 * time.Second); !slices.Contains(p.input(t), probe); time.Sleep(20 * time.Millisecond) {
		send(t, screen, pointerEvent(0, 7, 7))
		if time.Now().After(deadline) {
			t.Fatal("the holder never got control")
		}
	}
}

func contains(wanted ...fake.Input) func([]fake.Input) bool {
	return func(input []fake.Input) bool {
		return !slices.ContainsFunc(wanted, func(w fake.Input) bool { return !slices.Contains(input, w) })
	}
}

func TestTakeoverGivesTheBrowserToOneTab(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	passed := protocol.Progress{Kind: "test_end", ID: "a", Title: "works", File: "tests/browser/a.spec.ts", Line: 1, Status: "passed", Final: true}
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}), paint("#ff0000"), {WaitFor: "action"}, paint("#0000ff"), {WaitFor: "over"}, reported(passed),
	}})
	run := p.launchLive(t)
	engineer, admin, onlooker := p.api.SignIn(t, biz.RoleQAEngineer), p.member(t, p.api.SignIn(t, biz.RoleAdmin)), p.member(t, p.api.SignIn(t, biz.RoleViewer))
	events := p.watchRun(t, p.stack, onlooker, run.ID)
	tab := p.api.OpenPreview(t, p.path(run), engineer)
	screen := support.WatchScreen(t, tab)
	var others []*support.Screen
	for _, account := range []support.Account{engineer, admin, onlooker} {
		others = append(others, support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), account)))
	}
	if got := p.takeover(t, run, onlooker); got.Holder != nil || got.Automation != "running" || got.TimeLimitAt == nil || time.Until(*got.TimeLimitAt) < time.Minute {
		t.Errorf("before the takeover = %+v", got)
	}

	held := p.claim(t, run, engineer, tab.ViewerID)
	if held.TakeoverID == "" || held.Takeover.Holder == nil || held.Takeover.Holder.User.ID != engineer.ID || time.Until(held.ExpiresAt) <= 0 {
		t.Errorf("claim = %+v", held)
	}
	view := awaitTakeover(t, events, "pausing", "")
	if view.Holder.User.ID != engineer.ID || view.Holder.User.Name == "" {
		t.Errorf("event = %+v", view)
	}
	elsewhere := p.api.SignIn(t, biz.RoleQAEngineer)
	for _, account := range []support.Account{engineer, elsewhere} { // From another tab and from another session.
		res := p.api.Do(t, "POST", p.path(run)+"/takeover", account.AccessToken, nil)
		res.WantError(t, 409, "TAKEOVER_HELD")
		var problem struct {
			Details []struct {
				Field  string
				Errors []string
			}
		}
		res.Want(t, 409, &problem)
		if len(problem.Details) != 1 || problem.Details[0].Field != "holder" || problem.Details[0].Errors[0] != view.Holder.User.Name+" has control of the browser" {
			t.Errorf("problem = %+v", problem)
		}
	}
	// The ID does not help another session.
	p.api.Do(t, "PUT", p.path(run)+"/takeover", elsewhere.AccessToken, map[string]string{"takeoverId": held.TakeoverID}).WantError(t, 409, "TAKEOVER_LOST")
	p.release(t, run, elsewhere, held.TakeoverID)
	if got := p.takeover(t, run, onlooker); got.Holder == nil || got.Holder.User.ID != engineer.ID || got.Automation != "pausing" {
		t.Errorf("during the takeover = %+v", got)
	}

	// An action is under way, and the holder can already help it.
	p.awaitControl(t, screen)
	for i, other := range others {
		send(t, other, keyEvent(byte('0'+i), true), pointerEvent(1, 100, 100))
	}
	send(t, screen, keyEvent('a', true), keyEvent('a', false), pointerEvent(1, 30, 40))
	p.awaitInput(t, "the click", contains(fake.Input{Key: 'a', Down: true}, fake.Input{Key: 'a'}, fake.Input{X: 30, Y: 40, Buttons: 1}))

	p.stack.SignalRunner(t, "action")
	awaitTakeover(t, events, "paused", "")
	if got := p.takeover(t, run, onlooker); got.Automation != "paused" {
		t.Errorf("automation = %q, want paused", got.Automation)
	}
	time.Sleep(300 * time.Millisecond)
	if picture := others[0].Picture(); picture.RGBAAt(1, 1) != red {
		t.Error("the automation went on during the takeover")
	}

	// The holder leaves with a button and a key pressed.
	send(t, screen, keyEvent('x', true))
	p.awaitInput(t, "x", contains(fake.Input{Key: 'x', Down: true}))
	p.release(t, run, engineer, held.TakeoverID)
	view = awaitTakeover(t, events, "running", "released")
	if view.Ended.User.ID != engineer.ID || view.Ended.User.Name == "" {
		t.Errorf("event = %+v", view)
	}
	p.awaitInput(t, "the release of all that was pressed", contains(fake.Input{Key: 'x'}, fake.Input{X: 30, Y: 40}))
	others[0].Await(t, "blue", support.Shows(1, 1, blue))
	send(t, screen, keyEvent('b', true), pointerEvent(1, 50, 60))
	p.release(t, run, engineer, held.TakeoverID) // Again.

	p.stack.SignalRunner(t, "over")
	support.WantClosed(t, screen.AwaitEnd(t), websocket.CloseNormalClosure, "ended")
	run = p.awaitRun(t, run.ID, finished)
	if run.Status != "passed" || run.PausedMs < 300 || run.PausedMs > run.DurationMS || run.TimeLimitAt == nil {
		t.Errorf("run = %+v", run)
	}
	for _, input := range p.input(t) {
		if input.Key >= '0' && input.Key <= '2' || input.X == 100 || input.Key == 'b' || input.X == 50 {
			t.Errorf("the browser got %+v from somebody without control", input)
		}
	}
	if got := p.takeover(t, run, onlooker); got.Holder != nil || got.Automation != "none" {
		t.Errorf("after the run = %+v", got)
	}
	p.api.Do(t, "POST", p.path(run)+"/takeover", engineer.AccessToken, nil).WantError(t, 409, "TEST_RUN_NOT_LIVE")
	wantNothingLeft(t, p.stack, p.worker)
}

func TestTakeoverEndsByItself(t *testing.T) {
	t.Parallel()
	setRole := func(t *testing.T, p previewStage, by support.Account, role string) {
		t.Helper()
		if _, err := p.stack.OpenDB(t).ExecContext(t.Context(), "UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE name = $2) WHERE user_id = $1", by.ID, role); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		end        func(t *testing.T, p previewStage, run testRun, by support.Account, tab *support.Preview)
		automation string
		reason     string
		// next is what the owner gets who claims again, after a new sign-in. It
		// is 0 for one who cannot sign in.
		next int
		// watches tells that the owner still sees the browser.
		watches bool
	}{
		"closed tab": {func(_ *testing.T, _ previewStage, _ testRun, _ support.Account, tab *support.Preview) {
			tab.Close()
		}, "running", "disconnected", 200, false},
		"crash of the API": {func(t *testing.T, p previewStage, _ testRun, _ support.Account, _ *support.Preview) {
			p.api.Kill(t)
		}, "running", "expired", 200, false},
		"signed out": {func(t *testing.T, p previewStage, _ testRun, by support.Account, _ *support.Preview) {
			p.api.Do(t, "POST", "/api/v1/auth/logout", by.AccessToken, nil).Want(t, 204, nil)
		}, "running", "access_lost", 200, false},
		"deactivated user": {func(t *testing.T, p previewStage, _ testRun, by support.Account, _ *support.Preview) {
			p.api.Do(t, "POST", "/api/v1/users/"+by.ID+"/deactivate", p.api.SignIn(t, biz.RoleAdmin).AccessToken, nil).Want(t, 200, nil)
		}, "running", "access_lost", 0, false},
		"lost permission": {func(t *testing.T, p previewStage, _ testRun, by support.Account, _ *support.Preview) {
			setRole(t, p, by, biz.RoleViewer)
		}, "running", "access_lost", 403, true},
		// They keep the oversight that administrators have of every Project.
		"administrator removed from the Project": {func(t *testing.T, p previewStage, _ testRun, by support.Account, _ *support.Preview) {
			setRole(t, p, by, biz.RoleAdmin)
			p.api.Unshare(t, p.project.ID, by)
		}, "running", "access_lost", 403, true},
		"cancelled run": {func(t *testing.T, p previewStage, run testRun, _ support.Account, _ *support.Preview) {
			p.api.Do(t, "POST", p.path(run)+"/cancel", p.account.AccessToken, nil).Want(t, 200, nil)
		}, "none", "run_ended", 409, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newTakeoverStage(t)
			p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {WaitFor: "action"}, paint("#0000ff"), {Hang: fake.HangUntilCancelled}}})
			by := p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))
			p.environment = p.as(by)
			run := p.launchLive(t)
			// This stream belongs to a process that goes on.
			second := p.stack.Start(t, "api")
			watched := p
			watched.srv = second
			events := watched.watchRun(t, p.stack, watched.member(t, second.SignIn(t, biz.RoleViewer)), run.ID)
			onlooker := support.WatchScreen(t, second.OpenPreview(t, p.path(run), second.SignIn(t, biz.RoleViewer)))
			tab := p.api.OpenPreview(t, p.path(run), by)
			screen := support.WatchScreen(t, tab)
			p.claim(t, run, by, tab.ViewerID)
			// The worker has to know of the takeover before the action ends, or it
			// comes too late to pause the script.
			step := awaitTakeoverStep(t, events)
			p.awaitControl(t, screen)
			p.stack.SignalRunner(t, "action")
			for step != "paused" {
				step = awaitTakeoverStep(t, events)
			}
			send(t, screen, keyEvent('x', true))
			p.awaitInput(t, "x", contains(fake.Input{Key: 'x', Down: true}))
			time.Sleep(4 * time.Second) // The open preview keeps control for longer than the lock lasts.
			if picture := onlooker.Picture(); picture.RGBAAt(1, 1) != red {
				t.Fatal("control ended although the preview is open")
			}
			c.end(t, p, run, by, tab)
			view := awaitTakeover(t, events, c.automation, c.reason)
			if view.Ended.User.ID != by.ID {
				t.Errorf("event = %+v", view)
			}
			if c.automation == "running" { // Else the browser may be gone before the release.
				p.awaitInput(t, "the release of x", contains(fake.Input{Key: 'x'}))
				onlooker.Await(t, "blue", support.Shows(1, 1, blue))
			}
			if c.watches {
				screen.Await(t, "blue", support.Shows(1, 1, blue))
			}
			// Only the owner can have it again.
			second.Do(t, "POST", p.path(run)+"/takeover", watched.member(t, second.SignIn(t, biz.RoleAdmin)).AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
			if c.next != 0 {
				owner := second.Login(t, by.Email, by.Password)
				second.Do(t, "POST", p.path(run)+"/takeover", owner.AccessToken, nil).Want(t, c.next, nil)
			}
		})
	}
}

// The preview of a user who lost access may notice before the worker does. It
// then says why control ended. Here the worker cannot find out by itself.
func TestPreviewTellsThatItsUserLostAccess(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"TAKEOVER_LOCK_TTL": "3s", "TAKEOVER_RECONNECT_GRACE": "1s"})
	direct := stack.Env["DB_ADDR"]
	database := newTCPLink(t, direct)
	stack.Env["DB_ADDR"] = database.addr
	p := previewStage{stack: stack, worker: stack.Start(t, "worker")}
	stack.Env["DB_ADDR"] = direct
	p.api = stack.Start(t, "api")
	p.environment = newTracker(t, p.api).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	p.environment = p.as(p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer)))
	run, admin := p.launchLive(t), p.api.SignIn(t, biz.RoleAdmin)
	tab := p.api.OpenPreview(t, p.path(run), p.account)
	screen := support.WatchScreen(t, tab)
	p.claim(t, run, p.account, tab.ViewerID)
	p.awaitControl(t, screen)

	database.set(linkCut)
	p.api.Unshare(t, p.project.ID, p.account)
	support.WantClosed(t, screen.AwaitEnd(t), websocket.ClosePolicyViolation, "access_lost")
	ended := support.Await(t, 10*time.Second, func() takeoverView { return p.takeover(t, run, admin) },
		func(v takeoverView) bool { return v.Holder == nil }, func(takeoverView) string { return "control never ended" })
	if ended.reason() != "access_lost" {
		t.Errorf("control ended with %q, want access_lost", ended.reason())
	}
	database.set(linkUp)
}

// awaitTakeoverStep returns the automation of the next takeover event.
func awaitTakeoverStep(t *testing.T, events *viewer) string {
	t.Helper()
	for {
		event, ok := events.next()
		if !ok {
			t.Fatal("the stream ended without a takeover event")
		}
		if event.Type == "takeover" {
			var view takeoverView
			if err := json.Unmarshal([]byte(event.Data), &view); err != nil {
				t.Fatal(err)
			}
			return view.Automation
		}
	}
}

func TestTakeoverSurvivesAReconnect(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	run := p.launchLive(t)
	by := p.api.SignIn(t, biz.RoleQAEngineer)
	tab := p.api.OpenPreview(t, p.path(run), by)
	first := support.WatchScreen(t, tab)
	held := p.claim(t, run, by, tab.ViewerID)
	p.awaitControl(t, first)
	tab.Close()

	again := p.api.OpenPreview(t, p.path(run), by)
	second := support.WatchScreen(t, again)
	var renewed heldTakeover
	p.api.Do(t, "PUT", p.path(run)+"/takeover", by.AccessToken, map[string]string{"takeoverId": held.TakeoverID, "viewerId": again.ViewerID}).Want(t, 200, &renewed)
	if renewed.TakeoverID != held.TakeoverID || renewed.Takeover.Holder == nil {
		t.Errorf("renewed = %+v", renewed)
	}
	time.Sleep(4 * time.Second)
	send(t, second, keyEvent('y', true))
	p.awaitInput(t, "y", contains(fake.Input{Key: 'y', Down: true}))
	p.release(t, run, by, held.TakeoverID)
	p.api.Do(t, "PUT", p.path(run)+"/takeover", by.AccessToken, map[string]string{"takeoverId": held.TakeoverID}).WantError(t, 409, "TAKEOVER_LOST")
}

func TestTakeoverAccess(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{WaitFor: "launched"}, paint("#808080"), {Hang: fake.HangUntilCancelled}}})
	run := p.launch(t, map[string]any{"mode": "ui_live"})
	headless := p.launch(t, map[string]any{"mode": "ui_headless"})
	onlooker, by := p.member(t, p.api.SignIn(t, biz.RoleViewer)), p.api.SignIn(t, biz.RoleQAEngineer)
	p.api.Do(t, "POST", p.path(run)+"/takeover", by.AccessToken, nil).WantError(t, 409, "TEST_RUN_NOT_LIVE")
	p.stack.SignalRunner(t, "launched")
	p.awaitPreview(t, run, "live")
	body := map[string]string{"takeoverId": uuid.NewString()}
	p.api.Do(t, "POST", p.path(run)+"/takeover", onlooker.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "PUT", p.path(run)+"/takeover", onlooker.AccessToken, body).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "POST", p.path(run)+"/takeover/release", onlooker.AccessToken, body).WantError(t, 403, "AUTH_FORBIDDEN")
	p.api.Do(t, "POST", p.path(headless)+"/takeover", by.AccessToken, nil).WantError(t, 409, "TEST_RUN_HAS_NO_PREVIEW")
	p.api.Do(t, "GET", p.path(headless)+"/takeover", onlooker.AccessToken, nil).WantError(t, 409, "TEST_RUN_HAS_NO_PREVIEW")
	other := createProject(t, p.api, p.account, "elsewhere")
	p.api.Share(t, other.ID, onlooker)
	elsewhere := testRunsPath(other) + "/" + run.ID
	p.api.Do(t, "POST", elsewhere+"/takeover", by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	p.api.Do(t, "GET", elsewhere+"/takeover", onlooker.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// A copy of the link cannot share control, nor can somebody else's preview
	// have it.
	var link struct{ URL, ViewerID string }
	p.api.Do(t, "POST", p.path(run)+"/preview-links", by.AccessToken, nil).Want(t, 201, &link)
	p.stack.KeepSecret(tokenOf(link.URL))
	theirs := p.api.OpenPreview(t, p.path(run), onlooker)
	stranger := support.WatchScreen(t, theirs)
	original, duplicate := support.WatchScreen(t, p.api.DialPreview(t, link.URL)), support.WatchScreen(t, p.api.DialPreview(t, link.URL))
	held := p.claim(t, run, by, link.ViewerID)
	p.awaitControl(t, original)
	send(t, duplicate, keyEvent('d', true))
	p.release(t, run, by, held.TakeoverID)
	held = p.claim(t, run, by, theirs.ViewerID)
	send(t, stranger, keyEvent('s', true))
	send(t, original, keyEvent('o', true))
	time.Sleep(500 * time.Millisecond)
	if slices.ContainsFunc(p.input(t), func(input fake.Input) bool { return input.Key != 0 }) {
		t.Errorf("the browser got %+v", p.input(t))
	}
	p.release(t, run, by, held.TakeoverID)
	stranger.Await(t, "grey", support.Shows(1, 1, color.RGBA{128, 128, 128, 255}))
}
