package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceAssignment struct {
	ID, ProjectID, ReviewID, Participant string
	Responsibility                       biz.Responsibility
	AreaID                               *string
	AreaName                             string
	AssignedBy                           *string
	AssignedByName                       string
	AssignedAt                           time.Time
	RevokedBy, RevokedByName             *string
	RevokedAt                            *time.Time
}

type acceptanceDecision struct {
	ID, ProjectID, ReviewID, AssignmentID, DecisionMaker string
	Responsibility                                       biz.Responsibility
	AreaID                                               *string
	AreaName                                             string
	AgreementRevision                                    int
	Outcome                                              biz.DecisionOutcome
	DecidedOn                                            time.Time
	Evidence                                             string
	SupersedesID, SupersedesPriorID, RecordedBy          *string
	Reason                                               string
	RecordedByName                                       string
	RecordedAt                                           time.Time
}

type acceptanceCondition struct {
	ID, ProjectID, ReviewID, DecisionID string
	Position                            int
	Commitment, Owner                   string
	DueOn                               time.Time
}

// Assignments implements biz.DecisionRepo.
func (s *Store) Assignments(ctx context.Context, projectID, reviewID string) ([]biz.ResponsibilityAssignment, error) {
	var rows []acceptanceAssignment
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	assignments := make([]biz.ResponsibilityAssignment, len(rows))
	for i, row := range rows {
		assignments[i] = biz.ResponsibilityAssignment{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID,
			Participant: row.Participant, Responsibility: row.Responsibility, AreaID: value(row.AreaID), AreaName: row.AreaName,
			AssignedBy: biz.UserRef{ID: value(row.AssignedBy), Name: row.AssignedByName}, AssignedAt: row.AssignedAt}
		if row.RevokedAt != nil {
			assignments[i].Revocation = &biz.Revocation{By: biz.UserRef{ID: value(row.RevokedBy), Name: value(row.RevokedByName)},
				At: *row.RevokedAt}
		}
	}
	return assignments, nil
}

// InsertAssignment implements biz.DecisionRepo.
func (s *Store) InsertAssignment(ctx context.Context, a biz.ResponsibilityAssignment) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, a.ProjectID, a.ReviewID); err != nil {
			return err
		}
		return tx.Create(&acceptanceAssignment{ID: a.ID, ProjectID: a.ProjectID, ReviewID: a.ReviewID,
			Participant: a.Participant, Responsibility: a.Responsibility, AreaID: optional(a.AreaID), AreaName: a.AreaName,
			AssignedBy: optional(a.AssignedBy.ID), AssignedByName: a.AssignedBy.Name, AssignedAt: a.AssignedAt}).Error
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return biz.ResponsibilityAssigned
	}
	return err
}

// RevokeAssignment implements biz.DecisionRepo.
func (s *Store) RevokeAssignment(ctx context.Context, projectID, reviewID, id string, by biz.Revocation) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, projectID, reviewID); err != nil {
			return err
		}
		result := tx.Model(&acceptanceAssignment{}).
			Where("project_id = ? AND review_id = ? AND id = ? AND revoked_at IS NULL", projectID, reviewID, id).
			Updates(map[string]any{"revoked_by": optional(by.By.ID), "revoked_by_name": by.By.Name, "revoked_at": by.At})
		if result.Error == nil && result.RowsAffected == 0 {
			return biz.NotFound
		}
		return result.Error
	})
}

// AcceptanceDecisions implements biz.DecisionRepo.
func (s *Store) AcceptanceDecisions(ctx context.Context, projectID, reviewID string) ([]biz.AcceptanceDecision, error) {
	db := s.db.WithContext(ctx)
	var rows []acceptanceDecision
	if err := db.Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	// Read after the decisions, so that each of them has all its conditions.
	var conditionRows []acceptanceCondition
	err := db.Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("decision_id, position").Find(&conditionRows).Error
	if err != nil {
		return nil, err
	}
	conditions := map[string][]biz.AcceptanceCondition{}
	for _, c := range conditionRows {
		conditions[c.DecisionID] = append(conditions[c.DecisionID],
			biz.AcceptanceCondition{ID: c.ID, Commitment: c.Commitment, Owner: c.Owner, DueOn: c.DueOn})
	}
	decisions := make([]biz.AcceptanceDecision, len(rows))
	for i, row := range rows {
		decisions[i] = biz.AcceptanceDecision{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID,
			AssignmentID: row.AssignmentID, DecisionMaker: row.DecisionMaker, Responsibility: row.Responsibility,
			AreaID: value(row.AreaID), AreaName: row.AreaName, AgreementRevision: row.AgreementRevision, Outcome: row.Outcome,
			DecidedOn: row.DecidedOn, Evidence: row.Evidence, Conditions: conditions[row.ID], SupersedesID: value(row.SupersedesID),
			SupersedesPriorID: value(row.SupersedesPriorID), Reason: row.Reason,
			RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName}, RecordedAt: row.RecordedAt}
	}
	return decisions, nil
}

// InsertAcceptanceDecision implements biz.DecisionRepo.
func (s *Store) InsertAcceptanceDecision(ctx context.Context, d biz.AcceptanceDecision) (biz.AcceptanceDecision, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The lock on the review also makes decisions line up, so that each
		// supersedes the one before it.
		err := holdAgreement(tx, d.ProjectID, d.ReviewID, d.AgreementRevision)
		if errors.Is(err, biz.VerificationOutdated) {
			return biz.DecisionOutdated
		}
		if err != nil {
			return err
		}
		var assignment acceptanceAssignment
		err = tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").
			Where("project_id = ? AND review_id = ? AND id = ? AND revoked_at IS NULL", d.ProjectID, d.ReviewID, d.AssignmentID).
			Take(&assignment).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.NotFound
		}
		if err != nil {
			return err
		}
		var previous []string
		err = tx.Model(&acceptanceDecision{}).Where("assignment_id = ?", d.AssignmentID).Order("id DESC").Limit(1).
			Pluck("id", &previous).Error
		if err != nil {
			return err
		}
		if len(previous) > 0 {
			d.SupersedesID = previous[0]
		}
		err = tx.Create(&acceptanceDecision{ID: d.ID, ProjectID: d.ProjectID, ReviewID: d.ReviewID, AssignmentID: d.AssignmentID,
			DecisionMaker: d.DecisionMaker, Responsibility: d.Responsibility, AreaID: optional(d.AreaID), AreaName: d.AreaName,
			AgreementRevision: d.AgreementRevision, Outcome: d.Outcome, DecidedOn: d.DecidedOn, Evidence: d.Evidence,
			SupersedesID: optional(d.SupersedesID), SupersedesPriorID: optional(d.SupersedesPriorID), Reason: d.Reason, RecordedBy: optional(d.RecordedBy.ID), RecordedByName: d.RecordedBy.Name,
			RecordedAt: d.RecordedAt}).Error
		if err != nil || len(d.Conditions) == 0 {
			return err
		}
		rows := make([]acceptanceCondition, len(d.Conditions))
		for i, c := range d.Conditions {
			rows[i] = acceptanceCondition{ID: c.ID, ProjectID: d.ProjectID, ReviewID: d.ReviewID, DecisionID: d.ID, Position: i,
				Commitment: c.Commitment, Owner: c.Owner, DueOn: c.DueOn}
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return biz.AcceptanceDecision{}, err
	}
	return d, nil
}
