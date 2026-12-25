package biz

import (
	"context"
	"errors"
	"slices"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/google/uuid"
)

// RefSource says where the ref of a Tracked Repository comes from.
type RefSource string

// The sources of a ref.
const (
	RefFromOverride      RefSource = "override" // Chosen for one run or Chat Thread.
	RefFromMapping       RefSource = "mapping"
	RefFromDefaultBranch RefSource = "default_branch"
)

// RefStatus says whether a ref leads to a commit.
type RefStatus string

// The statuses of a ref.
const (
	RefResolved RefStatus = "resolved"
	// RefNotSynced means the Tracked Repository has no synced state to look in.
	RefNotSynced RefStatus = "not_synced"
	// RefMissing means the last sync saw no such ref: it is not pushed yet or
	// was deleted.
	RefMissing RefStatus = "missing"
)

// RepositoryRef is the ref of a Tracked Repository that a Target Environment
// stands for.
type RepositoryRef struct {
	RepositoryID, RepositoryName string
	// Ref is a branch name, or what an override gave. It is empty for the
	// default branch of a repository that was never synced.
	Ref    string
	Source RefSource
	Status RefStatus
	// Commit is the ID of the commit Ref named at the last sync; empty unless
	// Status is RefResolved.
	Commit string
}

// ResolvedEnvironment is what a run needs to know about its Target
// Environment.
type ResolvedEnvironment struct {
	Environment TargetEnvironment
	// Repositories holds every Tracked Repository of the Project, ordered by
	// name, each with a commit unless Record returned it.
	Repositories []RepositoryRef
}

// UnresolvedRefsError reports the Tracked Repositories without a commit for
// their ref. It matches RefsUnresolved.
type UnresolvedRefsError struct{ Refs []RepositoryRef }

func (e *UnresolvedRefsError) Error() string { return string(RefsUnresolved) }

// Unwrap returns the failure code.
func (e *UnresolvedRefsError) Unwrap() error { return RefsUnresolved }

// ErrUnknownRevision reports that a mirror has no such branch, tag or commit.
var ErrUnknownRevision = errors.New("unknown revision")

// CommitResolver looks up commits in the mirrors of Tracked Repositories.
type CommitResolver interface {
	// ResolveCommit returns the ID of the commit that revision names. It
	// returns NotFound without a mirror and ErrUnknownRevision when the mirror
	// lacks the revision.
	ResolveCommit(repositoryID, revision string) (string, error)
}

// BranchMappingRepo stores Branch Mappings.
type BranchMappingRepo interface {
	// BranchMappings returns the mapped branches of a Target Environment by
	// Tracked Repository ID, or NotFound when the Project has no such
	// environment.
	BranchMappings(ctx context.Context, projectID, environmentID string) (map[string]string, error)
	// SetBranchMapping creates or replaces a mapping. It returns NotFound
	// unless both the environment and the repository belong to the Project.
	SetBranchMapping(ctx context.Context, projectID, environmentID, repositoryID, branch string) error
	DeleteBranchMapping(ctx context.Context, projectID, environmentID, repositoryID string) error
	// TargetEnvironments is TargetEnvironmentRepo.TargetEnvironments.
	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
	// TrackedRepositories is TrackedRepositoryRepo.TrackedRepositories.
	TrackedRepositories(ctx context.Context, projectID, id string) ([]TrackedRepository, error)
}

// BranchMappingUsecase manages which branch of each Tracked Repository a
// Target Environment stands for.
type BranchMappingUsecase struct {
	Repo    BranchMappingRepo
	Commits CommitResolver
	Audit   *Auditor
}

// List returns the branch of every Tracked Repository of the Project, ordered
// by its name. A repository without a mapping has its default branch.
func (uc BranchMappingUsecase) List(ctx context.Context, projectID, environmentID string) ([]RepositoryRef, error) {
	return uc.refs(ctx, projectID, environmentID, "", nil)
}

// Set maps the Tracked Repository to branch and returns the result. The
// branch need not exist in the mirror, because it may be synced later.
func (uc BranchMappingUsecase) Set(ctx context.Context, projectID, environmentID, repositoryID, branch string) (_ RepositoryRef, err error) {
	event := projectEvent(AuditBranchMappingSet, TargetTargetEnvironment, projectID, environmentID)
	event.Details["repository_id"] = repositoryID
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if plumbing.NewBranchReferenceName(branch).Validate() != nil {
		return RepositoryRef{}, &InvalidField{Code: InvalidBranch, Field: "branch", Reason: "Must be a valid Git branch name"}
	}
	event.Details["branch"] = branch
	if err := uc.Repo.SetBranchMapping(ctx, projectID, environmentID, repositoryID, branch); err != nil {
		return RepositoryRef{}, err
	}
	refs, err := uc.refs(ctx, projectID, environmentID, repositoryID, nil)
	if err != nil {
		return RepositoryRef{}, err
	}
	return refs[0], nil
}

