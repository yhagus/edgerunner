// Package runner tests the control plane's side of the runner through
// biz.RunnerExecutor. The fake daemon speaks the real protocol over an
// in-memory connection, so only the container is missing. Nothing here needs
// Docker.
package runner

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/fake"
)

const authToken = "auth-token-that-only-the-cli-may-see"

// lab is an executor on fake runners, with everything one test needs.
type lab struct {
	*runner.Executor
	// dir is where the fake reads scripts and records requests.
	dir string
	// logs is what the executor and the fake logged.
	logs *logBuffer
}

func newLab(t *testing.T) lab {
	t.Helper()
	l := lab{dir: t.TempDir(), logs: &logBuffer{}}
	logger := slog.New(slog.NewTextHandler(l.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	l.Executor = runner.NewExecutor(&fake.Launcher{Dir: l.dir, Logger: logger}, logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := l.Close(ctx); err != nil {
			t.Errorf("close executor: %v", err)
		}
	})
	return l
}

// script makes the fake follow s.
func (l lab) script(t *testing.T, s fake.Script) {
	t.Helper()
	if err := fake.WriteScript(l.dir, uuid.NewString(), s); err != nil {
		t.Fatal(err)
	}
}

// requests returns what the fake runners were asked to run, oldest first.
func (l lab) requests(t *testing.T) []fake.Request {
	t.Helper()
	requests, err := fake.ReadRequests(l.dir)
	if err != nil {
		t.Fatal(err)
	}
	return requests
}

// create starts a runner on workspace.
func (l lab) create(t *testing.T, workspace biz.Workspace) biz.Runner {
	t.Helper()
	r, err := l.Create(t.Context(), biz.RunnerSpec{Workspace: workspace})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return r
}

// newWorkspace returns a Workspace without Tracked Repositories.
func newWorkspace(t *testing.T) biz.Workspace {
	t.Helper()
	dir := t.TempDir()
	w := biz.Workspace{ID: uuid.NewString(), AssetsDir: filepath.Join(dir, "qa"), ArtifactsDir: filepath.Join(dir, "artifacts"), UserID: 1000, GroupID: 1000}
	for _, path := range []string{w.AssetsDir, w.ArtifactsDir} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// newTurn returns the first turn of a conversation.
func newTurn(prompt string) biz.AgentTurn {
	return biz.AgentTurn{Prompt: prompt, SessionID: uuid.NewString(), Timeout: time.Minute,
		Auth: biz.ResolvedAuthProfile{BaseURL: "https://llm.internal", Model: "claude-test", Token: biz.NewSecret(authToken)}}
}

// events collects what a turn reports.
type events []biz.TurnEvent

func (e *events) add(event biz.TurnEvent) { *e = append(*e, event) }

func (e *events) text() string {
	var text string
	for _, event := range *e {
		if delta, ok := event.(biz.TextDelta); ok {
			text += delta.Text
		}
	}
	return text
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
