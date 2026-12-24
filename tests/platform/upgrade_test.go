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

	// The way back, where an administrator has named a role user meanwhile.
	stack.State.InsertRole(t, "01930000-0000-7000-8000-000000000004", "user")
	stack.State.ReplaceGrants(t, "user", "sessions:read")
	if _, err := migrations.DownTo(t.Context(), lastTwoRoleMigration); err != nil {
		t.Fatal(err)
	}
	if down, _ := stack.State.Role(t, "user"); down.ID != before.ID || !down.IsSystem || !slices.Equal(down.Permissions, []string{"users:read"}) {
		t.Errorf("downgraded role = %+v, want system role %s with its former grants", down, before.ID)
	}
	if custom, _ := stack.State.Role(t, "user-custom"); custom.ID != "01930000-0000-7000-8000-000000000004" || !slices.Equal(custom.Permissions, []string{"sessions:read"}) {
		t.Errorf("custom role = %+v, want it renamed with its grants", custom)
	}
	if former, _ := stack.State.Role(t, "viewer"); former.ID != "01930000-0000-7000-8000-000000000003" {
		t.Errorf("custom role = %+v, want its former name back", former)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	stack.Seed(t)
	srv := stack.Start(t)
	viewer := srv.SignIn(t, biz.RoleViewer)
	srv.Do(t, "GET", "/api/v1/users", viewer.AccessToken, nil).Want(t, 200, nil)
}

// TestForeignKeysHaveAnIndex finds the tables that PostgreSQL would read as a
// whole for each deletion of what they refer to. Of a key with two columns, the
// last one alone finds the few rows: the first is the Project.
func TestForeignKeysHaveAnIndex(t *testing.T) {
	t.Parallel()
	rows, err := support.NewStack(t, nil).OpenDB(t).QueryContext(t.Context(), `
		SELECT key.conrelid::regclass || '.' || key.conname FROM pg_constraint AS key
		WHERE key.contype = 'f' AND NOT EXISTS (
			SELECT FROM pg_index AS index WHERE index.indrelid = key.conrelid
			AND ((index.indkey::int2[])[0:cardinality(key.conkey) - 1] @> key.conkey OR index.indkey[0] = key.conkey[cardinality(key.conkey)])
			AND (index.indpred IS NULL OR pg_get_expr(index.indpred, index.indrelid) LIKE '%IS NOT NULL%'))
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		t.Errorf("foreign key %s has no index", key)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
