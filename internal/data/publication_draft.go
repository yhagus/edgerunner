package data

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type publicationDraft biz.PublicationDraft

func (s *Store) PublicationDraft(ctx context.Context, projectID, runID, publisherID string) (biz.PublicationDraft, error) {
	var draft publicationDraft
	err := s.db.WithContext(ctx).Where("project_id = ? AND test_run_id = ? AND publisher_id = ?", projectID, runID, publisherID).First(&draft).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.PublicationDraft{}, nil
	}
	return biz.PublicationDraft(draft), err
}

func (s *Store) SavePublicationDraft(ctx context.Context, draft biz.PublicationDraft) error {
	row := publicationDraft(draft)
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "project_id"}, {Name: "test_run_id"}, {Name: "publisher_id"}}, DoUpdates: clause.AssignmentColumns([]string{"internal_name", "title", "summary", "limitations", "recommendation"})}).Create(&row).Error
}
