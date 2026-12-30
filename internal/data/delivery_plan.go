package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type acceptanceDeliveryPlan struct {
	ProjectID, ReviewID string
	Version             int
	TargetDate          *time.Time
	Checkpoints         []biz.PlannedCheckpoint `gorm:"serializer:json"`
	RecordedBy          *string
	RecordedByName      string
	RecordedAt          time.Time
}

// DeliveryPlans implements biz.ProgressRepo.
func (s *Store) DeliveryPlans(ctx context.Context, projectID, reviewID string) ([]biz.DeliveryPlan, error) {
	var rows []acceptanceDeliveryPlan
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("version").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	plans := make([]biz.DeliveryPlan, len(rows))
	for i, row := range rows {
		plans[i] = biz.DeliveryPlan{ProjectID: row.ProjectID, ReviewID: row.ReviewID, Version: row.Version,
			Checkpoints: row.Checkpoints, RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName},
			RecordedAt: row.RecordedAt}
		if row.TargetDate != nil {
			plans[i].TargetDate = *row.TargetDate
		}
	}
	return plans, nil
}

// InsertDeliveryPlan implements biz.ProgressRepo.
func (s *Store) InsertDeliveryPlan(ctx context.Context, p biz.DeliveryPlan) error {
	row := acceptanceDeliveryPlan{ProjectID: p.ProjectID, ReviewID: p.ReviewID, Version: p.Version, Checkpoints: p.Checkpoints,
		RecordedBy: optional(p.RecordedBy.ID), RecordedByName: p.RecordedBy.Name, RecordedAt: p.RecordedAt}
	if !p.TargetDate.IsZero() {
		row.TargetDate = &p.TargetDate
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, p.ProjectID, p.ReviewID); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return biz.DeliveryPlanChanged
	}
	return err
}
