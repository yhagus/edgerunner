//go:build contract

package contract

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

// shopPassword needs escaping in every format that a report or trace uses.
const shopPassword = `S3cret "va/lue"&+9`

// newGatedShop serves a product with a login: a page that repeats the
// password it was given, and an API behind Basic authentication.
func newGatedShop(t *testing.T) (baseURL string, rule protocol.Destination) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<h1>Shop</h1><form onsubmit="login(event)"><label>Password <input id="password"></label><button>Sign in</button></form><p id="answer"></p>
<script>async function login(event) {
  event.preventDefault();
  const password = document.getElementById('password').value;
  const response = await fetch('login?from=' + encodeURIComponent(password), { method: 'POST', body: JSON.stringify({ password }) });
  document.getElementById('answer').textContent = (await response.json()).message;
}</script>`)
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Welcome, " + in.Password})
	})
	mux.HandleFunc("GET /api/teapots", func(w http.ResponseWriter, r *http.Request) {
		if _, password, _ := r.BasicAuth(); password != shopPassword {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"name":"Brown Betty"}]`)
	})
	return serveOnHost(t, mux)
}

// texts returns every readable text in an artifact by name: that of the files
// in an archive, and of the results in the page of a report.
func texts(t *testing.T, name string, content []byte) map[string]string {
	t.Helper()
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpeg", ".webm":
		return nil
	}
	found := map[string]string{name: string(content)}
	archive := func(name string, data []byte) {
		r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, entry := range r.File {
			file, err := entry.Open()
			if err != nil {
				t.Fatalf("%s: %v", entry.Name, err)
			}
			data, err := io.ReadAll(file)
			if err != nil {
				t.Fatalf("%s: %v", entry.Name, err)
			}
			maps.Copy(found, texts(t, name+"!"+entry.Name, data))
		}
	}
	if bytes.HasPrefix(content, []byte("PK\x03\x04")) {
		delete(found, name)
		archive(name, content)
	}
	if _, rest, ok := strings.Cut(string(content), "data:application/zip;base64,"); ok {
		encoded, _, _ := strings.Cut(rest, "<")
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		archive(name, data)
	}
	return found
}

// wantNoSecret looks for the password of the shop in all common encodings.
func wantNoSecret(t *testing.T, found map[string]string) {
	t.Helper()
	quoted, err := json.Marshal(shopPassword)
	if err != nil {
		t.Fatal(err)
	}
	basic := base64.StdEncoding.EncodeToString([]byte("qa:" + shopPassword))
	forms := []string{shopPassword, string(quoted[1 : len(quoted)-1]), url.QueryEscape(shopPassword), url.PathEscape(shopPassword),
		strings.ReplaceAll(url.QueryEscape(shopPassword), "+", "%20"), basic[6:22], "va/lue"}
	for name, text := range found {
		for _, form := range forms {
			if at := strings.Index(text, form); at >= 0 {
				t.Errorf("%s contains %q: ...%s...", name, form, text[max(0, at-80):min(len(text), at+80)])
			}
		}
	}
}

// saved writes the stored artifacts, with everything a report refers to, into
// the QA Assets of a new Workspace below stored/.
func (s stage) saved(t *testing.T, artifacts []artifact) biz.Workspace {
	t.Helper()
	w := newWorkspace(t)
	for _, a := range artifacts {
		name := a.Name
		if a.Name == "index.html" {
			name = "report/index.html"
			// The page names its attachments in the results.
			for _, text := range texts(t, a.Name, a.content) {
				for _, part := range strings.Split(text, `"`) {
					if strings.HasPrefix(part, "data/") && !strings.ContainsAny(part, " \n") {
						write(t, filepath.Join(w.AssetsDir, "stored/report", part), string(s.download(t, a.ID, part)))
					}
				}
			}
		}
		write(t, filepath.Join(w.AssetsDir, "stored", name), string(a.content))
	}
	return w
}

