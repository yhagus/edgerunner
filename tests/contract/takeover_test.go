//go:build contract

package contract

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

const (
	loginPassword = "Teapots-4711-secret"
	loginSession  = "s3ssion-0815-of-the-qa-user"
	// loginInterim is the session until the server replaces it, as many do.
	loginInterim = "s3ssion-0001-right-after-login"
	loginToken   = "local-storage-token-0815"
)

// newLoginShop serves a shop that is only there for users with a session. Its
// controls are where a person at the screen expects them, see typeText and
// clickAt.
func newLoginShop(t *testing.T) (baseURL string, rule protocol.Destination) {
	t.Helper()
	mux := http.NewServeMux()
	setSession := func(w http.ResponseWriter, session string) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: session, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	signedIn := func(r *http.Request) bool {
		cookie, err := r.Cookie("sid")
		return err == nil && cookie.Value == loginSession
	}
	page := func(w http.ResponseWriter, content string) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><body style="margin:0">`+content)
	}
	const field, button = `style="position:absolute;left:300px;top:100px;width:200px;height:30px"`, `style="position:absolute;left:300px;top:200px;width:200px;height:80px"`
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if !signedIn(r) {
			page(w, `<title>Login</title><form method="post" action="/login"><input name="password" type="password" aria-label="Password" `+field+`><button `+button+`>Sign in</button></form>`)
			return
		}
		page(w, `<title>Shop</title><script>localStorage.setItem('token', '`+loginToken+`')</script>
<button `+button+` onclick="document.body.style.background = '#00ff00'; this.textContent = 'Bought'">Buy</button>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		next := "/"
		if r.FormValue("password") == loginPassword {
			setSession(w, loginInterim)
			next = "/welcome"
		}
		http.Redirect(w, r, next, http.StatusSeeOther)
	})
	mux.HandleFunc("GET /welcome", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("sid"); err == nil && cookie.Value == loginInterim {
			setSession(w, loginSession)
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		if !signedIn(r) {
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	return serveOnHost(t, mux)
}

// showsLogin tells whether a picture has the button of the login.
func showsLogin(p *image.RGBA) bool {
	grey := func(c color.RGBA) bool { return c.R == c.G && c.G == c.B && c.R > 220 && c.R < 250 }
	return count(p, image.Rect(310, 200+barHeight, 490, 270+barHeight), grey) > 8000
}

// barHeight is that of the bars of the browser window above the page.
const barHeight = 87

// clickAt clicks a point of the page with the pointer of the screen.
func clickAt(t *testing.T, screen *support.Screen, x, y uint16) {
	t.Helper()
	for _, buttons := range []byte{0, 1, 0} {
		message := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16([]byte{5, buttons}, x), y+barHeight)
		if err := screen.Send(message); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond) // As a person does.
	}
}

// Keysyms of keys without a character.
const (
	keyEnter   = 0xff0d
	keyControl = 0xffe3
)

func pressKey(t *testing.T, screen *support.Screen, symbol uint32, down bool) {
	t.Helper()
	message := []byte{4, 0, 0, 0}
	if down {
		message[1] = 1
	}
	if err := screen.Send(binary.BigEndian.AppendUint32(message, symbol)); err != nil {
		t.Fatal(err)
	}
}

func typeText(t *testing.T, screen *support.Screen, text string) {
	t.Helper()
	for _, char := range text {
		pressKey(t, screen, uint32(char), true)
		pressKey(t, screen, uint32(char), false)
	}
}

