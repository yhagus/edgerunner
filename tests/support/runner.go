package support

import (
	"testing"

	"github.com/google/uuid"

	"edgerunner/internal/runner/fake"
)

// ScriptRunner makes the runners of the stack's servers follow script from
// now on. Without a script that matches, a turn repeats its prompt and a
// Playwright run passes one test. Give each turn a prompt of its own and
// match on it, or the first script that was added wins.
func (s *Stack) ScriptRunner(t *testing.T, script fake.Script) {
	t.Helper()
	name, err := uuid.NewV7() // Sorts by time.
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.WriteScript(s.Env["RUNNER_FAKE_DIR"], name.String(), script); err != nil {
		t.Fatal(err)
	}
}

// SignalRunner lets the scripts go on that wait for name.
func (s *Stack) SignalRunner(t *testing.T, name string) {
	t.Helper()
	if err := fake.Signal(s.Env["RUNNER_FAKE_DIR"], name); err != nil {
		t.Fatal(err)
	}
}

// RunnerRequests returns everything the stack's servers asked runners to run,
// oldest first, with arguments, environment and files.
func (s *Stack) RunnerRequests(t *testing.T) []fake.Request {
	t.Helper()
	requests, err := fake.ReadRequests(s.Env["RUNNER_FAKE_DIR"])
	if err != nil {
		t.Fatal(err)
	}
	return requests
}