// opening is a Test Spec that opens a stored report and trace as a user does.
const opening = `
import { test, expect } from '@playwright/test';
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import type { AddressInfo } from 'node:net';
const types: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.webmanifest': 'application/json' };
const serve = async (folders: Record<string, string>) => {
  const server = http.createServer((request, response) => {
    const { pathname } = new URL(request.url!, 'http://localhost');
    const [, first, ...rest] = decodeURIComponent(pathname).split('/');
    try {
      const file = path.join(folders[first], ...rest);
      const content = fs.readFileSync(file);
      response.setHeader('Content-Type', types[path.extname(file)] ?? 'application/octet-stream');
      response.end(content);
    } catch { response.statusCode = 404; response.end(); }
  });
  await new Promise<void>((resolve) => server.listen(0, 'localhost', resolve));
  return 'http://localhost:' + (server.address() as AddressInfo).port;
};
test('the report opens', async ({ page }) => {
  const origin = await serve({ report: '/qa/stored/report' });
  await page.goto(origin + '/report/index.html');
  await expect(page.getByText(/^logs in/).first()).toBeVisible();
  await page.getByText(/^rejects/).first().click();
  await expect(page.getByText('[REDACTED]').first()).toBeVisible();
});
test('the trace opens', async ({ page }) => {
  const folder = fs.readdirSync('/qa/stored/test-results').find((name) => name.includes('logs-in'));
  const origin = await serve({ viewer: '/opt/runner/node_modules/playwright-core/lib/vite/traceViewer', trace: '/qa/stored/test-results/' + folder });
  await page.goto(origin + '/viewer/index.html?trace=' + origin + '/trace/trace.zip');
  await expect(page.getByText(/^Fill/).first()).toBeVisible({ timeout: 20_000 });
  await expect(page.getByText(/^Click/).first()).toBeVisible();
  await page.getByText(/^Click/).first().click();
  // The page as it was, from the snapshot in the trace.
  await expect(page.frameLocator('iframe.snapshot-visible').getByRole('button', { name: 'Sign in' })).toBeVisible();
});
`

func TestBrowserTestRunKeepsWhatPlaywrightLeft(t *testing.T) {
	t.Parallel()
	shop, rule := newGatedShop(t)
	s := newStage(t, shop, shop+"api/", []protocol.Destination{rule}, nil)
	s.addSecret(t, "QA_PASSWORD", shopPassword)
	s.addTestSpec(t, "tests/browser/login.spec.ts", `
import { test, expect } from '@playwright/test';
test.use({ trace: 'on', video: 'on', screenshot: 'on' });
const password = process.env.QA_PASSWORD!;
test('logs in', { tag: '@login' }, async ({ page }, info) => {
  console.log('typing ' + password);
  await page.goto('');
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.locator('#answer')).toHaveText('Welcome, ' + password);
  await info.attach('session', { body: JSON.stringify({ password }), contentType: 'application/json' });
});
test('rejects ' + password, { tag: '@login' }, async () => { expect({ password }).toEqual({ password: 'x' }); });
test('has a longer tag', { tag: '@login-full' }, () => {});
test('mentions qa@login', () => {});
`)
	run := s.await(t, s.launch(t, biz.PlaywrightHeadless, map[string]any{"tags": []string{"@login"}}).ID, finished)
	if run.Status != "failed" || run.Counts.Total != 2 || run.Counts.Passed != 1 || run.Counts.Failed != 1 || len(run.OmittedArtifacts) != 0 {
		t.Errorf("run = %+v, %+v", run, run.Failure)
	}
	want := map[string]string{"[browser] › logs in": "passed", "[browser] › rejects [REDACTED]": "failed"}
	if statuses := s.statuses(t, run.ID); !maps.Equal(statuses, want) {
		t.Errorf("tests = %v, want %v", statuses, want)
	}

	artifacts := s.artifacts(t, run.ID)
	kinds := map[string]int{}
	redacted := map[string]bool{} // By kind, so that nothing goes unread below.
	for _, a := range artifacts {
		kinds[a.Kind]++
		if len(a.content) == 0 {
			t.Errorf("%s is empty", a.Name)
		}
		found := texts(t, a.Name, a.content)
		wantNoSecret(t, found)
		for _, text := range found {
			redacted[a.Kind] = redacted[a.Kind] || strings.Contains(text, "[REDACTED]")
		}
	}
	if !redacted["report"] || !redacted["trace"] || !redacted["log"] {
		t.Errorf("secrets were hidden in %v only", redacted)
	}
	// The JSON and the HTML report; one trace and one video for each test.
	if kinds["report"] != 2 || kinds["trace"] != 2 || kinds["video"] == 0 || kinds["screenshot"] == 0 || kinds["log"] == 0 {
		t.Errorf("artifacts = %v", kinds)
	}
	i := slices.IndexFunc(artifacts, func(a artifact) bool { return a.Name == "run.log" })
	if i < 0 || !strings.Contains(string(artifacts[i].content), "typing [REDACTED]") {
		t.Error("run.log lacks the output of the test")
	}

	w := s.saved(t, artifacts)
	write(t, filepath.Join(w.AssetsDir, "tests/browser/open.spec.ts"), opening)
	result, statuses := play(t, newLab(t, nil).create(t, w), biz.PlaywrightRun{Mode: biz.PlaywrightHeadless})
	if result.Outcome != biz.RunCompleted || result.Passed != 2 {
		t.Errorf("stored report and trace: %v", statuses)
	}
}

