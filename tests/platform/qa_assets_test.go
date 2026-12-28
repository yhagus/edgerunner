package platform_test

import (
	"fmt"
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
type assetChange struct{ Path, Version, CommitSHA string }

// createAssetProject creates a Project and returns its API path and the directory
// of its QA Asset repository.
func createAssetProject(t *testing.T, stack *support.Stack, srv *support.Server, by support.Account) (path, repository string) {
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
	path, repository := createAssetProject(t, stack, srv, engineer)
	files := path + "/qa-assets/file"

	var created assetChange
	srv.Do(t, "POST", files, engineer.AccessToken, map[string]string{
		"path": "scenarios/royalties/payout.md", "content": "  # Payout\n", "message": "Describe payouts",
	}).Want(t, 201, &created)
	if got := support.Git(t, repository, "rev-parse", "main"); got != created.CommitSHA {
		t.Errorf("main = %s, want %s", got, created.CommitSHA)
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
	if got := support.Git(t, repository, "rev-parse", "main^"); got != created.CommitSHA {
		t.Errorf("parent of the update = %s, want %s", got, created.CommitSHA)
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
	if want := (assetChange{Path: created.Path, CommitSHA: support.Git(t, repository, "rev-parse", "main")}); deleted != want {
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
	path, repository := createAssetProject(t, stack, srv, engineer)
	create := func(name string) support.Response {
		return srv.Do(t, "POST", path+"/qa-assets/file", engineer.AccessToken, map[string]string{"path": name, "content": "x"})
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
	srv.Do(t, "POST", "/api/v1/projects/01930000-0000-7000-8000-000000000001/qa-assets/file", engineer.AccessToken,
		map[string]string{"path": "a.md"}).WantError(t, 404, "NOT_FOUND")
}

// TestQAAssetConcurrentEdits sends edits to two server processes at once.
func TestQAAssetConcurrentEdits(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	servers := []*support.Server{stack.Start(t, "api"), stack.Start(t, "api")}
	engineer := servers[0].SignIn(t, biz.RoleQAEngineer)
	path, repository := createAssetProject(t, stack, servers[0], engineer)
	files := path + "/qa-assets/file"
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
	if got := support.Git(t, repository, "rev-list", "--count", shared.CommitSHA+"..main"); got != strconv.Itoa(edits+1) {
		t.Errorf("commits = %s, want %d", got, edits+1)
	}
	support.Git(t, repository, "fsck", "--strict")
}

func TestNewProjectHasQAAssets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	_, repository := createAssetProject(t, stack, srv, engineer)
	want := []string{"README.md", "fixtures/README.md", "playwright.config.ts", "scenarios/availability.md",
		"tests/api/availability.spec.ts", "tests/browser/availability.spec.ts"}
	if got := strings.Fields(support.Git(t, repository, "ls-tree", "-r", "--name-only", "main")); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if got := support.Git(t, repository, "log", "--format=%an|%ae|%s", "main"); got != "qa_engineer|"+engineer.ID+"@users.invalid|Create QA Assets" {
		t.Errorf("history = %q", got)
	}
}

// revertProject is a Project to revert commits of.
type revertProject struct {
	srv             *support.Server
	by              support.Account
	api, repository string
}

func (p revertProject) edit(t *testing.T, method, name, content string) string {
	t.Helper()
	body := map[string]string{"path": name, "content": content}
	if method == "PUT" {
		body["version"] = support.Git(t, p.repository, "rev-parse", "main:"+name)
	}
	var change assetChange
	status := map[string]int{"POST": 201, "PUT": 200}[method]
	p.srv.Do(t, method, p.api+"/file", p.by.AccessToken, body).Want(t, status, &change)
	return change.CommitSHA
}

func (p revertProject) delete(t *testing.T, name string) string {
	t.Helper()
	var change assetChange
	query := "?path=" + name + "&version=" + support.Git(t, p.repository, "rev-parse", "main:"+name)
	p.srv.Do(t, "DELETE", p.api+"/file"+query, p.by.AccessToken, nil).Want(t, 200, &change)
	return change.CommitSHA
}

func (p revertProject) revert(t *testing.T, commit string) support.Response {
	t.Helper()
	return p.srv.Do(t, "POST", p.api+"/commits/"+commit+"/revert", p.by.AccessToken, nil)
}

func (p revertProject) tree(t *testing.T, commit string) string {
	t.Helper()
	return support.Git(t, p.repository, "rev-parse", commit+"^{tree}")
}

func TestQAAssetRevert(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	p := revertProject{srv: srv, by: srv.SignIn(t, biz.RoleQAEngineer)}
	var path string
	path, p.repository = createAssetProject(t, stack, srv, p.by)
	p.api = path + "/qa-assets"
	first := support.Git(t, p.repository, "rev-parse", "main")

	added := p.edit(t, "POST", "notes/a.md", "1\n2\n3\n4\n5\n")
	changed := p.edit(t, "PUT", "notes/a.md", "one\n2\n3\n4\n5\n")
	p.edit(t, "PUT", "notes/a.md", "one\n2\n3\n4\nfive\n")

	var reverted struct {
		SHA, ParentSHA, Message, ChatThreadID, RevertedSHA string
		Author                                             userRef
	}
	before := support.Git(t, p.repository, "rev-parse", "main")
	p.revert(t, changed).Want(t, 200, &reverted)
	if head := support.Git(t, p.repository, "rev-parse", "main"); reverted.SHA != head || reverted.ParentSHA != before ||
		reverted.RevertedSHA != changed || reverted.Message != `Revert "Update notes/a.md"` || reverted.Author.ID != p.by.ID || reverted.Author.Name != "qa_engineer" {
		t.Errorf("revert = %+v", reverted)
	}
	if got := support.Git(t, p.repository, "show", "main:notes/a.md"); got != "1\n2\n3\n4\nfive" {
		t.Errorf("after reverting an earlier line = %q, want the later change kept", got)
	}
	p.revert(t, changed).WantError(t, 409, "QA_ASSET_NOTHING_TO_REVERT")
	p.revert(t, reverted.SHA).Want(t, 200, nil)
	if got := support.Git(t, p.repository, "show", "main:notes/a.md"); got != "one\n2\n3\n4\nfive" {
		t.Errorf("after reverting the revert = %q", got)
	}

	conflict := p.revert(t, added)
	conflict.WantError(t, 409, "QA_ASSET_REVERT_CONFLICT")
	if !strings.Contains(string(conflict.Body), `"field":"notes/a.md"`) {
		t.Errorf("conflict = %s, want it to name the file", conflict.Body)
	}
	p.edit(t, "PUT", "notes/a.md", "uno\n2\n3\n4\nfive\n")
	p.revert(t, changed).WantError(t, 409, "QA_ASSET_REVERT_CONFLICT")

	// A deletion comes back, unless something else took its place.
	full := p.tree(t, "main")
	deleted := p.delete(t, "notes/a.md")
	p.revert(t, deleted).Want(t, 200, nil)
	if p.tree(t, "main") != full {
		t.Error("reverting a deletion did not restore the files")
	}
	deleted = p.delete(t, "notes/a.md")
	p.edit(t, "POST", "notes", "a file where the folder was")
	p.revert(t, deleted).WantError(t, 409, "QA_ASSET_REVERT_CONFLICT")

	// The first commit has no parent; what was added later stays.
	p.revert(t, first).Want(t, 200, nil)
	if got := support.Git(t, p.repository, "ls-tree", "-r", "--name-only", "main"); got != "notes" {
		t.Errorf("files after reverting the first commit = %q, want notes", got)
	}
	p.revert(t, strings.Repeat("0", 40)).WantError(t, 404, "NOT_FOUND")
	p.revert(t, strings.Repeat("a", 40)).WantError(t, 404, "NOT_FOUND")
	p.revert(t, "main").WantError(t, 400, "VALIDATION_FAILED")
	support.Git(t, p.repository, "fsck", "--strict")
}

// TestQAAssetBrowsing reads as a viewer what an engineer wrote.
func TestQAAssetBrowsing(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	p := revertProject{srv: srv, by: engineer}
	var path string
	path, p.repository = createAssetProject(t, stack, srv, engineer)
	srv.Share(t, strings.TrimPrefix(path, "/api/v1/projects/"), viewer)
	p.api = path + "/qa-assets"
	added := p.edit(t, "POST", "notes/a.md", "one\ntwo\n")
	changed := p.edit(t, "PUT", "notes/a.md", "one\nzwei\n")
	read := func(query string) support.Response {
		t.Helper()
		return srv.Do(t, "GET", p.api+query, viewer.AccessToken, nil)
	}

	var tree struct {
		CommitSHA string
		Entries   []struct{ Path, Kind string }
	}
	read("/tree").Want(t, 200, &tree)
	if len(tree.Entries) != 6 || tree.CommitSHA != changed || tree.Entries[1].Path != "notes" || tree.Entries[1].Kind != "directory" {
		t.Errorf("tree = %+v", tree)
	}
	var file struct{ SHA, Content string }
	read("/file?path=notes/a.md").Want(t, 200, &file)
	if file.Content != "one\nzwei\n" {
		t.Errorf("content = %q", file.Content)
	}
	srv.Do(t, "PUT", p.api+"/file", engineer.AccessToken, map[string]string{"path": "notes/a.md", "version": file.SHA, "content": file.Content}).Want(t, 200, nil)
	read("/file?path=notes/a.md&ref="+added).Want(t, 200, &file)
	if file.Content != "one\ntwo\n" {
		t.Errorf("content at the first commit = %q", file.Content)
	}
	for _, outside := range []string{"../HEAD", "/etc/passwd"} {
		read("/file?path="+outside).WantError(t, 400, "VALIDATION_FAILED")
	}
	read("/file?path=notes/b.md").WantError(t, 404, "GIT_PATH_NOT_FOUND")

	var history struct {
		Items []struct {
			SHA, ParentSHA, Message string
			Author                  userRef
		}
		NextPageToken string
	}
	read("/commits?path=notes").Want(t, 200, &history)
	if len(history.Items) != 2 || history.Items[0].SHA != changed || history.Items[0].ParentSHA != added ||
		history.Items[0].Author.ID != engineer.ID || history.Items[0].Message != "Update notes/a.md" {
		t.Errorf("history of notes = %+v", history)
	}
	read("/commits?limit=2").Want(t, 200, &history)
	if len(history.Items) != 2 || history.NextPageToken == "" {
		t.Fatalf("first page = %+v", history)
	}
	read("/commits?limit=2&pageToken="+history.NextPageToken).Want(t, 200, &history)
	if len(history.Items) != 1 || history.Items[0].ParentSHA != "" || history.NextPageToken != "" {
		t.Errorf("last page = %+v", history)
	}

	var diff struct {
		Commit struct{ SHA string }
		Diff   struct {
			Files []struct {
				Path, Change string
				Hunks        []struct {
					Lines []struct{ Kind, Text string }
				}
			}
		}
	}
	read("/commits/"+changed).Want(t, 200, &diff)
	if got, want := fmt.Sprint(diff), "{{"+changed+"} {[{notes/a.md modified [{[{context one} {deleted two} {added zwei}]}]}]}}"; got != want {
		t.Errorf("diff = %s, want %s", got, want)
	}

	head := support.Git(t, p.repository, "rev-parse", "main")
	edit := map[string]string{"path": "v.md", "version": file.SHA, "content": "x"}
	for _, denied := range []support.Response{
		srv.Do(t, "POST", p.api+"/file", viewer.AccessToken, map[string]string{"path": "v.md", "content": "x"}),
		srv.Do(t, "PUT", p.api+"/file", viewer.AccessToken, edit),
		srv.Do(t, "DELETE", p.api+"/file?path=notes/a.md&version="+file.SHA, viewer.AccessToken, nil),
		srv.Do(t, "POST", p.api+"/commits/"+changed+"/revert", viewer.AccessToken, nil),
	} {
		denied.WantError(t, 403, "AUTH_FORBIDDEN")
	}
	if got := support.Git(t, p.repository, "rev-parse", "main"); got != head {
		t.Errorf("main = %s after denied edits, want %s", got, head)
	}

	// A repository from before Projects started with files has no commits.
	support.Git(t, p.repository, "update-ref", "-d", "refs/heads/main")
	read("/tree").Want(t, 200, &tree)
	read("/commits").Want(t, 200, &history)
	if len(tree.Entries)+len(history.Items) != 0 {
		t.Errorf("without commits: tree %+v, history %+v", tree, history)
	}
	p.edit(t, "POST", "first.md", "x")
	read("/file?path=first.md").Want(t, 200, nil)
}
