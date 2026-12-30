package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceFocus struct {
	ThreadID, ProjectID, ReviewID string
	AreaID                        *string
	AreaName, TestingFocus        string
	Checks                        []authorizedCheck `gorm:"serializer:json"`
	UpdatedAt                     time.Time
}

// authorizedCheck is a biz.AuthorizedCheck.
type authorizedCheck struct {
	CriterionID     string `json:"criterion_id"`
	WordingRevision int    `json:"wording_revision"`
}

func (acceptanceFocus) TableName() string { return "chat_acceptance_focus" }

type acceptanceCoverage struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	WordingRevision                                     int
	Coverage                                            biz.Coverage
	Assets                                              []string `gorm:"serializer:json"`
	Note                                                string
	ProposedBy                                          *string
	ProposedByName                                      string
	ProposedAt                                          time.Time
	ConfirmedBy                                         *string
	ConfirmedByName                                     string
	ConfirmedAt                                         *time.Time
}

func (acceptanceCoverage) TableName() string { return "acceptance_coverage" }

func (c acceptanceCoverage) entity() biz.CoverageEntry {
	e := biz.CoverageEntry{ID: c.ID, ProjectID: c.ProjectID, ReviewID: c.ReviewID, RequirementID: c.RequirementID, CriterionID: c.CriterionID,
		WordingRevision: c.WordingRevision, Coverage: c.Coverage, Assets: c.Assets, Note: c.Note,
		ProposedBy: biz.UserRef{ID: value(c.ProposedBy), Name: c.ProposedByName}, ProposedAt: c.ProposedAt}
	if c.ConfirmedAt != nil {
		e.Confirmation = &biz.Confirmation{By: biz.UserRef{ID: value(c.ConfirmedBy), Name: c.ConfirmedByName}, At: *c.ConfirmedAt}
	}
	return e
}

type acceptanceRisk struct {
	ID, ProjectID, ReviewID string
	Description, Reason     string
	ProposedBy              string
	ProposedAt              time.Time
}

// AcceptanceFocus implements biz.AssistanceRepo.
func (s *Store) AcceptanceFocus(ctx context.Context, threadID string) (biz.AcceptanceFocus, error) {
	var row acceptanceFocus
	err := s.db.WithContext(ctx).Where("thread_id = ?", threadID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.AcceptanceFocus{}, biz.NotFound
	}
	var checks []biz.AuthorizedCheck
	for _, c := range row.Checks {
		checks = append(checks, biz.AuthorizedCheck(c))
	}
	return biz.AcceptanceFocus{Checks: checks, ThreadID: row.ThreadID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, AreaID: value(row.AreaID),
		AreaName: row.AreaName, TestingFocus: row.TestingFocus, UpdatedAt: row.UpdatedAt}, err
}

// SaveAcceptanceFocus implements biz.AssistanceRepo.
func (s *Store) SaveAcceptanceFocus(ctx context.Context, f biz.AcceptanceFocus) error {
	checks := make([]authorizedCheck, len(f.Checks))
	for i, c := range f.Checks {
		checks[i] = authorizedCheck(c)
	}
	row := acceptanceFocus{Checks: checks, ThreadID: f.ThreadID, ProjectID: f.ProjectID, ReviewID: f.ReviewID, AreaID: optional(f.AreaID),
		AreaName: f.AreaName, TestingFocus: f.TestingFocus, UpdatedAt: f.UpdatedAt}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "thread_id"}}, UpdateAll: true}).Create(&row).Error
}

// DeleteAcceptanceFocus implements biz.AssistanceRepo.
func (s *Store) DeleteAcceptanceFocus(ctx context.Context, threadID string) error {
	return s.db.WithContext(ctx).Where("thread_id = ?", threadID).Delete(&acceptanceFocus{}).Error
}

// CoverageEntries implements biz.AssistanceRepo.
func (s *Store) CoverageEntries(ctx context.Context, projectID, reviewID, userID string) ([]biz.CoverageEntry, error) {
	var rows []acceptanceCoverage
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ? AND (confirmed_at IS NOT NULL OR proposed_by = ?)", projectID, reviewID, userID).
		Order("id").Find(&rows).Error
	entries := make([]biz.CoverageEntry, len(rows))
	for i, row := range rows {
		entries[i] = row.entity()
	}
	return entries, err
}

