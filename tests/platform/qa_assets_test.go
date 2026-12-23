package platform_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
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

func TestQAAssetPaths(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	path, repository := createProject(t, stack, srv, engineer)
	create := func(name string) support.Response {
		return srv.Do(t, "POST", path+"/qa-assets/files", engineer.AccessToken, map[string]string{"path": name, "content": "x"})
	}
	create("notes/a b – ü.md").Want(t, 201, nil)
	head := support.Git(t, repository, "rev-parse", "main")
	for _, name := range []string{
		"", "/etc/passwd", "../outside", "notes/../../outside", "notes/./b", "notes//b", "notes/", `notes\b`, "notes/\x00", "notes/a\nb",
		"notes/\u200bb", ".git/config", "notes/.GIT/hooks/x", ".git./x", "git~1/x", "node_modules/x.js", "tests/node_modules/x.js", "test-results/x.png",
		strings.Repeat("a", 256), strings.Repeat("a/", 256) + "a",
	} {
		create(name).WantError(t, 400, "VALIDATION_FAILED")
	}
	for _, name := range []string{"notes", "notes/a b – ü.md", "notes/a b – ü.md/below"} {
		create(name).WantError(t, 409, "QA_ASSET_PATH_TAKEN")
	}
	if got := support.Git(t, repository, "rev-parse", "main"); got != head {
		t.Errorf("main = %s after rejected edits, want %s", got, head)
	}
	srv.Do(t, "POST", "/api/v1/projects/01930000-0000-7000-8000-000000000001/qa-assets/files", engineer.AccessToken,
		map[string]string{"path": "a.md"}).WantError(t, 404, "NOT_FOUND")
}

// TestQAAssetConcurrentEdits sends edits to two server processes at once.
func TestQAAssetConcurrentEdits(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	servers := []*support.Server{stack.Start(t, "api"), stack.Start(t, "api")}
	engineer := servers[0].SignIn(t, biz.RoleQAEngineer)
	path, repository := createProject(t, stack, servers[0], engineer)
	files := path + "/qa-assets/files"
	var shared assetChange
	servers[0].Do(t, "POST", files, engineer.AccessToken, map[string]string{"path": "shared.md", "content": "start"}).Want(t, 201, &shared)

	const edits = 16
	var statuses [edits]int
	var wg sync.WaitGroup
	for i := range edits {
		wg.Go(func() {
			srv, content := servers[i%2], strconv.Itoa(i)
			statuses[i] = srv.Do(t, "PUT", files, engineer.AccessToken, map[string]string{"path": "shared.md", "version": shared.Version, "content": content}).Status
			if own := srv.Do(t, "POST", files, engineer.AccessToken, map[string]string{"path": "own/" + content, "content": content}); own.Status != 201 {
				t.Errorf("creating own/%d = %d %s", i, own.Status, own.Body)
			}
		})
	}
	wg.Wait()
	slices.Sort(statuses[:])
	if statuses[0] != 200 || statuses[1] != 409 || statuses[edits-1] != 409 {
		t.Errorf("edits of one version = %v, want one 200 and the rest 409", statuses)
	}
	if got := strings.Fields(support.Git(t, repository, "ls-tree", "-r", "--name-only", "main", "own/")); len(got) != edits {
		t.Errorf("own files = %v, want %d", got, edits)
	}
	if got := support.Git(t, repository, "rev-list", "--count", shared.CommitID+"..main"); got != strconv.Itoa(edits+1) {
		t.Errorf("commits = %s, want %d", got, edits+1)
	}
	support.Git(t, repository, "fsck", "--strict")
}

func TestNewProjectHasQAAssets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	_, repository := createProject(t, stack, srv, engineer)
	want := []string{"README.md", "fixtures/README.md", "playwright.config.ts", "scenarios/availability.md",
		"tests/api/availability.spec.ts", "tests/browser/availability.spec.ts"}
	if got := strings.Fields(support.Git(t, repository, "ls-tree", "-r", "--name-only", "main")); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if got := support.Git(t, repository, "log", "--format=%an|%ae|%s", "main"); got != "qa_engineer|"+engineer.ID+"@users.invalid|Create QA Assets" {
		t.Errorf("history = %q", got)
	}
}
