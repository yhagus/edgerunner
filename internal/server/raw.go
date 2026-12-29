package server

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/mux"

	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

const (
	// writeStallTimeout cuts off a client that stops taking the data written
	// to it, which would otherwise hold its connection forever.
	writeStallTimeout = time.Minute
	// liveCheckInterval is how soon a live connection ends after its user
	// lost access, unless biz.AccessChanges tells it earlier.
	liveCheckInterval = 5 * time.Second
	// redacted replaces a credential in a logged path.
	redacted = "[REDACTED]"
)

// RawRoute is a GET endpoint that streams or upgrades its connection and so
// cannot be a Protobuf operation: a download, server-sent events or a
// WebSocket. A request passes the same client address, throttling,
// authentication, permission, audit and observability steps as an operation,
// under REQUEST_TIMEOUT. Serve then runs without that deadline.
//
// Browsers that cannot send an Authorization header use a URL from
// service.SignedURL instead.
type RawRoute struct {
	// Operation names the route in logs, metrics, traces and audit records.
	Operation string
	// Path is a gorilla/mux template such as /api/v1/test-runs/{id}/events.
	// Serve reads its variables with mux.Vars.
	Path string
	// Permission is what the user must hold, in the Project of the route. An
	// empty one denies everyone.
	Permission string
	// Project returns the ID of the Project that the request with these path
	// variables is about, or NotFound. A route without it has the ID in the
	// variable projectId. One with neither is refused if its permission is about
	// what belongs to a Project.
	Project func(ctx context.Context, vars map[string]string) (string, error)
	// Check, unless nil, decides whether the user of ctx may reach what the path
	// variables name, beyond holding Permission. It runs before Serve and, while
	// a live connection is open, with every check of the user's access: the
	// connection ends when it returns Unauthenticated, Forbidden or NotFound.
	Check func(ctx context.Context, vars map[string]string) error
	// Live marks a connection that stays open until the client leaves. The
	// request context then also ends when the server shuts down and, within
	// seconds, when the user loses access. Other handlers get the shutdown
	// period to finish.
	Live bool
	// Serve answers the request; service.Current returns the user. Flush and
	// hijack through http.NewResponseController. An error returned before
	// anything was written becomes the usual error response, a later one is
	// logged.
	Serve func(w http.ResponseWriter, r *http.Request) error
}

// Why the context of a live route ended, as context.Cause tells. Without one of
// these the client has left.
var (
	errShuttingDown = errors.New("the server shuts down")
	errAccessLost   = errors.New("the user lost access")
)

type (
	signedTokenKey struct{}
	connectionKey  struct{}
	rawAccessKey   struct{}
)

// rawAccess is what a request to a raw route needs.
type rawAccess struct {
	permission string
	// project returns the ID of the Project of the request, or empty.
	project func(ctx context.Context) (string, error)
}

// rawRequests prepares requests for raw routes. It runs inside the browser
// controls and outside the router, which adds the request deadline.
//
// A signed path, /api/v1/signed/<token>/<rest>, continues as /api/v1/<rest>
// with the token as its only credential. Having the token in front lets a
// page behind such a URL load the files next to it by relative URL.
func rawRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), connectionKey{}, r.Context())
		signed, ok := strings.CutPrefix(r.URL.Path, service.SignedPrefix)
		if !ok {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		token, rest, _ := strings.Cut(signed, "/")
		r = r.Clone(context.WithValue(ctx, signedTokenKey{}, token))
		r.Header.Del("Authorization")
		r.URL.Path, r.URL.RawPath = service.APIPrefix+rest, ""
		r.RequestURI = r.URL.RequestURI()
		next.ServeHTTP(w, r)
	})
}

// isSigned reports whether r came in on a signed path.
func isSigned(r *http.Request) bool { return r.Context().Value(signedTokenKey{}) != nil }

// loggedPath returns path without the token of a signed path.
func loggedPath(path string) string {
	for _, prefix := range []string{"/api/v1/shared-reports/", "/api/v1/shared-findings/"} {
		if strings.HasPrefix(path, prefix) {
			return prefix + redacted
		}
	}
	signed, ok := strings.CutPrefix(path, service.SignedPrefix)
	if !ok {
		return path
	}
	_, rest, _ := strings.Cut(signed, "/")
	return service.SignedPrefix + redacted + "/" + rest
}

// mountRaw adds routes to srv for GET and HEAD. live counts the running
// handlers of live routes, unless it is nil.
func mountRaw(srv *khttp.Server, auth *biz.AuthUsecase, routes []RawRoute, live *sync.WaitGroup) {
	closing, shutdown := context.WithCancel(context.Background())
	srv.RegisterOnShutdown(shutdown)
	router := srv.Route("/")
	for _, route := range routes {
		handler := route.handler(auth, closing)
		if serve := handler; route.Live && live != nil {
			handler = func(c khttp.Context) error {
				live.Add(1)
				defer live.Done()
				return serve(c)
			}
		}
		router.GET(route.Path, handler)
		router.HEAD(route.Path, handler)
	}
}

