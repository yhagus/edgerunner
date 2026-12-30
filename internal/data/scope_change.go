package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type acceptanceScopeChange struct {
	ID, ProjectID, ReviewID  string
	BaseRevision             int
	Status                   biz.ScopeChangeStatus
	Reason, Representative   string
	ResponsiblePeople        []string `gorm:"serializer:json"`
	RaisedOn                 time.Time
	Differences              []scopeDifference `gorm:"serializer:json"`
	SupersedesID, ProposedBy *string
	ProposedByName           string
	CreatedAt                time.Time
	Evidence                 *string
	DecidedOn                *time.Time
	RecordedBy               *string
	RecordedByName           *string
	RecordedAt               *time.Time
	Revision                 *int
}

type scopeDifference struct {
	Before *scopeRequirement `json:"before"`
	After  *scopeRequirement `json:"after"`
}

func newScopeChange(c biz.ScopeChange) acceptanceScopeChange {
	row := acceptanceScopeChange{ID: c.ID, ProjectID: c.ProjectID, ReviewID: c.ReviewID, BaseRevision: c.BaseRevision,
		Status: c.Status, Reason: c.Reason, Representative: c.Representative, ResponsiblePeople: c.ResponsiblePeople,
		RaisedOn: c.RaisedOn, SupersedesID: optional(c.SupersedesID), ProposedBy: optional(c.ProposedBy.ID),
		ProposedByName: c.ProposedBy.Name, CreatedAt: c.CreatedAt}
	for _, d := range c.Differences {
		var stored scopeDifference
		if d.Before != nil {
			stored.Before = new(newScopeRequirement(*d.Before))
		}
		if d.After != nil {
			stored.After = new(newScopeRequirement(*d.After))
		}
		row.Differences = append(row.Differences, stored)
	}
	return row
}

func (row acceptanceScopeChange) entity() biz.ScopeChange {
	c := biz.ScopeChange{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, BaseRevision: row.BaseRevision,
		Status: row.Status, Reason: row.Reason, Representative: row.Representative, ResponsiblePeople: row.ResponsiblePeople,
		RaisedOn: row.RaisedOn, SupersedesID: value(row.SupersedesID),
		ProposedBy: biz.UserRef{ID: value(row.ProposedBy), Name: row.ProposedByName}, CreatedAt: row.CreatedAt}
	for _, stored := range row.Differences {
		var d biz.ScopeDifference
		if stored.Before != nil {
			d.Before = new(stored.Before.entity())
		}
		if stored.After != nil {
			d.After = new(stored.After.entity())
		}
		c.Differences = append(c.Differences, d)
	}
	if row.RecordedAt != nil {
		c.Decision = &biz.ScopeDecision{Evidence: value(row.Evidence), DecidedOn: *row.DecidedOn,
			RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: value(row.RecordedByName)}, RecordedAt: *row.RecordedAt}
		if row.Revision != nil {
			c.Decision.Revision = *row.Revision
		}
	}
	return c
}

// ScopeChanges implements biz.AcceptanceReviewRepo.
func (s *Store) ScopeChanges(ctx context.Context, projectID, reviewID string) ([]biz.ScopeChange, error) {
	var rows []acceptanceScopeChange
	// IDs are UUIDv7, so they are in the order of creation.
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	changes := make([]biz.ScopeChange, len(rows))
	for i, row := range rows {
		changes[i] = row.entity()
	}
	return changes, nil
}

// ScopeChange implements biz.AcceptanceReviewRepo.
func (s *Store) ScopeChange(ctx context.Context, projectID, reviewID, id string) (biz.ScopeChange, error) {
	var row acceptanceScopeChange
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ? AND id = ?", projectID, reviewID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.ScopeChange{}, biz.NotFound
	}
	if err != nil {
		return biz.ScopeChange{}, err
	}
	return row.entity(), nil
}

// InsertScopeChange implements biz.AcceptanceReviewRepo.
func (s *Store) InsertScopeChange(ctx context.Context, c biz.ScopeChange) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, c.ProjectID, c.ReviewID); err != nil {
			return err
		}
		if c.SupersedesID != "" {
			if err := leavePending(tx, c.ProjectID, c.ReviewID, c.SupersedesID, map[string]any{"status": biz.ScopeChangeSuperseded}); err != nil {
				return err
			}
		}
		row := newScopeChange(c)
		return tx.Create(&row).Error
	})
}

// DecideScopeChange implements biz.AcceptanceReviewRepo.
func (s *Store) DecideScopeChange(ctx context.Context, c biz.ScopeChange, a *biz.AcceptanceAgreement) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, c.ProjectID, c.ReviewID); err != nil {
			return err
		}
		d := c.Decision
		columns := map[string]any{"status": c.Status, "evidence": d.Evidence, "decided_on": d.DecidedOn,
			"recorded_by": optional(d.RecordedBy.ID), "recorded_by_name": d.RecordedBy.Name, "recorded_at": d.RecordedAt}
		if a != nil {
			// The key on review and revision lets one change make a revision.
			// Lock the change first, so that a repeated approval is told it is
			// decided rather than outdated.
			if err := leavePending(tx, c.ProjectID, c.ReviewID, c.ID, map[string]any{"status": c.Status}); err != nil {
				return err
			}
			err := tx.Create(newAcceptanceAgreement(c.ProjectID, c.ReviewID, *a)).Error
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return biz.ScopeChangeOutdated
			}
			if err != nil {
				return err
			}
			columns["revision"] = a.Revision
			return tx.Model(&acceptanceScopeChange{}).Where("project_id = ? AND id = ?", c.ProjectID, c.ID).Updates(columns).Error
		}
		return leavePending(tx, c.ProjectID, c.ReviewID, c.ID, columns)
	})
}

// leavePending updates a pending Scope Change, or returns ScopeChangeDecided
// when it is not pending.
func leavePending(db *gorm.DB, projectID, reviewID, id string, columns map[string]any) error {
	result := db.Model(&acceptanceScopeChange{}).
		Where("project_id = ? AND review_id = ? AND id = ? AND status = ?", projectID, reviewID, id, biz.ScopeChangePending).
		Updates(columns)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.ScopeChangeDecided
	}
	return nil
}
