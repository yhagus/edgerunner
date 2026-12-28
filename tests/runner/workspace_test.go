package runner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/gitstore"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/workspace"
	"edgerunner/tests/support"
)

const keepSnapshots = time.Hour

// workshop prepares Workspaces from the mirror of one Tracked Repository.
type workshop struct {
	*workspace.Workspaces
	mirrors *gitstore.Mirrors
	remote  *support.Remote
	id      string
	root    string
}

// assets checks out one Test Spec.
type assets struct{}

func (assets) CheckOut(_ context.Context, _, dir string) (string, error) {
	return "a55e75", os.WriteFile(filepath.Join(dir, "login.spec.ts"), []byte("// test"), 0o600)
}

func newWorkshop(t *testing.T) workshop {
	t.Helper()
	mirrors, err := gitstore.NewMirrors(t.TempDir(), gitstore.Options{AllowLocalRemotes: true})
	if err != nil {
		t.Fatal(err)
	}
	w := workshop{mirrors: mirrors, remote: support.NewRemote(t), id: uuid.NewString(), root: t.TempDir()}
	w.Workspaces = &workspace.Workspaces{Root: w.root, Snapshots: mirrors, Assets: assets{}, KeepSnapshots: keepSnapshots, MaxAge: 24 * time.Hour}
	return w
}

// sync fetches the remote and returns the ref of a commit in it.
func (w workshop) sync(t *testing.T, commit string) biz.RepositoryRef {
	t.Helper()
	if _, err := w.mirrors.Sync(t.Context(), biz.MirrorSource{RepositoryID: w.id, RemoteURL: w.remote.URL}); err != nil {
		t.Fatal(err)
	}
	return biz.RepositoryRef{RepositoryID: w.id, RepositoryName: "Shop API", Ref: "main", Status: biz.RefResolved, Commit: commit}
}

func (w workshop) prepare(t *testing.T, refs ...biz.RepositoryRef) biz.Workspace {
	t.Helper()
	prepared, err := w.Prepare(t.Context(), uuid.NewString(), refs)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	return prepared
}

