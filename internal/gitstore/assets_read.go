package gitstore

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/go-git/go-git/v5"

	"edgerunner/internal/biz"
)

// Tree lists one folder at a commit; the empty commit is the latest one, and
// the empty path the root.
func (a Assets) Tree(ctx context.Context, projectID, commit, path string) (biz.GitTree, error) {
	return readAssets(a, projectID, func(repo *git.Repository) (biz.GitTree, error) {
		if empty, err := hasNoCommits(repo); err != nil || empty && commit == "" && path == "" {
			return biz.GitTree{}, err
		}
		return ReadTree(ctx, repo, commit, path)
	})
}

// File reads one file at a commit; the empty commit is the latest one.
func (a Assets) File(_ context.Context, projectID, commit, path string) (biz.GitFile, error) {
	return readAssets(a, projectID, func(repo *git.Repository) (biz.GitFile, error) { return ReadFile(repo, commit, path) })
}

// History returns one page of the history, newest first. A path keeps the
// commits that changed this file or folder.
func (a Assets) History(ctx context.Context, projectID, path string, limit int, cursor string) (biz.AssetHistory, error) {
	return readAssets(a, projectID, func(repo *git.Repository) (biz.AssetHistory, error) {
		if empty, err := hasNoCommits(repo); err != nil || empty {
			return biz.AssetHistory{}, err
		}
		page, err := ListCommits(ctx, repo, biz.CommitQuery{Path: path, Limit: limit, Cursor: cursor})
		if err != nil {
			return biz.AssetHistory{}, err
		}
		out := biz.AssetHistory{Next: page.Next, Commits: make([]biz.AssetCommit, len(page.Commits))}
		for i, c := range page.Commits {
			if out.Commits[i], err = describeAssetCommit(repo, c); err != nil {
				return biz.AssetHistory{}, err
			}
		}
		return out, nil
	})
}

// CommitDiff returns a commit with what it changed. A path limits the diff to
// one file or folder.
func (a Assets) CommitDiff(ctx context.Context, projectID, commit, path string) (biz.AssetCommit, biz.GitDiff, error) {
	var described biz.AssetCommit
	diff, err := readAssets(a, projectID, func(repo *git.Repository) (biz.GitDiff, error) {
		out, err := DiffCommit(ctx, repo, commit, path)
		if err != nil {
			return biz.GitDiff{}, err
		}
		described, err = describeAssetCommit(repo, out.Commit)
		return out.Diff, err
	})
	return described, diff, err
}

// maxIndexedFile is the largest file that WalkLatest reads.
const maxIndexedFile = 1 << 20

// LatestCommit implements biz.AssetWalker.
func (a Assets) LatestCommit(_ context.Context, projectID string) (string, error) {
	return readAssets(a, projectID, func(repo *git.Repository) (string, error) {
		head, err := headCommit(repo)
		if err != nil || head.IsZero() {
			return "", err
		}
		return head.String(), nil
	})
}

// WalkLatest implements biz.AssetWalker.
func (a Assets) WalkLatest(ctx context.Context, projectID string, visit func(biz.AssetFile) error) (string, error) {
	return readAssets(a, projectID, func(repo *git.Repository) (string, error) {
		head, err := headCommit(repo)
		if err != nil || head.IsZero() {
			return "", err
		}
		files, err := readFiles(repo, head)
		if err != nil {
			return "", err
		}
		for _, path := range slices.Sorted(maps.Keys(files)) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			file := biz.AssetFile{Path: path, Version: files[path].String(), Read: func() ([]byte, bool, error) {
				content, size, err := readBlob(repo, files[path], maxIndexedFile)
				return content, size <= maxIndexedFile && !isBinary(content), err
			}}
			if err := visit(file); err != nil {
				return "", err
			}
		}
		return head.String(), nil
	})
}

func hasNoCommits(repo *git.Repository) (bool, error) {
	head, err := headCommit(repo)
	return head.IsZero(), err
}

// readAssets runs read on the repository of the Project. Reading needs no
// lock: commits only add objects, and the branch moves in one step.
func readAssets[T any](a Assets, projectID string, read func(*git.Repository) (T, error)) (T, error) {
	var none T
	repo, err := a.Open(projectID)
	if err != nil {
		return none, err
	}
	out, err := read(repo)
	if errors.Is(err, context.DeadlineExceeded) {
		return none, biz.GitReadTimedOut
	}
	return out, err
}
