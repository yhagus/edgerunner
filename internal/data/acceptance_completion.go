package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

// CompleteReview implements biz.CompletionRepo.
func (s *Store) CompleteReview(ctx context.Context, projectID, reviewID string, revision int, c biz.Completion) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The lock waits for changes under way, and later ones see the review
		// completed.
		if err := holdAgreement(tx, projectID, reviewID, revision); err != nil {
			return err
		}
		return tx.Model(&acceptanceReview{}).Where("project_id = ? AND id = ?", projectID, reviewID).
			Updates(map[string]any{"completed_at": c.At, "completed_by": optional(c.By.ID), "completed_by_name": c.By.Name}).Error
	})
}

// FrozenSummary implements biz.CompletionRepo.
func (s *Store) FrozenSummary(ctx context.Context, projectID, reviewID string) ([]byte, error) {
	var row struct{ Summary []byte }
	err := s.db.WithContext(ctx).Model(&acceptanceReview{}).Select("summary").
		Where("project_id = ? AND id = ?", projectID, reviewID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.NotFound
	}
	return row.Summary, err
}

// FreezeSummary implements biz.CompletionRepo.
func (s *Store) FreezeSummary(ctx context.Context, projectID, reviewID string, summary []byte) ([]byte, error) {
	err := s.db.WithContext(ctx).Model(&acceptanceReview{}).
		Where("project_id = ? AND id = ? AND completed_at IS NOT NULL AND summary IS NULL", projectID, reviewID).
		UpdateColumn("summary", string(summary)).Error
	if err != nil {
		return nil, err
	}
	return s.FrozenSummary(ctx, projectID, reviewID)
}

// Commitments implements biz.CompletionRepo.
func (s *Store) Commitments(ctx context.Context, projectID, reviewID string, offset, limit int) ([]biz.AcceptanceCommitment, int, error) {
	db := s.db.WithContext(ctx)
	// A decision counts when it is the latest of an assignment that holds and
	// was given on the current agreement, as biz.DecisionRecord.Current says.
	query := db.Table("acceptance_conditions c").
		Joins("JOIN acceptance_decisions d ON d.id = c.decision_id").
		Joins("JOIN acceptance_assignments a ON a.id = d.assignment_id AND a.revoked_at IS NULL").
		Joins("JOIN acceptance_reviews r ON r.id = c.review_id").
		Where("c.project_id = ?", projectID).
		Where("NOT EXISTS (SELECT 1 FROM acceptance_decisions n WHERE n.assignment_id = d.assignment_id AND n.id > d.id)").
		Where("d.agreement_revision = (SELECT MAX(revision) FROM acceptance_agreements g WHERE g.review_id = r.id)")
	if reviewID == "" {
		query = query.Where("r.completed_at IS NOT NULL")
	} else {
		query = query.Where("r.id = ?", reviewID)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit > 0 {
		query = query.Offset(offset).Limit(limit)
	}
	var rows []struct {
		ID, Commitment, Owner                                     string
		DueOn                                                     time.Time
		ReviewID, ReviewName, DecisionID, DecisionMaker, AreaName string
		Responsibility                                            biz.Responsibility
		AreaID, SupersededByID                                    *string
	}
	err := query.Select(`c.id, c.commitment, c.owner, c.due_on, r.id AS review_id, r.name AS review_name, d.id AS decision_id,
		d.decision_maker, d.responsibility, d.area_id, d.area_name,
		(SELECT s.id FROM acceptance_decisions s WHERE s.supersedes_prior_id = d.id ORDER BY s.id DESC LIMIT 1) AS superseded_by_id`).
		Order("c.due_on, c.id").Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	commitments := make([]biz.AcceptanceCommitment, len(rows))
	for i, row := range rows {
		commitments[i] = biz.AcceptanceCommitment{
			AcceptanceCondition: biz.AcceptanceCondition{ID: row.ID, Commitment: row.Commitment, Owner: row.Owner, DueOn: row.DueOn},
			ReviewID:            row.ReviewID, ReviewName: row.ReviewName, DecisionID: row.DecisionID, DecisionMaker: row.DecisionMaker,
			Responsibility: row.Responsibility, AreaID: value(row.AreaID), AreaName: row.AreaName,
			SupersededByID: value(row.SupersededByID)}
	}
	return commitments, int(total), nil
}
