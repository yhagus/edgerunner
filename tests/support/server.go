package support

import (
	"bytes"
	"context"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	serverStartTimeout = 30 * time.Second
	serverStopTimeout  = 20 * time.Second
)

// The server logs the ports it picked, as text or, in production, as JSON.
var (
	httpListening = regexp.MustCompile(`\[HTTP\] server listening".*?"?addr"?[=:]"?([^\s",]+)`)
	grpcListening = regexp.MustCompile(`\[gRPC\] server listening".*?"?addr"?[=:]"?([^\s",]+)`)
)

// Server is a running server process of a Stack.
type Server struct {
	// URL is the HTTP base URL without a trailing slash.
	URL string
	// GRPC is a connection to the gRPC API. Authenticate calls with Bearer.
	GRPC *grpc.ClientConn

	stack *Stack
	cmd   *exec.Cmd
	out   *output
	// done closes once the process has exited with waitErr.
	done    chan struct{}
	waitErr error
}

// Start runs the server with the stack's environment and waits until it
// accepts connections. Without args one process serves the API and runs the
// workers; pass "api" or "worker" to run one role, in which case a worker has
// no URL and no GRPC connection. The process stops when t ends, and t fails
// if its logs contain a kept secret.
func (s *Stack) Start(t *testing.T, args ...string) *Server {
	t.Helper()
	srv := &Server{stack: s, out: &output{}, done: make(chan struct{})}
	srv.cmd = requirePlatform(t).command(context.Background(), s.Env, "server", args...)
	srv.cmd.Stdout, srv.cmd.Stderr = srv.out, srv.out
	if err := srv.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		srv.waitErr = srv.cmd.Wait()
		close(srv.done)
	}()
	t.Cleanup(func() {
		srv.Stop(t)
		RequireNoSecrets(t, srv.Logs(), s.keptSecrets()...)
	})
	if slices.Contains(args, "worker") {
		return srv
	}
	srv.URL = "http://" + srv.waitAddr(t, httpListening)
	conn, err := grpc.NewClient(srv.waitAddr(t, grpcListening), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	srv.GRPC = conn
	return srv
}

// waitAddr returns the address the server logged for the listener.
func (s *Server) waitAddr(t *testing.T, listening *regexp.Regexp) string {
	t.Helper()
	deadline := time.After(serverStartTimeout)
	for {
		if match := listening.FindStringSubmatch(s.Logs()); match != nil {
			return match[1]
		}
		select {
		case <-s.done:
			t.Fatalf("server exited: %v\n%s", s.waitErr, s.Logs())
		case <-deadline:
			t.Fatalf("server did not start\n%s", s.Logs())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Logs returns everything the server printed so far.
func (s *Server) Logs() string { return s.out.String() }

// Stop ends the server with SIGTERM and requires a clean exit. Stopping a
// stopped server does nothing.
func (s *Server) Stop(t *testing.T) {
	t.Helper()
	select {
	case <-s.done:
		return
	default:
	}
	_ = s.cmd.Process.Signal(syscall.SIGTERM) // it may have exited meanwhile
	select {
	case <-s.done:
		if s.waitErr != nil {
			t.Errorf("server stopped: %v\n%s", s.waitErr, s.Logs())
		}
	case <-time.After(serverStopTimeout):
		_ = s.cmd.Process.Kill()
		<-s.done
		t.Errorf("server ignored SIGTERM\n%s", s.Logs())
	}
}

// Kill ends the server without giving it time to clean up, as a crash does.
func (s *Server) Kill(t *testing.T) {
	t.Helper()
	if err := s.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-s.done
}

// RequireNoSecrets fails t when logs contain any of the secrets. It names a
// leaked secret by position only.
func RequireNoSecrets(t *testing.T, logs string, secrets ...string) {
	t.Helper()
	for i, secret := range secrets {
		if secret == "" {
			t.Errorf("secret %d is empty", i)
			continue
		}
		for line := range strings.Lines(logs) {
			if strings.Contains(line, secret) {
				t.Errorf("logs contain secret %d: %s", i, strings.ReplaceAll(line, secret, "<secret>"))
				break
			}
		}
	}
}

// output collects what a running process prints.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}
