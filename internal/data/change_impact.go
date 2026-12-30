package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceChangeImpact struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	WordingRevision                                     int
	Reason                                              string
	Changes                                             []biz.RepositoryChange `gorm:"serializer:json"`
	ProposedBy                                          string
	ProposedAt                                          time.Time
}

type acceptanceCheckRule struct {
	ID, ProjectID, ReviewID string
	EnvironmentID           *string
	EnvironmentName         string
	Criteria                []biz.AuthorizedCheck `gorm:"serializer:json"`
	CreatedBy               string
	CreatedByName           string
	CreatedAt               time.Time
	RevokedBy               *string
	RevokedByName           string
	RevokedAt               *time.Time
}

type acceptanceAutomaticCheck struct {
	ID, RuleID   string
	CriterionIDs []string `gorm:"serializer:json"`
	CreatedAt    time.Time
}

// ChangeImpacts implements biz.ImpactRepo.
func (s *Store) ChangeImpacts(ctx context.Context, projectID, reviewID, userID string) ([]biz.ChangeImpact, error) {
	var rows []acceptanceChangeImpact
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ? AND proposed_by = ?", projectID, reviewID, userID).
		Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	impacts := make([]biz.ChangeImpact, len(rows))
	for i, row := range rows {
		impacts[i] = biz.ChangeImpact{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, RequirementID: row.RequirementID,
			CriterionID: row.CriterionID, WordingRevision: row.WordingRevision, Reason: row.Reason, Changes: row.Changes,
			ProposedBy: biz.UserRef{ID: row.ProposedBy}, ProposedAt: row.ProposedAt}
	}
	return impacts, nil
}

// SaveChangeImpacts implements biz.ImpactRepo.
func (s *Store) SaveChangeImpacts(ctx context.Context, projectID, reviewID string, revision int, impacts []biz.ChangeImpact, risks []biz.AcceptanceRisk) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, projectID, reviewID, revision); err != nil {
			return err
		}
		for _, i := range impacts {
			row := acceptanceChangeImpact{ID: i.ID, ProjectID: i.ProjectID, ReviewID: i.ReviewID, RequirementID: i.RequirementID,
				CriterionID: i.CriterionID, WordingRevision: i.WordingRevision, Reason: i.Reason, Changes: i.Changes,
				ProposedBy: i.ProposedBy.ID, ProposedAt: i.ProposedAt}
			err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "review_id"}, {Name: "criterion_id"}, {Name: "wording_revision"}, {Name: "proposed_by"}},
				DoUpdates: clause.AssignmentColumns([]string{"reason", "changes", "proposed_at"}),
			}).Create(&row).Error
			if err != nil {
				return err
			}
		}
		return saveRisks(tx, risks)
	})
}

// DismissChangeImpact implements biz.ImpactRepo.
func (s *Store) DismissChangeImpact(ctx context.Context, projectID, reviewID, userID, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, projectID, reviewID); err != nil {
			return err
		}
		result := tx.Where("project_id = ? AND review_id = ? AND proposed_by = ? AND id = ?", projectID, reviewID, userID, id).
			Delete(&acceptanceChangeImpact{})
		if result.Error == nil && result.RowsAffected == 0 {
			return biz.NotFound
		}
		return result.Error
	})
}

// CheckRules implements biz.ImpactRepo.
func (s *Store) CheckRules(ctx context.Context, projectID, reviewID string) ([]biz.CheckRule, error) {
	db := s.db.WithContext(ctx)
	var rows []acceptanceCheckRule
	if err := db.Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var checks []acceptanceAutomaticCheck
	if err := db.Where("rule_id IN ?", ids).Order("created_at, id").Find(&checks).Error; err != nil {
		return nil, err
	}
	started := map[string][]biz.AutomaticCheck{}
	for _, c := range checks {
		started[c.RuleID] = append(started[c.RuleID], biz.AutomaticCheck{ID: c.ID, ProjectID: projectID, ReviewID: reviewID,
			RuleID: c.RuleID, CriterionIDs: c.CriterionIDs, CreatedAt: c.CreatedAt})
	}
	rules := make([]biz.CheckRule, len(rows))
	for i, row := range rows {
		rules[i] = biz.CheckRule{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, EnvironmentID: value(row.EnvironmentID),
			EnvironmentName: row.EnvironmentName, Criteria: row.Criteria, CreatedBy: biz.UserRef{ID: row.CreatedBy, Name: row.CreatedByName},
			CreatedAt: row.CreatedAt, Checks: started[row.ID]}
		if row.RevokedAt != nil {
			rules[i].Revocation = &biz.Confirmation{By: biz.UserRef{ID: value(row.RevokedBy), Name: row.RevokedByName}, At: *row.RevokedAt}
		}
	}
	return rules, nil
}

// InsertCheckRule implements biz.ImpactRepo.
func (s *Store) InsertCheckRule(ctx context.Context, r biz.CheckRule, revision int) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, r.ProjectID, r.ReviewID, revision); err != nil {
			return err
		}
		var name string
		err := tx.Table("target_environments").Select("name").Where("project_id = ? AND id = ?", r.ProjectID, r.EnvironmentID).Take(&name).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		return tx.Create(&acceptanceCheckRule{ID: r.ID, ProjectID: r.ProjectID, ReviewID: r.ReviewID, EnvironmentID: &r.EnvironmentID,
			EnvironmentName: name, Criteria: r.Criteria, CreatedBy: r.CreatedBy.ID, CreatedByName: r.CreatedBy.Name, CreatedAt: r.CreatedAt}).Error
	})
}

// RevokeCheckRule implements biz.ImpactRepo.
func (s *Store) RevokeCheckRule(ctx context.Context, projectID, reviewID, id string, by biz.Confirmation) error {
	db := s.db.WithContext(ctx)
	var row acceptanceCheckRule
	err := db.Select("id").Where("project_id = ? AND review_id = ? AND id = ?", projectID, reviewID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.NotFound
	}
	if err != nil {
		return err
	}
	return db.Model(&acceptanceCheckRule{}).Where("id = ? AND revoked_at IS NULL", id).
		Updates(map[string]any{"revoked_by": by.By.ID, "revoked_by_name": by.By.Name, "revoked_at": by.At}).Error
}

// revokeCheckRules ends the rules of a user who leaves a Project.
func revokeCheckRules(tx *gorm.DB, projectID, userID string) error {
	return tx.Model(&acceptanceCheckRule{}).Where("project_id = ? AND created_by = ? AND revoked_at IS NULL", projectID, userID).
		Update("revoked_at", gorm.Expr("now()")).Error
}

// ReserveAutomaticCheck implements biz.ImpactRepo.
func (s *Store) ReserveAutomaticCheck(ctx context.Context, c biz.AutomaticCheck, revision int) (bool, error) {
	var created bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, c.ProjectID, c.ReviewID, revision); err != nil {
			return err
		}
		// The share of the rule makes a revocation wait for the reservation.
		var rule acceptanceCheckRule
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").
			Where("project_id = ? AND id = ? AND revoked_at IS NULL", c.ProjectID, c.RuleID).Take(&rule).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.ErrCheckRuleRevoked
		}
		if err != nil {
			return err
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&acceptanceAutomaticCheck{ID: c.ID, RuleID: c.RuleID, CriterionIDs: c.CriterionIDs, CreatedAt: c.CreatedAt})
		created = result.RowsAffected == 1
		return result.Error
	})
	return created, err
}

// ReleaseAutomaticCheck implements biz.ImpactRepo.
func (s *Store) ReleaseAutomaticCheck(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&acceptanceAutomaticCheck{}).Error
}