func TestAPITestRunNeedsNoBrowser(t *testing.T) {
	t.Parallel()
	shop, rule := newGatedShop(t)
	s := newStage(t, shop, shop+"api/", []protocol.Destination{rule}, nil)
	s.addSecret(t, "QA_PASSWORD", shopPassword)
	s.addTestSpec(t, "tests/browser/page.spec.ts", "import { test } from '@playwright/test';\ntest('uses a page', async ({ page }) => { await page.goto(''); });\n")
	s.addTestSpec(t, "tests/api/teapots.spec.ts", browsers+`
import { test, expect } from '@playwright/test';
test.use({ trace: 'on' });
test('lists teapots', async ({ request }) => {
  const response = await request.get('teapots', { headers: { Authorization: 'Basic ' + Buffer.from('qa:' + process.env.QA_PASSWORD).toString('base64') } });
  expect(await response.json()).toEqual([{ name: 'Brown Betty' }]);
  expect(browsers()).toEqual([]);
});
`)
	run := s.await(t, s.launch(t, biz.PlaywrightAPI, nil).ID, finished)
	// The second test comes with every new Project.
	if statuses := s.statuses(t, run.ID); run.Status != "passed" || !maps.Equal(statuses, map[string]string{"[api] › lists teapots": "passed", "[api] › the API answers": "passed"}) {
		t.Errorf("run = %+v, %+v, tests = %v", run, run.Failure, statuses)
	}
	kinds := map[string]int{}
	for _, a := range s.artifacts(t, run.ID) {
		kinds[a.Kind]++
		wantNoSecret(t, texts(t, a.Name, a.content))
	}
	if kinds["report"] != 2 || kinds["trace"] != 1 || kinds["video"]+kinds["screenshot"] != 0 {
		t.Errorf("artifacts = %v", kinds)
	}
}

func TestInterruptedTestRunKeepsPartialResults(t *testing.T) {
	t.Parallel()
	const spec = `
import { test, expect } from '@playwright/test';
test('is quick', async ({ page }) => { await page.goto(''); });
test('never ends', async ({ page }) => {
  test.setTimeout(0);
  await page.goto('');
  await page.evaluate(() => fetch('/ready'));
  await page.getByRole('button', { name: 'Not there' }).click();
});
`
	want := map[string]string{"[browser] › is quick": "passed", "[browser] › never ends": "interrupted"}
	ready := make(chan struct{}, 1)
	for _, c := range []struct {
		status, code string
		settings     map[string]string
		interrupt    func(t *testing.T, s stage, run string)
	}{
		{"cancelled", "CANCELLED", nil, func(t *testing.T, s stage, run string) {
			s.await(t, run, func(r testRun) bool { return r.Counts.Passed == 1 })
			select {
			case <-ready:
			case <-time.After(time.Minute):
				t.Fatal("second test never reached its page")
			}
			s.call(t, "POST", "/test-runs/"+run+"/cancel", map[string]any{}, http.StatusOK, nil)
		}},
		{"timed_out", "TIMED_OUT", map[string]string{"RUNNER_RUN_TIMEOUT": "20s"}, func(*testing.T, stage, string) {}},
	} {
		t.Run(c.status, func(t *testing.T) {
			t.Parallel()
			shop, rule := serveOnHost(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if c.status == "cancelled" && r.URL.Path == "/ready" {
					select {
					case ready <- struct{}{}:
					default:
					}
				}
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, "<h1>Shop</h1>")
			}))
			s := newStage(t, shop, shop, []protocol.Destination{rule}, c.settings)
			s.addTestSpec(t, "tests/browser/slow.spec.ts", spec)
			id := s.launch(t, biz.PlaywrightHeadless, map[string]any{"files": []string{"tests/browser/slow.spec.ts"}}).ID
			c.interrupt(t, s, id)
			run := s.await(t, id, finished)
			if run.Status != c.status || run.Failure == nil || run.Failure.Code != c.code || run.Counts.Total != 2 || run.Counts.Passed != 1 {
				t.Errorf("run = %+v, %+v", run, run.Failure)
			}
			if statuses := s.statuses(t, id); !maps.Equal(statuses, want) {
				t.Errorf("tests = %v, want %v", statuses, want)
			}
			artifacts := s.artifacts(t, id)
			i := slices.IndexFunc(artifacts, func(a artifact) bool { return a.Name == "report.json" })
			if i < 0 || !strings.Contains(string(artifacts[i].content), "is quick") {
				t.Errorf("no JSON report among %d artifacts", len(artifacts))
			}
			if !slices.ContainsFunc(artifacts, func(a artifact) bool { return a.Name == "index.html" }) {
				t.Error("no HTML report")
			}
			if left, err := os.ReadDir(filepath.Join(s.stack.Env["WORKSPACE_ROOT"], "executions")); err != nil || len(left) != 0 {
				t.Errorf("left behind: %v, %v", left, err)
			}
		})
	}
}
