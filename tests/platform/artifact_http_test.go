package platform_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
	"edgerunner/tests/support"
)

// artifactPath is where the API serves the file called name of an artifact.
func artifactPath(id, name string) string { return "/api/v1/artifacts/" + id + "/files/" + name }

func put(t *testing.T, store *biz.ArtifactStore, in biz.NewArtifact, content string) biz.Artifact {
	t.Helper()
	a, err := store.Put(t.Context(), in, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// sharedRun returns a Test Run as the owner of artifacts, in a Project that
// members can read.
func sharedRun(t *testing.T, stack *support.Stack, srv *support.Server, members ...support.Account) biz.ArtifactOwner {
	t.Helper()
	p := createProject(t, srv, srv.SignIn(t, biz.RoleQAEngineer), "rights")
	srv.Share(t, p.ID, members...)
	return biz.ArtifactOwner{Type: biz.TestRunArtifacts, ID: stack.State.InsertTestRun(t, p.ID)}
}

// createLink asks the API for a signed URL of the artifact.
func createLink(t *testing.T, stack *support.Stack, srv *support.Server, user support.Account, id string) string {
	t.Helper()
	var link struct {
		URL       string
		ExpiresAt time.Time
	}
	srv.Do(t, "POST", "/api/v1/artifacts/"+id+"/links", user.AccessToken, nil).Want(t, 201, &link)
	if left := time.Until(link.ExpiresAt); left <= 0 || left > 10*time.Minute {
		t.Errorf("link lasts %v, want at most 10m", left)
	}
	stack.KeepSecret(tokenOf(link.URL))
	return link.URL
}

func TestArtifactDownload(t *testing.T) {
	t.Parallel()
	eachDriver(t, func(t *testing.T, stack *support.Stack) {
		srv := stack.Start(t)
		viewer := srv.SignIn(t, biz.RoleViewer)
		run := sharedRun(t, stack, srv, viewer)
		video := put(t, stack.Artifacts(t), biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "Bezahlen übersicht.webm", Owner: run}, "0123456789")
		path := artifactPath(video.ID, "Bezahlen%20%C3%BCbersicht.webm")

		request := func(method, path string, header map[string]string) (*http.Response, string) {
			t.Helper()
			req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range header {
				req.Header.Set(key, value)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			return res, string(body)
		}
		bearer := "Bearer " + viewer.AccessToken
		full, _ := request("GET", path, map[string]string{"Authorization": bearer})
		etag := full.Header.Get("ETag")
		for _, tc := range []struct {
			name, method string
			header       map[string]string
			status       int
			body         string
			want         map[string]string
		}{
			{"whole file", "GET", nil, 200, "0123456789", map[string]string{"Content-Length": "10", "Content-Type": "video/webm", "Accept-Ranges": "bytes",
				"Cache-Control": "private, no-cache", "X-Content-Type-Options": "nosniff",
				"Content-Disposition": "inline; filename*=utf-8''Bezahlen%20%C3%BCbersicht.webm"}},
			{"metadata only", "HEAD", nil, 200, "", map[string]string{"Content-Length": "10", "Content-Type": "video/webm"}},
			{"first bytes", "GET", map[string]string{"Range": "bytes=0-3"}, 206, "0123", map[string]string{"Content-Range": "bytes 0-3/10", "Content-Length": "4", "Content-Type": "video/webm"}},
			{"from the middle", "GET", map[string]string{"Range": "bytes=7-"}, 206, "789", map[string]string{"Content-Range": "bytes 7-9/10"}},
			{"last bytes", "GET", map[string]string{"Range": "bytes=-2"}, 206, "89", map[string]string{"Content-Range": "bytes 8-9/10"}},
			{"past the end", "GET", map[string]string{"Range": "bytes=10-"}, 416, "invalid range: failed to overlap\n", map[string]string{"Content-Range": "bytes */10"}},
			{"unchanged", "GET", map[string]string{"If-None-Match": etag}, 304, "", nil},
			{"range of another version", "GET", map[string]string{"Range": "bytes=0-3", "If-Range": `"other"`}, 200, "0123456789", nil},
		} {
			header := map[string]string{"Authorization": bearer}
			for key, value := range tc.header {
				header[key] = value
			}
			res, body := request(tc.method, path, header)
			if res.StatusCode != tc.status || body != tc.body {
				t.Errorf("%s = %d %q, want %d %q", tc.name, res.StatusCode, body, tc.status, tc.body)
			}
			for key, want := range tc.want {
				if got := res.Header.Get(key); got != want {
					t.Errorf("%s: %s = %q, want %q", tc.name, key, got, want)
				}
			}
		}
		if res, _ := request("GET", path+"?download=true", map[string]string{"Authorization": bearer}); !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment;") {
			t.Errorf("download disposition = %q, want an attachment", res.Header.Get("Content-Disposition"))
		}

		// A media element loads the signed URL without any header.
		link := createLink(t, stack, srv, viewer, video.ID)
		if res, body := request("GET", link, map[string]string{"Range": "bytes=2-4"}); res.StatusCode != 206 || body != "234" {
			t.Errorf("signed range = %d %q, want 206 234", res.StatusCode, body)
		}
		if !strings.Contains(srv.Logs(), "operation=artifacts.file") {
			t.Error("access log does not name the operation")
		}
	})
}

func TestArtifactAccess(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, viewer := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleViewer)
	run := sharedRun(t, stack, srv, viewer)
	store := stack.Artifacts(t)
	log := put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log", Owner: run}, "log line")
	path := artifactPath(log.ID, "run.log")
	links := "/api/v1/artifacts/" + log.ID + "/links"

	srv.Do(t, "GET", path, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", artifactPath(log.ID, "other.log"), viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", artifactPath("not-an-id", "run.log"), viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", "/api/v1/artifacts/01930000-0000-7000-8000-000000000009/links", viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// A Chat Thread transcript is platform state, not a Test Artifact.
	transcript := put(t, store, biz.NewArtifact{Kind: biz.ArtifactThreadTranscript, Name: "session.jsonl", Keep: true, Owner: run}, "{}")
	if transcript.ExpiresAt != nil {
		t.Errorf("kept transcript expires at %v, want never", transcript.ExpiresAt)
	}
	srv.Do(t, "GET", artifactPath(transcript.ID, "session.jsonl"), admin.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", "/api/v1/artifacts/"+transcript.ID+"/links", admin.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	short := *store
	short.Retention = -time.Second
	expired := put(t, &short, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "old.log", Owner: run}, "old")
	srv.Do(t, "GET", artifactPath(expired.ID, "old.log"), viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// A signed URL opens its artifact only, and only while its user may.
	link := createLink(t, stack, srv, viewer, log.ID)
	srv.Do(t, "GET", link, "", nil).Want(t, 200, nil)
	second := put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log", Owner: run}, "another run")
	srv.Do(t, "GET", strings.Replace(link, log.ID, second.ID, 1), "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	srv.Do(t, "POST", service.SignedPrefix+tokenOf(link)+"/artifacts/"+log.ID+"/links", "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	stack.State.ReplaceGrants(t, biz.RoleViewer, "projects:read")
	srv.Do(t, "GET", link, "", nil).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", path, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", links, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	stack.State.ReplaceGrants(t, biz.RoleViewer, "test_runs:read")
	srv.Do(t, "GET", link, "", nil).Want(t, 200, nil)
	srv.Do(t, "POST", "/api/v1/users/"+viewer.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", link, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
}

func TestReportIsServedInASandbox(t *testing.T) {
	t.Parallel()
	eachDriver(t, func(t *testing.T, stack *support.Stack) {
		stack.Env["CORS_ORIGINS"] = "https://qa.acme.internal"
		srv := stack.Start(t)
		viewer := srv.SignIn(t, biz.RoleViewer)
		run := sharedRun(t, stack, srv, viewer)
		store := stack.Artifacts(t)
		const index = "<!DOCTYPE html><html><head><title>Report</title></head><body><script>render()</script></body></html>"
		report, err := store.PutReport(t.Context(), biz.NewArtifact{Kind: biz.ArtifactReport, Owner: run}, fstest.MapFS{
			"index.html":        {Data: []byte(index)},
			"data/shot.png":     {Data: []byte("png")},
			"data/note.md":      {Data: []byte("# Error")},
			"trace/index.html":  {Data: []byte("viewer")},
			"data/bad\nname.md": {Data: []byte("skipped")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if n := artifactRows(t, stack); n != 4 {
			t.Errorf("report has %d records, want 4", n)
		}

		link := createLink(t, stack, srv, viewer, report.ID)
		page := srv.Do(t, "GET", link, "", nil)
		page.Want(t, 200, nil)
		if !bytes.HasSuffix(page.Body, []byte(index)) || !bytes.HasPrefix(page.Body, []byte("<!DOCTYPE html><script>")) {
			t.Errorf("report page = %q, want the storage stand-in and then the report", page.Body)
		}
		policy := page.Header.Get("Content-Security-Policy")
		sandbox, _, _ := strings.Cut(policy, ";")
		if sandbox != "sandbox allow-scripts allow-popups allow-downloads" {
			t.Errorf("sandbox = %q, want scripts, popups and downloads without the server's origin", sandbox)
		}
		for _, directive := range []string{"default-src 'none'", "form-action 'none'", "frame-ancestors 'self' https://qa.acme.internal"} {
			if !strings.Contains(policy, directive) {
				t.Errorf("policy %q lacks %q", policy, directive)
			}
		}
		for header, want := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
			// Either would keep the dashboard or a new tab from showing the report.
			"X-Frame-Options": "", "Cross-Origin-Opener-Policy": ""} {
			if got := page.Header.Get(header); got != want {
				t.Errorf("%s = %q, want %q", header, got, want)
			}
		}
		// The page finds its other files by relative URL.
		base := strings.TrimSuffix(link, "index.html")
		shot := srv.Do(t, "GET", base+"data/shot.png", "", nil)
		shot.Want(t, 200, nil)
		if string(shot.Body) != "png" || shot.Header.Get("Content-Type") != "image/png" {
			t.Errorf("report file = %q as %s, want the image", shot.Body, shot.Header.Get("Content-Type"))
		}
		// Its origin is opaque, so fetching a file needs a CORS grant.
		if got := srv.Do(t, "GET", base+"data/note.md", "", nil).Header.Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
		}
		// The download is the file as the test wrote it.
		if saved := srv.Do(t, "GET", artifactPath(report.ID, "index.html")+"?download=true", viewer.AccessToken, nil); string(saved.Body) != index {
			t.Errorf("downloaded report = %q, want it unchanged", saved.Body)
		}

		// Any other HTML gets no scripts at all.
		html := put(t, store, biz.NewArtifact{Kind: biz.ArtifactLog, Name: "log.html", Owner: run}, "<script>alert(1)</script>")
		res := srv.Do(t, "GET", artifactPath(html.ID, "log.html"), viewer.AccessToken, nil)
		if policy := res.Header.Get("Content-Security-Policy"); !strings.HasPrefix(policy, "sandbox; default-src 'none'") || string(res.Body) != "<script>alert(1)</script>" {
			t.Errorf("other HTML = %q with policy %q, want it unchanged without scripts", res.Body, policy)
		}

		if err := store.Delete(t.Context(), report.ID); err != nil {
			t.Fatal(err)
		}
		srv.Do(t, "GET", base+"data/shot.png", "", nil).WantError(t, 404, "NOT_FOUND")
		if n := artifactRows(t, stack); n != 1 {
			t.Errorf("%d records after deleting the report, want only the other artifact", n)
		}
	})
}

func TestReportLeavesOutLinks(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	store := stack.Artifacts(t)
	secret, dir := filepath.Join(t.TempDir(), "server.env"), t.TempDir()
	for _, step := range []error{os.WriteFile(secret, []byte("JWT_SECRET"), 0o600), os.WriteFile(filepath.Join(dir, "index.html"), []byte("report"), 0o600),
		os.Symlink(secret, filepath.Join(dir, "stolen.txt"))} {
		if step != nil {
			t.Fatal(step)
		}
	}
	report, err := store.PutReport(t.Context(), biz.NewArtifact{Kind: biz.ArtifactReport}, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(t.Context(), report.ID, "stolen.txt"); !errors.Is(err, biz.NotFound) {
		t.Errorf("linked file = %v, want NotFound", err)
	}

	if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutReport(t.Context(), biz.NewArtifact{Kind: biz.ArtifactReport}, os.DirFS(dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("report without a page = %v, want ErrNotExist", err)
	}
	if n := artifactRows(t, stack); n != 1 {
		t.Errorf("%d records, want only the stored report", n)
	}
}
