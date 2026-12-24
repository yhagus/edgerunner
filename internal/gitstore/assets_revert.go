package gitstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	"edgerunner/internal/biz"
)

// RevertCommit undoes what a commit changed, in a new commit. Later changes
// stay when they are in other files or other lines. Otherwise nothing is
// reverted and the error is a *biz.AssetConflicts.
func (a Assets) RevertCommit(ctx context.Context, projectID, commitID string, author biz.AssetAuthor) (biz.AssetCommit, error) {
	repo, err := a.Open(projectID)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	target := plumbing.NewHash(commitID)
	parent, message, err := findInHistory(ctx, repo, target)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	after, err := readFiles(repo, target)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	before, err := readFiles(repo, parent)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	undo := changesBetween(after, before)
	subject, _, _ := strings.Cut(message, "\n")
	entry := assetEntry{author: author, message: `Revert "` + subject + `"`, reverts: target}
	id, created, err := a.commit(ctx, projectID, entry, func(repo *git.Repository, files assetFiles) (assetFiles, error) {
		conflicts, err := files.apply(repo, undo)
		if err == nil && len(conflicts) > 0 {
			err = &biz.AssetConflicts{Paths: conflicts}
		}
		return files, err
	})
	if err != nil {
		return biz.AssetCommit{}, err
	}
	if !created {
		return biz.AssetCommit{}, biz.AssetNothingToRevert
	}
	c, err := repo.CommitObject(id)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	return describeAssetCommit(describeCommit(c)), nil
}

// findInHistory returns the parent and the message of a commit that the
// latest one descends from, else biz.NotFound.
func findInHistory(ctx context.Context, repo *git.Repository, target plumbing.Hash) (parent plumbing.Hash, message string, err error) {
	at, err := headCommit(repo)
	if err != nil {
		return plumbing.ZeroHash, "", err
	}
	for !at.IsZero() {
		if err := ctx.Err(); err != nil {
			return plumbing.ZeroHash, "", err
		}
		c, err := repo.CommitObject(at)
		if err != nil {
			return plumbing.ZeroHash, "", fmt.Errorf("read QA Asset history: %w", err)
		}
		parent := plumbing.ZeroHash
		if len(c.ParentHashes) > 0 {
			parent = c.ParentHashes[0]
		}
		if at == target {
			return parent, c.Message, nil
		}
		at = parent
	}
	return plumbing.ZeroHash, "", biz.NotFound
}

// describeAssetCommit reads the attribution that assetEntry.text wrote. Only
// the last paragraph counts: a user can write lines like it anywhere before.
func describeAssetCommit(c biz.GitCommit) biz.AssetCommit {
	out := biz.AssetCommit{ID: c.SHA, Message: c.Message, Time: c.Committer.Time}
	if len(c.Parents) > 0 {
		out.ParentID = c.Parents[0]
	}
	end := strings.LastIndex(c.Message, "\n\n")
	if end < 0 || !strings.HasPrefix(c.Message[end+2:], actorTrailer) {
		return out
	}
	out.Message, out.Author.Name = c.Message[:end], c.Author.Name
	for line := range strings.SplitSeq(c.Message[end+2:], "\n") {
		if id, ok := strings.CutPrefix(line, actorTrailer); ok {
			out.Author.UserID = id
		} else if id, ok := strings.CutPrefix(line, threadTrailer); ok {
			out.Author.ThreadID = id
		} else if id, ok := strings.CutPrefix(line, revertTrailer); ok {
			out.RevertedID = id
		}
	}
	return out
}
