package platform_test

import (
	"reflect"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const mcpCatalog = "/api/v1/mcp-catalog"

// mcpParameter is a catalog parameter in requests and responses.
type mcpParameter struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Secret       bool   `json:"secret"`
	Required     bool   `json:"required"`
	DefaultValue string `json:"defaultValue"`
}

// catalogEntry is an MCP Catalog entry as the API returns it.
type catalogEntry struct {
	ID, Name, Description, Command string
	Parameters                     []mcpParameter
	Enabled                        bool
	CreatedAt, UpdatedAt           string
}

// issueTracker returns a valid request to create a catalog entry with a
// required secret and an optional plain parameter.
func issueTracker(name string) map[string]any {
	return map[string]any{
		"name": name, "description": "Reads issues", "command": "issue-tracker-mcp",
		"parameters": []mcpParameter{
			{Name: "API_TOKEN", Description: "Personal access token", Secret: true, Required: true},
			{Name: "SITE", DefaultValue: "https://issues.example.com"},
		},
	}
}

func createEntry(t *testing.T, srv *support.Server, admin support.Account, input map[string]any) catalogEntry {
	t.Helper()
	var created catalogEntry
	srv.Do(t, "POST", mcpCatalog, admin.AccessToken, input).Want(t, 201, &created)
	return created
}

func listEntries(t *testing.T, srv *support.Server, user support.Account) []catalogEntry {
	t.Helper()
	var entries []catalogEntry
	srv.Do(t, "GET", mcpCatalog, user.AccessToken, nil).Want(t, 200, &entries)
	return entries
}

func TestMCPCatalog(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin, engineer := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)

	created := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	want := catalogEntry{ID: created.ID, Name: "issue-tracker", Description: "Reads issues", Command: "issue-tracker-mcp", Enabled: true,
		Parameters: issueTracker("")["parameters"].([]mcpParameter), CreatedAt: created.CreatedAt, UpdatedAt: created.UpdatedAt}
	if created.ID == "" || !reflect.DeepEqual(created, want) {
		t.Errorf("created entry = %+v, want %+v", created, want)
	}
	srv.Do(t, "POST", mcpCatalog, admin.AccessToken, issueTracker("issue-tracker")).WantError(t, 409, "MCP_SERVER_NAME_TAKEN")
	if listed := listEntries(t, srv, engineer); !reflect.DeepEqual(listed, []catalogEntry{created}) {
		t.Errorf("engineer lists %+v, want %+v", listed, created)
	}

	// Only administrators decide which local servers exist.
	path := mcpCatalog + "/" + created.ID
	srv.Do(t, "POST", mcpCatalog, engineer.AccessToken, issueTracker("own-server")).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]any{"enabled": false}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	var updated catalogEntry
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"enabled": false}).Want(t, 200, &updated)
	if want.Enabled, want.UpdatedAt = false, updated.UpdatedAt; !reflect.DeepEqual(updated, want) || updated.UpdatedAt == created.UpdatedAt {
		t.Errorf("disabled entry = %+v, want %+v", updated, want)
	}
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"enabled": true, "description": "Issues", "parameters": []mcpParameter{}}).Want(t, 200, &updated)
	want.Enabled, want.Description, want.Parameters, want.UpdatedAt = true, "Issues", []mcpParameter{}, updated.UpdatedAt
	if !reflect.DeepEqual(updated, want) {
		t.Errorf("updated entry = %+v, want %+v", updated, want)
	}

	// Users gave their secrets to this server, so it stays the same one.
	for field, value := range map[string]string{"name": "renamed", "command": "another-mcp"} {
		wantViolation(t, srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{field: value}), field)
	}

	srv.Do(t, "DELETE", path, admin.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", path, admin.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"enabled": true}).WantError(t, 404, "NOT_FOUND")
	if left := listEntries(t, srv, admin); len(left) != 0 {
		t.Errorf("listed after deletion = %+v", left)
	}
}

// TestInvalidMCPCatalogEntries requires that an entry can only name an
// executable of the runner image, never describe how to run something.
func TestInvalidMCPCatalogEntries(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)

	parameter := func(p mcpParameter) []mcpParameter { return []mcpParameter{p} }
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"command line", "command", "npx -y some-server"},
		{"path", "command", "/bin/sh"},
		{"parent directory", "command", ".."},
		{"option", "command", "--eval"},
		{"shell syntax", "command", "server;id"},
		{"line break after the command", "command", "server\n"},
		{"no command", "command", ""},
		{"arguments", "args", []string{"-c", "id"}},
		{"environment", "env", map[string]string{"NODE_OPTIONS": "--require=/tmp/x.js"}},

		{"no name", "name", ""},
		{"separator of tool names", "name", "issue__tracker"},
		{"upper case", "name", "Issues"},
		{"built-in Platform server", "name", "platform"},
		{"name the agent runtime reserves", "name", "workspace"},
		{"prefix the agent runtime reserves", "name", "claude-artifacts"},

		{"parameter that is no variable name", "parameters", parameter(mcpParameter{Name: "api token"})},
		{"parameter without a name", "parameters", parameter(mcpParameter{})},
		{"secret with a public default", "parameters", parameter(mcpParameter{Name: "TOKEN", Secret: true, DefaultValue: "x"})},
		{"default the agent runtime would expand", "parameters", parameter(mcpParameter{Name: "SITE", DefaultValue: "https://${ANTHROPIC_BASE_URL}"})},
		{"repeated parameter", "parameters", []mcpParameter{{Name: "SITE"}, {Name: "SITE"}}},
		{"NUL in the description", "description", "a\x00b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := issueTracker("valid-name")
			input[tc.field] = tc.value
			wantViolation(t, srv.Do(t, "POST", mcpCatalog, admin.AccessToken, input), tc.field)
		})
	}
	if stored := listEntries(t, srv, admin); len(stored) != 0 {
		t.Fatalf("stored invalid entries: %+v", stored)
	}

	path := mcpCatalog + "/" + createEntry(t, srv, admin, issueTracker("valid-name")).ID
	wantViolation(t, srv.Do(t, "PATCH", path, admin.AccessToken,
		map[string]any{"parameters": parameter(mcpParameter{Name: "TOKEN", Secret: true, DefaultValue: "x"})}), "parameters")
}
