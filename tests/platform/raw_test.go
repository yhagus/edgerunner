package platform_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/server"
	"edgerunner/internal/service"
	"edgerunner/tests/support"
)

const (
	// rawTimeout is the request deadline of the in-process server, which raw
	// handlers must outlive.
	rawTimeout = 300 * time.Millisecond
	rawBase    = "/api/v1/test-runs/01930000-0000-7000-8000-000000000001"
	// rawProject is the Project of what raw routes are about unless they say
	// otherwise. Every account is a member.
	rawProject = "01930000-0000-7000-8000-0000000000aa"
)

// rawServer serves the raw routes a later feature would add, next to the
// stack's compiled server, which signs users in.
type rawServer struct {
	*httptest.Server
	auth *biz.AuthUsecase
	logs *lockedBuffer
}

func startRaw(t *testing.T, stack *support.Stack, limit int32, routes ...server.RawRoute) rawServer {
	t.Helper()
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	cache := data.OpenRedis(stack.Env["REDIS_ADDR"], db)
	t.Cleanup(func() { cache.Close() })
	stack.State.InsertProject(t, rawProject)
	for i := range routes {
		if routes[i].Project == nil {
			routes[i].Project = func(context.Context, map[string]string) (string, error) { return rawProject, nil }
		}
	}
	logs := &lockedBuffer{}
	auth := &biz.AuthUsecase{Repo: store, Cache: cache, Secret: []byte(stack.Env["JWT_SECRET"]), AccessTTL: time.Minute,
		Audit: &biz.Auditor{Repo: store, Logger: slog.New(slog.NewTextHandler(logs, nil)), Context: service.AuditContext}}
	guard := server.Guard{Counter: cache, CounterTimeout: time.Second,
		Limits: &conf.Throttle{Global: &conf.Limit{Count: limit, WindowSeconds: 60}}}
	h := server.NewHTTPServer("127.0.0.1:0", rawTimeout, server.Services{Health: &service.HealthService{}, Raw: routes,
		Auth: &service.AuthService{Auth: auth}, Users: &service.UserService{}, Roles: &service.RoleService{}}, false, guard, server.Observer{})
	ts := httptest.NewUnstartedServer(h)
	ts.Config = h.Server // Shutdown hooks belong to the real server.
	ts.Start()
	t.Cleanup(ts.Close)
	t.Cleanup(ts.CloseClientConnections) // Otherwise Close waits for open streams.
	return rawServer{ts, auth, logs}
}

// get opens path without reading the body, which a live route never ends.
func (s rawServer) get(t *testing.T, path, accessToken string) *http.Response {
	t.Helper()
	return openStream(t, s.URL+path, accessToken)
}

