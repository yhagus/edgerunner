//go:build contract

package contract

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

// newShop serves the product under test: a page and an API.
func newShop(t *testing.T) (baseURL string, rule protocol.Destination) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<button onclick="this.textContent = 'Bought'">Buy</button>`)
	})
	mux.HandleFunc("GET /api/teapots", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"name":"Brown Betty"}]`)
	})
	return serveOnHost(t, mux)
}

// serveOnHost serves handler at an address that a runner with the rule can
// reach.
//
// It ends with the test, whether or not a handler still waits for a step that
// a failed test never got to. Waiting for that one would hang the suite.
func serveOnHost(t *testing.T, handler http.Handler) (baseURL string, rule protocol.Destination) {
	t.Helper()
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			server.Close()
		}()
		select {
		case <-closed:
		case <-time.After(20 * time.Second):
			t.Error("a request to the server of the test never got its answer")
		}
	})
	hostPort, rule := onHost(t, listener.Addr())
	return "http://" + hostPort + "/", rule
}

// browsers is a function for Test Specs that lists the running browsers.
const browsers = `
import fs from 'node:fs';
const browsers = () => fs.readdirSync('/proc').filter((pid) => /^\d+$/.test(pid)).filter((pid) => {
  try { return /chrom/i.test(fs.readFileSync('/proc/' + pid + '/cmdline', 'utf8')); } catch { return false; }
});
`

// play runs Test Specs and returns the final status by title.
func play(t *testing.T, r biz.Runner, run biz.PlaywrightRun) (biz.PlaywrightResult, map[string]biz.TestStatus) {
	t.Helper()
	run.Timeout = 2 * time.Minute
	statuses := map[string]biz.TestStatus{}
	result, err := r.Playwright(t.Context(), run, func(event biz.PlaywrightEvent) {
		t.Logf("%+v", event)
		if e, ok := event.(biz.TestFinished); ok && e.Final {
			statuses[e.Test.Title] = e.Status
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return result, statuses
}

func TestPlaywrightRunsBrowserTests(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	shop, rule := newShop(t)
	useStarterConfig(t, w)
	write(t, filepath.Join(w.AssetsDir, "tests/browser/buy.spec.ts"), browsers+`
import { test, expect } from '@playwright/test';
import { faker } from '@faker-js/faker';
import { z } from 'zod';
import Ajv from 'ajv';
test('buys a teapot', async ({ page }) => {
  await page.goto('');
  await page.getByRole('button', { name: 'Buy' }).click();
  await expect(page.getByRole('button')).toHaveText('Bought');
  expect(browsers().length).toBeGreaterThan(0);
  await page.screenshot({ path: test.info().outputPath('bought.png') });
});
test('finds the libraries', () => {
  expect(z.string().parse(faker.person.fullName())).toBeTruthy();
  expect(new Ajv().validate({ type: 'string' }, 'x')).toBe(true);
  console.log('from the test');
});
test('fails', () => { expect(1).toBe(2); });
test.skip('is skipped', () => {});
test('is flaky', ({}, info) => { expect(info.retry).toBe(1); });
`)
	r := newLab(t, []protocol.Destination{rule}).create(t, w)
	result, statuses := play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightHeadless, WebBaseURL: shop, Retries: 1})
	if result.Outcome != biz.RunFailed || result.Passed != 2 || result.Failed != 1 || result.Skipped != 1 || result.Flaky != 1 || result.Unreadable != 0 {
		t.Errorf("result = %+v", result)
	}
	if statuses["[browser] › buys a teapot"] != biz.TestPassed || statuses["[browser] › fails"] != biz.TestFailed || statuses["[browser] › is flaky"] != biz.TestFlaky {
		t.Errorf("statuses = %v", statuses)
	}
	if shots, err := filepath.Glob(filepath.Join(w.ArtifactsDir, "test-results", "*", "bought.png")); len(shots) != 1 {
		t.Errorf("screenshots = %v, %v", shots, err)
	}
	if entries, err := os.ReadDir(w.AssetsDir); err != nil || len(entries) != 2 {
		t.Errorf("the run left %v in the QA Assets, %v", entries, err)
	}
}

// The capture settings of a Run Preset win over the Playwright configuration,
// here that of a new Project. It keeps no trace or screenshot of a test that
// passes, and leaves videos to the platform, which records them.
func TestCaptureSettingsReachPlaywright(t *testing.T) {
	t.Parallel()
	shop, rule := newShop(t)
	for name, tt := range map[string]struct {
		capture             biz.CaptureSettings
		trace, video, shots int
	}{
		"left to the Project": {biz.CaptureSettings{Trace: biz.CaptureDefault}, 0, 1, 0},
		"everything":          {biz.CaptureSettings{Trace: biz.CaptureOn, Video: biz.CaptureOn, Screenshots: biz.CaptureOn}, 2, 2, 2},
		"failures and videos": {biz.CaptureSettings{Trace: biz.CaptureOnFailure, Video: biz.CaptureOn, Screenshots: biz.CaptureOnFailure}, 1, 2, 1},
		"nothing":             {biz.CaptureSettings{Trace: biz.CaptureOff, Video: biz.CaptureOff, Screenshots: biz.CaptureOff}, 0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorkspace(t)
			useStarterConfig(t, w)
			spec := `
import { test, expect } from '@playwright/test';
test('passes', async ({ page }) => { await page.goto(''); });
`
			if name != "left to the Project" && name != "nothing" {
				spec += `test('fails', async ({ page }) => { await page.goto(''); expect(1).toBe(2); });`
			}
			write(t, filepath.Join(w.AssetsDir, "tests/browser/buy.spec.ts"), spec)
			r := newLab(t, []protocol.Destination{rule}).create(t, w)
			play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightHeadless, WebBaseURL: shop, Capture: tt.capture})
			for pattern, want := range map[string]int{"trace.zip": tt.trace, "*.webm": tt.video, "*.png": tt.shots} {
				if found, err := filepath.Glob(filepath.Join(w.ArtifactsDir, "test-results", "*", pattern)); err != nil || len(found) != want {
					t.Errorf("%s: found %v, %v; want %d", pattern, found, err, want)
				}
			}
		})
	}
}