// AcceptanceRisks implements biz.AssistanceRepo.
func (s *Store) AcceptanceRisks(ctx context.Context, projectID, reviewID, userID string) ([]biz.AcceptanceRisk, error) {
	var rows []acceptanceRisk
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ? AND proposed_by = ?", projectID, reviewID, userID).Order("id").Find(&rows).Error
	risks := make([]biz.AcceptanceRisk, len(rows))
	for i, row := range rows {
		risks[i] = biz.AcceptanceRisk{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, Description: row.Description, Reason: row.Reason,
			ProposedBy: biz.UserRef{ID: row.ProposedBy}, ProposedAt: row.ProposedAt}
	}
	return risks, err
}

// ProposeCoverage implements biz.AssistanceRepo.
func (s *Store) ProposeCoverage(ctx context.Context, entries []biz.CoverageEntry, risks []biz.AcceptanceRisk) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// One call of the agent is about one review.
		var projectID, reviewID string
		if len(entries) > 0 {
			projectID, reviewID = entries[0].ProjectID, entries[0].ReviewID
		} else {
			projectID, reviewID = risks[0].ProjectID, risks[0].ReviewID
		}
		if err := holdOpenReview(tx, projectID, reviewID); err != nil {
			return err
		}
		for _, e := range entries {
			row := acceptanceCoverage{ID: e.ID, ProjectID: e.ProjectID, ReviewID: e.ReviewID, RequirementID: e.RequirementID, CriterionID: e.CriterionID,
				WordingRevision: e.WordingRevision, Coverage: e.Coverage, Assets: e.Assets, Note: e.Note,
				ProposedBy: optional(e.ProposedBy.ID), ProposedByName: e.ProposedBy.Name, ProposedAt: e.ProposedAt}
			// The new ID keeps a confirmation from taking what its user has not seen.
			err := tx.Clauses(clause.OnConflict{
				Columns:     []clause.Column{{Name: "review_id"}, {Name: "criterion_id"}, {Name: "wording_revision"}, {Name: "proposed_by"}},
				TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "confirmed_at IS NULL"}}},
				DoUpdates:   clause.AssignmentColumns([]string{"id", "coverage", "assets", "note", "proposed_at"}),
			}).Create(&row).Error
			if err != nil {
				return err
			}
		}
		return saveRisks(tx, risks)
	})
}

// saveRisks stores risks, each replacing the reason of the same one.
func saveRisks(tx *gorm.DB, risks []biz.AcceptanceRisk) error {
	for _, r := range risks {
		row := acceptanceRisk{ID: r.ID, ProjectID: r.ProjectID, ReviewID: r.ReviewID, Description: r.Description, Reason: r.Reason,
			ProposedBy: r.ProposedBy.ID, ProposedAt: r.ProposedAt}
		err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "review_id"}, {Name: "proposed_by"}, {Name: "description"}},
			DoUpdates: clause.AssignmentColumns([]string{"reason"}),
		}).Create(&row).Error
		if err != nil {
			return err
		}
	}
	return nil
}

// ConfirmCoverage implements biz.AssistanceRepo.
func (s *Store) ConfirmCoverage(ctx context.Context, proposals []biz.CoverageEntry, by biz.Confirmation) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// This also keeps two confirmations of a criterion apart.
		if err := holdOpenReview(tx, proposals[0].ProjectID, proposals[0].ReviewID); err != nil {
			return err
		}
		for _, p := range proposals {
			err := tx.Where("review_id = ? AND criterion_id = ? AND wording_revision = ? AND confirmed_at IS NOT NULL",
				p.ReviewID, p.CriterionID, p.WordingRevision).Delete(&acceptanceCoverage{}).Error
			if err != nil {
				return err
			}
			result := tx.Model(&acceptanceCoverage{}).Where("id = ? AND confirmed_at IS NULL", p.ID).
				Updates(map[string]any{"confirmed_by": by.By.ID, "confirmed_by_name": by.By.Name, "confirmed_at": by.At})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return biz.CoverageOutdated
			}
		}
		return nil
	})
}

// DismissProposal implements biz.AssistanceRepo.
func (s *Store) DismissProposal(ctx context.Context, projectID, reviewID, userID, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, projectID, reviewID); err != nil {
			return err
		}
		mine := "project_id = ? AND review_id = ? AND proposed_by = ? AND id = ?"
		result := tx.Where(mine+" AND confirmed_at IS NULL", projectID, reviewID, userID, id).Delete(&acceptanceCoverage{})
		if result.Error != nil || result.RowsAffected > 0 {
			return result.Error
		}
		result = tx.Where(mine, projectID, reviewID, userID, id).Delete(&acceptanceRisk{})
		if result.Error == nil && result.RowsAffected == 0 {
			return biz.NotFound
		}
		return result.Error
	})
}
