package gitstore

import (
	"errors"

	"github.com/go-git/go-git/v5/plumbing"

	"edgerunner/internal/biz"
)

// ResolveCommit returns the ID of the commit that revision names in the
// mirror of the Tracked Repository, by the rules of the function ResolveCommit.
// Unlike there, HEAD is no revision, because it would follow the default branch
// without saying so. It returns biz.NotFound before the first sync and
// biz.ErrUnknownRevision for anything the mirror lacks.
func (m *Mirrors) ResolveCommit(repositoryID, revision string) (string, error) {
	repo, err := m.Open(repositoryID)
	if err != nil {
		return "", err
	}
	if revision == "" || revision == plumbing.HEAD.String() {
		return "", biz.ErrUnknownRevision
	}
	commit, err := ResolveCommit(repo, revision)
	if errors.Is(err, biz.GitRefNotFound) || errors.Is(err, biz.InvalidGitRef) {
		return "", biz.ErrUnknownRevision
	}
	if err != nil {
		return "", err
	}
	return commit.Hash.String(), nil
}
