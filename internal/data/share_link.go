package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type shareLink struct {
	ID, SnapshotID, ProjectID, TestRunID, PublisherID string
	InternalName, Revision                            string
	Report                                            []byte
	ExpiresAt                                         *time.Time
	Revoked                                           bool
}

// CreateShareLink stores a snapshot only while its reviewed draft is unchanged.
// The caller must enforce authorization, current policy and text checks.
func (s *Store) CreateShareLink(ctx context.Context, link biz.StoredShareLink) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var draft publicationDraft
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND test_run_id = ? AND publisher_id = ?", link.ProjectID, link.TestRunID, link.PublisherID).Take(&draft).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.DraftChanged
		}
		if err != nil {
			return err
		}
		if !draft.Reviewed || link.Revision == "" || draft.Revision != link.Revision || draft.InternalName != link.InternalName || draft.Title != link.Report.Title || draft.Summary != link.Report.Summary || draft.Limitations != link.Report.Limitations || draft.Recommendation != link.Report.Recommendation {
			return biz.DraftChanged
		}
		report, err := json.Marshal(link.Report)
		if err != nil {
			return err
		}
		return tx.Create(&shareLink{ID: link.ID, SnapshotID: link.SnapshotID, ProjectID: link.ProjectID, TestRunID: link.TestRunID, PublisherID: link.PublisherID, InternalName: link.InternalName, Revision: link.Revision, Report: report, ExpiresAt: link.ExpiresAt, Revoked: link.Revoked}).Error
	})
}

// ShareLink returns a private record; callers must perform live access checks.
func (s *Store) ShareLink(ctx context.Context, id string) (biz.StoredShareLink, error) {
	var row shareLink
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error; err != nil {
		return biz.StoredShareLink{}, err
	}
	link := biz.StoredShareLink{ID: row.ID, SnapshotID: row.SnapshotID, ProjectID: row.ProjectID, TestRunID: row.TestRunID, PublisherID: row.PublisherID, InternalName: row.InternalName, Revision: row.Revision, ExpiresAt: row.ExpiresAt, Revoked: row.Revoked}
	if err := json.Unmarshal(row.Report, &link.Report); err != nil {
		return biz.StoredShareLink{}, err
	}
	return link, nil
}
