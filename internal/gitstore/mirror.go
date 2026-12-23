package gitstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/storage/memory"

	"edgerunner/internal/biz"
)

const (
	// currentLink names the mirror to read inside a repository's directory.
	currentLink = "current"
	// maxPacks is how many packs a mirror collects, one per sync that
	// fetched something, before a sync downloads it afresh as a single pack.
	maxPacks = 50
	// maxLinkReads is how often the link is read when that fails, because
	// macOS rejects reading a link at the moment another one replaces it.
	maxLinkReads = 10
)

// Mirrors holds a bare mirror per Tracked Repository under one root:
//
//	<root>/<repository ID>/current -> mirror-123
//	<root>/<repository ID>/mirror-123/   a bare Git repository
//
// Branches and tags change in one step at the end of a sync, so readers see
// the state before or after it, also when the process dies half-way. The
// caller must not run two syncs of one repository at once.
type Mirrors struct{ root string }

// Open returns the mirror of the Tracked Repository for reading, or
// biz.NotFound before its first successful sync. HEAD names the default
// branch. Open it anew for each operation: the result is not safe for
// concurrent use and does not follow later syncs.
func (m *Mirrors) Open(repositoryID string) (*git.Repository, error) {
	path, err := m.current(repositoryID)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, biz.NotFound
	}
	return git.Open(filesystem.NewStorage(changingFiles{osfs.New(path)}, cache.NewObjectLRUDefault()), nil)
}

// Remove deletes the mirror of a deleted Tracked Repository.
func (m *Mirrors) Remove(repositoryID string) error {
	return os.RemoveAll(filepath.Join(m.root, repositoryID))
}

// Sync brings the mirror up to date with source and returns its new state.
// Failures of the remote are *biz.SyncError; others are local. After any
// failure the mirror still holds what the previous sync left.
func (m *Mirrors) Sync(ctx context.Context, source biz.MirrorSource) (biz.MirrorState, error) {
	dir := filepath.Join(m.root, source.RepositoryID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return biz.MirrorState{}, err
	}
	current, err := m.current(source.RepositoryID)
	if err != nil {
		return biz.MirrorState{}, err
	}
	if err := removeOthers(dir, currentLink, filepath.Base(current)); err != nil {
		return biz.MirrorState{}, err
	}
	if current != "" {
		packs, err := cleanPacks(current)
		if err == nil && packs < maxPacks {
			var state biz.MirrorState
			if state, err = fetch(ctx, current, source); err == nil {
				return state, nil
			}
		}
		if _, remote := errors.AsType[*biz.SyncError](err); remote {
			return biz.MirrorState{}, err
		}
		if err := ctx.Err(); err != nil {
			return biz.MirrorState{}, err
		}
		// The mirror is due for a fresh download or damaged.
	}
	return m.download(ctx, dir, source)
}

// download fetches source into a new mirror and then makes it the current
// one. The next sync deletes the old one, so its readers can finish.
func (m *Mirrors) download(ctx context.Context, dir string, source biz.MirrorSource) (_ biz.MirrorState, err error) {
	next, err := os.MkdirTemp(dir, "mirror-")
	if err != nil {
		return biz.MirrorState{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(next))
		}
	}()
	if _, err := git.PlainInit(next, true); err != nil {
		return biz.MirrorState{}, fmt.Errorf("create mirror: %w", err)
	}
	state, err := fetch(ctx, next, source)
	if err != nil {
		return biz.MirrorState{}, err
	}
	link := filepath.Join(dir, "next")
	if err := os.Symlink(filepath.Base(next), link); err != nil {
		return biz.MirrorState{}, err
	}
	if err := os.Rename(link, filepath.Join(dir, currentLink)); err != nil {
		return biz.MirrorState{}, err
	}
	return state, nil
}

// current returns the path of the mirror to read, or "" when there is none.
func (m *Mirrors) current(repositoryID string) (string, error) {
	dir := filepath.Join(m.root, repositoryID)
	name, err := os.Readlink(filepath.Join(dir, currentLink))
	for tries := 1; errors.Is(err, syscall.EINVAL) && tries < maxLinkReads; tries++ {
		name, err = os.Readlink(filepath.Join(dir, currentLink))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// removeOthers deletes everything in dir that keep does not name: replaced
// mirrors and what interrupted syncs left.
func removeOthers(dir string, keep ...string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if slices.Contains(keep, entry.Name()) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// cleanPacks returns the number of packs in the mirror at path after
// deleting what an interrupted sync left: temporary files and indexes
// without their pack. go-git writes the index first and would later trust an
// incomplete one.
func cleanPacks(path string) (int, error) {
	dir := filepath.Join(path, "objects", "pack")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	packs := map[string]bool{}
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), ".pack"); ok {
			packs[name] = true
		}
	}
	for _, entry := range entries {
		if packs[strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			return 0, err
		}
	}
	return len(packs), nil
}