// useStarterConfig writes the configuration that every Project starts with.
func useStarterConfig(t *testing.T, w biz.Workspace) {
	t.Helper()
	config, err := os.ReadFile("../../internal/gitstore/template/playwright.config.ts")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(w.AssetsDir, "playwright.config.ts"), string(config))
}

// TestRunLeavesReportsAndRecordings covers what biz.TestRunRunner stores: the
// paths are those in internal/biz/test_run_artifacts.go.
func TestRunLeavesReportsAndRecordings(t *testing.T) {
	t.Parallel()
	shop, rule := newShop(t)
	const spec = `
import { test, expect } from '@playwright/test';
test('buys', async ({ page }) => {
  await page.goto(process.env.WEB_BASE_URL!);
  await page.getByRole('button', { name: 'Buy' }).click();
  await expect(page.getByRole('button')).toHaveText('Bought');
});
`
	for name, files := range map[string]map[string]string{
		"without a configuration": {"tests/browser/buy.spec.ts": spec},
		"with an ES module of its own that moves everything": {
			"package.json":      `{"type":"module"}`,
			"specs/buy.spec.ts": spec,
			"playwright.config.ts": `
import { defineConfig } from '@playwright/test';
export default defineConfig({ testDir: 'specs', outputDir: 'out', reporter: 'dot', use: { headless: false },
  projects: [{ name: 'shop', testDir: './specs', outputDir: 'out' }] });
`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorkspace(t)
			for path, content := range files {
				write(t, filepath.Join(w.AssetsDir, path), content)
			}
			r := newLab(t, []protocol.Destination{rule}).create(t, w)
			result, _ := play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightHeadless, WebBaseURL: shop})
			if result.Outcome != biz.RunCompleted || result.Passed != 1 {
				t.Fatalf("result = %+v", result)
			}
			for _, pattern := range []string{"report/index.html", "report.json", "test-results/*/trace.zip", "test-results/*/*.webm", "test-results/*/*.png"} {
				if found, err := filepath.Glob(filepath.Join(w.ArtifactsDir, pattern)); len(found) != 1 {
					t.Errorf("%s: found %v, %v", pattern, found, err)
				}
			}
			var report struct{ Stats struct{ Expected int } }
			data, err := os.ReadFile(filepath.Join(w.ArtifactsDir, "report.json"))
			if err == nil {
				err = json.Unmarshal(data, &report)
			}
			if err != nil || report.Stats.Expected != 1 {
				t.Errorf("report.json counts %d passed tests, %v", report.Stats.Expected, err)
			}
			if _, err := os.Stat(filepath.Join(w.AssetsDir, "out")); err == nil {
				t.Error("the run wrote into the QA Assets")
			}
		})
	}
}

