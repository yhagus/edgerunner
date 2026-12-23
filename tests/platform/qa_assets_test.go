package platform_test

import (
	"path/filepath"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// assetChange is the outcome of an edit as the API returns it.
type assetChange struct{ Path, Version, CommitID string }

// createProject creates a Project and returns its API path and the directory
// of its QA Asset repository.
func createProject(t *testing.T, stack *support.Stack, srv *support.Server, by support.Account) (path, repository string) {
	t.Helper()
	var created project
	srv.Do(t, "POST", "/api/v1/projects", by.AccessToken, map[string]string{"slug": "rights", "name": "Rights"}).Want(t, 201, &created)
	return "/api/v1/projects/" + created.ID, filepath.Join(stack.Env["QA_ASSET_ROOT"], created.ID)
}

func TestQAAssetEditing(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	path, repository := createProject(t, stack, srv, engineer)
	files := path + "/qa-assets/files"

	var created assetChange
	srv.Do(t, "POST", files, engineer.AccessToken, map[string]string{
		"path": "scenarios/royalties/payout.md", "content": "  # Payout\n", "message": "Describe payouts",
	}).Want(t, 201, &created)
	if got := support.Git(t, repository, "rev-parse", "main"); got != created.CommitID {
		t.Errorf("main = %s, want %s", got, created.CommitID)
	}
	if got := support.Git(t, repository, "cat-file", "-s", "main:scenarios/royalties/payout.md"); got != "11" {
		t.Errorf("size of the new file = %s, want 11", got)
	}
	if got := support.Git(t, repository, "log", "-1", "--format=%an|%ae|%s", "main"); got != "qa_engineer|"+engineer.ID+"@users.invalid|Describe payouts" {
		t.Errorf("commit = %q", got)
	}

	var updated assetChange
	srv.Do(t, "PUT", files, engineer.AccessToken, map[string]string{
		"path": created.Path, "version": created.Version, "content": "# Payouts\n",
	}).Want(t, 200, &updated)
	if got := support.Git(t, repository, "show", "main:"+created.Path); got != "# Payouts" {
		t.Errorf("content after the update = %q", got)
	}
	if got := support.Git(t, repository, "rev-parse", "main^"); got != created.CommitID {
		t.Errorf("parent of the update = %s, want %s", got, created.CommitID)
	}

	stale := map[string]string{"path": created.Path, "version": created.Version, "content": "lost"}
	srv.Do(t, "PUT", files, engineer.AccessToken, stale).WantError(t, 409, "QA_ASSET_CHANGED")
	query := "?path=" + created.Path + "&version="
	srv.Do(t, "DELETE", files+query+created.Version, engineer.AccessToken, nil).WantError(t, 409, "QA_ASSET_CHANGED")

	var unchanged assetChange
	srv.Do(t, "PUT", files, engineer.AccessToken, map[string]string{
		"path": created.Path, "version": updated.Version, "content": "# Payouts\n",
	}).Want(t, 200, &unchanged)
	if unchanged != updated {
		t.Errorf("saving the same content = %+v, want %+v", unchanged, updated)
	}

	var deleted assetChange
	srv.Do(t, "DELETE", files+query+updated.Version, engineer.AccessToken, nil).Want(t, 200, &deleted)
	if want := (assetChange{Path: created.Path, CommitID: support.Git(t, repository, "rev-parse", "main")}); deleted != want {
		t.Errorf("deletion = %+v, want %+v", deleted, want)
	}
	if got := support.Git(t, repository, "ls-tree", "-r", "--name-only", "main", "scenarios/royalties"); got != "" {
		t.Errorf("files after the deletion = %q, want none", got)
	}
	stale["version"] = updated.Version
	srv.Do(t, "PUT", files, engineer.AccessToken, stale).WantError(t, 409, "QA_ASSET_CHANGED")
	support.Git(t, repository, "fsck", "--strict")
}
