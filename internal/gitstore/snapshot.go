package gitstore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"

	"edgerunner/internal/biz"
)

// The limits of a snapshot that a caller leaves open.
const (
	defaultSnapshotBytes     = 2 << 30
	defaultSnapshotEntries   = 200_000
	defaultSnapshotFileBytes = 20 << 20
)

// Snapshot writes the files of a commit in the Tracked Repository's mirror
// into dir, which it creates. It returns how many files and folders it
// omitted: those that are too large or have a name that cannot be written.
//
// The result has no Git data and nothing that leads out of dir. A symbolic
// link becomes a file with the target as its text, as Git does where links
// are not supported. Submodules are left out. Files are read-only and never
// executable, and everybody can read them, because the runner's user does.
//
// It returns biz.TrackedRepositoryNotSynced, biz.ErrUnknownRevision when the
// mirror lacks the commit and biz.ErrRepositoryTooLarge. After an error, dir
// may hold a part of the files.
func (m *Mirrors) Snapshot(ctx context.Context, repositoryID, commit, dir string, limits biz.SnapshotLimits) (omitted int, err error) {
	if !plumbing.IsHash(commit) {
		return 0, biz.ErrUnknownRevision
	}
	// It starts over when a sync replaces the mirror meanwhile.
	return readMirror(mirrorReader{mirrors: m, repositoryID: repositoryID}, func(repo *git.Repository) (int, error) {
		if err := os.RemoveAll(dir); err != nil {
			return 0, err
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			return 0, err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return 0, err
		}
		defer root.Close()
		// The process may have a stricter umask.
		if err := root.Chmod(".", 0o755); err != nil {
			return 0, err
		}
		found, err := repo.CommitObject(plumbing.NewHash(commit))
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			return 0, biz.ErrUnknownRevision
		}
		if err != nil {
			return 0, err
		}
		s := &snapshot{repo: repo, root: root, bytes: cmp.Or(limits.Bytes, defaultSnapshotBytes),
			entries: cmp.Or(limits.Entries, defaultSnapshotEntries), fileBytes: cmp.Or(limits.FileBytes, defaultSnapshotFileBytes)}
		if err := s.tree(ctx, found.TreeHash, ""); err != nil {
			return 0, err
		}
		return s.omitted, nil
	})
}

// snapshot writes the tree of a commit.
type snapshot struct {
	repo *git.Repository
	root *os.Root
	// bytes and entries are what is left of the limits.
	bytes     int64
	entries   int
	fileBytes int64
	omitted   int
}

// tree writes the entries of a tree into the folder at dir.
func (s *snapshot) tree(ctx context.Context, hash plumbing.Hash, dir string) error {
	tree, err := s.repo.TreeObject(hash)
	if err != nil {
		return fmt.Errorf("read tree of %q: %w", dir, err)
	}
	for _, entry := range tree.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if s.entries--; s.entries < 0 {
			return biz.ErrRepositoryTooLarge
		}
		if !safeName(entry.Name) {
			s.omitted++
			continue
		}
		name := path.Join(dir, entry.Name)
		switch entry.Mode {
		case filemode.Submodule:
			continue
		case filemode.Dir:
			err = s.folder(ctx, entry.Hash, name)
		default:
			err = s.file(entry.Hash, name)
		}
		if unwritable(err) {
			s.omitted++
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *snapshot) folder(ctx context.Context, hash plumbing.Hash, name string) error {
	if err := s.root.Mkdir(name, 0o755); err != nil {
		return err
	}
	if err := s.root.Chmod(name, 0o755); err != nil {
		return err
	}
	return s.tree(ctx, hash, name)
}

func (s *snapshot) file(hash plumbing.Hash, name string) (err error) {
	size, err := s.repo.Storer.EncodedObjectSize(hash)
	if err != nil {
		return fmt.Errorf("read %q: %w", name, err)
	}
	if size > s.fileBytes {
		s.omitted++
		return nil
	}
	if s.bytes -= size; s.bytes < 0 {
		return biz.ErrRepositoryTooLarge
	}
	blob, err := s.repo.BlobObject(hash)
	if err != nil {
		return fmt.Errorf("read %q: %w", name, err)
	}
	content, err := blob.Reader()
	if err != nil {
		return fmt.Errorf("read %q: %w", name, err)
	}
	defer content.Close()
	file, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Chmod(0o444), file.Close())
}

// safeName reports whether name may become a file. The directory could
// otherwise be taken for a Git repository, whose configuration runs commands.
func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00") && !strings.EqualFold(name, ".git")
}

// unwritable reports whether the file system refuses a name: it is too long,
// has an invalid encoding, or is the name of another entry to a file system
// that ignores case.
func unwritable(err error) bool {
	return errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENAMETOOLONG) || errors.Is(err, syscall.EILSEQ) || errors.Is(err, syscall.EINVAL)
}
