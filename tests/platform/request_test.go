package platform_test

import (
	"strings"
	"testing"

	"edgerunner/tests/support"
)

// TestRequestBodyLimit covers public operations too: bodies are decoded
// before the caller is authenticated.
func TestRequestBodyLimit(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	login := func(size int) support.Response {
		return srv.Do(t, "POST", "/api/v1/auth/login", "", map[string]any{"email": "a@example.test", "password": strings.Repeat("x", size)})
	}
	login(4<<20).WantError(t, 413, "REQUEST_TOO_LARGE")
	login(3<<20).WantError(t, 400, "VALIDATION_FAILED")
}
