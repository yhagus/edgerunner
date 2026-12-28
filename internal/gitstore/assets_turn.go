package gitstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	"edgerunner/internal/biz"
)

const (
	// maxTurnFileBytes is the largest file a turn can commit, and
	// maxTurnBytes what all its new and changed files may have together.
	maxTurnFileBytes = 5 << 20
	maxTurnBytes     = 50 << 20
	// maxTurnEntries is how many files and folders are looked at.
	maxTurnEntries = 20000
	// turnCommitTimeout bounds CommitTurn, which ignores a cancelled turn.
	turnCommitTimeout = 2 * time.Minute
	// conflictFolder holds the files of turns that met another change.
	conflictFolder = "conflicts"
)

// CheckOut writes the latest QA Assets of the Project into dir, an existing
// empty directory, and returns their commit for CommitTurn. It is empty when
// there is none yet. The caller gives the runner's user access to dir.
func (a Assets) CheckOut(ctx context.Context, projectID, dir string) (commitID string, err error) {
	repo, err := a.Open(projectID)
	if err != nil {
		return "", err
	}
	head, err := headCommit(repo)
	if err != nil {
		return "", err
	}
	files, err := readFiles(repo, head)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	existing, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return "", err
	}
	if len(existing) > 0 {
		return "", errors.New("the directory to check out QA Assets into is not empty")
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := checkOutFile(repo, root, name, files[name]); err != nil {
			return "", fmt.Errorf("check out QA Asset %q: %w", name, err)
		}
	}
	if head.IsZero() {
		return "", nil
	}
	return head.String(), nil
}

func checkOutFile(repo *git.Repository, root *os.Root, name string, hash plumbing.Hash) (err error) {
	if err := biz.CheckAssetPath(name); err != nil {
		return err
	}
	blob, err := repo.BlobObject(hash)
	if err != nil {
		return err
	}
	content, err := blob.Reader()
	if err != nil {
		return err
	}
	defer content.Close()
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	// O_EXCL also fails when the file system confuses two names, which would
	// otherwise look like a deletion after the turn.
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Close())
}

// CommitTurn commits what a turn changed in the directory that CheckOut
// filled. Call it after the runner stopped, also when the turn was cancelled:
// it ignores the cancellation of ctx. Committing a turn twice changes nothing
// more.
//
// The directory is untrusted. Links are not followed, and links, special
// files, unreadable files and files that are too large are skipped and
// reported. Git's own folders, node_modules and test results are ignored.
//
// Changes made to the QA Assets meanwhile are kept. Where the turn changed
// other lines of the same file, both are merged. Otherwise the turn's version
// goes to the conflicts folder.
//
// It returns biz.AssetLimitReached, and commits nothing, when the turn left
// too many files or too much data. When there is something to commit, it calls
// allowed with the Project locked, and commits nothing if that returns an error,
// which it passes on.
func (a Assets) CommitTurn(ctx context.Context, projectID string, turn biz.AssetTurn, allowed func(context.Context) error) (biz.AssetTurnResult, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnCommitTimeout)
	defer cancel()
	repo, err := a.Open(projectID)
	if err != nil {
		return biz.AssetTurnResult{}, err
	}
	if turn.Base != "" && !plumbing.IsHash(turn.Base) {
		return biz.AssetTurnResult{}, fmt.Errorf("invalid base commit %q of a turn", turn.Base)
	}
	base, err := readFiles(repo, plumbing.NewHash(turn.Base))
	if err != nil {
		return biz.AssetTurnResult{}, fmt.Errorf("read base of a turn: %w", err)
	}
	left, skipped, err := scanTurn(ctx, repo, turn.Dir, base)
	if err != nil {
		return biz.AssetTurnResult{}, err
	}
	result := biz.AssetTurnResult{Skipped: skipped}
	changes := changesBetween(base, left)
	if len(changes) == 0 {
		return result, nil
	}
	entry := assetEntry{author: turn.Author, message: agentTurnMessage}
	commitID, created, err := a.commit(ctx, projectID, entry, func(repo *git.Repository, files assetFiles) (assetFiles, error) {
		if err := allowed(ctx); err != nil {
			return nil, err
		}
		conflicts, err := files.apply(repo, changes)
		if err != nil {
			return nil, err
		}
		result.Conflicts = files.saveConflicts(conflicts, changes, time.Now().UTC())
		return files, nil
	})
	if err != nil {
		return biz.AssetTurnResult{}, err
	}
	if created {
		result.CommitID = commitID.String()
	}
	return result, nil
}

