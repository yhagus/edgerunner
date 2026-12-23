package platform_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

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