// openStream opens url without reading the body.
func openStream(t *testing.T, url, accessToken string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func (s rawServer) wantError(t *testing.T, path, accessToken string, status int, code string) {
	t.Helper()
	res := s.get(t, path, accessToken)
	body, _ := io.ReadAll(res.Body) // a short body fails the check below
	if res.StatusCode != status || !strings.Contains(string(body), `"errorCode":"`+code+`"`) || res.Header.Get("Content-Type") != "application/json" {
		t.Errorf("GET %s = %d %s, want %d %s", path, res.StatusCode, body, status, code)
	}
}

// signed returns the path of a signed URL for target that covers resource.
func (s rawServer) signed(t *testing.T, stack *support.Stack, user support.Account, resource, target string) string {
	t.Helper()
	id, err := s.auth.Authenticate(t.Context(), user.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	url, expiresAt, err := service.SignedURL(service.WithIdentity(t.Context(), id), s.auth, resource, target)
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(expiresAt); left <= 0 || left > 10*time.Minute {
		t.Errorf("signed URL lasts %v, want at most 10m", left)
	}
	stack.KeepSecret(tokenOf(url))
	return url
}

// tokenOf returns the token segment of a signed URL.
func tokenOf(url string) string {
	token, _, _ := strings.Cut(strings.TrimPrefix(url, service.SignedPrefix), "/")
	return token
}

// ticks streams a line every 50 ms until its request ends.
func ticks(w http.ResponseWriter, r *http.Request) error {
	for n := 0; ; n++ {
		if _, err := fmt.Fprintf(w, "tick %d for %s\n", n, service.Current(r.Context()).Profile.Email); err != nil {
			return err
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return err
		}
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func liveRoute() server.RawRoute {
	return server.RawRoute{Operation: "test_runs.events", Path: "/api/v1/test-runs/{id}/events", Permission: "test_runs:read", Live: true, Serve: ticks}
}

func TestRawRouteStreamsPastTheRequestDeadline(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	viewer := stack.Start(t).SignIn(t, biz.RoleViewer)
	ended := make(chan struct{})
	route := liveRoute()
	route.Serve = func(w http.ResponseWriter, r *http.Request) error {
		defer close(ended)
		return ticks(w, r)
	}
	srv := startRaw(t, stack, 1000, route)
	res := srv.get(t, rawBase+"/events", viewer.AccessToken)
	if res.StatusCode != http.StatusOK || res.Header.Get("X-Request-ID") == "" {
		t.Fatalf("stream = %d with headers %v, want 200 with a request ID", res.StatusCode, res.Header)
	}
	started, lines := time.Now(), bufio.NewScanner(res.Body)
	for time.Since(started) < 3*rawTimeout {
		if !lines.Scan() || !strings.HasSuffix(lines.Text(), "for viewer@qa.test") {
			t.Fatalf("stream ended after %v with %q, %v", time.Since(started), lines.Text(), lines.Err())
		}
	}
	res.Body.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("handler still runs after the client left")
	}
}

func TestLiveRouteEndsOnShutdown(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	viewer := stack.Start(t).SignIn(t, biz.RoleViewer)
	srv := startRaw(t, stack, 1000, liveRoute())
	res := srv.get(t, rawBase+"/events", viewer.AccessToken)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown with an open stream = %v, want nil", err)
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Errorf("stream ended with %v, want a clean end", err)
	}
}

func TestLiveRouteEndsWhenTheUserIsDeactivated(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	api := stack.Start(t)
	admin, viewer := api.SignIn(t, biz.RoleAdmin), api.SignIn(t, biz.RoleViewer)
	srv := startRaw(t, stack, 1000, liveRoute())
	path := srv.signed(t, stack, viewer, rawBase+"/events", rawBase+"/events")
	res := srv.get(t, path, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("signed stream = %d, want 200", res.StatusCode)
	}
	api.Do(t, "POST", "/api/v1/users/"+viewer.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	srv.wantError(t, path, "", 401, "AUTH_UNAUTHENTICATED")
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = io.Copy(io.Discard, res.Body) // Any end will do.
	}()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Error("stream still open 20s after the user was deactivated")
	}
}

func TestRawRouteAnswersLikeAnOperation(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	api := stack.Start(t)
	since := support.AuditClock()
	viewer, engineer := api.SignIn(t, biz.RoleViewer), api.SignIn(t, biz.RoleQAEngineer)
	failing := func(err error) func(http.ResponseWriter, *http.Request) error {
		return func(http.ResponseWriter, *http.Request) error { return err }
	}
	srv := startRaw(t, stack, 1000,
		server.RawRoute{Operation: "takeover", Path: "/api/v1/test-runs/{id}/takeover", Permission: "interactive_takeover:claim", Serve: failing(nil)},
		server.RawRoute{Operation: "missing", Path: "/api/v1/test-runs/{id}/missing", Permission: "test_runs:read", Serve: failing(fmt.Errorf("find: %w", biz.NotFound))},
		server.RawRoute{Operation: "broken", Path: "/api/v1/test-runs/{id}/broken", Permission: "test_runs:read", Serve: failing(errors.New("disk on fire"))},
		server.RawRoute{Operation: "undeclared", Path: "/api/v1/test-runs/{id}/undeclared", Serve: failing(nil)},
		server.RawRoute{Operation: "homeless", Path: "/api/v1/test-runs/{id}/homeless", Permission: "test_runs:read", Serve: failing(nil),
			Project: func(context.Context, map[string]string) (string, error) { return "", nil }},
	)
	srv.wantError(t, rawBase+"/takeover", "", 401, "AUTH_UNAUTHENTICATED")
	srv.wantError(t, rawBase+"/takeover", viewer.AccessToken, 403, "AUTH_FORBIDDEN")
	if res := srv.get(t, rawBase+"/takeover", engineer.AccessToken); res.StatusCode != http.StatusOK {
		t.Errorf("permitted request = %d, want 200", res.StatusCode)
	}
	srv.wantError(t, rawBase+"/missing", viewer.AccessToken, 404, "NOT_FOUND")
	srv.wantError(t, rawBase+"/broken", viewer.AccessToken, 500, "INTERNAL_ERROR")
	srv.wantError(t, rawBase+"/undeclared", engineer.AccessToken, 403, "AUTH_FORBIDDEN")
	srv.wantError(t, rawBase+"/homeless", engineer.AccessToken, 403, "AUTH_FORBIDDEN")

	res, err := http.Post(srv.URL+rawBase+"/takeover", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("POST to a raw route = %d, want 404", res.StatusCode)
	}

	var denied []string
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "auth.access_denied" && e.IP == "127.0.0.1" {
			denied = append(denied, e.Actor+" "+e.Details)
		}
	}
	want := []string{viewer.ID + ` {"operation": "takeover"}`, engineer.ID + ` {"operation": "undeclared"}`, engineer.ID + ` {"operation": "homeless"}`}
	if !slices.Equal(denied, want) {
		t.Errorf("denied access in the audit trail = %q, want %q", denied, want)
	}
}