// mirrorStorage reads and writes objects on disk but keeps references in
// memory, so a fetch cannot leave some of them updated and others not.
type mirrorStorage struct {
	*filesystem.Storage
	memory.ReferenceStorage
}

// fetch downloads the branches and tags of source into the bare repository
// at path and then replaces its references.
func fetch(ctx context.Context, path string, source biz.MirrorSource) (biz.MirrorState, error) {
	disk := filesystem.NewStorage(osfs.New(path), cache.NewObjectLRUDefault())
	storage := mirrorStorage{Storage: disk, ReferenceStorage: memory.ReferenceStorage{}}
	stored, err := disk.IterReferences()
	if err != nil {
		return biz.MirrorState{}, err
	}
	err = stored.ForEach(func(ref *plumbing.Reference) error {
		if ref.Type() == plumbing.HashReference {
			return storage.SetReference(ref)
		}
		return nil
	})
	if err != nil {
		return biz.MirrorState{}, err
	}

	auth, sshAuth, err := authMethod(source)
	if err != nil {
		return biz.MirrorState{}, err
	}
	// The URL stays out of the mirror's configuration.
	remote := git.NewRemote(storage, &config.RemoteConfig{Name: "origin", URLs: []string{source.RemoteURL}})
	advertised, err := remote.ListContext(ctx, &git.ListOptions{Auth: auth})
	if err != nil {
		return biz.MirrorState{}, syncError(err)
	}
	err = remote.FetchContext(ctx, &git.FetchOptions{Auth: auth, Force: true, Prune: true, Tags: git.NoTags,
		RefSpecs: []config.RefSpec{"+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*"}})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return biz.MirrorState{}, syncError(err)
	}
	if err := ctx.Err(); err != nil {
		return biz.MirrorState{}, err
	}

	// Names a remote made up must not reach the references file.
	for name := range storage.ReferenceStorage {
		if name.Validate() != nil {
			delete(storage.ReferenceStorage, name)
		}
	}
	branch := defaultBranch(advertised, storage.ReferenceStorage)
	if err := writeReferences(path, storage.ReferenceStorage, branch); err != nil {
		return biz.MirrorState{}, err
	}
	state := biz.MirrorState{DefaultBranch: branch.Short()}
	if ref := storage.ReferenceStorage[branch]; ref != nil {
		state.Commit = ref.Hash().String()
	}
	if sshAuth != nil {
		state.SSHHostKey = sshAuth.presented
	}
	return state, nil
}

// defaultBranch returns the branch the remote's HEAD names. A remote with a
// detached HEAD gets main, master or its first branch instead, and one
// without branches gets main.
func defaultBranch(advertised []*plumbing.Reference, refs memory.ReferenceStorage) plumbing.ReferenceName {
	for _, ref := range advertised {
		if ref.Name() == plumbing.HEAD && ref.Type() == plumbing.SymbolicReference && refs[ref.Target()] != nil {
			return ref.Target()
		}
	}
	for _, name := range []plumbing.ReferenceName{plumbing.Main, plumbing.Master} {
		if refs[name] != nil {
			return name
		}
	}
	for _, name := range sortedNames(refs) {
		if name.IsBranch() {
			return name
		}
	}
	return plumbing.Main
}

func sortedNames(refs memory.ReferenceStorage) []plumbing.ReferenceName {
	names := make([]plumbing.ReferenceName, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// writeReferences makes refs the only references of the bare repository at
// path, all in one packed-refs file, and points HEAD at head.
func writeReferences(path string, refs memory.ReferenceStorage, head plumbing.ReferenceName) error {
	var packed strings.Builder
	for _, name := range sortedNames(refs) {
		fmt.Fprintf(&packed, "%s %s\n", refs[name].Hash(), name)
	}
	if err := replaceFile(filepath.Join(path, "packed-refs"), packed.String()); err != nil {
		return err
	}
	return replaceFile(filepath.Join(path, "HEAD"), "ref: "+head.String()+"\n")
}

// replaceFile swaps in the new content, so readers never see part of it.
func replaceFile(path, content string) error {
	next := path + ".next"
	if err := os.WriteFile(next, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Rename(next, path)
}

// authMethod returns how to sign in to source, or nil for a public remote.
// The second result is the same value for SSH remotes and nil for others.
func authMethod(source biz.MirrorSource) (transport.AuthMethod, *sshAuth, error) {
	if source.Login == nil {
		return nil, nil, nil
	}
	if source.Login.Kind == biz.SSHKey {
		auth, err := newSSHAuth(source.Login.Secret.Reveal(), source.SSHHostKey)
		if err != nil {
			return nil, nil, err
		}
		return auth, auth, nil
	}
	return basicAuth(source.Login), nil, nil
}