// Delete returns the Tracked Repository to its default branch. It returns
// NotFound when it has no mapping.
func (uc BranchMappingUsecase) Delete(ctx context.Context, projectID, environmentID, repositoryID string) (err error) {
	event := projectEvent(AuditBranchMappingDelete, TargetTargetEnvironment, projectID, environmentID)
	event.Details["repository_id"] = repositoryID
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.DeleteBranchMapping(ctx, projectID, environmentID, repositoryID)
}

// Resolve returns the Target Environment with a commit for every Tracked
// Repository of its Project, for a run or a Chat Thread turn to pin. Each
// repository uses its entry in overrides, else its mapping, else its default
// branch. Overrides go by Tracked Repository ID and name a branch, a tag, a
// full ref name or a full commit ID.
//
// It returns NotFound when the environment or an overridden repository is
// not in the Project, and an *UnresolvedRefsError listing the repositories
// that have no commit for their ref. It never falls back to another ref,
// because a run on other code than was asked for would mislead. The caller
// has already checked the user's permission.
func (uc BranchMappingUsecase) Resolve(ctx context.Context, projectID, environmentID string, overrides map[string]string) (ResolvedEnvironment, error) {
	resolved, err := uc.Record(ctx, projectID, environmentID, overrides)
	if err != nil {
		return ResolvedEnvironment{}, err
	}
	var unresolved []RepositoryRef
	for _, ref := range resolved.Repositories {
		if ref.Status != RefResolved {
			unresolved = append(unresolved, ref)
		}
	}
	if len(unresolved) > 0 {
		return ResolvedEnvironment{}, &UnresolvedRefsError{Refs: unresolved}
	}
	return resolved, nil
}

// Record is Resolve for a run that does not read product code: it returns the
// repositories without a commit among the others, and their Status says why.
func (uc BranchMappingUsecase) Record(ctx context.Context, projectID, environmentID string, overrides map[string]string) (ResolvedEnvironment, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(environmentID) != nil {
		return ResolvedEnvironment{}, NotFound
	}
	environments, err := uc.Repo.TargetEnvironments(ctx, projectID, environmentID)
	if err != nil {
		return ResolvedEnvironment{}, err
	}
	refs, err := uc.refs(ctx, projectID, environmentID, "", overrides)
	if err != nil {
		return ResolvedEnvironment{}, err
	}
	for id := range overrides {
		if !slices.ContainsFunc(refs, func(ref RepositoryRef) bool { return ref.RepositoryID == id }) {
			return ResolvedEnvironment{}, NotFound
		}
	}
	return ResolvedEnvironment{Environment: environments[0], Repositories: refs}, nil
}

// refs returns the ref of one Tracked Repository, or of all when
// repositoryID is empty.
func (uc BranchMappingUsecase) refs(ctx context.Context, projectID, environmentID, repositoryID string, overrides map[string]string) ([]RepositoryRef, error) {
	mapped, err := uc.Repo.BranchMappings(ctx, projectID, environmentID)
	if err != nil {
		return nil, err
	}
	repositories, err := uc.Repo.TrackedRepositories(ctx, projectID, repositoryID)
	if err != nil {
		return nil, err
	}
	refs := make([]RepositoryRef, len(repositories))
	for i, r := range repositories {
		ref := RepositoryRef{RepositoryID: r.ID, RepositoryName: r.Name, Ref: r.DefaultBranch, Source: RefFromDefaultBranch}
		if branch, ok := mapped[r.ID]; ok {
			ref.Ref, ref.Source = branch, RefFromMapping
		}
		// The full name keeps a tag or commit of the same name out.
		revision := plumbing.NewBranchReferenceName(ref.Ref).String()
		if override, ok := overrides[r.ID]; ok {
			ref.Ref, ref.Source, revision = override, RefFromOverride, override
		}
		if refs[i], err = uc.locate(r, ref, revision); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

// locate completes ref with the commit that revision names in the mirror of r.
func (uc BranchMappingUsecase) locate(r TrackedRepository, ref RepositoryRef, revision string) (RepositoryRef, error) {
	// After a change of the remote, the mirror holds the old one's branches
	// until the next sync. The record already forgot them.
	if r.LastSyncedAt == nil {
		ref.Status = RefNotSynced
		return ref, nil
	}
	commit, err := uc.Commits.ResolveCommit(r.ID, revision)
	switch {
	case errors.Is(err, NotFound):
		ref.Status = RefNotSynced
	case errors.Is(err, ErrUnknownRevision):
		ref.Status = RefMissing
	case err != nil:
		return RepositoryRef{}, err
	default:
		ref.Status, ref.Commit = RefResolved, commit
	}
	return ref, nil
}
