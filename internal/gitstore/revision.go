package gitstore

import (
	"errors"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"edgerunner/internal/biz"
)

// ResolveCommit returns the ID of the commit that revision names in the
// mirror of the Tracked Repository. A revision is, in this order, a full
// commit ID, a full name such as refs/heads/main, a branch or a tag. It
// returns biz.NotFound before the first sync and biz.ErrUnknownRevision for
// anything the mirror lacks.
func (m *Mirrors) ResolveCommit(repositoryID, revision string) (string, error) {
	repo, err := m.Open(repositoryID)
	if err != nil {
		return "", err
	}
	if plumbing.IsHash(revision) {
		return commitID(repo, plumbing.NewHash(revision))
	}
	for _, name := range []plumbing.ReferenceName{
		plumbing.ReferenceName(revision), plumbing.NewBranchReferenceName(revision), plumbing.NewTagReferenceName(revision),
	} {
		// The mirror holds branches and tags only. Checking the name also
		// keeps go-git from reading a path outside its references.
		if (!name.IsBranch() && !name.IsTag()) || name.Validate() != nil {
			continue
		}
		ref, err := repo.Reference(name, true)
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		return commitID(repo, ref.Hash())
	}
	return "", biz.ErrUnknownRevision
}

// commitID returns the ID of the commit that id is or, for an annotated tag,
// points to.
func commitID(repo *git.Repository, id plumbing.Hash) (string, error) {
	for {
		found, err := repo.Object(plumbing.AnyObject, id)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			return "", biz.ErrUnknownRevision
		}
		if err != nil {
			return "", err
		}
		switch o := found.(type) {
		case *object.Commit:
			return o.Hash.String(), nil
		case *object.Tag:
			id = o.Target // May be another tag.
		default:
			return "", biz.ErrUnknownRevision
		}
	}
}
