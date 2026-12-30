package platform_test

import (
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// qaEngineerGrants and viewerGrants are the access rules agreed for the
// platform, written out so that a change to the catalog has to repeat them.
var (
	qaEngineerGrants = []string{
		"agent_profiles:read", "agent_profiles:update",
		"browser_auth_states:create", "browser_auth_states:delete", "browser_auth_states:read",
		"chat_threads:create", "chat_threads:delete", "chat_threads:prompt", "chat_threads:read", "chat_threads:update",
		"environment_secrets:create", "environment_secrets:delete", "environment_secrets:read", "environment_secrets:update",
		"git_credentials:create", "git_credentials:delete", "git_credentials:read", "git_credentials:update",
		"interactive_takeover:claim",
		"mcp_catalog:read",
		"personal_auth_profiles:create", "personal_auth_profiles:delete", "personal_auth_profiles:read", "personal_auth_profiles:update",
		"projects:create", "projects:delete", "projects:read", "projects:update",
		"qa_assets:read", "qa_assets:update",
		"qa_findings:create", "qa_findings:delete", "qa_findings:read", "qa_findings:update",
		"run_presets:create", "run_presets:delete", "run_presets:read", "run_presets:update",
		"runner_settings:read",
		"scheduled_runs:create", "scheduled_runs:delete", "scheduled_runs:read", "scheduled_runs:update",
		"shared_auth_profiles:read",
		"target_environments:create", "target_environments:delete", "target_environments:read", "target_environments:update",
		"test_runs:cancel", "test_runs:create", "test_runs:read",
		"tracked_repositories:create", "tracked_repositories:delete", "tracked_repositories:read", "tracked_repositories:sync", "tracked_repositories:update",
		"usage:read",
		"user_acceptance:assign", "user_acceptance:create", "user_acceptance:read", "user_acceptance:update",
	}
	viewerGrants = []string{
		"browser_auth_states:read",
		"chat_threads:read",
		"environment_secrets:read",
		"projects:read",
		"qa_assets:read",
		"qa_findings:read",
		"run_presets:read",
		"scheduled_runs:read",
		"target_environments:read",
		"test_runs:read",
		"tracked_repositories:read",
		"user_acceptance:read",
	}
	// adminOnlyGrants are the permissions no other system role has.
	adminOnlyGrants = []string{
		"mcp_catalog:create", "mcp_catalog:delete", "mcp_catalog:update",
		"roles:create", "roles:delete", "roles:read", "roles:update",
		"runner_settings:update",
		"sessions:read", "sessions:revoke",
		"shared_auth_profiles:create", "shared_auth_profiles:delete", "shared_auth_profiles:update",
		"users:create", "users:delete", "users:read", "users:update",
	}
)

func TestSeededRoles(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)

	var catalog []string
	srv.Do(t, "GET", "/api/v1/permissions", admin.AccessToken, nil).Want(t, 200, &catalog)
	if want := slices.Sorted(slices.Values(slices.Concat(qaEngineerGrants, adminOnlyGrants))); !slices.Equal(catalog, want) {
		t.Errorf("permission catalog = %q, want %q", catalog, want)
	}

	var roles []struct {
		Name, Description string
		IsSystem          bool
		Permissions       []string
	}
	srv.Do(t, "GET", "/api/v1/roles", admin.AccessToken, nil).Want(t, 200, &roles)
	want := map[string][]string{"admin": catalog, "qa_engineer": qaEngineerGrants, "viewer": viewerGrants}
	if len(roles) != len(want) {
		t.Errorf("seeded roles = %+v, want admin, qa_engineer and viewer", roles)
	}
	for _, role := range roles {
		if !role.IsSystem || role.Description == "" || !slices.Equal(role.Permissions, want[role.Name]) {
			t.Errorf("seeded role = %+v, want a described system role with %q", role, want[role.Name])
		}
	}
}

// TestAdministratorAdjustsSystemRole edits a system role the way a form does,
// sending its unchanged name along.
func TestAdministratorAdjustsSystemRole(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, engineer := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	srv.Do(t, "GET", "/api/v1/users", engineer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	path := "/api/v1/roles/" + roleIDs(t, srv, admin)["qa_engineer"]
	edit := map[string]any{"name": "qa_engineer", "description": "Leads", "permissions": []string{"users:read"}}
	srv.Do(t, "PATCH", path, admin.AccessToken, edit).Want(t, 200, nil)
	srv.Do(t, "GET", "/api/v1/users", engineer.AccessToken, nil).Want(t, 200, nil)

	stack.Seed(t)
	if role, _ := stack.State.Role(t, "qa_engineer"); !slices.Equal(role.Permissions, []string{"users:read"}) {
		t.Errorf("grants after another seed = %q, want the administrator's choice", role.Permissions)
	}
}
