package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type trackedRepository struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	Name, RemoteURL      string
	GitCredentialID      *string
	SSHHostKey           string `gorm:"column:ssh_host_key"`
	DefaultBranch        string
	LastSyncedCommit     string
	LastSyncedAt         *time.Time
	SyncStatus           string
	SyncError            string
	SyncRequestedAt      *time.Time
	SyncStartedAt        *time.Time
	SyncLeaseUntil       *time.Time
	SyncToken            *string
}

func (r trackedRepository) entity() biz.TrackedRepository {
	out := biz.TrackedRepository{ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, RemoteURL: r.RemoteURL, SSHHostKey: r.SSHHostKey,
		DefaultBranch: r.DefaultBranch, LastSyncedCommit: r.LastSyncedCommit, LastSyncedAt: r.LastSyncedAt,
		Outcome: biz.SyncStatus(r.SyncStatus), SyncError: biz.SyncErrorCode(r.SyncError),
		SyncRequestedAt: r.SyncRequestedAt, SyncStartedAt: r.SyncStartedAt, SyncLeaseUntil: r.SyncLeaseUntil,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.GitCredentialID != nil {
		out.GitCredentialID = *r.GitCredentialID
	}
	return out
}

func trackedRepositoryError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.TrackedRepositoryNameTaken
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, gorm.ErrForeignKeyViolated):
		// The Project or the Git Credential does not exist, or no longer.
		return biz.NotFound
	default:
		return err
	}
}

// nullable stores an empty reference as NULL.
func nullable(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

func (s *Store) TrackedRepositories(ctx context.Context, projectID, id string) ([]biz.TrackedRepository, error) {
	q := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("name, id")
	if id != "" {
		q = q.Where("id = ?", id)
	}
	var rows []trackedRepository
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if id != "" {
			return nil, biz.NotFound
		}
		if _, err := s.Projects(ctx, projectID); err != nil {
			return nil, err
		}
	}
	repositories := make([]biz.TrackedRepository, len(rows))
	for i, row := range rows {
		repositories[i] = row.entity()
	}
	return repositories, nil
}

func (s *Store) InsertTrackedRepository(ctx context.Context, r biz.TrackedRepository) (biz.TrackedRepository, error) {
	row := trackedRepository{ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, RemoteURL: r.RemoteURL,
		GitCredentialID: nullable(r.GitCredentialID), SyncStatus: string(biz.SyncPending)}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return biz.TrackedRepository{}, trackedRepositoryError(err)
	}
	return row.entity(), nil
}

func (s *Store) UpdateTrackedRepository(ctx context.Context, projectID, id string, patch biz.TrackedRepositoryPatch) (biz.TrackedRepository, error) {
	changes := map[string]any{"updated_at": time.Now().UTC()}
	if patch.Name != nil {
		changes["name"] = *patch.Name
	}
	if patch.GitCredentialID != nil {
		changes["git_credential_id"] = nullable(*patch.GitCredentialID)
	}
	if patch.RemoteURL != nil {
		changes["remote_url"] = *patch.RemoteURL
		changes["ssh_host_key"], changes["default_branch"] = "", ""
		changes["last_synced_commit"], changes["last_synced_at"] = "", nil
		changes["sync_status"], changes["sync_error"] = string(biz.SyncPending), ""
	}
	var row trackedRepository
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).Where("project_id = ? AND id = ?", projectID, id).Updates(changes)
	if result.Error != nil {
		return biz.TrackedRepository{}, trackedRepositoryError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.TrackedRepository{}, biz.NotFound
	}
	return row.entity(), nil
}

func (s *Store) DeleteTrackedRepository(ctx context.Context, projectID, id string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&trackedRepository{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}

func (s *Store) RequestSync(ctx context.Context, id string, now, staleBefore time.Time) (bool, error) {
	var row trackedRepository
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).
		Where("id = ? AND (sync_requested_at IS NULL OR sync_requested_at < ?)", id, staleBefore).
		UpdateColumn("sync_requested_at", now)
	if result.Error != nil {
		return false, result.Error
	}
	running := row.SyncLeaseUntil != nil && row.SyncLeaseUntil.After(now)
	return result.RowsAffected > 0 && !running, nil
}

func (s *Store) CancelSyncRequest(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&trackedRepository{}).Where("id = ?", id).UpdateColumn("sync_requested_at", nil).Error
}

func (s *Store) DueSyncs(ctx context.Context, startedBefore, now time.Time) ([]string, error) {
	var ids []string
	err := s.db.WithContext(ctx).Model(&trackedRepository{}).
		Where("(sync_started_at IS NULL OR sync_started_at <= ?) AND (sync_lease_until IS NULL OR sync_lease_until <= ?)", startedBefore, now).
		Order("sync_started_at NULLS FIRST").Pluck("id", &ids).Error
	return ids, err
}

func (s *Store) ClaimSync(ctx context.Context, id, token string, now, until time.Time) (biz.TrackedRepository, bool, error) {
	var row trackedRepository
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).
		Where("id = ? AND (sync_lease_until IS NULL OR sync_lease_until <= ?)", id, now).
		UpdateColumns(map[string]any{"sync_token": token, "sync_started_at": now, "sync_lease_until": until, "sync_requested_at": nil})
	if result.Error != nil || result.RowsAffected == 0 {
		return biz.TrackedRepository{}, false, result.Error
	}
	return row.entity(), true, nil
}

func (s *Store) ExtendSync(ctx context.Context, id, token string, until time.Time) (bool, error) {
	result := s.db.WithContext(ctx).Model(&trackedRepository{}).Where("id = ? AND sync_token = ?", id, token).UpdateColumn("sync_lease_until", until)
	return result.RowsAffected > 0, result.Error
}

func (s *Store) ReleaseSync(ctx context.Context, id, token string) error {
	return s.db.WithContext(ctx).Model(&trackedRepository{}).Where("id = ? AND sync_token = ?", id, token).
		UpdateColumns(map[string]any{"sync_token": nil, "sync_lease_until": nil}).Error
}

func (s *Store) FinishSync(ctx context.Context, id, token string, result biz.SyncResult) (again bool, err error) {
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row trackedRepository
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&row).Error; err != nil {
			return trackedRepositoryError(err)
		}
		if row.SyncToken == nil || *row.SyncToken != token {
			return biz.ErrSyncClaimLost
		}
		again = row.SyncRequestedAt != nil
		changes := map[string]any{"sync_token": nil, "sync_lease_until": nil}
		switch {
		case row.RemoteURL != result.RemoteURL:
			// The result describes a remote that was replaced meanwhile.
		case result.Error != "":
			changes["sync_status"], changes["sync_error"] = string(biz.SyncFailed), string(result.Error)
		default:
			changes["sync_status"], changes["sync_error"] = string(biz.SyncSynced), ""
			changes["default_branch"], changes["last_synced_commit"] = result.State.DefaultBranch, result.State.Commit
			changes["last_synced_at"], changes["ssh_host_key"] = result.FinishedAt, result.State.SSHHostKey
		}
		return tx.Model(&trackedRepository{}).Where("id = ?", id).UpdateColumns(changes).Error
	})
	return again, err
}
