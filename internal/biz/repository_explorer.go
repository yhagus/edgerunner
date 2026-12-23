package biz

import "context"

// TrackedRepositoryFinder looks up Tracked Repositories.
type TrackedRepositoryFinder interface {
	// TrackedRepositories is described at TrackedRepositoryRepo.
	TrackedRepositories(ctx context.Context, projectID, id string) ([]TrackedRepository, error)
}

// MirrorReaders gives access to the mirrors of Tracked Repositories.
type MirrorReaders interface {
	Reader(repositoryID string) GitReader
}

// RepositoryExplorerUsecase reads the Tracked Repositories of a Project. It
// offers no way to change them.
type RepositoryExplorerUsecase struct {
	Repositories TrackedRepositoryFinder
	Mirrors      MirrorReaders
}

// Open returns a reader of the Project's Tracked Repository. It returns
// NotFound for a repository of another Project and TrackedRepositoryNotSynced
// before the first successful sync from its present remote.
func (uc RepositoryExplorerUsecase) Open(ctx context.Context, projectID, id string) (GitReader, error) {
	found, err := uc.Repositories.TrackedRepositories(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	// After a change of remote, the mirror holds the former one until a sync.
	if found[0].LastSyncedAt == nil {
		return nil, TrackedRepositoryNotSynced
	}
	return uc.Mirrors.Reader(id), nil
}
