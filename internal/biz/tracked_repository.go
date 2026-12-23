package biz

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// SyncStatus says where a Tracked Repository's mirror stands.
type SyncStatus string

// The sync statuses. Pending, synced and failed are the outcome of the last
// finished sync; queued and syncing describe the next one.
const (
	SyncPending SyncStatus = "pending" // Never synced.
	SyncQueued  SyncStatus = "queued"
	SyncRunning SyncStatus = "syncing"
	SyncSynced  SyncStatus = "synced"
	SyncFailed  SyncStatus = "failed"
)

// syncRequestTTL is how long a queued sync may wait before it counts as lost
// and can be requested again.
const syncRequestTTL = 15 * time.Minute

// TrackedRepository is a read-only Git repository registered to a Project.
type TrackedRepository struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	Name, RemoteURL      string
	// GitCredentialID is empty for a public remote.
	GitCredentialID string
	// SSHHostKey is the host key of the last successful sync in
	// authorized_keys format; empty for other remotes.
	SSHHostKey string

	// DefaultBranch, LastSyncedCommit (its tip) and LastSyncedAt describe the
	// last successful sync. They are empty before it.
	DefaultBranch    string
	LastSyncedCommit string
	LastSyncedAt     *time.Time
	// Outcome is SyncPending, SyncSynced or SyncFailed, with SyncError set
	// for the last. Status adds what is going on now.
	Outcome   SyncStatus
	SyncError SyncErrorCode
	// SyncStartedAt is when the latest sync began.
	SyncStartedAt *time.Time
	// SyncRequestedAt is set while a sync waits for a worker.
	SyncRequestedAt *time.Time
	// SyncLeaseUntil is set while a worker syncs. It keeps moving, so a past
	// time means the worker died.
	SyncLeaseUntil *time.Time
}

// Status returns the sync status at the given time.
func (r TrackedRepository) Status(now time.Time) SyncStatus {
	switch {
	case r.SyncLeaseUntil != nil && r.SyncLeaseUntil.After(now):
		return SyncRunning
	case r.SyncRequestedAt != nil && r.SyncRequestedAt.After(now.Add(-syncRequestTTL)):
		return SyncQueued
	default:
		return r.Outcome
	}
}

// TrackedRepositoryPatch lists the changes to a Tracked Repository; nil
// fields stay as they are. A new RemoteURL forgets the previous syncs and
// the SSH host key.
type TrackedRepositoryPatch struct {
	Name, RemoteURL *string
	// GitCredentialID detaches the credential when it is empty.
	GitCredentialID *string
}

// TrackedRepositoryRepo stores Tracked Repositories.
type TrackedRepositoryRepo interface {
	// TrackedRepositories returns the Project's Tracked Repository with the
	// given ID, or all of them ordered by name when id is empty. It returns
	// NotFound for an unknown Project.
	TrackedRepositories(ctx context.Context, projectID, id string) ([]TrackedRepository, error)
	InsertTrackedRepository(ctx context.Context, r TrackedRepository) (TrackedRepository, error)
	UpdateTrackedRepository(ctx context.Context, projectID, id string, patch TrackedRepositoryPatch) (TrackedRepository, error)
	DeleteTrackedRepository(ctx context.Context, projectID, id string) error
	SyncRequests
}

// SyncRequests records which Tracked Repositories wait for a sync.
type SyncRequests interface {
	// RequestSync marks the repository as waiting, unless it has been since
	// staleBefore. enqueue is false when a sync is already queued, or when
	// one is running, which then starts the next.
	RequestSync(ctx context.Context, id string, now, staleBefore time.Time) (enqueue bool, err error)
	// CancelSyncRequest undoes RequestSync.
	CancelSyncRequest(ctx context.Context, id string) error
}

// SyncQueue hands Tracked Repositories to the workers that sync them.
type SyncQueue interface {
	EnqueueSync(ctx context.Context, repositoryID string) error
}

// SyncRequester queues syncs, at most one per Tracked Repository.
type SyncRequester struct {
	Repo  SyncRequests
	Queue SyncQueue
}

// Request queues a sync of the Tracked Repository unless one is waiting. It
// returns Unavailable when the queue is down.
func (r SyncRequester) Request(ctx context.Context, id string) error {
	now := time.Now().UTC()
	enqueue, err := r.Repo.RequestSync(ctx, id, now, now.Add(-syncRequestTTL))
	if err != nil || !enqueue {
		return err
	}
	if err := r.Queue.EnqueueSync(ctx, id); err != nil {
		return errors.Join(Unavailable, err, r.Repo.CancelSyncRequest(context.WithoutCancel(ctx), id))
	}
	return nil
}

// MirrorRemover deletes the files of a Tracked Repository.
type MirrorRemover interface {
	Remove(repositoryID string) error
}

// TrackedRepositoryUsecase manages the Tracked Repositories of a Project.
type TrackedRepositoryUsecase struct {
	Repo        TrackedRepositoryRepo
	Credentials GitCredentialRepo
	Mirrors     MirrorRemover
	Syncs       SyncRequester
	Audit       *Auditor
	Logger      *slog.Logger
	// AllowLocalRemotes accepts file:// remotes.
	AllowLocalRemotes bool
}

