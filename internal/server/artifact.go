package server

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// reportPreamble goes in front of a served report page. The sandbox denies
// the page localStorage, and the Playwright report stops at the exception, so
// this puts a stand-in there that lasts as long as the page.
const reportPreamble = `<!DOCTYPE html><script>for (const name of ["localStorage", "sessionStorage"]) {
  try { window[name] } catch {
    const storage = Object.create({
      getItem(key) { return this[key] ?? null }, setItem(key, value) { this[key] = String(value) },
      removeItem(key) { delete this[key] }, clear() { for (const key of Object.keys(this)) delete this[key] },
    });
    Object.defineProperty(window, name, { value: storage });
  }
}</script>`

// Test Artifacts are written by the tests, so none of them is trusted. The
// sandbox directive gives a page an origin of its own, from which it reaches
// neither the dashboard nor this API's storage and cookies, however it is
// opened. Only reports may run scripts.
const (
	artifactPolicy = "sandbox; default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
	reportPolicy = "sandbox allow-scripts allow-popups allow-downloads; default-src 'none'; script-src 'self' 'unsafe-inline'; " +
		"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data:; " +
		"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
)

// ArtifactRoutes serves the files of store's Test Artifacts. Pages of the
// origins in dashboards may show them in frames.
func ArtifactRoutes(store *biz.ArtifactStore, dashboards []string) []RawRoute {
	files := artifactFiles{store: store, framedBy: strings.Join(dashboards, " ")}
	return []RawRoute{{
		Operation: artifactFileOperation, Path: service.ArtifactFilesPath + "{id}/files/{name:.+}",
		Permission: "test_runs:read", Serve: files.serve,
		Project: func(ctx context.Context, vars map[string]string) (string, error) {
			return store.Project(ctx, vars["id"])
		},
		Check: func(ctx context.Context, vars map[string]string) error {
			return store.CheckReader(ctx, service.Current(ctx).Profile, vars["id"])
		},
	}}
}

type artifactFiles struct {
	store    *biz.ArtifactStore
	framedBy string
}

// serve answers with the file or the byte range of it that r asks for.
func (f artifactFiles) serve(w http.ResponseWriter, r *http.Request) error {
	vars := mux.Vars(r)
	a, content, err := f.store.Open(r.Context(), vars["id"], vars["name"])
	if err != nil {
		return err
	}
	defer content.Close()

	mediaType, _, _ := mime.ParseMediaType(a.ContentType) // ArtifactStore checked it.
	download := r.URL.Query().Get("download") == "true"
	watched := &watchedContent{ReadSeeker: content}
	served, policy, etag := io.ReadSeeker(watched), artifactPolicy, a.ID
	if a.Kind == biz.ArtifactReport && mediaType == "text/html" && !download {
		served, policy, etag = &prefixedContent{prefix: reportPreamble, content: watched}, reportPolicy, a.ID+"-page"
	}

	h := w.Header()
	h.Set("Content-Type", a.ContentType)
	disposition := "inline"
	if download {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(a.Name)}))
	// The content never changes, but who may read it does.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+etag+`"`)
	f.isolate(h, policy)
	if h.Get("Access-Control-Allow-Origin") == "" && isSigned(r) {
		// A sandboxed report fetches its files from an opaque origin. The URL
		// is the credential here, and no cookie is involved.
		h.Set("Access-Control-Allow-Origin", "*")
	}
	h.Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Disposition, Content-Length, Content-Range, ETag")
	http.ServeContent(w, r, "", a.CreatedAt, served)
	return watched.err
}

// isolate replaces the headers that keep API responses out of every page by
// a policy that lets the dashboard show the content without trusting it.
func (f artifactFiles) isolate(h http.Header, policy string) {
	if f.framedBy != "" {
		policy += " " + f.framedBy
	}
	h.Set("Content-Security-Policy", policy)
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Del("X-Frame-Options") // frame-ancestors decides.
	// Browsers refuse to open a sandboxed page that sets this policy.
	h.Del("Cross-Origin-Opener-Policy")
}

// watchedContent remembers a failed read, which http.ServeContent hides.
type watchedContent struct {
	io.ReadSeeker
	err error
}

func (c *watchedContent) Read(p []byte) (int, error) {
	n, err := c.ReadSeeker.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		c.err = err
	}
	return n, err
}

// prefixedContent reads as prefix followed by content.
type prefixedContent struct {
	prefix  string
	content io.ReadSeeker
	offset  int64
}

func (c *prefixedContent) Read(p []byte) (int, error) {
	if c.offset < int64(len(c.prefix)) {
		n := copy(p, c.prefix[c.offset:])
		c.offset += int64(n)
		return n, nil
	}
	n, err := c.content.Read(p)
	c.offset += int64(n)
	return n, err
}

func (c *prefixedContent) Seek(offset int64, whence int) (int64, error) {
	length := int64(len(c.prefix))
	switch whence {
	case io.SeekCurrent:
		offset += c.offset
	case io.SeekEnd:
		size, err := c.content.Seek(0, io.SeekEnd)
		if err != nil {
			return 0, err
		}
		offset += length + size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start")
	}
	if _, err := c.content.Seek(max(0, offset-length), io.SeekStart); err != nil {
		return 0, err
	}
	c.offset = offset
	return offset, nil
}
