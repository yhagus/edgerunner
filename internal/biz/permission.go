package biz

import "slices"

// Names of the system roles.
const (
	RoleAdmin      = "admin"
	RoleQAEngineer = "qa_engineer"
	RoleViewer     = "viewer"
)

// readOnlyPermissions let a user inspect everything a Project contains.
// They never reveal a secret value: environment_secrets:read lists key names
// and browser_auth_states:read lists labels. test_runs:read also covers a
// run's Test Artifacts and its watch-only live preview.
var readOnlyPermissions = []string{
	"projects:read",
	"tracked_repositories:read",
	"target_environments:read", // Includes Branch Mappings.
	"environment_secrets:read",
	"chat_threads:read",
	"qa_assets:read",
	"run_presets:read",
	"scheduled_runs:read",
	"test_runs:read",
	"browser_auth_states:read",
	"qa_findings:read",
	"user_acceptance:read",
}

// ownerPermissions manage a Project and the infrastructure it tests. A role
// grants them for the Projects that its holder owns, and for no others.
var ownerPermissions = []string{
	"projects:update", "projects:delete",
	"tracked_repositories:create", "tracked_repositories:update", "tracked_repositories:delete", "tracked_repositories:sync",
	// target_environments:update also covers Branch Mappings.
	"target_environments:create", "target_environments:update", "target_environments:delete",
	"environment_secrets:create", "environment_secrets:update", "environment_secrets:delete",
	// user_acceptance:assign covers who is responsible for an Acceptance Review.
	"user_acceptance:assign",
}

// ProjectOwnerRequirements returns the permissions that the roles of a user have
// to grant before a Project can be given to them.
func ProjectOwnerRequirements() []string {
	return []string{"projects:create", "projects:update", "projects:delete"}
}

// engineeringPermissions add authoring and execution, and the credentials
// and personal profiles that work needs. Holders of a personal_auth_profiles
// or agent_profiles permission reach only their own records.
var engineeringPermissions = []string{
	"projects:create",
	"git_credentials:read", "git_credentials:create", "git_credentials:update", "git_credentials:delete",
	"shared_auth_profiles:read",
	"personal_auth_profiles:read", "personal_auth_profiles:create", "personal_auth_profiles:update", "personal_auth_profiles:delete",
	"agent_profiles:read", "agent_profiles:update",
	"mcp_catalog:read",
	// chat_threads:prompt sends and cancels turns.
	"chat_threads:create", "chat_threads:update", "chat_threads:delete", "chat_threads:prompt",
	// qa_assets:update covers every committed change: writes, deletions and reverts.
	"qa_assets:update",
	"run_presets:create", "run_presets:update", "run_presets:delete",
	"scheduled_runs:create", "scheduled_runs:update", "scheduled_runs:delete",
	// test_runs:create launches a run, also from a Run Preset.
	"test_runs:create", "test_runs:cancel",
	"interactive_takeover:claim",
	"browser_auth_states:create", "browser_auth_states:delete",
	"qa_findings:create", "qa_findings:update", "qa_findings:delete",
	// user_acceptance:create and update cover the requirement library.
	"user_acceptance:create", "user_acceptance:update",
	"runner_settings:read",
	// usage:read covers the turns of every user in the Projects that the holder
	// may access, and the cost of a turn in its Chat Thread.
	"usage:read",
}

// administrationPermissions govern accounts and what the whole team shares.
var administrationPermissions = []string{
	"users:read", "users:create", "users:update", "users:delete",
	"roles:read", "roles:create", "roles:update", "roles:delete",
	"sessions:read", "sessions:revoke",
	"shared_auth_profiles:create", "shared_auth_profiles:update", "shared_auth_profiles:delete",
	"mcp_catalog:create", "mcp_catalog:update", "mcp_catalog:delete",
	"runner_settings:update",
}

// Permissions returns the permission catalog roles grant from.
func Permissions() []string {
	return slices.Concat(readOnlyPermissions, ownerPermissions, engineeringPermissions, administrationPermissions)
}

// SystemRoles returns the roles every installation has, with the grants
// they start with. Administrators may later change the grants of every
// system role but admin.
func SystemRoles() []Role {
	return []Role{
		{Name: RoleAdmin, Description: "Full access, including accounts and shared configuration", IsSystem: true,
			Permissions: Permissions()},
		{Name: RoleQAEngineer, Description: "Authors QA Assets and runs the agent and tests", IsSystem: true,
			Permissions: slices.Concat(readOnlyPermissions, ownerPermissions, engineeringPermissions)},
		{Name: RoleViewer, Description: "Read-only access to Projects and their results", IsSystem: true,
			Permissions: slices.Clone(readOnlyPermissions)},
	}
}
