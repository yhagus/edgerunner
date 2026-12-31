package support

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// gitEnv isolates the git command from the configuration of the user running
// the tests.
var gitEnv = []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
	"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=dev@acme.internal", "GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=dev@acme.internal"}

// Git runs the git command in dir and returns its trimmed output. Tests
// judge the application's repositories with it, because it is the reference
// implementation and the application does not use it.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), gitEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Remote is a bare Git repository that a Tracked Repository can point at.
type Remote struct {
	// Dir is the repository itself, and URL its file:// address.
	Dir, URL string
	work     string
	// BeforeFetch, if set before ServeHTTPS, runs on each authenticated request.
	BeforeFetch func()
}

// NewRemote creates an empty remote whose HEAD names main. It is removed
// when t ends.
func NewRemote(t *testing.T) *Remote {
	t.Helper()
	root := t.TempDir()
	r := &Remote{Dir: filepath.Join(root, "remote.git"), work: filepath.Join(root, "work")}
	r.URL = "file://" + r.Dir
	Git(t, root, "init", "--quiet", "--bare", "--initial-branch=main", r.Dir)
	Git(t, root, "init", "--quiet", "--initial-branch=main", r.work)
	Git(t, r.work, "remote", "add", "origin", r.Dir)
	return r
}

// Commit writes one file on the branch, which starts at the current one when
// it is new, pushes it and returns the ID of the commit.
func (r *Remote) Commit(t *testing.T, branch, name, content string) string {
	t.Helper()
	if exec.CommandContext(t.Context(), "git", "-C", r.work, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Run() == nil {
		Git(t, r.work, "checkout", "--quiet", branch)
	} else {
		Git(t, r.work, "checkout", "--quiet", "-b", branch)
	}
	path := filepath.Join(r.work, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	Git(t, r.work, "add", name)
	Git(t, r.work, "commit", "--quiet", "--message", "Change "+name)
	Git(t, r.work, "push", "--quiet", "origin", branch)
	return Git(t, r.work, "rev-parse", "HEAD")
}

// Tag tags the last commit with an annotated tag and pushes it.
func (r *Remote) Tag(t *testing.T, name string) {
	t.Helper()
	Git(t, r.work, "tag", "--annotate", "--message", name, name)
	Git(t, r.work, "push", "--quiet", "origin", "refs/tags/"+name)
}

// ServeHTTPS serves the remote over https to requests with the user and
// token. It returns the remote's URL and a PEM file with the certificate to
// trust.
func (r *Remote) ServeHTTPS(t *testing.T, username, token string) (remoteURL, caFile string) {
	t.Helper()
	backend := &cgi.Handler{
		Path: filepath.Join(Git(t, r.Dir, "--exec-path"), "git-http-backend"),
		Env:  append([]string{"GIT_PROJECT_ROOT=" + filepath.Dir(r.Dir), "GIT_HTTP_EXPORT_ALL=1"}, gitEnv...),
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		user, password, _ := req.BasicAuth()
		if user != username || subtle.ConstantTimeCompare([]byte(password), []byte(token)) != 1 {
			// A careless host that repeats the credential it rejects.
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "rejected "+user+":"+password, http.StatusUnauthorized)
			return
		}
		if r.BeforeFetch != nil {
			r.BeforeFetch()
		}
		backend.ServeHTTP(w, req)
	}))
	t.Cleanup(srv.Close)
	caFile = filepath.Join(t.TempDir(), "ca.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(caFile, certificate, 0o600); err != nil {
		t.Fatal(err)
	}
	return srv.URL + "/" + filepath.Base(r.Dir), caFile
}

// SSHHost is an SSH server that serves the repositories on this machine to
// one key.
type SSHHost struct {
	// Addr is the host:port to connect to.
	Addr string

	mu      sync.Mutex
	hostKey ssh.Signer
	allowed ssh.PublicKey
}

// StartSSHHost starts a host with a fresh host key that admits the holder of
// the private key. It stops when t ends.
func StartSSHHost(t *testing.T, privateKey string) *SSHHost {
	t.Helper()
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := &SSHHost{Addr: listener.Addr().String(), allowed: signer.PublicKey()}
	h.ChangeHostKey(t)
	var connections sync.WaitGroup
	connections.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // The listener was closed.
			}
			connections.Go(func() { h.serve(conn) })
		}
	})
	t.Cleanup(func() {
		listener.Close()
		connections.Wait()
	})
	return h
}

// ChangeHostKey gives the host another identity.
func (h *SSHHost) ChangeHostKey(t *testing.T) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hostKey = signer
}

// HostKey returns the public key the host presents.
func (h *SSHHost) HostKey() ssh.PublicKey {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hostKey.PublicKey()
}

func (h *SSHHost) serve(conn net.Conn) {
	defer conn.Close()
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if !bytes.Equal(key.Marshal(), h.allowed.Marshal()) {
			return nil, os.ErrPermission
		}
		return nil, nil
	}}
	h.mu.Lock()
	cfg.AddHostKey(h.hostKey)
	h.mu.Unlock()
	_, channels, requests, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return // The client was rejected or hung up.
	}
	go ssh.DiscardRequests(requests)
	for offered := range channels {
		channel, requests, err := offered.Accept()
		if err != nil {
			return
		}
		for req := range requests {
			var command struct{ Line string }
			if req.Type != "exec" || ssh.Unmarshal(req.Payload, &command) != nil {
				_ = req.Reply(false, nil)
				continue
			}
			_ = req.Reply(true, nil)
			h.run(channel, command.Line)
			break
		}
		channel.Close()
	}
}

// run executes a git-upload-pack line in a shell, as sshd does.
func (h *SSHHost) run(channel ssh.Channel, line string) {
	status := struct{ Code uint32 }{127}
	if strings.HasPrefix(line, "git-upload-pack ") {
		cmd := exec.Command("sh", "-c", "git "+strings.TrimPrefix(line, "git-"))
		cmd.Env = append(os.Environ(), gitEnv...)
		cmd.Stdout, cmd.Stderr = channel, channel.Stderr()
		stdin, err := cmd.StdinPipe()
		if err != nil || cmd.Start() != nil {
			return
		}
		go func() {
			defer stdin.Close()
			_, _ = io.Copy(stdin, channel) // git may exit before it read everything
		}()
		_ = cmd.Wait() // the exit status below is what the client sees
		status.Code = uint32(cmd.ProcessState.ExitCode())
	}
	_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(status))
}