// list returns every path below dir with a slash after directories.
func list(t *testing.T, dir string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if entry.IsDir() {
			name += "/"
		}
		paths = append(paths, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestWorkspaceHoldsSnapshotsAndAssets(t *testing.T) {
	w := newWorkshop(t)
	older := w.remote.Commit(t, "main", "src/app.go", "package old")
	w.remote.Commit(t, "main", "src/app.go", "package new")
	ref := w.sync(t, older)
	second := ref
	second.RepositoryName = "shop api"
	missing := biz.RepositoryRef{RepositoryID: uuid.NewString(), RepositoryName: "web", Status: biz.RefMissing}

	got := w.prepare(t, ref, second, missing)
	if len(got.Repositories) != 2 || got.Repositories[0].Name != "shop-api" || got.Repositories[1].Name != "shop-api-2" {
		t.Fatalf("repositories = %+v, want the two with a commit under different names", got.Repositories)
	}
	dir := got.Repositories[0].Dir
	if content, err := os.ReadFile(filepath.Join(dir, "src/app.go")); err != nil || string(content) != "package old" {
		t.Errorf("src/app.go = %q, %v, want the pinned commit's", content, err)
	}
	if paths := list(t, dir); !slices.Equal(paths, []string{"src/", "src/app.go"}) {
		t.Errorf("snapshot holds %q, want the files and no .git", paths)
	}
	if content, err := os.ReadFile(filepath.Join(got.AssetsDir, "login.spec.ts")); err != nil || string(content) != "// test" || got.AssetsCommit != "a55e75" {
		t.Errorf("QA Assets = %q at %q, %v", content, got.AssetsCommit, err)
	}
	if got.UserID == 0 || got.GroupID == 0 {
		t.Errorf("the runner would be root: %+v", got)
	}

	if err := w.Remove(got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got.AssetsDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the QA Assets directory is left: %v", err)
	}
}

func TestSnapshotOfAHostileRepository(t *testing.T) {
	w := newWorkshop(t)
	work := t.TempDir()
	support.Git(t, work, "init", "--quiet", "--initial-branch=main")
	support.Git(t, work, "config", "core.protectHFS", "false")
	blob := func(content string) string {
		file := filepath.Join(t.TempDir(), "blob")
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return support.Git(t, work, "hash-object", "-w", file)
	}
	script, target, large := blob("#!/bin/sh\nid"), blob("/proc/self/environ"), blob(strings.Repeat("x", 2000))
	tree := func(entries ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", "-C", work, "mktree", "--missing")
		cmd.Stdin = strings.NewReader(strings.Join(entries, "\n") + "\n")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	hooks := tree("100755 blob " + script + "\tpost-checkout")
	root := tree(
		"040000 tree "+hooks+"\t.GIT",
		"040000 tree "+hooks+"\t..",
		"100755 blob "+script+"\trun.sh",
		"120000 blob "+target+"\tlink",
		"160000 commit "+strings.Repeat("1", 40)+"\tvendored",
		"100644 blob "+large+"\tlarge.bin",
		"100644 blob "+script+"\t"+strings.Repeat("n", 300),
	)
	commit := support.Git(t, work, "commit-tree", root, "-m", "hostile")
	support.Git(t, work, "update-ref", "refs/heads/main", commit)
	support.Git(t, work, "push", "--quiet", w.remote.Dir, "main")
	w.Limits.FileBytes = 1000

	snapshot := w.prepare(t, w.sync(t, commit)).Repositories[0]
	if paths := list(t, snapshot.Dir); !slices.Equal(paths, []string{"link", "run.sh"}) {
		t.Fatalf("snapshot holds %q, want only the harmless entries", paths)
	}
	if snapshot.Omitted != 4 {
		t.Errorf("omitted = %d, want .GIT, .., the large file and the long name", snapshot.Omitted)
	}
	link, err := os.Lstat(filepath.Join(snapshot.Dir, "link"))
	if err != nil || !link.Mode().IsRegular() {
		t.Errorf("the link is %v, %v, want a file with its target as text", link.Mode(), err)
	}
	if script, err := os.Stat(filepath.Join(snapshot.Dir, "run.sh")); err != nil || script.Mode().Perm() != 0o444 {
		t.Errorf("run.sh has mode %v, %v, want 0444", script.Mode(), err)
	}
}

func TestSnapshotLimits(t *testing.T) {
	w := newWorkshop(t)
	w.remote.Commit(t, "main", "a.txt", "12345")
	ref := w.sync(t, w.remote.Commit(t, "main", "b.txt", "12345"))
	for name, limits := range map[string]biz.SnapshotLimits{"bytes": {Bytes: 9}, "entries": {Entries: 1}} {
		w.Limits = limits
		if _, err := w.Prepare(t.Context(), uuid.NewString(), []biz.RepositoryRef{ref}); !errors.Is(err, biz.ErrRepositoryTooLarge) {
			t.Errorf("%s: %v, want %v", name, err, biz.ErrRepositoryTooLarge)
		}
	}
	if paths := list(t, w.root); slices.ContainsFunc(paths, func(p string) bool { return strings.HasSuffix(p, ".txt") || strings.Contains(p, "login") }) {
		t.Errorf("failed attempts left %q", paths)
	}
}

func TestSnapshotOfAnUnknownCommit(t *testing.T) {
	w := newWorkshop(t)
	ref := w.sync(t, w.remote.Commit(t, "main", "a.txt", "1"))
	for name, commit := range map[string]string{"gone": strings.Repeat("1", 40), "path": "../../mirrors"} {
		ref.Commit = commit
		if _, err := w.Prepare(t.Context(), uuid.NewString(), []biz.RepositoryRef{ref}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSnapshotsAreShared(t *testing.T) {
	w := newWorkshop(t)
	ref := w.sync(t, w.remote.Commit(t, "main", "a.txt", "1"))
	dirs := make([]string, 8)
	var wg sync.WaitGroup
	for i := range dirs {
		wg.Go(func() {
			prepared, err := w.Prepare(t.Context(), uuid.NewString(), []biz.RepositoryRef{ref})
			if err != nil {
				t.Error(err)
				return
			}
			dirs[i] = prepared.Repositories[0].Dir
		})
	}
	wg.Wait()
	if unique := slices.Compact(slices.Sorted(slices.Values(dirs))); len(unique) != 1 {
		t.Errorf("one commit has the snapshots %q", unique)
	}
	// The mirror is no longer needed.
	if err := w.mirrors.Remove(w.id); err != nil {
		t.Fatal(err)
	}
	w.prepare(t, ref)
}

func TestWorkspaceCleanUp(t *testing.T) {
	w := newWorkshop(t)
	age := func(path string, by time.Duration) {
		t.Helper()
		then := time.Now().Add(-by)
		if err := os.Chtimes(path, then, then); err != nil {
			t.Fatal(err)
		}
	}
	// The directory of a snapshot holds its tree and a description.
	snapshotOf := func(r biz.Workspace) string { return filepath.Dir(r.Repositories[0].Dir) }
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}

	inUse := w.prepare(t, w.sync(t, w.remote.Commit(t, "main", "a.txt", "1")))
	unused := w.prepare(t, w.sync(t, w.remote.Commit(t, "main", "a.txt", "2")))
	recent := w.prepare(t, w.sync(t, w.remote.Commit(t, "main", "a.txt", "3")))
	crashed := w.prepare(t)
	for _, done := range []biz.Workspace{unused, recent} {
		if err := w.Remove(done); err != nil {
			t.Fatal(err)
		}
	}
	age(snapshotOf(inUse), 2*keepSnapshots)
	age(snapshotOf(unused), 2*keepSnapshots)
	age(filepath.Dir(crashed.AssetsDir), 25*time.Hour)
	// A runner can leave a directory that its owner cannot list.
	if err := os.Mkdir(filepath.Join(crashed.AssetsDir, "locked"), 0); err != nil {
		t.Fatal(err)
	}

	if err := w.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		path string
		want bool
	}{
		"snapshot in use":        {snapshotOf(inUse), true},
		"old unused snapshot":    {snapshotOf(unused), false},
		"recent unused snapshot": {snapshotOf(recent), true},
		"Workspace in use":       {inUse.AssetsDir, true},
		"Workspace of a crash":   {crashed.AssetsDir, false},
	} {
		if got := exists(tc.path); got != tc.want {
			t.Errorf("%s exists = %v, want %v", name, got, tc.want)
		}
	}
}

// TestTurnBecomesACommit follows the QA Assets of a turn from the Project's
// repository to the runner and back.
func TestTurnBecomesACommit(t *testing.T) {
	w := newWorkshop(t)
	store := gitstore.Assets{Root: t.TempDir(), Lock: func(ctx context.Context, _ string, critical func(context.Context) error) error { return critical(ctx) }}
	projectID, author := uuid.NewString(), biz.AssetAuthor{UserID: uuid.NewString(), Name: "Ana"}
	if err := store.Create(projectID, author); err != nil {
		t.Fatal(err)
	}
	w.Assets = store
	prepared, err := w.Prepare(t.Context(), projectID, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := newLab(t)
	l.script(t, fake.Script{Turn: []fake.Step{{Write: &fake.File{Path: "tests/api/login.spec.ts", Content: "// from the agent\n"}}}})
	if _, err := l.create(t, prepared).Turn(t.Context(), newTurn("write a test"), (&events{}).add); err != nil {
		t.Fatal(err)
	}
	result, err := store.CommitTurn(t.Context(), projectID, biz.AssetTurn{Dir: prepared.AssetsDir, Base: prepared.AssetsCommit, Author: author},
		func(context.Context) error { return nil })
	if err != nil || result.CommitID == "" || len(result.Skipped)+len(result.Conflicts) > 0 {
		t.Fatalf("CommitTurn = %+v, %v", result, err)
	}
	file, err := store.File(t.Context(), projectID, result.CommitID, "tests/api/login.spec.ts")
	if err != nil || string(file.Content) != "// from the agent\n" {
		t.Errorf("committed Test Spec = %q, %v", file.Content, err)
	}
}