func TestAPIOnlyRunNeverStartsABrowser(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	useStarterConfig(t, w)
	write(t, filepath.Join(w.AssetsDir, "tests/browser/page.spec.ts"), "import { test } from '@playwright/test';\ntest('uses a page', async ({ page }) => { await page.goto('about:blank'); });\n")
	write(t, filepath.Join(w.AssetsDir, "tests/api/plain.spec.ts"), "import { test } from '@playwright/test';\ntest('uses none', () => {});\n")
	r := newLab(t, nil).create(t, w)
	// Without a selection, only the API project runs.
	result, statuses := play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightAPI})
	if result.Outcome != biz.RunCompleted || len(statuses) != 1 || statuses["[api] › uses none"] != biz.TestPassed {
		t.Errorf("result = %+v, statuses = %v", result, statuses)
	}
	// An API Test Spec that asks for a page fails instead of getting one.
	write(t, filepath.Join(w.AssetsDir, "tests/api/page.spec.ts"), "import { test } from '@playwright/test';\ntest('asks for a page', async ({ page }) => { await page.goto('about:blank'); });\n")
	if _, statuses = play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightAPI, Files: []string{"tests/api/page.spec.ts"}}); statuses["[api] › asks for a page"] != biz.TestFailed {
		t.Errorf("statuses = %v", statuses)
	}
	// A browser run has both.
	if _, statuses = play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightHeadless}); statuses["[browser] › uses a page"] != biz.TestPassed || statuses["[api] › uses none"] != biz.TestPassed {
		t.Errorf("statuses = %v", statuses)
	}
}

func TestPlaywrightRunsAPITestsWithoutABrowser(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	shop, rule := newShop(t)
	write(t, filepath.Join(w.AssetsDir, "tests/api/teapots.spec.ts"), browsers+`
import { test, expect } from '@playwright/test';
test('lists teapots', async ({ request }) => {
  const response = await request.get(process.env.API_BASE_URL + 'teapots');
  expect(await response.json()).toEqual([{ name: 'Brown Betty' }]);
  expect(browsers()).toEqual([]);
});
`)
	r := newLab(t, []protocol.Destination{rule}).create(t, w)
	result, _ := play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightAPI, APIBaseURL: shop + "api/"})
	if result.Outcome != biz.RunCompleted || result.Passed != 1 {
		t.Errorf("result = %+v", result)
	}
}