func TestRawRouteIsThrottled(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	viewer := stack.Start(t).SignIn(t, biz.RoleViewer)
	srv := startRaw(t, stack, 2, server.RawRoute{Operation: "ok", Path: "/api/v1/test-runs/{id}/ok", Permission: "test_runs:read",
		Serve: func(http.ResponseWriter, *http.Request) error { return nil }})
	for range 2 {
		if res := srv.get(t, rawBase+"/ok", viewer.AccessToken); res.StatusCode != http.StatusOK {
			t.Fatalf("request within the limit = %d, want 200", res.StatusCode)
		}
	}
	srv.wantError(t, rawBase+"/ok", viewer.AccessToken, 429, "RATE_LIMITED")
}

func TestSignedURLCoversOneResourceOnly(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	api := stack.Start(t)
	viewer := api.SignIn(t, biz.RoleViewer)
	whoami := func(w http.ResponseWriter, r *http.Request) error {
		_, err := io.WriteString(w, service.Current(r.Context()).Profile.Email)
		return err
	}
	srv := startRaw(t, stack, 1000,
		server.RawRoute{Operation: "files", Path: "/api/v1/test-runs/{id}/files/{name:.+}", Permission: "test_runs:read", Serve: whoami},
		server.RawRoute{Operation: "takeover", Path: "/api/v1/test-runs/{id}/takeover", Permission: "interactive_takeover:claim", Serve: whoami},
	)
	files := rawBase + "/files"
	signed := srv.signed(t, stack, viewer, files, files+"/a b/index.html")
	for _, path := range []string{signed, service.SignedPrefix + tokenOf(signed) + strings.TrimPrefix(files, "/api/v1") + "/data/shot.png"} {
		res := srv.get(t, path, "")
		if body, _ := io.ReadAll(res.Body); res.StatusCode != 200 || string(body) != "viewer@qa.test" {
			t.Errorf("GET below the signed resource = %d %q, want 200 viewer@qa.test", res.StatusCode, body)
		}
	}
	token := tokenOf(signed)
	other := strings.Replace(files, "0001/", "0002/", 1)
	for name, path := range map[string]string{
		"another resource": service.SignedPrefix + token + strings.TrimPrefix(other, "/api/v1") + "/index.html",
		"a longer name":    service.SignedPrefix + token + strings.TrimPrefix(files, "/api/v1") + "2/index.html",
		"an operation":     service.SignedPrefix + token + "/auth/me",
		"no token":         service.SignedPrefix + "/test-runs/x/files/index.html",
		"an access token":  service.SignedPrefix + viewer.AccessToken + strings.TrimPrefix(files, "/api/v1") + "/index.html",
		"an altered token": service.SignedPrefix + token[:len(token)-4] + "AAAA" + strings.TrimPrefix(files, "/api/v1") + "/index.html",
		"a climbing path":  service.SignedPrefix + token + strings.TrimPrefix(files, "/api/v1") + "/%2e%2e/takeover",
	} {
		t.Run(name, func(t *testing.T) {
			if name == "a longer name" {
				// No route matches either; what matters is that nothing is served.
				if res := srv.get(t, path, ""); res.StatusCode != 404 {
					t.Errorf("GET = %d, want 404", res.StatusCode)
				}
				return
			}
			srv.wantError(t, path, "", 401, "AUTH_UNAUTHENTICATED")
		})
	}
	// Neither transport takes the token for an access token.
	srv.wantError(t, "/api/v1/auth/me", token, 401, "AUTH_UNAUTHENTICATED")
	// The token grants no more than the user may do.
	takeover := srv.signed(t, stack, viewer, rawBase+"/takeover", rawBase+"/takeover")
	srv.wantError(t, takeover, "", 403, "AUTH_FORBIDDEN")
	// The compiled server logs these requests; its logs must not hold the tokens.
	for _, path := range []string{signed, takeover} {
		api.Do(t, "GET", path, "", nil)
	}
	if !strings.Contains(api.Logs(), service.SignedPrefix+"[REDACTED]/test-runs/") {
		t.Error("access log does not show the signed request")
	}
}

func TestRawRouteHandsOverTheConnection(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	viewer := stack.Start(t).SignIn(t, biz.RoleViewer)
	srv := startRaw(t, stack, 1000, server.RawRoute{Operation: "preview", Path: "/api/v1/test-runs/{id}/preview", Permission: "test_runs:read", Live: true,
		Serve: func(w http.ResponseWriter, r *http.Request) error {
			// The way gorilla/websocket upgrades.
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return err
			}
			defer conn.Close()
			fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
			if err := rw.Flush(); err != nil {
				return err
			}
			line, err := rw.ReadString('\n')
			if err != nil {
				return err
			}
			fmt.Fprint(rw, line)
			return rw.Flush()
		}})
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: qa.test\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n",
		srv.signed(t, stack, viewer, rawBase+"/preview", rawBase+"/preview"))
	in := bufio.NewReader(conn)
	res, err := http.ReadResponse(in, nil)
	if err != nil || res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade = %v, %v, want 101", res, err)
	}
	time.Sleep(2 * rawTimeout) // The connection outlives the request deadline.
	fmt.Fprint(conn, "ping\n")
	if line, err := in.ReadString('\n'); line != "ping\n" {
		t.Errorf("echo = %q, %v, want ping", line, err)
	}
}

// lockedBuffer collects log output from concurrent requests.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
