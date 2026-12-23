package platform_test

import (
	"os"
	"slices"
	"testing"

	"github.com/pressly/goose/v3"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// lastTwoRoleMigration is the schema of installations seeded with the roles
// user and admin.
const lastTwoRoleMigration = 7

// TestUpgradeFromUserRole takes an installation whose accounts hold the
// former user role through the migrations and the seed.
func TestUpgradeFromUserRole(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	migrations, err := goose.NewProvider(goose.DialectPostgres, stack.OpenDB(t), os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(t.Context(), lastTwoRoleMigration); err != nil {
		t.Fatal(err)
	}
	before, ok := stack.State.Role(t, "user")
	if !ok || !before.IsSystem || len(before.Permissions) != 0 {
		t.Fatalf("role after downgrade = %+v, want the system role user without grants", before)
	}
	// Administrators could extend the user role and name a role viewer.
	stack.State.ReplaceGrants(t, "user", "users:read")
	stack.State.InsertRole(t, "01930000-0000-7000-8000-000000000003", "viewer")
	stack.State.ReplaceGrants(t, "viewer", "sessions:read")

	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	stack.Seed(t)
	after, _ := stack.State.Role(t, "viewer")
	want := slices.Sorted(slices.Values(append([]string{"users:read"}, viewerGrants...)))
	if after.ID != before.ID || !after.IsSystem || !slices.Equal(after.Permissions, want) {
		t.Errorf("upgraded role = %+v, want system role %s with %q", after, before.ID, want)
	}
	if custom, _ := stack.State.Role(t, "viewer-custom"); custom.ID != "01930000-0000-7000-8000-000000000003" || !slices.Equal(custom.Permissions, []string{"sessions:read"}) {
		t.Errorf("custom role = %+v, want it renamed with its grants", custom)
	}
	srv := stack.Start(t)
	viewer := srv.SignIn(t, biz.RoleViewer)
	srv.Do(t, "GET", "/api/v1/users", viewer.AccessToken, nil).Want(t, 200, nil)
}