func TestPlaywrightRunsWhatIsSelected(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	for _, name := range []string{"tea", "pots", "tea-pots"} {
		write(t, filepath.Join(w.AssetsDir, "tests/api", name+".spec.ts"), `
import { test } from '@playwright/test';
test('`+name+` works', () => {});
test('`+name+` is fast @smoke', () => {});
`)
	}
	r := newLab(t, nil).create(t, w)
	for _, c := range []struct {
		run  biz.PlaywrightRun
		want []string
	}{
		{biz.PlaywrightRun{}, []string{"pots is fast @smoke", "pots works", "tea is fast @smoke", "tea works", "tea-pots is fast @smoke", "tea-pots works"}},
		{biz.PlaywrightRun{Files: []string{"tests/api/tea.spec.ts"}}, []string{"tea is fast @smoke", "tea works"}},
		{biz.PlaywrightRun{Files: []string{"tests/api/tea.spec.ts", "tests/api/pots.spec.ts"}, Grep: "@smoke"}, []string{"pots is fast @smoke", "tea is fast @smoke"}},
	} {
		c.run.Mode = biz.PlaywrightAPI
		_, statuses := play(t, r, c.run)
		if got := slices.Sorted(maps.Keys(statuses)); !slices.Equal(got, c.want) {
			t.Errorf("files %v, grep %q ran %q, want %q", c.run.Files, c.run.Grep, got, c.want)
		}
	}
}

func TestLiveRunIsHeadedEveryTime(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	shop, rule := newShop(t)
	write(t, filepath.Join(w.AssetsDir, "tests/browser/live.spec.ts"), `
import { test, expect } from '@playwright/test';
test('is headed', async ({ page }) => {
  await page.goto(process.env.WEB_BASE_URL!);
  // A headless browser would report itself as such.
  expect(await page.evaluate(() => navigator.userAgent)).not.toContain('Headless');
});
`)
	r := newLab(t, []protocol.Destination{rule}).create(t, w)
	for range 2 { // The programs of the first run are gone in the second.
		result, _ := play(t, r, biz.PlaywrightRun{Mode: biz.PlaywrightLive, WebBaseURL: shop})
		if result.Outcome != biz.RunCompleted || result.Passed != 1 {
			t.Errorf("result = %+v", result)
		}
	}
}

func TestPlaywrightReportsWhatIsNoTest(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	write(t, filepath.Join(w.AssetsDir, "tests/api/broken.spec.ts"), "this is not TypeScript")
	var log strings.Builder
	r := newLab(t, nil).create(t, w)
	result, err := r.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightAPI, Timeout: time.Minute}, func(event biz.PlaywrightEvent) {
		if line, ok := event.(biz.RunLog); ok {
			log.WriteString(line.Text + "\n")
		}
	})
	if err != nil || result.Outcome != biz.RunFailed || !strings.Contains(log.String(), "broken.spec.ts") {
		t.Errorf("result = %+v, %v\n%s", result, err, log.String())
	}
}

func TestRunLeavesNothingForTheNext(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	r := newLab(t, nil).create(t, w)
	var ignored any
	inspect(t, r, w, biz.PlaywrightRun{}, `
  for (const dir of ['/tmp', '/dev/shm', process.env.HOME!, '/run/runnerd']) {
    fs.mkdirSync(dir + '/left/closed', { recursive: true });
    fs.writeFileSync(dir + '/left/closed/file', 'x');
    fs.chmodSync(dir + '/left/closed', 0);
  }
  require('node:child_process').spawn('sleep', ['600'], { detached: true, stdio: 'inherit' }).unref();
  found = null;`, &ignored)
	var found map[string]string
	inspect(t, r, w, biz.PlaywrightRun{}, `
  const programs = fs.readdirSync('/proc').filter((pid) => /^\d+$/.test(pid)).map((pid) => fs.readFileSync('/proc/' + pid + '/comm', 'utf8').trim());
  found = {
    'left files': ['/tmp', '/dev/shm', process.env.HOME!, '/run/runnerd'].filter((dir) => fs.existsSync(dir + '/left')).join(),
    'left process': String(programs.includes('sleep')),
  };`, &found)
	compare(t, found, map[string]string{"left files": "", "left process": "false"})
}
