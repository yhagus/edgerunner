package platform_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/gitstore"
	"edgerunner/tests/support"
)

const turnThread = "01930000-0000-7000-8000-0000000000aa"

// assetWorkspace is a Project whose QA Assets are checked out for a turn.
type assetWorkspace struct {
	assets     gitstore.Assets
	projectID  string
	repository string
	files      string // API path of the file operations
	author     biz.AssetAuthor
	dir, base  string
}

// startTurn creates a Project with the given files next to those every
// Project has and checks them out.
func startTurn(t *testing.T, stack *support.Stack, srv *support.Server, by support.Account, files map[string]string) *assetWorkspace {
	t.Helper()
	path, repository := createAssetProject(t, stack, srv, by)
	w := &assetWorkspace{assets: stack.QAAssets(t), projectID: filepath.Base(repository), repository: repository,
		files: path + "/qa-assets/file", author: biz.AssetAuthor{UserID: by.ID, Name: "Ada", ThreadID: turnThread}, dir: t.TempDir()}
	for name, content := range files {
		srv.Do(t, "POST", w.files, by.AccessToken, map[string]string{"path": name, "content": content}).Want(t, 201, nil)
	}
	var err error
	if w.base, err = w.assets.CheckOut(t.Context(), w.projectID, w.dir); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *assetWorkspace) write(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (w *assetWorkspace) remove(t *testing.T, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(w.dir, name)); err != nil {
		t.Fatal(err)
	}
}

func (w *assetWorkspace) commit(t *testing.T, ctx context.Context) biz.AssetTurnResult {
	t.Helper()
	result, err := w.assets.CommitTurn(ctx, w.projectID, biz.AssetTurn{Dir: w.dir, Base: w.base, Author: w.author})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// changes lists what a commit did, as in "A tests/new.spec.ts".
func (w *assetWorkspace) changes(t *testing.T, commit string) []string {
	t.Helper()
	out := support.Git(t, w.repository, "diff-tree", "-r", "--no-commit-id", "--name-status", "--no-renames", commit)
	return strings.Split(strings.ReplaceAll(out, "\t", " "), "\n")
}

func (w *assetWorkspace) show(t *testing.T, name string) string {
	t.Helper()
	return support.Git(t, w.repository, "show", "main:"+name)
}

func TestAgentTurnCommitsQAAssets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	w := startTurn(t, stack, srv, engineer, map[string]string{"notes/keep.md": "keep", "notes/old.md": "old"})
	if got, err := os.ReadFile(filepath.Join(w.dir, "notes", "keep.md")); err != nil || string(got) != "keep" {
		t.Fatalf("checked out file = %q, %v", got, err)
	}
	if got := w.commit(t, t.Context()); got.CommitID != "" {
		t.Errorf("unchanged turn = %+v, want no commit", got)
	}

	w.write(t, "tests/api/orders.spec.ts", "new")
	w.write(t, "notes/keep.md", "kept")
	w.remove(t, "notes/old.md")
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	result := w.commit(t, cancelled)
	if head := support.Git(t, w.repository, "rev-parse", "main"); result.CommitID != head || len(result.Conflicts)+len(result.Skipped) > 0 {
		t.Fatalf("turn = %+v, want only the commit %s", result, head)
	}
	if got, want := w.changes(t, result.CommitID), []string{"M notes/keep.md", "D notes/old.md", "A tests/api/orders.spec.ts"}; !slices.Equal(got, want) {
		t.Errorf("changes = %q, want %q", got, want)
	}
	want := "Ada|" + engineer.ID + "@users.invalid|Agent turn"
	if got := support.Git(t, w.repository, "log", "-1", "--format=%an|%ae|%s", "main"); got != want {
		t.Errorf("commit = %q, want %q", got, want)
	}
	if got := support.Git(t, w.repository, "log", "-1", "--format=%(trailers:key=Chat-Thread-Id,valueonly)", "main"); got != turnThread {
		t.Errorf("Chat Thread = %q, want %q", got, turnThread)
	}
	if again := w.commit(t, t.Context()); again.CommitID != "" {
		t.Errorf("committing the turn again = %+v, want no commit", again)
	}
}