// Create registers a Tracked Repository and queues its first sync.
func (uc TrackedRepositoryUsecase) Create(ctx context.Context, r TrackedRepository) (_ TrackedRepository, err error) {
	event := AuditEvent{Action: AuditTrackedRepositoryCreate, TargetType: TargetTrackedRepository, Details: map[string]any{"project_id": r.ProjectID, "name": r.Name}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.checkRemote(ctx, r.RemoteURL, r.GitCredentialID); err != nil {
		return TrackedRepository{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return TrackedRepository{}, err
	}
	r.ID, event.TargetID = id.String(), id.String()
	if _, err := uc.Repo.InsertTrackedRepository(ctx, r); err != nil {
		return TrackedRepository{}, err
	}
	return uc.queueAndRead(ctx, r.ProjectID, r.ID)
}

// Update applies patch to a Tracked Repository. It queues a sync when the
// remote or the credential changes.
func (uc TrackedRepositoryUsecase) Update(ctx context.Context, projectID, id string, patch TrackedRepositoryPatch) (_ TrackedRepository, err error) {
	event := AuditEvent{Action: AuditTrackedRepositoryUpdate, TargetType: TargetTrackedRepository, TargetID: id, Details: map[string]any{"project_id": projectID}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	found, err := uc.Repo.TrackedRepositories(ctx, projectID, id)
	if err != nil {
		return TrackedRepository{}, err
	}
	stored := found[0]
	// Forms send every field: an unchanged remote keeps its sync state.
	if patch.RemoteURL != nil && *patch.RemoteURL == stored.RemoteURL {
		patch.RemoteURL = nil
	}
	if patch.GitCredentialID != nil && *patch.GitCredentialID == stored.GitCredentialID {
		patch.GitCredentialID = nil
	}
	resync := patch.RemoteURL != nil || patch.GitCredentialID != nil
	event.Details["remote_changed"], event.Details["access_changed"] = patch.RemoteURL != nil, patch.GitCredentialID != nil
	if resync {
		remote, credentialID := stored.RemoteURL, stored.GitCredentialID
		if patch.RemoteURL != nil {
			remote = *patch.RemoteURL
		}
		if patch.GitCredentialID != nil {
			credentialID = *patch.GitCredentialID
		}
		if err := uc.checkRemote(ctx, remote, credentialID); err != nil {
			return TrackedRepository{}, err
		}
	}
	updated, err := uc.Repo.UpdateTrackedRepository(ctx, projectID, id, patch)
	if err != nil || !resync {
		return updated, err
	}
	return uc.queueAndRead(ctx, projectID, id)
}

// Delete removes a Tracked Repository and its mirror. A running sync stops
// by itself and removes what it still writes.
func (uc TrackedRepositoryUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	event := AuditEvent{Action: AuditTrackedRepositoryDelete, TargetType: TargetTrackedRepository, TargetID: id, Details: map[string]any{"project_id": projectID}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.Repo.DeleteTrackedRepository(ctx, projectID, id); err != nil {
		return err
	}
	removeMirror(ctx, uc.Mirrors, uc.Logger, id)
	return nil
}

// Sync queues a sync now and returns the Tracked Repository. It returns
// Unavailable when the queue is down.
func (uc TrackedRepositoryUsecase) Sync(ctx context.Context, projectID, id string) (_ TrackedRepository, err error) {
	event := AuditEvent{Action: AuditTrackedRepositorySync, TargetType: TargetTrackedRepository, TargetID: id, Details: map[string]any{"project_id": projectID}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if _, err := uc.Repo.TrackedRepositories(ctx, projectID, id); err != nil {
		return TrackedRepository{}, err
	}
	if err := uc.Syncs.Request(ctx, id); err != nil {
		return TrackedRepository{}, err
	}
	return uc.read(ctx, projectID, id)
}

// queueAndRead queues a sync after a stored change. The change stands
// without it, because the periodic sync catches up.
func (uc TrackedRepositoryUsecase) queueAndRead(ctx context.Context, projectID, id string) (TrackedRepository, error) {
	if err := uc.Syncs.Request(ctx, id); err != nil {
		uc.Logger.WarnContext(ctx, "sync not queued", "repository_id", id, "error", err)
	}
	return uc.read(ctx, projectID, id)
}

func (uc TrackedRepositoryUsecase) read(ctx context.Context, projectID, id string) (TrackedRepository, error) {
	found, err := uc.Repo.TrackedRepositories(ctx, projectID, id)
	if err != nil {
		return TrackedRepository{}, err
	}
	return found[0], nil
}

// checkRemote validates a remote URL together with the credential for it.
func (uc TrackedRepositoryUsecase) checkRemote(ctx context.Context, remote, credentialID string) error {
	scheme, err := remoteScheme(remote, uc.AllowLocalRemotes)
	if err != nil {
		return err
	}
	if credentialID == "" {
		return checkCredentialKind(scheme, nil)
	}
	credentials, err := uc.Credentials.GitCredentials(ctx, credentialID)
	if errors.Is(err, NotFound) {
		return errUnknownGitCredential
	}
	if err != nil {
		return err
	}
	return checkCredentialKind(scheme, &credentials[0])
}

// removeMirror deletes the mirror of a Tracked Repository whose record is
// gone. Files that cannot be removed are logged and unreachable.
func removeMirror(ctx context.Context, mirrors MirrorRemover, logger *slog.Logger, id string) {
	if err := mirrors.Remove(id); err != nil {
		logger.ErrorContext(ctx, "mirror not removed", "repository_id", id, "error", err)
	}
}