// saveConflicts adds the turn's version of each conflicting file in a new
// folder.
func (files assetFiles) saveConflicts(paths []string, changes fileChanges, now time.Time) []biz.AssetConflict {
	if len(paths) == 0 {
		return nil
	}
	stamp := now.Format("20060102-150405")
	folder := conflictFolder + "/" + stamp
	for i := 2; !files.hasRoom(folder); i++ {
		folder = fmt.Sprintf("%s-%d/%s", conflictFolder, i, stamp)
	}
	conflicts := make([]biz.AssetConflict, len(paths))
	for i, name := range paths {
		conflicts[i].Path = name
		after := changes[name].after
		if after.IsZero() {
			continue
		}
		savedAs := folder + "/" + name
		if biz.CheckAssetPath(savedAs) != nil { // It became too long.
			savedAs = fmt.Sprintf("%s/long-path-%d/%s", folder, i+1, path.Base(name))
		}
		conflicts[i].SavedAs, files[savedAs] = savedAs, after
	}
	return conflicts
}

// turnScan reads the directory of a turn.
type turnScan struct {
	repo *git.Repository
	root *os.Root
	base assetFiles
	// files is what the directory holds.
	files   assetFiles
	skipped map[string]biz.AssetSkipReason
	entries int
	bytes   int
}

// scanTurn returns the files in dir and stores the contents that base lacks.
// What base has at or below a skipped path counts as unchanged.
func scanTurn(ctx context.Context, repo *git.Repository, dir string, base assetFiles) (assetFiles, []biz.SkippedAsset, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	scan := &turnScan{repo: repo, root: root, base: base, files: assetFiles{}, skipped: map[string]biz.AssetSkipReason{}}
	top, err := root.Open(".")
	if err != nil {
		return nil, nil, err
	}
	if err := scan.folder(ctx, "", top); err != nil {
		return nil, nil, err
	}
	for name, hash := range base {
		_, kept := scan.skipped[name]
		for folder := range parentFolders(name) {
			_, skipped := scan.skipped[folder]
			kept = kept || skipped
		}
		if kept {
			scan.files[name] = hash
		}
	}
	var skipped []biz.SkippedAsset
	for _, name := range slices.Sorted(maps.Keys(scan.skipped)) {
		skipped = append(skipped, biz.SkippedAsset{Path: strings.ToValidUTF8(name, "\uFFFD"), Reason: scan.skipped[name]})
	}
	return scan.files, skipped, nil
}

// folder scans an open directory and closes it.
func (s *turnScan) folder(ctx context.Context, name string, dir *os.File) error {
	defer dir.Close()
	for {
		// A small batch keeps a directory with very many names out of memory.
		entries, err := dir.ReadDir(100)
		for _, entry := range entries {
			if s.entries++; s.entries > maxTurnEntries {
				return biz.AssetLimitReached
			}
			if err := s.entry(ctx, path.Join(name, entry.Name())); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil && name == "" {
			return err // Everything would look deleted.
		}
		if err != nil {
			s.skipped[name] = biz.AssetUnreadable
			return ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// entry scans one name of a directory.
func (s *turnScan) entry(ctx context.Context, name string) error {
	if biz.AssetPathIgnored(name) {
		return nil
	}
	if biz.CheckAssetPath(name) != nil {
		s.skipped[name] = biz.AssetInvalidPath
		return nil
	}
	file, info, reason := s.open(name)
	if reason != "" {
		s.skipped[name] = reason
		return nil
	}
	if info.IsDir() {
		return s.folder(ctx, name, file)
	}
	defer file.Close()
	if info.Size() > maxTurnFileBytes {
		s.skipped[name] = biz.AssetTooLarge
		return nil
	}
	// A process that survived the runner could still be writing.
	content, err := io.ReadAll(io.LimitReader(file, maxTurnFileBytes+1))
	if err != nil || len(content) > maxTurnFileBytes {
		s.skipped[name] = biz.AssetUnreadable
		return nil
	}
	hash := plumbing.ComputeHash(plumbing.BlobObject, content)
	if s.base[name] != hash {
		if s.bytes += len(content); s.bytes > maxTurnBytes {
			return biz.AssetLimitReached
		}
		if hash, err = writeBlob(s.repo.Storer, content); err != nil {
			return err
		}
	}
	s.files[name] = hash
	return nil
}

// open opens a regular file or directory without following a link at name,
// also when it is replaced at the same time. Links above it cannot lead out
// of the root. A reason says why name was not opened.
func (s *turnScan) open(name string) (*os.File, fs.FileInfo, biz.AssetSkipReason) {
	expected, err := s.root.Lstat(name)
	if err != nil {
		return nil, nil, biz.AssetUnreadable
	}
	if !expected.Mode().IsRegular() && !expected.IsDir() {
		return nil, nil, biz.AssetNotRegular
	}
	// Opening a pipe would wait for a writer without O_NONBLOCK.
	file, err := s.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, biz.AssetUnreadable
	}
	info, err := file.Stat()
	if err != nil || !os.SameFile(expected, info) {
		file.Close()
		return nil, nil, biz.AssetUnreadable
	}
	return file, info, ""
}
