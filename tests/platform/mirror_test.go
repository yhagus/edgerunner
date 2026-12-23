package platform_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/gitstore"
	"edgerunner/tests/support"
)

// TestMirrorRecovery syncs mirrors in states that a running server reaches
// only by dying or after many syncs. It is not parallel because NewMirrors
// configures the whole process.
func TestMirrorRecovery(t *testing.T) {
	const id = "01930000-0000-7000-8000-000000000001"
	setup := func(t *testing.T) (*gitstore.Mirrors, *support.Remote, string) {
		t.Helper()
		root := t.TempDir()
		mirrors, err := gitstore.NewMirrors(root, gitstore.Options{AllowLocalRemotes: true})
		if err != nil {
			t.Fatal(err)
		}
		remote := support.NewRemote(t)
		remote.Commit(t, "main", "a.txt", "1")
		return mirrors, remote, filepath.Join(root, id)
	}
	sync := func(t *testing.T, mirrors *gitstore.Mirrors, remote *support.Remote) {
		t.Helper()
		state, err := mirrors.Sync(t.Context(), biz.MirrorSource{RepositoryID: id, RemoteURL: remote.URL})
		if err != nil || state.Commit != support.Git(t, remote.Dir, "rev-parse", "main") {
			t.Fatalf("Sync = %+v, %v; want the remote's main", state, err)
		}
	}

	t.Run("before the first sync", func(t *testing.T) {
		mirrors, _, _ := setup(t)
		if _, err := mirrors.Open(id); !errors.Is(err, biz.NotFound) {
			t.Errorf("Open = %v, want NotFound", err)
		}
	})

	t.Run("interrupted while writing", func(t *testing.T) {
		mirrors, remote, dir := setup(t)
		sync(t, mirrors, remote)
		before := support.Git(t, remote.Dir, "rev-parse", "main")
		remote.Commit(t, "main", "a.txt", "2")

		// The next pack will have this name: plant the torn index a crash leaves.
		other, _, otherDir := setup(t)
		sync(t, other, remote)
		packs := filepath.Join(dir, "current", "objects", "pack")
		planted, err := filepath.Glob(filepath.Join(otherDir, "current", "objects", "pack", "*.idx"))
		if err != nil || len(planted) != 1 {
			t.Fatalf("indexes = %v, %v; want one", planted, err)
		}
		for _, path := range []string{filepath.Join(packs, filepath.Base(planted[0])), filepath.Join(packs, "tmp_pack_1")} {
			if err := os.WriteFile(path, []byte("torn"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(dir, "mirror-abandoned"), 0o700); err != nil {
			t.Fatal(err)
		}
		repo, err := mirrors.Open(id)
		if err != nil {
			t.Fatal(err)
		}
		if head, err := repo.Head(); err != nil || head.Hash().String() != before {
			t.Errorf("head after the crash = %v, %v; want %s", head, err, before)
		}

		sync(t, mirrors, remote)
		support.Git(t, filepath.Join(dir, "current"), "fsck", "--strict")
		if left, _ := filepath.Glob(filepath.Join(packs, "tmp_*")); len(left) > 0 {
			t.Errorf("left behind: %v", left)
		}
		if _, err := os.Stat(filepath.Join(dir, "mirror-abandoned")); !os.IsNotExist(err) {
			t.Errorf("abandoned download: %v, want it gone", err)
		}
	})

	t.Run("damaged", func(t *testing.T) {
		mirrors, remote, dir := setup(t)
		sync(t, mirrors, remote)
		if err := os.WriteFile(filepath.Join(dir, "current", "packed-refs"), []byte("garbage"), 0o600); err != nil {
			t.Fatal(err)
		}
		sync(t, mirrors, remote)
		support.Git(t, filepath.Join(dir, "current"), "fsck", "--strict")
	})

	t.Run("many packs", func(t *testing.T) {
		mirrors, remote, dir := setup(t)
		sync(t, mirrors, remote)
		current := filepath.Join(dir, "current")
		for i := range 50 {
			// A pack of one new blob, as one more sync would leave.
			blob := filepath.Join(t.TempDir(), "blob")
			if err := os.WriteFile(blob, []byte(strconv.Itoa(i)), 0o600); err != nil {
				t.Fatal(err)
			}
			object := support.Git(t, current, "hash-object", "-w", blob)
			list := filepath.Join(filepath.Dir(blob), "objects")
			if err := os.WriteFile(list, []byte(object+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			support.Git(t, current, "-c", "alias.pack=!git pack-objects --quiet objects/pack/pack <"+list, "pack")
		}
		reader, err := mirrors.Open(id)
		if err != nil {
			t.Fatal(err)
		}
		sync(t, mirrors, remote)
		if packs, _ := filepath.Glob(filepath.Join(current, "objects", "pack", "*.pack")); len(packs) != 1 {
			t.Errorf("%d packs after a sync, want one", len(packs))
		}
		// A reader that opened the mirror before can finish.
		head, err := reader.Head()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reader.CommitObject(head.Hash()); err != nil {
			t.Errorf("read with the earlier mirror: %v", err)
		}
	})
}

// TestReadingDuringSyncs reads a mirror while syncs move its branches and
// replace all of its files. It is not parallel for the same reason as
// TestMirrorRecovery.
func TestReadingDuringSyncs(t *testing.T) {
	const id = "01930000-0000-7000-8000-000000000001"
	root := t.TempDir()
	mirrors, err := gitstore.NewMirrors(root, gitstore.Options{AllowLocalRemotes: true})
	if err != nil {
		t.Fatal(err)
	}
	reader := mirrors.Reader(id)
	if _, err := reader.Branches(t.Context(), ""); !errors.Is(err, biz.TrackedRepositoryNotSynced) {
		t.Errorf("reading before the first sync = %v, want TrackedRepositoryNotSynced", err)
	}
	remote := support.NewRemote(t)
	contents := map[string]string{}
	update := func(i int) {
		t.Helper()
		content := strconv.Itoa(i)
		contents[remote.Commit(t, "main", "a.txt", content)] = content
		remote.Commit(t, "side", "b.txt", content)
		if _, err := mirrors.Sync(t.Context(), biz.MirrorSource{RepositoryID: id, RemoteURL: remote.URL}); err != nil {
			t.Fatal(err)
		}
	}
	update(0)
	expired, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()
	if _, err := reader.Commits(expired, biz.CommitQuery{Limit: 1}); !errors.Is(err, biz.GitReadTimedOut) {
		t.Errorf("reading past the deadline = %v, want GitReadTimedOut", err)
	}

	var readers sync.WaitGroup
	var mu sync.Mutex
	read := map[string]string{} // commit to content
	done, reads := make(chan struct{}), 0
	stop := sync.OnceFunc(func() { close(done); readers.Wait() })
	defer stop()
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				file, err := reader.File(t.Context(), "main", "a.txt")
				if err != nil {
					t.Errorf("file: %v", err)
					return
				}
				branches, err := reader.Branches(t.Context(), "")
				if err != nil || len(branches.Items) != 2 {
					t.Errorf("branches = %+v, %v; want 2", branches, err)
					return
				}
				if _, err := reader.Compare(t.Context(), "main", "side", ""); err != nil {
					t.Errorf("compare: %v", err)
					return
				}
				if page, err := reader.Commits(t.Context(), biz.CommitQuery{Limit: 100}); err != nil || len(page.Commits) == 0 {
					t.Errorf("history = %+v, %v", page, err)
					return
				}
				mu.Lock()
				read[file.Commit] = string(file.Content)
				reads++
				mu.Unlock()
			}
		})
	}
	for i := range 15 {
		if i%4 != 0 {
			// Enough packs to make the next sync download everything again.
			for n := range 50 {
				if err := os.WriteFile(filepath.Join(root, id, "current", "objects", "pack", strconv.Itoa(n)+".pack"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		update(i + 1)
	}
	stop()
	for commit, content := range read {
		if contents[commit] != content {
			t.Errorf("a.txt at %s = %q, want %q", commit, content, contents[commit])
		}
	}
	t.Logf("%d reads saw %d of %d states", reads, len(read), len(contents))
	if len(read) < 3 {
		t.Errorf("readers saw %d states: they did not overlap with the syncs", len(read))
	}
}
