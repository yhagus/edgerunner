package data

import (
	"context"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type acceptanceReadinessRecommendation struct {
	ID, ProjectID, ReviewID string
	AgreementRevision       int
	Status                  biz.ReadinessStatus
	Summary                 string
	NextActions             []string `gorm:"serializer:json"`
	RecordedBy              *string
	RecordedByName          string
	RecordedAt              time.Time
}

// ReadinessRecommendations implements biz.ProgressRepo.
func (s *Store) ReadinessRecommendations(ctx context.Context, projectID, reviewID string) ([]biz.ReadinessRecommendation, error) {
	var rows []acceptanceReadinessRecommendation
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	recommendations := make([]biz.ReadinessRecommendation, len(rows))
	for i, row := range rows {
		recommendations[i] = biz.ReadinessRecommendation{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID,
			AgreementRevision: row.AgreementRevision, Status: row.Status, Summary: row.Summary, NextActions: row.NextActions,
			RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName}, RecordedAt: row.RecordedAt}
	}
	return recommendations, nil
}

// InsertReadinessRecommendation implements biz.ProgressRepo.
func (s *Store) InsertReadinessRecommendation(ctx context.Context, r biz.ReadinessRecommendation) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, r.ProjectID, r.ReviewID, r.AgreementRevision); err != nil {
			return err
		}
		return tx.Create(&acceptanceReadinessRecommendation{ID: r.ID, ProjectID: r.ProjectID, ReviewID: r.ReviewID,
			AgreementRevision: r.AgreementRevision, Status: r.Status, Summary: r.Summary, NextActions: r.NextActions,
			RecordedBy: optional(r.RecordedBy.ID), RecordedByName: r.RecordedBy.Name, RecordedAt: r.RecordedAt}).Error
	})
}