// TestPersonSignsInForATest is what Interactive Takeover is for: a test waits
// at a login, a person does that by hand, and later runs start signed in.
func TestPersonSignsInForATest(t *testing.T) {
	t.Parallel()
	shop, rule := newLoginShop(t)
	s := newStage(t, shop, shop, []protocol.Destination{rule}, map[string]string{"TAKEOVER_RECONNECT_GRACE": "2s"})
	s.stack.KeepSecret(loginPassword, loginSession, loginInterim, loginToken)
	// The test may take less time than the person does.
	s.addTestSpec(t, "tests/browser/buy.spec.ts", `
import { test, expect } from '@playwright/test';
test('buys', async ({ page }) => {
  test.setTimeout(12_000);
  await page.goto(process.env.WEB_BASE_URL!);
  await page.getByRole('button', { name: 'Buy' }).click();
  await expect(page.getByRole('button')).toHaveText('Bought');
});
`)
	s.addTestSpec(t, "tests/api/me.spec.ts", `
import { test, expect } from '@playwright/test';
test('knows me', async ({ request }) => {
  expect((await request.get(process.env.API_BASE_URL + 'api/me')).status()).toBe(200);
});
`)
	run := s.launch(t, biz.PlaywrightLive, map[string]any{"files": []string{"tests/browser/buy.spec.ts"}, "slowMotionMs": 100})
	path := s.project + "/test-runs/" + run.ID
	preview := s.api.OpenPreview(t, path, s.engineer)
	screen := support.WatchScreen(t, preview)
	other := support.WatchScreen(t, s.api.OpenPreview(t, path, s.member(t, biz.RoleAdmin)))
	screen.Await(t, "the login", showsLogin)
	time.Sleep(time.Second) // The click on "Buy" waits by now.

	var held struct{ TakeoverID string }
	s.call(t, "POST", "/test-runs/"+run.ID+"/takeover", map[string]string{"viewerId": preview.ViewerID}, http.StatusOK, &held)
	claimed := time.Now()
	// Only the launcher may claim control. A second session of the launcher
	// passes that check and competes with the first for the same browser.
	s.api.Do(t, "POST", path+"/takeover", s.api.SignIn(t, biz.RoleAdmin).AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	s.api.Do(t, "POST", path+"/takeover", s.api.SignIn(t, biz.RoleQAEngineer).AccessToken, nil).WantError(t, 409, "TAKEOVER_HELD")
	automation := func() string {
		var view struct{ Automation string }
		s.call(t, "GET", "/test-runs/"+run.ID+"/takeover", nil, http.StatusOK, &view)
		return view.Automation
	}
	if got := automation(); got != "pausing" {
		t.Errorf("automation = %q while an action waits, want pausing", got)
	}
	time.Sleep(time.Until(claimed.Add(13 * time.Second))) // Longer than the test has.
	clickAt(t, other, 400, 240)                           // Somebody who only watches.
	clickAt(t, screen, 400, 115)
	typeText(t, screen, loginPassword)
	keepPicture(t, "6-typed", screen.Picture())
	clickAt(t, screen, 400, 240)
	// The action that waited goes on, and the automation stops before the next.
	screen.Await(t, "the shop after the login", mostly(green))
	for deadline := time.Now().Add(20 * time.Second); automation() != "paused"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("automation = %q, want paused\n%s", automation(), s.worker.Logs())
		}
	}
	time.Sleep(2 * time.Second)
	screen.Await(t, "the shop with nothing in front of it", mostly(green))

	var saved struct {
		ID, Label        string
		Cookies, Origins int
	}
	s.call(t, "POST", "/test-runs/"+run.ID+"/auth-states", map[string]any{"label": "QA user", "takeoverId": held.TakeoverID}, http.StatusCreated, &saved)
	if saved.Cookies != 1 || saved.Origins != 1 {
		t.Errorf("saved = %+v", saved)
	}
	s.call(t, "POST", "/test-runs/"+run.ID+"/takeover/release", map[string]string{"takeoverId": held.TakeoverID}, http.StatusNoContent, nil)
	run = s.await(t, run.ID, finished)
	if run.Status != "passed" {
		t.Errorf("run = %+v, %+v\n%v", run, run.Failure, s.statuses(t, run.ID))
	}
	s.wantNoLogin(t, run.ID)

	for name, c := range map[string]struct {
		mode      biz.PlaywrightMode
		selection map[string]any
		status    string
	}{
		"browser":               {biz.PlaywrightHeadless, map[string]any{"files": []string{"tests/browser/buy.spec.ts"}, "authStateId": saved.ID}, "passed"},
		"API":                   {biz.PlaywrightAPI, map[string]any{"files": []string{"tests/api/me.spec.ts"}, "authStateId": saved.ID}, "passed"},
		"API without the state": {biz.PlaywrightAPI, map[string]any{"files": []string{"tests/api/me.spec.ts"}}, "failed"},
	} {
		again := s.await(t, s.launch(t, c.mode, c.selection).ID, finished)
		if again.Status != c.status {
			t.Errorf("%s = %+v, %+v", name, again, again.Failure)
		}
		s.wantNoLogin(t, again.ID)
	}
}

