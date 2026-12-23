// Package platform_test verifies access control, account provisioning,
// secret storage and configuration through the running server.
package platform_test

import (
	"testing"

	"edgerunner/tests/support"
)

func TestMain(m *testing.M) { support.Main(m) }

// TestSeparateRoles runs the API and the workers as two processes of one
// stack, the way a deployment scales them.
func TestSeparateRoles(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	worker := stack.Start(t, "worker")
	api := stack.Start(t, "api")
	api.Do(t, "GET", "/readyz", "", nil).Want(t, 200, nil)
	if worker.URL != "" || worker.GRPC != nil {
		t.Errorf("worker serves %q, want no API", worker.URL)
	}
}
