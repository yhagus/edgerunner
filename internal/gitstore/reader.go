package gitstore

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage/filesystem"

	"edgerunner/internal/biz"
)

const (
	// readCacheSize bounds the objects one read keeps in memory.
	readCacheSize = 32 * cache.MiByte
	// maxReadAttempts is how often a read runs when syncs keep changing the
	// mirror underneath it.
	maxReadAttempts = 3
)

// Reader returns a reader of the Tracked Repository's mirror. Its methods
// return biz.TrackedRepositoryNotSynced before the first successful sync.
func (m *Mirrors) Reader(repositoryID string) biz.GitReader {
	return mirrorReader{mirrors: m, repositoryID: repositoryID}
}

// mirrorReader opens the mirror anew for each call, so callers never share
// state, and answers from one state of it.
type mirrorReader struct {
	mirrors      *Mirrors
	repositoryID string
}

func (r mirrorReader) Branches(ctx context.Context, search string) (biz.GitRefs, error) {
	return readMirror(r, func(repo *git.Repository) (biz.GitRefs, error) { return ListBranches(ctx, repo, search) })
}

func (r mirrorReader) Tags(ctx context.Context, search string) (biz.GitRefs, error) {
	return readMirror(r, func(repo *git.Repository) (biz.GitRefs, error) { return ListTags(ctx, repo, search) })
}

func (r mirrorReader) Commits(ctx context.Context, query biz.CommitQuery) (biz.CommitPage, error) {
	return readMirror(r, func(repo *git.Repository) (biz.CommitPage, error) { return ListCommits(ctx, repo, query) })
}

func (r mirrorReader) Tree(ctx context.Context, ref, path string) (biz.GitTree, error) {
	return readMirror(r, func(repo *git.Repository) (biz.GitTree, error) { return ReadTree(ctx, repo, ref, path) })
}

func (r mirrorReader) File(_ context.Context, ref, path string) (biz.GitFile, error) {
	return readMirror(r, func(repo *git.Repository) (biz.GitFile, error) { return ReadFile(repo, ref, path) })
}

func (r mirrorReader) CommitDiff(ctx context.Context, ref, path string) (biz.CommitDiff, error) {
	return readMirror(r, func(repo *git.Repository) (biz.CommitDiff, error) { return DiffCommit(ctx, repo, ref, path) })
}

func (r mirrorReader) Compare(ctx context.Context, base, head, path string) (biz.GitComparison, error) {
	return readMirror(r, func(repo *git.Repository) (biz.GitComparison, error) { return Compare(ctx, repo, base, head, path) })
}

func (r mirrorReader) Contains(ctx context.Context, ref, commit string) (bool, error) {
	return readMirror(r, func(repo *git.Repository) (bool, error) { return Contains(ctx, repo, ref, commit) })
}

// readMirror runs read on the mirror. A sync may move the branches between
// two lookups of a read, or delete a replaced mirror that is still being
// read. Such a read starts over instead of holding up the sync.
func readMirror[T any](r mirrorReader, read func(*git.Repository) (T, error)) (T, error) {
	var none T
	for range maxReadAttempts {
		before, err := r.mirrors.version(r.repositoryID)
		if err != nil {
			return none, err
		}
		out, err := readOnce(before.path, read)
		if errors.Is(err, context.DeadlineExceeded) {
			return none, biz.GitReadTimedOut
		}
		after, checkErr := r.mirrors.version(r.repositoryID)
		if checkErr != nil {
			return none, checkErr
		}
		// A replaced mirror may already be half deleted, which can look like
		// a repository without objects: not even a success counts then.
		if after == before || err == nil && after.path == before.path {
			return out, err
		}
	}
	return none, biz.Unavailable
}

// readOnce opens the repository at path for a single read.
func readOnce[T any](path string, read func(*git.Repository) (T, error)) (T, error) {
	// Open files make reading many objects several times faster.
	storage := filesystem.NewStorageWithOptions(changingFiles{osfs.New(path)}, cache.NewObjectLRU(readCacheSize), filesystem.Options{KeepDescriptors: true})
	defer storage.Close()
	repo, err := git.Open(storage, nil)
	if err != nil {
		var none T
		return none, err
	}
	return read(repo)
}

// changingFiles lists directories that a sync writes to. The usual listing
// fails when a file vanishes meanwhile, as a sync's temporary files do, and
// go-git then takes the repository for one without packs.
type changingFiles struct{ billy.Filesystem }

func (f changingFiles) ReadDir(path string) ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(filepath.Join(f.Root(), path))
	if err != nil {
		return nil, err
	}
	infos := make([]fs.FileInfo, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		infos = append(infos, info)
	}
	return infos, nil
}

// mirrorVersion changes whenever a sync changes what readers see.
type mirrorVersion struct {
	path string
	// refsWritten and headWritten are the modification times of the files a
	// sync replaces; zero when they are missing.
	refsWritten, headWritten time.Time
}

// version returns the present version of a mirror, or
// biz.TrackedRepositoryNotSynced when there is none.
func (m *Mirrors) version(repositoryID string) (mirrorVersion, error) {
	path, err := m.current(repositoryID)
	if err != nil {
		return mirrorVersion{}, err
	}
	if path == "" {
		return mirrorVersion{}, biz.TrackedRepositoryNotSynced
	}
	out := mirrorVersion{path: path}
	for name, written := range map[string]*time.Time{"packed-refs": &out.refsWritten, "HEAD": &out.headWritten} {
		info, err := os.Stat(filepath.Join(path, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return mirrorVersion{}, err
		}
		*written = info.ModTime()
	}
	return out, nil
}