// wantNoLogin looks for the login of the gated shop in all texts of a run.
func (s stage) wantNoLogin(t *testing.T, id string) {
	t.Helper()
	for _, a := range s.artifacts(t, id) {
		for name, text := range texts(t, a.Name, a.content) {
			for _, secret := range []string{loginPassword, loginSession, loginInterim, loginToken} {
				if strings.Contains(text, secret) {
					t.Errorf("%s of run %s contains %s", name, id, secret)
				}
			}
		}
	}
}

// live is a live run on a runner without a server around it.
type live struct {
	biz.Runner
	workspace biz.Workspace
	screen    *support.Screen
	ended     chan biz.PlaywrightResult
	// interrupt asks Playwright to stop.
	interrupt context.CancelFunc
}

// playLive runs spec in a live browser on the gated shop. The spec can wait for
// let(name) with hold(name), and write to /artifacts/found.json with found.
func playLive(t *testing.T, spec string) (l live, let func(name string)) {
	t.Helper()
	shop, rule := newLoginShop(t)
	l = live{workspace: newWorkspace(t), ended: make(chan biz.PlaywrightResult, 1)}
	write(t, filepath.Join(l.workspace.AssetsDir, "fixtures/page.html"), "<title>Fixture</title>")
	write(t, filepath.Join(l.workspace.AssetsDir, "tests/browser/live.spec.ts"), `
import { test, expect } from '@playwright/test';
import fs from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';
const shop = process.env.WEB_BASE_URL!;
// Neither of these is an action of Playwright.
const hold = async (name: string) => { while (!fs.existsSync('/artifacts/let-' + name)) await sleep(20); };
const found = (value: unknown) => fs.writeFileSync('/artifacts/found.json', JSON.stringify(value));
const mark = (name: string) => fs.writeFileSync('/artifacts/did-' + name, '');
void [expect, hold, found, mark, shop];
`+spec)
	// Several pages need more processes than the other tests allow.
	runner, err := newLab(t, []protocol.Destination{rule}).Create(t.Context(), biz.RunnerSpec{Workspace: l.workspace,
		Limits: biz.RunnerLimits{MemoryBytes: 2 << 30, CPUs: limits.CPUs, Processes: 1024}})
	if err != nil {
		t.Fatal(err)
	}
	l.Runner = runner
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	l.interrupt = cancel
	go func() {
		result, err := l.Playwright(ctx, biz.PlaywrightRun{Mode: biz.PlaywrightLive, WebBaseURL: shop, APIBaseURL: shop, Timeout: 2 * time.Minute},
			func(event biz.PlaywrightEvent) { t.Logf("%+v", event) })
		if err != nil {
			t.Error(err)
		}
		l.ended <- result
	}()
	conn, err := l.Display(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	l.screen = support.WatchScreen(t, conn)
	return l, func(name string) { write(t, filepath.Join(l.workspace.ArtifactsDir, "let-"+name), "") }
}

// awaitMark waits until the spec called mark.
func (l live) awaitMark(t *testing.T, name string) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !l.did(name); time.Sleep(20 * time.Millisecond) {
		select {
		case result := <-l.ended:
			t.Fatalf("the run ended before %s: %+v", name, result)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the test never did %s", name)
		}
	}
}

func (l live) did(name string) bool {
	_, err := os.Stat(filepath.Join(l.workspace.ArtifactsDir, "did-"+name))
	return err == nil
}

// pause pauses the automation. states tells what became of it.
func (l live) pause(t *testing.T) (states <-chan bool, resume func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	changes := make(chan bool, 10)
	ended := make(chan error, 1)
	go func() { ended <- l.Pause(ctx, func(paused bool) { changes <- paused }) }()
	time.Sleep(200 * time.Millisecond) // The order travels to the browser.
	return changes, func() {
		t.Helper()
		cancel()
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("Pause = %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the pause does not end")
		}
	}
}

