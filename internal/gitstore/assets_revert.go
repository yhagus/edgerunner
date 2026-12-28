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
	undone, err := findInHistory(ctx, repo, target)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	after, err := readFiles(repo, target)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	before, err := readFiles(repo, plumbing.NewHash(undone.ParentID))
	if err != nil {
		return biz.AssetCommit{}, err
	}
	undo := changesBetween(after, before)
	subject, _, _ := strings.Cut(undone.Message, "\n")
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
	return describeAssetCommit(repo, describeCommit(c))
}

// findInHistory returns a commit that the latest one descends from, else
// biz.NotFound.
func findInHistory(ctx context.Context, repo *git.Repository, target plumbing.Hash) (biz.AssetCommit, error) {
	at, err := headCommit(repo)
	if err != nil {
		return biz.AssetCommit{}, err
	}
	for !at.IsZero() {
		if err := ctx.Err(); err != nil {
			return biz.AssetCommit{}, err
		}
		c, err := repo.CommitObject(at)
		if err != nil {
			return biz.AssetCommit{}, fmt.Errorf("read QA Asset history: %w", err)
		}
		if at == target {
			return describeAssetCommit(repo, describeCommit(c))
		}
		at = plumbing.ZeroHash
		if len(c.ParentHashes) > 0 {
			at = c.ParentHashes[0]
		}
	}
	return biz.AssetCommit{}, biz.NotFound
}

// describeAssetCommit returns the commit as everybody in the Project may see
// it.
func describeAssetCommit(repo *git.Repository, c biz.GitCommit) (biz.AssetCommit, error) {
	out, quotesPrompt := readAttribution(c)
	var err error
	out.Message, err = publicMessage(repo, out, quotesPrompt)
	return out, err
}

// readAttribution reads what assetEntry.text wrote. Only the last paragraph
// counts: a user can write lines like it anywhere before. quotesPrompt marks an
// agent turn of an earlier version.
func readAttribution(c biz.GitCommit) (out biz.AssetCommit, quotesPrompt bool) {
	out = biz.AssetCommit{ID: c.SHA, Message: c.Message, Time: c.Committer.Time}
	if len(c.Parents) > 0 {
		out.ParentID = c.Parents[0]
	}
	end := strings.LastIndex(c.Message, "\n\n")
	if end < 0 || !strings.HasPrefix(c.Message[end+2:], actorTrailer) {
		return out, false
	}
	out.Message, out.Author.Name = c.Message[:end], c.Author.Name
	for line := range strings.SplitSeq(c.Message[end+2:], "\n") {
		if id, ok := strings.CutPrefix(line, actorTrailer); ok {
			out.Author.UserID = id
		} else if strings.HasPrefix(line, threadTrailer) {
			quotesPrompt = true
		} else if id, ok := strings.CutPrefix(line, revertTrailer); ok {
			out.RevertedID = id
		}
	}
	return out, quotesPrompt
}

// publicMessage returns the message of a commit without the prompt that agent
// turns of earlier versions quote, and that reverts of them repeat. The stored
// history stays as it is.
func publicMessage(repo *git.Repository, commit biz.AssetCommit, quotesPrompt bool) (string, error) {
	undone, reverts := commit, 0
	for undone.RevertedID != "" {
		c, err := repo.CommitObject(plumbing.NewHash(undone.RevertedID))
		if err != nil {
			return "", fmt.Errorf("read reverted QA Asset commit %s: %w", undone.RevertedID, err)
		}
		undone, quotesPrompt = readAttribution(describeCommit(c))
		reverts++
	}
	if !quotesPrompt {
		return commit.Message, nil
	}
	return cutText(strings.Repeat(`Revert "`, reverts)+agentTurnMessage+strings.Repeat(`"`, reverts), maxAssetMessage), nil
}
