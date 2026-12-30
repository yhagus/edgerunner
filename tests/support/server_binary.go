package support

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// ServerBinary builds the server on first use and shares only its executable
// across a test package. Defer Remove in TestMain before calling m.Run.
type ServerBinary struct {
	mu  sync.Mutex
	dir string
}

// Path returns the binary for a new server process.
func (b *ServerBinary) Path(t *testing.T) string {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dir != "" {
		return filepath.Join(b.dir, "server.exe")
	}
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "edgerunner-test-server-")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "server.exe")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/server")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		t.Fatalf("build server: %v: %s", err, out)
	}
	b.dir = dir
	return binary
}

// Remove releases the package's temporary executable after all servers stop.
func (b *ServerBinary) Remove() {
	if b.dir != "" {
		if err := os.RemoveAll(b.dir); err != nil {
			fmt.Fprintln(os.Stderr, "remove test server:", err)
		}
	}
}