func awaitPaused(t *testing.T, states <-chan bool) {
	t.Helper()
	select {
	case paused := <-states:
		if !paused {
			t.Fatal("the automation goes on")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the automation does not pause")
	}
}

func (l live) wantEnd(t *testing.T, outcome biz.RunOutcome, passed int) {
	t.Helper()
	select {
	case result := <-l.ended:
		if result.Outcome != outcome || result.Passed != passed {
			t.Errorf("result = %+v, want %s with %d passed", result, outcome, passed)
		}
	case <-time.After(time.Minute):
		t.Fatal("the run hangs")
	}
}

func TestAutomationPausesAtEveryPlace(t *testing.T) {
	t.Parallel()
	l, let := playLive(t, `
test.describe.configure({ timeout: 6000 });
test('first', async ({ page, browser, context }) => {
  await page.goto(shop);
  mark('ready');
  await hold('early');
  await page.getByRole('button').hover();
  mark('hovered');
  await hold('context');
  const other = await browser.newContext();
  const second = await other.newPage();
  await second.goto(shop);
  mark('opened');
  await hold('popup');
  const opening = context.waitForEvent('page');
  await page.evaluate((url) => { window.open(url); }, shop);
  const popup = await opening;
  mark('popup');
  await popup.getByRole('button').hover();
  mark('hovered-popup');
  await hold('end');
});
test('second', async ({ page }) => {
  mark('second');
  await page.goto(shop);
});
`)
	l.awaitMark(t, "ready")
	// Resuming before the pause took effect is where Playwright would hang.
	for range 2 {
		_, resume := l.pause(t)
		resume()
	}
	let("early")
	l.awaitMark(t, "hovered")

	states, resume := l.pause(t)
	let("context")
	awaitPaused(t, states)
	time.Sleep(7 * time.Second) // More than the test may take.
	if l.did("opened") {
		t.Error("another browser context went on during the pause")
	}
	resume()
	l.awaitMark(t, "opened")

	states, resume = l.pause(t)
	let("popup")
	awaitPaused(t, states)
	resume()
	l.awaitMark(t, "hovered-popup")

	// The test ends, and Playwright pauses before it closes the browser.
	states, resume = l.pause(t)
	let("end")
	awaitPaused(t, states)
	if l.did("second") {
		t.Error("the next test began during the pause")
	}
	resume()
	l.wantEnd(t, biz.RunCompleted, 2)
}

func TestPausedRunCanBeCancelled(t *testing.T) {
	t.Parallel()
	l, let := playLive(t, `
test('waits', async ({ page }) => {
  await page.goto(shop);
  mark('ready');
  await hold('go');
  await page.getByRole('button').hover();
  await page.waitForTimeout(60_000);
});
`)
	l.awaitMark(t, "ready")
	states, resume := l.pause(t)
	defer resume()
	let("go")
	awaitPaused(t, states)
	started := time.Now()
	l.interrupt()
	l.wantEnd(t, biz.RunCancelled, 0)
	if took := time.Since(started); took > 9*time.Second {
		t.Errorf("the run took %s to end", took)
	}
	if _, err := os.Stat(filepath.Join(l.workspace.ArtifactsDir, "report/index.html")); err != nil {
		t.Errorf("no report: %v", err)
	}
}

// What a person can do with a browser beside the page is limited, and none of
// that limits a Test Spec.
func TestBrowserKeepsFilesOfTheRunner(t *testing.T) {
	t.Parallel()
	l, let := playLive(t, `
test('files', async ({ page }) => {
  await page.setContent('<body style="margin:0"><input type="file" style="position:absolute;left:300px;top:200px;width:200px;height:80px;background:#eee">');
  mark('ready');
  await hold('dialog');
  const choosing = page.waitForEvent('filechooser');
  await page.locator('input').click();
  await (await choosing).setFiles('/qa/fixtures/page.html');
  const chosen = await page.locator('input').evaluate((input: HTMLInputElement) => input.files![0].name);
  await page.goto('file:///qa/fixtures/page.html');
  const fixture = await page.title();
  mark('fixture');
  await hold('address');
  found({ chosen, fixture, url: page.url(), text: await page.locator('body').innerText().catch(String) });
});
`)
	l.awaitMark(t, "ready")
	_, resume := l.pause(t)
	field := func(c color.RGBA) bool { return c == color.RGBA{238, 238, 238, 255} }
	before := l.screen.Await(t, "the whole page", func(p *image.RGBA) bool {
		return mostly(color.RGBA{255, 255, 255, 255})(p) && count(p, image.Rect(300, 230+barHeight, 500, 280+barHeight), field) > 9000
	})
	clickAt(t, l.screen, 340, 240)
	time.Sleep(2 * time.Second)
	after := l.screen.Picture()
	keepPicture(t, "7-no-dialog", after)
	different := 0
	for y := 400; y < 800; y++ { // Below the field. A dialog would cover the page.
		for x := range 1280 {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				different++
			}
		}
	}
	if different > 5000 {
		t.Errorf("%d pixels changed after the click: a dialog opened", different)
	}
	resume()
	let("dialog")
	l.awaitMark(t, "fixture")

	_, resume = l.pause(t)
	pressKey(t, l.screen, keyControl, true)
	typeText(t, l.screen, "l")
	pressKey(t, l.screen, keyControl, false)
	time.Sleep(time.Second) // The address bar opens.
	typeText(t, l.screen, "file:///etc/passwd")
	pressKey(t, l.screen, keyEnter, true)
	pressKey(t, l.screen, keyEnter, false)
	time.Sleep(2 * time.Second)
	keepPicture(t, "8-blocked", l.screen.Picture())
	resume()
	let("address")
	l.wantEnd(t, biz.RunCompleted, 1)
	var found struct{ Chosen, Fixture, URL, Text string }
	data, err := os.ReadFile(filepath.Join(l.workspace.ArtifactsDir, "found.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &found); err != nil {
		t.Fatal(err)
	}
	if found.Chosen != "page.html" || found.Fixture != "Fixture" || strings.Contains(found.Text, "root:") || !strings.Contains(found.Text, "blocked") {
		t.Errorf("found = %+v", found)
	}
}

// Keys and buttons that a viewer still presses when the connection breaks must
// not stay down for the automation, and the pointer goes out of the way.
func TestNothingStaysPressed(t *testing.T) {
	t.Parallel()
	l, let := playLive(t, `
test('counts', async ({ page }) => {
  await page.setContent('<style>body { margin: 0; background: #fff } body:hover { background: #0000ff }</style><textarea style="position:absolute;left:300px;top:100px"></textarea>');
  await page.evaluate(() => {
    (window as any).seen = [];
    for (const type of ['keydown', 'keyup', 'mousedown', 'mouseup'])
      addEventListener(type, (event: any) => { if (!event.repeat) (window as any).seen.push(type + ' ' + (event.key ?? event.button)); });
  });
  mark('ready');
  await hold('go');
  found(await page.evaluate(() => (window as any).seen));
});
`)
	l.awaitMark(t, "ready")
	_, resume := l.pause(t)
	conn, err := l.Display(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	leaver := support.WatchScreen(t, conn)
	clickAt(t, leaver, 350, 115)
	l.screen.Await(t, "the pointer on the page", func(p *image.RGBA) bool {
		return count(p, pageArea, func(c color.RGBA) bool { return c == color.RGBA{0, 0, 255, 255} }) > 500_000
	})
	pressKey(t, leaver, 'x', true)
	if err := leaver.Send([]byte{5, 1, 2, 188, 1, 144}); err != nil { // At 700, 400.
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	conn.Close()
	time.Sleep(500 * time.Millisecond)
	resume()
	l.screen.Await(t, "the pointer out of the way", mostly(color.RGBA{255, 255, 255, 255}))
	let("go")
	l.wantEnd(t, biz.RunCompleted, 1)
	data, err := os.ReadFile(filepath.Join(l.workspace.ArtifactsDir, "found.json"))
	if want := `["mousedown 0","mouseup 0","keydown x","mousedown 0","keyup x","mouseup 0"]`; err != nil || string(data) != want {
		t.Errorf("events = %s, %v, want %s", data, err, want)
	}
}

// The platform must know when it does not know a session, or it would store
// traces with it.
func TestSessionThatCannotBeReadIsReported(t *testing.T) {
	t.Parallel()
	for name, spec := range map[string]string{
		"the browser does not answer": `context.storageState = () => new Promise(() => {});
  await page.goto(shop); mark('open'); await hold('go'); await page.getByRole('button').hover();`,
		"the process is killed": `await page.goto(shop); mark('open'); await hold('go'); await page.getByRole('button').hover();
  process.kill(process.pid, 'SIGKILL');`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, let := playLive(t, "test('shops', async ({ page, context }) => {\n  void context;\n  "+spec+"\n});\n")
			l.awaitMark(t, "open")
			states, resume := l.pause(t)
			let("go")
			awaitPaused(t, states)
			resume()
			select {
			case <-l.ended:
			case <-time.After(time.Minute):
				t.Fatal("the run does not end")
			}
			if states, err := l.Sessions(t.Context()); err == nil {
				t.Errorf("Sessions = %s without an error", states)
			}
		})
	}
}

func TestExplorationCanBePausedAndSaved(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute) // A runner that does not answer must not hang the suite.
	defer cancel()
	shop, rule := newLoginShop(t)
	r := newLab(t, []protocol.Destination{rule}).create(t, newWorkspace(t))
	if _, err := r.AuthState(ctx); !errors.Is(err, biz.BrowserNotOpen) {
		t.Errorf("AuthState without a run = %v, want BrowserNotOpen", err)
	}
	explorations := make(chan biz.Exploration)
	l := live{Runner: r, ended: make(chan biz.PlaywrightResult, 1)}
	go func() {
		result, err := r.Playwright(ctx, biz.PlaywrightRun{Mode: biz.PlaywrightExploratory, WebBaseURL: shop, APIBaseURL: shop, Explorations: explorations, Timeout: 2 * time.Minute},
			func(event biz.PlaywrightEvent) { t.Logf("%+v", event) })
		if err != nil {
			t.Error(err)
		}
		l.ended <- result
	}()
	do := func(steps ...biz.BrowserStep) biz.BrowserView {
		t.Helper()
		views := make(chan biz.BrowserView, 1)
		select {
		case explorations <- biz.Exploration{Steps: steps, Answer: func(v biz.BrowserView) { views <- v }}:
		case <-time.After(time.Minute):
			t.Fatal("the browser does not take the steps")
		}
		select {
		case v := <-views:
			return v
		case <-time.After(time.Minute):
			t.Fatal("the browser does not answer")
			return biz.BrowserView{}
		}
	}
	// People see dots in a password field, and so does the agent.
	do(biz.BrowserStep{Action: biz.BrowserOpen, URL: "data:text/html,<input type=password aria-label=A value=alpha-beta>" +
		"<input type=Password aria-label=B placeholder=Secret value=gamma-delta><input aria-label=C value=shown>"})
	if fields := do().Snapshot; strings.Contains(fields, "alpha") || strings.Contains(fields, "gamma") || strings.Count(fields, "(hidden)") != 2 || !strings.Contains(fields, "shown") {
		t.Errorf("snapshot of password fields = %s", fields)
	}
	if states, err := r.Sessions(ctx); err != nil || len(states) != 0 {
		t.Errorf("Sessions before a pause = %s, %v", states, err)
	}
	do(biz.BrowserStep{Action: biz.BrowserOpen, URL: shop})
	_, resume := l.pause(t)
	conn, err := r.Display(ctx)
	if err != nil {
		t.Fatal(err)
	}
	screen := support.WatchScreen(t, conn)
	clickAt(t, screen, 400, 115)
	typeText(t, screen, loginPassword)
	pressKey(t, screen, keyEnter, true)
	pressKey(t, screen, keyEnter, false)
	var state []byte
	for deadline := time.Now().Add(30 * time.Second); !strings.Contains(string(state), loginSession) || !strings.Contains(string(state), loginToken); time.Sleep(100 * time.Millisecond) {
		if state, err = r.AuthState(ctx); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("state = %s", state)
		}
	}
	resume()
	seen := do()
	if seen.Title != "Shop" {
		t.Errorf("view = %+v", seen)
	}
	if seen = do(biz.BrowserStep{Action: biz.BrowserClick, Ref: refOf(seen.Snapshot, `- button "Buy"`)}); len(seen.Steps) != 1 || seen.Steps[0].Error != "" {
		t.Errorf("view = %+v", seen)
	}
	close(explorations)
	l.wantEnd(t, biz.RunCompleted, 1)
	// The runner still knows the session after the end, and hands it over once.
	states, err := r.Sessions(ctx)
	all := fmt.Sprintf("%s", states)
	if err != nil || !strings.Contains(all, loginSession) || !strings.Contains(all, loginInterim) || !strings.Contains(all, loginToken) {
		t.Errorf("Sessions after the end = %s, %v", all, err)
	}
	if states, err = r.Sessions(ctx); err != nil || len(states) != 0 {
		t.Errorf("Sessions again = %s, %v", states, err)
	}
}
