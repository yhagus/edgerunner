package gitstore

import (
	"container/heap"
	"context"
	"slices"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Contains answers as biz.GitReader.Contains does. It reads the commits that are
// newer than commit, not the whole history.
func Contains(ctx context.Context, repo *git.Repository, ref, commit string) (bool, error) {
	tip, err := resolveField(repo, "ref", ref)
	if err != nil {
		return false, err
	}
	wanted, err := resolveField(repo, "commit", commit)
	if err != nil {
		return false, err
	}
	base, err := mergeBase(ctx, repo, wanted, tip)
	return base != nil && base.Hash == wanted.Hash, err
}

// side marks which of two commits a commit is an ancestor of.
type side uint8

const (
	ofFirst side = 1 << iota
	ofSecond
	// belowBase marks the ancestors of a common commit, which are common too
	// but not the best.
	belowBase
	ofBoth = ofFirst | ofSecond
)

// mergeBase returns the newest best common ancestor of two commits, or nil
// when they share none. Like Git, it walks both histories by commit date and
// stops once only ancestors of common commits are left, so its cost depends
// on how far the two diverged. go-git's own version always walks the whole
// history.
func mergeBase(ctx context.Context, repo *git.Repository, first, second *object.Commit) (*object.Commit, error) {
	if first.Hash == second.Hash {
		return first, nil
	}
	sides := map[plumbing.Hash]side{first.Hash: ofFirst, second.Hash: ofSecond}
	pending := commitQueue{first, second}
	heap.Init(&pending)
	undecided := func(c *object.Commit) bool { return sides[c.Hash]&belowBase == 0 }
	var common []*object.Commit
	for slices.ContainsFunc(pending, undecided) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		commit := heap.Pop(&pending).(*object.Commit)
		mark := sides[commit.Hash]
		if mark == ofBoth {
			if !slices.ContainsFunc(common, func(c *object.Commit) bool { return c.Hash == commit.Hash }) {
				common = append(common, commit)
			}
			mark |= belowBase
		}
		for _, hash := range commit.ParentHashes {
			if sides[hash]&mark == mark {
				continue
			}
			sides[hash] |= mark
			parent, err := repo.CommitObject(hash)
			if err != nil {
				return nil, err
			}
			heap.Push(&pending, parent)
		}
	}
	if i := slices.IndexFunc(common, undecided); i >= 0 {
		return common[i], nil
	}
	return nil, nil
}
