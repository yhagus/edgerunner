package migration_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/alexedwards/argon2id"
	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/tests/support"
)

func testSeed(t *testing.T, run func(string) string) {
	t.Helper()
	cfg, err := conf.Load()
	if err != nil {
		t.Fatal(err)
	}
	state := support.OpenState(t, cfg)
	state.InsertRole(t, "01930000-0000-7000-8000-000000000001", "admin")
	if err := exec.CommandContext(t.Context(), "make", "db-seed").Run(); err == nil {
		t.Fatal("seed promoted an existing custom role")
	}
	state.DeleteRole(t, "admin")
	type identity struct{ admin, engineer, viewer, account, digest string }
	seed := func() identity {
		t.Helper()
		if strings.Contains(run("db-seed"), cfg.SeedAdminPassword) {
			t.Fatal("seed logged password")
		}
		admin, okAdmin := state.Role(t, "admin")
		engineer, okEngineer := state.Role(t, "qa_engineer")
		viewer, okViewer := state.Role(t, "viewer")
		u, okUser := state.User(t, "admin@example.test")
		if !okAdmin || !okEngineer || !okViewer || !okUser || !admin.IsSystem || !engineer.IsSystem || !viewer.IsSystem || !u.EmailVerified || !slices.Contains(u.RoleIDs, admin.ID) {
			t.Fatalf("seed left admin role %+v, qa_engineer role %+v, viewer role %+v, administrator %+v", admin, engineer, viewer, u)
		}
		got := identity{admin: admin.ID, engineer: engineer.ID, viewer: viewer.ID, account: u.ID, digest: u.PasswordDigest}
		for _, id := range []string{got.admin, got.engineer, got.viewer, got.account} {
			if uuid.MustParse(id).Version() != 7 {
				t.Fatal("expected UUIDv7")
			}
		}
		if want := slices.Sorted(slices.Values(biz.Permissions())); !slices.Equal(admin.Permissions, want) {
			t.Fatalf("admin grants = %q, want the whole catalog", admin.Permissions)
		}
		return got
	}
	first := seed()
	match, err := argon2id.ComparePasswordAndHash(cfg.SeedAdminPassword, first.digest)
	if err != nil || !match || !strings.HasPrefix(first.digest, "$argon2id$") || strings.Contains(first.digest, cfg.SeedAdminPassword) {
		t.Fatal("invalid password digest")
	}
	state.ReplaceGrants(t, "admin")
	state.ReplaceGrants(t, "viewer", "users:read")
	state.ReplaceGrants(t, "qa_engineer")
	state.InsertUser(t, support.User{ID: "01930000-0000-7000-8000-000000000002", Email: "other@example.test", Name: "Other", PasswordDigest: first.digest})
	state.SetEmailVerified(t, "admin@example.test", false)
	if seed() != first {
		t.Fatal("seed changed IDs or password")
	}
	other, _ := state.User(t, "other@example.test")
	viewer, _ := state.Role(t, "viewer")
	engineer, _ := state.Role(t, "qa_engineer")
	if other.Name != "Other" || other.EmailVerified || len(other.RoleIDs) != 0 || !slices.Equal(viewer.Permissions, []string{"users:read"}) || len(engineer.Permissions) != 0 {
		t.Fatal("seed changed unrelated data")
	}

	// The seed of every Compose start must not bring back an administrator
	// whose email changed, and needs no credentials once there is one.
	state.ReplaceGrants(t, "admin")
	t.Run("first admin only", func(t *testing.T) {
		t.Setenv("SEED_ADMIN_EMAIL", "renamed@example.test")
		t.Setenv("SEED_ADMIN_PASSWORD", "")
		run("db-setup")
		if _, found := state.User(t, "renamed@example.test"); found {
			t.Fatal("setup created a second administrator")
		}
		admin, _ := state.Role(t, "admin")
		if !slices.Equal(admin.Permissions, slices.Sorted(slices.Values(biz.Permissions()))) {
			t.Fatal("setup did not restore the admin grants")
		}
	})
}