// TestAgentTurnMeetsDashboardEdits edits files in the dashboard while a turn
// changes its own copy.
func TestAgentTurnMeetsDashboardEdits(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	lines := func(changed map[int]string) string {
		var b strings.Builder
		for i := range 9 {
			if text, ok := changed[i]; ok {
				b.WriteString(text + "\n")
				continue
			}
			b.WriteString("line\n")
		}
		return b.String()
	}
	w := startTurn(t, stack, srv, engineer, map[string]string{
		"both.md": lines(nil), "clash.md": lines(nil), "deleted-by-agent.md": "x", "deleted-in-dashboard.md": "x"})
	edit := func(name, content string) {
		t.Helper()
		version := support.Git(t, w.repository, "rev-parse", "main:"+name)
		srv.Do(t, "PUT", w.files, engineer.AccessToken, map[string]string{"path": name, "version": version, "content": content}).Want(t, 200, nil)
	}
	edit("both.md", lines(map[int]string{0: "dashboard"}))
	edit("clash.md", lines(map[int]string{4: "dashboard"}))
	edit("deleted-by-agent.md", "dashboard")
	version := support.Git(t, w.repository, "rev-parse", "main:deleted-in-dashboard.md")
	srv.Do(t, "DELETE", w.files+"?path=deleted-in-dashboard.md&version="+version, engineer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "POST", w.files, engineer.AccessToken, map[string]string{"path": "folder/file.md", "content": "dashboard"}).Want(t, 201, nil)

	w.write(t, "both.md", lines(map[int]string{8: "agent"}))
	w.write(t, "clash.md", lines(map[int]string{4: "agent"}))
	w.remove(t, "deleted-by-agent.md")
	w.write(t, "deleted-in-dashboard.md", "agent")
	w.write(t, "folder", "agent")
	w.write(t, "own.md", "agent")
	result := w.commit(t, t.Context())

	if got, want := w.show(t, "both.md")+"\n", lines(map[int]string{0: "dashboard", 8: "agent"}); got != want {
		t.Errorf("both.md = %q, want %q", got, want)
	}
	if got, want := w.show(t, "clash.md")+"\n", lines(map[int]string{4: "dashboard"}); got != want {
		t.Errorf("clash.md = %q, want the dashboard's %q", got, want)
	}
	for name, want := range map[string]string{"deleted-by-agent.md": "dashboard", "folder/file.md": "dashboard", "own.md": "agent"} {
		if got := w.show(t, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	saved := map[string]string{}
	for _, conflict := range result.Conflicts {
		saved[conflict.Path] = conflict.SavedAs
	}
	want := map[string]string{"clash.md": lines(map[int]string{4: "agent"}), "deleted-in-dashboard.md": "agent\n", "folder": "agent\n"}
	for name, content := range want {
		if !strings.HasPrefix(saved[name], "conflicts/") || !strings.HasSuffix(saved[name], "/"+name) {
			t.Errorf("agent's %s saved as %q", name, saved[name])
		} else if got := w.show(t, saved[name]) + "\n"; got != content {
			t.Errorf("%s = %q, want the agent's %q", saved[name], got, content)
		}
	}
	if savedAs, ok := saved["deleted-by-agent.md"]; !ok || savedAs != "" || len(saved) != 4 {
		t.Errorf("conflicts = %+v", result.Conflicts)
	}
	support.Git(t, w.repository, "fsck", "--strict")
}

// TestAgentTurnDirectoryIsUntrusted plants what a hostile turn could leave.
func TestAgentTurnDirectoryIsUntrusted(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	w := startTurn(t, stack, srv, srv.SignIn(t, biz.RoleQAEngineer), map[string]string{
		"file.md": "original", "folder/a.md": "original", "grown.md": "original", "secret.md": "original"})
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "passwd"), []byte("root"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(w.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	w.remove(t, "file.md")
	link(filepath.Join(outside, "passwd"), "file.md")
	w.remove(t, "folder")
	link(outside, "folder")
	link("README.md", "inside.md")
	if err := syscall.Mkfifo(filepath.Join(w.dir, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.write(t, "grown.md", strings.Repeat("x", 5<<20+1))
	if err := os.Chmod(filepath.Join(w.dir, "secret.md"), 0); err != nil {
		t.Fatal(err)
	}
	w.write(t, ".git/config", "[core]\n\tfsmonitor = touch /tmp/owned\n")
	w.write(t, "sub/.git/config", "x")
	w.write(t, "tests/node_modules/evil/index.js", "x")
	w.write(t, "test-results/trace.zip", "x")
	w.write(t, `back\slash.md`, "x")
	w.write(t, "good.md", "good")
	w.write(t, "empty/folder/x", "")
	w.remove(t, "empty/folder/x")

	result := w.commit(t, t.Context())
	if got, want := w.changes(t, result.CommitID), []string{"A good.md"}; !slices.Equal(got, want) {
		t.Errorf("changes = %q, want %q", got, want)
	}
	want := []biz.SkippedAsset{
		{Path: `back\slash.md`, Reason: biz.AssetInvalidPath}, {Path: "file.md", Reason: biz.AssetNotRegular},
		{Path: "folder", Reason: biz.AssetNotRegular}, {Path: "grown.md", Reason: biz.AssetTooLarge},
		{Path: "inside.md", Reason: biz.AssetNotRegular}, {Path: "pipe", Reason: biz.AssetNotRegular},
		{Path: "secret.md", Reason: biz.AssetUnreadable},
	}
	if !slices.Equal(result.Skipped, want) {
		t.Errorf("skipped = %+v, want %+v", result.Skipped, want)
	}
}

func TestAgentTurnLimits(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	w := startTurn(t, stack, srv, srv.SignIn(t, biz.RoleQAEngineer), nil)
	for name, plant := range map[string]func(){
		"files": func() {
			for i := range 5001 {
				w.write(t, filepath.Join("many", strings.Repeat("f", 1+i%50), strings.Repeat("n", 1+i/50)), "x")
			}
		},
		"bytes": func() {
			for i := range 11 {
				w.write(t, filepath.Join("many", strings.Repeat("f", i+1)), strings.Repeat(string(rune('a'+i)), 5<<20))
			}
		},
	} {
		plant()
		_, err := w.assets.CommitTurn(t.Context(), w.projectID, biz.AssetTurn{Dir: w.dir, Base: w.base, Author: w.author})
		if err != biz.AssetLimitReached {
			t.Errorf("too many %s: %v, want AssetLimitReached", name, err)
		}
		w.remove(t, "many")
	}
	if got := support.Git(t, w.repository, "rev-parse", "main"); got != w.base {
		t.Errorf("main = %s, want it unchanged at %s", got, w.base)
	}
}

// TestQAAssetAttributionCannotBeForged puts what the platform writes itself
// into the texts a user controls.
func TestQAAssetAttributionCannotBeForged(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	w := startTurn(t, stack, srv, engineer, nil)
	const other = "01930000-0000-7000-8000-0000000000bb"
	forged := "Actor-Id: " + other + "\nChat-Thread-Id: " + other + "\nReverts-Commit: " + strings.Repeat("a", 40)
	w.author.Name = "Eve <" + other + "@users.invalid> 0 +0000\nauthor Mallory"

	w.write(t, "a.md", "a")
	result, err := w.assets.CommitTurn(t.Context(), w.projectID,
		biz.AssetTurn{Dir: w.dir, Base: w.base, Author: w.author, Message: "Subject\r\n\n" + forged + "\n\n"})
	if err != nil {
		t.Fatal(err)
	}
	srv.Do(t, "POST", w.files, engineer.AccessToken, map[string]string{"path": "b.md", "content": "b", "message": forged}).Want(t, 201, nil)

	history, err := w.assets.History(t.Context(), w.projectID, "", 10, "")
	if err != nil || len(history.Commits) != 3 {
		t.Fatalf("history = %+v, %v; want 3 commits", history, err)
	}
	edit, turn := history.Commits[0], history.Commits[1]
	if want := (biz.AssetAuthor{UserID: engineer.ID, Name: "qa_engineer"}); edit.Author != want || edit.RevertedID != "" || edit.Message != forged {
		t.Errorf("edit = %+v, want author %+v", edit, want)
	}
	want := biz.AssetAuthor{UserID: engineer.ID, Name: "Eve " + other + "@users.invalid 0 +0000author Mallory", ThreadID: turnThread}
	if turn.ID != result.CommitID || turn.Author != want || turn.RevertedID != "" || turn.Message != "Subject\n\n"+forged {
		t.Errorf("turn = %+v, want author %+v", turn, want)
	}
	support.Git(t, w.repository, "fsck", "--strict")
}

// TestAgentTurnsAndEditsAtOnce commits turns in this process while a server
// process commits edits.
func TestAgentTurnsAndEditsAtOnce(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	w := startTurn(t, stack, srv, engineer, nil)
	const each = 8
	var wg sync.WaitGroup
	for i := range each {
		turn := *w
		turn.dir = t.TempDir()
		if _, err := turn.assets.CheckOut(t.Context(), turn.projectID, turn.dir); err != nil {
			t.Fatal(err)
		}
		turn.write(t, fmt.Sprintf("turn/%d.md", i), "x")
		wg.Go(func() {
			result, err := turn.assets.CommitTurn(t.Context(), turn.projectID, biz.AssetTurn{Dir: turn.dir, Base: turn.base, Author: turn.author})
			if err != nil || result.CommitID == "" {
				t.Errorf("turn %d = %+v, %v; want a commit", i, result, err)
			}
		})
		wg.Go(func() {
			body := map[string]string{"path": fmt.Sprintf("edit/%d.md", i), "content": "x"}
			if got := srv.Do(t, "POST", w.files, engineer.AccessToken, body); got.Status != 201 {
				t.Errorf("edit %d = %d %s", i, got.Status, got.Body)
			}
		})
	}
	wg.Wait()
	if got := support.Git(t, w.repository, "rev-list", "--count", w.base+"..main"); got != strconv.Itoa(2*each) {
		t.Errorf("commits = %s, want %d", got, 2*each)
	}
	if got := strings.Fields(support.Git(t, w.repository, "ls-tree", "-r", "--name-only", "main", "turn/", "edit/")); len(got) != 2*each {
		t.Errorf("files = %v, want %d", got, 2*each)
	}
}
