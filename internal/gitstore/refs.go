package gitstore

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"edgerunner/internal/biz"
)

const (
	// maxRefs is how many branches or tags one answer lists.
	maxRefs = 1000
	// maxRefLength bounds a ref in a request.
	maxRefLength = 1024
	// minShortSHA is the shortest abbreviated commit SHA that is looked up.
	minShortSHA = 7
	// maxMetadataObject bounds the commits and annotated tags that are read,
	// because a user can name an object of any size by its SHA.
	maxMetadataObject = 16 << 20
)

// ListBranches lists the branches of repo as biz.GitReader.Branches does.
func ListBranches(ctx context.Context, repo *git.Repository, search string) (biz.GitRefs, error) {
	return listRefs(ctx, repo, plumbing.NewBranchReferenceName(""), search)
}

// ListTags lists the tags of repo as biz.GitReader.Tags does.
func ListTags(ctx context.Context, repo *git.Repository, search string) (biz.GitRefs, error) {
	return listRefs(ctx, repo, plumbing.NewTagReferenceName(""), search)
}

// listRefs lists the refs whose full name starts with prefix.
func listRefs(ctx context.Context, repo *git.Repository, prefix plumbing.ReferenceName, search string) (biz.GitRefs, error) {
	head, err := repo.Reference(plumbing.HEAD, false)
	if err != nil {
		return biz.GitRefs{}, err
	}
	stored, err := repo.References()
	if err != nil {
		return biz.GitRefs{}, err
	}
	var found []*plumbing.Reference
	search = strings.ToLower(search)
	err = stored.ForEach(func(ref *plumbing.Reference) error {
		name, ok := strings.CutPrefix(ref.Name().String(), prefix.String())
		if ok && ref.Type() == plumbing.HashReference && strings.Contains(strings.ToLower(name), search) {
			found = append(found, ref)
		}
		return nil
	})
	if err != nil {
		return biz.GitRefs{}, err
	}
	slices.SortFunc(found, func(a, b *plumbing.Reference) int {
		switch head.Target() {
		case a.Name():
			return -1
		case b.Name():
			return 1
		}
		return strings.Compare(a.Name().String(), b.Name().String())
	})

	var out biz.GitRefs
	for _, ref := range found {
		if len(out.Items) == maxRefs {
			out.Truncated = true
			break
		}
		if err := ctx.Err(); err != nil {
			return biz.GitRefs{}, err
		}
		commit, err := peel(repo, ref.Hash())
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			continue // It names something else than a commit.
		}
		if err != nil {
			return biz.GitRefs{}, err
		}
		out.Items = append(out.Items, biz.GitRef{
			Name:     validText(strings.TrimPrefix(ref.Name().String(), prefix.String())),
			FullName: validText(ref.Name().String()),
			Commit:   commit.Hash.String(),
			Default:  ref.Name() == head.Target(),
		})
	}
	return out, nil
}

// ResolveCommit returns the commit a ref names, as described for
// biz.GitReader. It returns an *biz.InvalidField for the field ref or
// biz.GitRefNotFound.
func ResolveCommit(repo *git.Repository, ref string) (*object.Commit, error) {
	return resolveField(repo, "ref", ref)
}

// resolveField is ResolveCommit for a ref from the named request field.
func resolveField(repo *git.Repository, field, ref string) (*object.Commit, error) {
	if ref == "" {
		ref = plumbing.HEAD.String()
	}
	candidates, err := refCandidates(field, ref)
	if err != nil {
		return nil, err
	}
	if plumbing.IsHash(ref) {
		commit, err := peel(repo, plumbing.NewHash(ref))
		if !errors.Is(err, plumbing.ErrObjectNotFound) {
			return commit, err
		}
	}
	for _, name := range candidates {
		stored, err := repo.Reference(name, true)
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		commit, err := peel(repo, stored.Hash())
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			continue
		}
		return commit, err
	}
	return resolveShort(repo, field, ref)
}

// refCandidates returns the full names ref may stand for, best first.
func refCandidates(field, ref string) ([]plumbing.ReferenceName, error) {
	full := plumbing.ReferenceName(ref)
	candidates := []plumbing.ReferenceName{full}
	if full != plumbing.HEAD && !full.IsBranch() && !full.IsTag() {
		candidates = []plumbing.ReferenceName{plumbing.NewBranchReferenceName(ref), plumbing.NewTagReferenceName(ref)}
	}
	if len(ref) > maxRefLength || strings.HasPrefix(ref, "refs/") && candidates[0] != full || candidates[0].Validate() != nil {
		return nil, &biz.InvalidField{Code: biz.InvalidGitRef, Field: field, Reason: "Must be a branch, a tag or a commit SHA"}
	}
	return candidates, nil
}

// resolveShort finds the only commit whose SHA starts with prefix.
func resolveShort(repo *git.Repository, field, prefix string) (*object.Commit, error) {
	objects, ok := repo.Storer.(interface {
		HashesWithPrefix(prefix []byte) ([]plumbing.Hash, error)
	})
	even := prefix[:len(prefix)&^1]
	start, err := hex.DecodeString(even)
	if !ok || err != nil || len(prefix) < minShortSHA || len(prefix) >= len(plumbing.ZeroHash)*2 {
		return nil, biz.GitRefNotFound
	}
	hashes, err := objects.HashesWithPrefix(start)
	if err != nil {
		return nil, err
	}
	var found *object.Commit
	for _, hash := range hashes {
		if !strings.HasPrefix(hash.String(), strings.ToLower(prefix)) {
			continue
		}
		commit, err := readCommit(repo, hash)
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			continue // Another kind of object.
		}
		if err != nil {
			return nil, err
		}
		if found != nil && found.Hash != commit.Hash {
			return nil, &biz.InvalidField{Code: biz.InvalidGitRef, Field: field, Reason: "Several commits start with this SHA: enter more of it"}
		}
		found = commit
	}
	if found == nil {
		return nil, biz.GitRefNotFound
	}
	return found, nil
}

// peel returns the commit with the given SHA or the one an annotated tag
// leads to, else plumbing.ErrObjectNotFound.
func peel(repo *git.Repository, hash plumbing.Hash) (*object.Commit, error) {
	for {
		commit, err := readCommit(repo, hash)
		if !errors.Is(err, plumbing.ErrObjectNotFound) {
			return commit, err
		}
		if err := checkMetadataSize(repo, hash); err != nil {
			return nil, err
		}
		tag, err := repo.TagObject(hash)
		if err != nil {
			return nil, err
		}
		hash = tag.Target
	}
}

// readCommit returns plumbing.ErrObjectNotFound for objects of other types.
func readCommit(repo *git.Repository, hash plumbing.Hash) (*object.Commit, error) {
	if err := checkMetadataSize(repo, hash); err != nil {
		return nil, err
	}
	return repo.CommitObject(hash)
}

// checkMetadataSize returns plumbing.ErrObjectNotFound for an object that is
// missing or too large for a commit or tag.
func checkMetadataSize(repo *git.Repository, hash plumbing.Hash) error {
	size, err := repo.Storer.EncodedObjectSize(hash)
	if err == nil && size > maxMetadataObject {
		return plumbing.ErrObjectNotFound
	}
	return err
}

// validText replaces bytes that are not UTF-8, which the API cannot carry.
func validText(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }
