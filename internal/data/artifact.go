package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type artifact struct {
	ID          string
	Kind        biz.ArtifactKind
	Name        string
	ContentType string
	ByteSize    int64
	Driver      string
	StorageKey  string
	OwnerType   *string
	OwnerID     *string
	ReportID    *string
	CreatedAt   time.Time
	PublishedAt *time.Time
	ExpiresAt   *time.Time
}

func (row artifact) toBiz() biz.Artifact {
	return biz.Artifact{ID: row.ID, Kind: row.Kind, Name: row.Name, ContentType: row.ContentType, Size: row.ByteSize,
		Driver: row.Driver, StorageKey: row.StorageKey, Owner: biz.ArtifactOwner{Type: value(row.OwnerType), ID: value(row.OwnerID)},
		ReportID: value(row.ReportID), CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt}
}

func artifactsToBiz(rows []artifact) []biz.Artifact {
	out := make([]biz.Artifact, len(rows))
	for i, row := range rows {
		out[i] = row.toBiz()
	}
	return out
}

// InsertArtifact implements biz.ArtifactRepo.
func (s *Store) InsertArtifact(ctx context.Context, a biz.Artifact) error {
	return s.db.WithContext(ctx).Create(&artifact{ID: a.ID, Kind: a.Kind, Name: a.Name, ContentType: a.ContentType, ByteSize: a.Size,
		Driver: a.Driver, StorageKey: a.StorageKey, OwnerType: optional(a.Owner.Type), OwnerID: optional(a.Owner.ID),
		ReportID: optional(a.ReportID), CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt}).Error
}

// SetArtifactSize implements biz.ArtifactRepo.
func (s *Store) SetArtifactSize(ctx context.Context, id string, size int64) error {
	return s.db.WithContext(ctx).Model(&artifact{}).Where("id = ?", id).Update("byte_size", size).Error
}

// PublishArtifact implements biz.ArtifactRepo.
func (s *Store) PublishArtifact(ctx context.Context, id string, at time.Time, expiresAt *time.Time) (int, error) {
	result := s.db.WithContext(ctx).Model(&artifact{}).Where("(id = ? OR report_id = ?) AND published_at IS NULL AND expires_at > ?", id, id, at).
		Updates(map[string]any{"published_at": at, "expires_at": expiresAt})
	return int(result.RowsAffected), result.Error
}

// readable selects published artifacts that have not expired by now.
func (s *Store) readable(ctx context.Context, now time.Time) *gorm.DB {
	return s.db.WithContext(ctx).Where("published_at IS NOT NULL AND (expires_at IS NULL OR expires_at > ?)", now)
}

func takeArtifact(query *gorm.DB) (biz.Artifact, error) {
	var row artifact
	err := query.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.Artifact{}, biz.NotFound
	}
	return row.toBiz(), err
}

// Artifact implements biz.ArtifactRepo.
func (s *Store) Artifact(ctx context.Context, id string, now time.Time) (biz.Artifact, error) {
	return takeArtifact(s.readable(ctx, now).Where("id = ?", id))
}

// ArtifactProject implements biz.ArtifactRepo.
func (s *Store) ArtifactProject(ctx context.Context, id string) (string, error) {
	run, err := s.artifactRun(ctx, id)
	return run.ProjectID, err
}

// ArtifactChatThread implements biz.ArtifactRepo.
func (s *Store) ArtifactChatThread(ctx context.Context, id string) (string, error) {
	run, err := s.artifactRun(ctx, id)
	return value(run.ChatThreadID), err
}

// artifactRun reads where the Test Run that has the artifact belongs. It returns
// biz.NotFound when there is none.
func (s *Store) artifactRun(ctx context.Context, artifactID string) (testRun, error) {
	var run testRun
	err := s.db.WithContext(ctx).Select("test_runs.project_id, test_runs.chat_thread_id").
		Joins("JOIN artifacts ON artifacts.owner_type = ? AND artifacts.owner_id = test_runs.id", biz.TestRunArtifacts).
		Where("artifacts.id = ?", artifactID).Take(&run).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return testRun{}, biz.NotFound
	}
	return run, err
}

// ArtifactFile implements biz.ArtifactRepo.
func (s *Store) ArtifactFile(ctx context.Context, id, name string, now time.Time) (biz.Artifact, error) {
	return takeArtifact(s.readable(ctx, now).Where("(id = ? OR report_id = ?) AND name = ?", id, id, name))
}

// ExpireArtifact implements biz.ArtifactRepo.
func (s *Store) ExpireArtifact(ctx context.Context, id string, now time.Time) ([]biz.Artifact, error) {
	files := func() *gorm.DB { return s.db.WithContext(ctx).Where("id = ? OR report_id = ?", id, id) }
	if err := files().Model(&artifact{}).Update("expires_at", now).Error; err != nil {
		return nil, err
	}
	var rows []artifact
	err := files().Find(&rows).Error
	return artifactsToBiz(rows), err
}

// ExpiredArtifacts implements biz.ArtifactRepo.
func (s *Store) ExpiredArtifacts(ctx context.Context, driver string, now time.Time, after biz.Artifact, limit int) ([]biz.Artifact, error) {
	query := s.db.WithContext(ctx).Where("driver = ? AND expires_at <= ?", driver, now)
	if after.ExpiresAt != nil {
		query = query.Where("(expires_at, id) > (?, ?)", *after.ExpiresAt, after.ID)
	}
	var rows []artifact
	err := query.Order("expires_at, id").Limit(limit).Find(&rows).Error
	return artifactsToBiz(rows), err
}

// DeleteArtifact implements biz.ArtifactRepo.
func (s *Store) DeleteArtifact(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&artifact{}).Error
}

// OwnedArtifacts implements biz.ArtifactRepo.
func (s *Store) OwnedArtifacts(ctx context.Context, owner biz.ArtifactOwner, now time.Time) ([]biz.Artifact, error) {
	var rows []artifact
	// The IDs are UUIDv7, which sort by time.
	err := s.readable(ctx, now).Where("owner_type = ? AND owner_id = ? AND report_id IS NULL", owner.Type, owner.ID).Order("id").Find(&rows).Error
	return artifactsToBiz(rows), err
}

// ExpireOwnedArtifacts implements biz.ArtifactRepo.
func (s *Store) ExpireOwnedArtifacts(ctx context.Context, owner biz.ArtifactOwner, now time.Time) error {
	return s.db.WithContext(ctx).Model(&artifact{}).Where("owner_type = ? AND owner_id = ?", owner.Type, owner.ID).Update("expires_at", now).Error
}