// handler admits a request through the server's middleware and serves it. The
// context of a live route ends with closing.
func (route RawRoute) handler(auth *biz.AuthUsecase, closing context.Context) khttp.HandlerFunc {
	return func(c khttp.Context) error {
		khttp.SetOperation(c, route.Operation)
		admit := c.Middleware(func(ctx context.Context, _ any) (any, error) { return ctx, nil })
		request := canonicalVars(c.Request())
		needed := rawAccess{permission: route.Permission, project: func(ctx context.Context) (string, error) {
			return route.project(ctx, mux.Vars(request))
		}}
		admitted, err := admit(context.WithValue(c, rawAccessKey{}, needed), nil)
		if err != nil {
			return err
		}
		// Keep what the middleware added to the context but not its deadline:
		// the connection alone decides when the request ends.
		ctx, cancel := context.WithCancelCause(context.WithoutCancel(admitted.(context.Context)))
		defer cancel(nil)
		defer context.AfterFunc(c.Value(connectionKey{}).(context.Context), func() { cancel(nil) })()
		if route.Check != nil {
			if err := route.Check(ctx, mux.Vars(request)); err != nil {
				return err
			}
		}
		if route.Live {
			defer context.AfterFunc(closing, func() { cancel(errShuttingDown) })()
			go func() {
				route.awaitLostAccess(ctx, auth, mux.Vars(request))
				cancel(errAccessLost)
			}()
		}
		w := &rawWriter{statusRecorder{ResponseWriter: c.Response(), status: http.StatusOK}}
		defer w.release()
		err = route.Serve(w, mux.SetURLVars(c.Request().WithContext(ctx), mux.Vars(request)))
		if err != nil && w.wroteHeader {
			if ctx.Err() == nil {
				slog.WarnContext(ctx, "response cut short", "operation", route.Operation, "error", err)
			}
			return nil
		}
		return err
	}
}

// project returns the ID of the Project that a request to the route is about,
// or empty.
func (route RawRoute) project(ctx context.Context, vars map[string]string) (string, error) {
	if route.Project != nil {
		return route.Project(ctx, vars)
	}
	id, named := vars["projectId"]
	if named && !validID(id) {
		return "", biz.NotFound
	}
	return id, nil
}

// canonicalVars returns r with the IDs in its path as the platform writes them,
// as validate does for the fields of an operation.
func canonicalVars(r *http.Request) *http.Request {
	vars := maps.Clone(mux.Vars(r))
	for name, value := range vars {
		if isID(name) {
			vars[name] = biz.CanonicalID(value)
		}
	}
	return mux.SetURLVars(r, vars)
}

// awaitLostAccess returns when the user of ctx may no longer use the route in
// the Project of ctx, or ctx ends. While that cannot be checked the connection stays.
func (route RawRoute) awaitLostAccess(ctx context.Context, auth *biz.AuthUsecase, vars map[string]string) {
	id := service.Current(ctx)
	projectID, _ := service.CurrentProject(ctx)
	var changed <-chan struct{}
	if auth.Changes != nil {
		var stop func()
		changed, stop = auth.Changes.Watch(ctx, id.Profile.ID)
		defer stop()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-time.After(liveCheckInterval):
		}
		checkCtx, cancel := context.WithTimeout(ctx, liveCheckInterval)
		err := auth.StillAllowed(checkCtx, id, projectID, route.Permission)
		lost := errors.Is(err, biz.Unauthenticated) || errors.Is(err, biz.Forbidden)
		if err == nil && route.Check != nil {
			err = route.Check(checkCtx, vars)
			lost = errors.Is(err, biz.Unauthenticated) || errors.Is(err, biz.Forbidden) || errors.Is(err, biz.NotFound)
		}
		cancel()
		if lost {
			slog.InfoContext(ctx, "live connection closed", "reason", err)
			return
		}
	}
}

// rawWriter gives each write its own deadline and remembers whether the
// response has begun.
type rawWriter struct{ statusRecorder }

func (w *rawWriter) Write(b []byte) (int, error) {
	// Unsupported outside a real connection, where nothing can stall.
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now().Add(writeStallTimeout))
	return w.statusRecorder.Write(b)
}

// release lifts the write deadline for the next request on the connection. A
// hijacked connection belongs to whoever took it.
func (w *rawWriter) release() {
	if w.status != http.StatusSwitchingProtocols {
		_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Time{}) // as in Write
	}
}
