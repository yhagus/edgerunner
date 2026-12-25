//go:build contract

package contract

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/rfb"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// newPaintShop serves a page that turns green when its button is clicked, and
// /hold/<name>, which answers after let was called with the name.
func newPaintShop(t *testing.T) (baseURL string, rule protocol.Destination, let func(name string)) {
	t.Helper()
	gates := map[string]chan struct{}{"start": make(chan struct{}), "end": make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>Paint</title><body style="margin:0;background:#fff">
<button style="position:absolute;left:300px;top:200px;width:200px;height:80px" onclick="document.body.style.background = '#00ff00'">Paint</button>`)
	})
	mux.HandleFunc("GET /hold/{name}", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-gates[r.PathValue("name")]:
		case <-r.Context().Done():
		}
	})
	baseURL, rule = serveOnHost(t, mux)
	return baseURL, rule, func(name string) { close(gates[name]) }
}

// paintSpec clicks the button between two holds, and takes the time.
const paintSpec = `
import { test, expect } from '@playwright/test';
test('paints', async ({ page, request }) => {
  await page.goto(process.env.WEB_BASE_URL!);
  await request.get(process.env.WEB_BASE_URL + 'hold/start');
  const started = Date.now();
  await page.getByRole('button').hover();
  await page.getByRole('button').click();
  expect(Date.now() - started).toBeGreaterThanOrEqual(2 * Number(process.env.RUNNER_SLOW_MOTION));
  await request.get(process.env.WEB_BASE_URL + 'hold/end');
});
`

var green = color.RGBA{0, 255, 0, 255}

// count returns how many pixels of area are as wanted.
func count(picture *image.RGBA, area image.Rectangle, wanted func(color.RGBA) bool) int {
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if wanted(picture.RGBAAt(x, y)) {
				n++
			}
		}
	}
	return n
}

// highlighted finds the color of visible.cjs, mixed with the page while it
// fades.
func highlighted(c color.RGBA) bool { return c.R > 200 && c.G < 200 && c.B < 200 && c.R > c.G+60 }

// keepPicture writes the picture where RUNNER_CONTRACT_PICTURES says, for a
// person to look at.
func keepPicture(t *testing.T, name string, picture image.Image) {
	t.Helper()
	dir := os.Getenv("RUNNER_CONTRACT_PICTURES")
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
}

func TestLiveRunCanBeWatched(t *testing.T) {
	t.Parallel()
	shop, rule, let := newPaintShop(t)
	w := newWorkspace(t)
	write(t, filepath.Join(w.AssetsDir, "tests/browser/paint.spec.ts"), paintSpec)
	r := newLab(t, []protocol.Destination{rule}).create(t, w)
	ended := make(chan biz.PlaywrightResult, 1)
	go func() {
		result, err := r.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightLive, WebBaseURL: shop, SlowMotion: time.Second, Timeout: 2 * time.Minute},
			func(event biz.PlaywrightEvent) { t.Logf("%+v", event) })
		if err != nil {
			t.Error(err)
		}
		ended <- result
	}()
	var screens []*support.Screen
	for range 2 {
		conn, err := r.Display(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		screens = append(screens, support.WatchScreen(t, conn))
	}
	page := image.Rect(0, 90, 1280, 800) // Below the bars of the window.
	white := func(c color.RGBA) bool { return c == color.RGBA{255, 255, 255, 255} }
	painted := func(c color.RGBA) bool { return c == green }
	for _, s := range screens {
		keepPicture(t, "1-page", s.Await(t, "the page", func(p *image.RGBA) bool { return count(p, page, white) > 850_000 }))
		// Nobody uses the pointer of the screen, so it is out of the way.
		dark := func(c color.RGBA) bool { return int(c.R)+int(c.G)+int(c.B) < 100 }
		s.Await(t, "no pointer", func(p *image.RGBA) bool {
			return count(p, image.Rect(0, 0, 14, 20), dark)+count(p, image.Rect(600, 390, 680, 440), dark) == 0
		})
	}
	// Somebody asks for pictures without end and takes none of them.
	stalled, err := r.Display(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	greedy := append([]byte(rfb.Greeting), 1, 1)
	for range 2000 {
		greedy = append(greedy, 3, 0, 0, 0, 0, 0, 5, 0, 3, 32)
	}
	if _, err := stalled.Write(greedy); err != nil {
		t.Fatal(err)
	}

	let("start")
	started := time.Now()
	for _, s := range screens {
		keepPicture(t, "2-action", s.Await(t, "the highlighted button", func(p *image.RGBA) bool { return count(p, page, highlighted) > 300 }))
	}
	for _, s := range screens {
		keepPicture(t, "3-clicked", s.Await(t, "the painted page", func(p *image.RGBA) bool { return count(p, page, painted) > 850_000 }))
	}

	if took := time.Since(started); took > 15*time.Second {
		t.Errorf("a viewer who does not read held up the others for %s", took)
	}

	// The pointer of the screen is part of the picture for everybody.
	screens[1].Await(t, "a page without decorations", func(p *image.RGBA) bool { return count(p, page, highlighted) == 0 })
	spot := image.Rect(900, 500, 920, 520)
	for _, area := range []image.Rectangle{spot, spot.Add(image.Pt(-300, 0))} {
		if err := screens[0].Send([]byte{5, 0, byte(area.Min.X >> 8), byte(area.Min.X), byte(area.Min.Y >> 8), byte(area.Min.Y)}); err != nil {
			t.Fatal(err)
		}
		other := func(c color.RGBA) bool { return c != green }
		keepPicture(t, "4-pointer", screens[1].Await(t, "the pointer", func(p *image.RGBA) bool { return count(p, area, other) > 20 }))
	}

	let("end")
	for _, s := range screens {
		if err := s.AwaitEnd(t); err != nil {
			t.Errorf("the screen ended with %v", err)
		}
	}
	if result := <-ended; result.Outcome != biz.RunCompleted || result.Passed != 1 {
		t.Errorf("result = %+v", result)
	}
}

// The preview of a run is live once Display returns, so there must be more to
// see than an empty screen.
func TestScreenOpensWithTheBrowser(t *testing.T) {
	t.Parallel()
	wantWindow := func(t *testing.T, screen *support.Screen) {
		t.Helper()
		first := screen.Await(t, "a whole picture", func(p *image.RGBA) bool {
			return count(p, p.Bounds(), func(c color.RGBA) bool { return c.A == 0 }) == 0
		})
		// The bars of the window alone have 100,000 pixels, and the pointer a few.
		if got := count(first, first.Bounds(), func(c color.RGBA) bool { return c != color.RGBA{A: 255} }); got < 50_000 {
			t.Errorf("the first picture is black but for %d pixels", got)
		}
	}
	t.Run("Test Run", func(t *testing.T) {
		t.Parallel()
		l, let := playLive(t, "test('shops', async ({ page }) => { await hold('end'); void page; });\n")
		wantWindow(t, l.screen)
		let("end")
		l.wantEnd(t, biz.RunCompleted, 1)
	})
	t.Run("exploration", func(t *testing.T) {
		t.Parallel()
		r := newLab(t, nil).create(t, newWorkspace(t))
		l := live{Runner: r, ended: make(chan biz.PlaywrightResult, 1)}
		explorations := make(chan biz.Exploration)
		go func() {
			result, err := r.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightExploratory, Explorations: explorations, Timeout: time.Minute}, func(biz.PlaywrightEvent) {})
			if err != nil {
				t.Error(err)
			}
			l.ended <- result
		}()
		conn, err := r.Display(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		wantWindow(t, support.WatchScreen(t, conn))
		close(explorations)
		l.wantEnd(t, biz.RunCompleted, 1)
	})
	t.Run("without a page", func(t *testing.T) {
		t.Parallel()
		l, let := playLive(t, "test('waits', async () => { await hold('end'); });\n")
		let("end") // The screen came although the test still runs.
		l.wantEnd(t, biz.RunCompleted, 1)
	})
}
