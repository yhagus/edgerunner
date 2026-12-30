package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type acceptanceReview struct {
	ID, ProjectID, Name, ReleaseVersion, Phase, DeliverySequence string
	DeliveryOrder                                                int
	Draft                                                        acceptanceScope `gorm:"serializer:json"`
	CreatedAt, UpdatedAt                                         time.Time
	Version                                                      int
	FollowUpOf                                                   *string
	CompletedAt                                                  *time.Time
	CompletedBy, CompletedByName                                 *string
}

type acceptanceAgreement struct {
	ProjectID, ReviewID string
	Revision            int
	Scope               acceptanceScope `gorm:"serializer:json"`
	ConfirmedBy         *string
	ConfirmedByName     string
	ConfirmedAt         time.Time
}

func newAcceptanceAgreement(projectID, reviewID string, a biz.AcceptanceAgreement) *acceptanceAgreement {
	return &acceptanceAgreement{ProjectID: projectID, ReviewID: reviewID, Revision: a.Revision, Scope: newAcceptanceScope(a.Scope),
		ConfirmedBy: optional(a.ConfirmedBy.ID), ConfirmedByName: a.ConfirmedBy.Name, ConfirmedAt: a.ConfirmedAt}
}

func (row acceptanceAgreement) entity() biz.AcceptanceAgreement {
	scope := row.Scope.entity()
	// Agreements confirmed before wording revisions were stored have none.
	for _, q := range scope.Requirements {
		for i := range q.Criteria {
			q.Criteria[i].WordingRevision = max(q.Criteria[i].WordingRevision, 1)
		}
	}
	return biz.AcceptanceAgreement{Revision: row.Revision, Scope: scope,
		ConfirmedBy: biz.UserRef{ID: value(row.ConfirmedBy), Name: row.ConfirmedByName}, ConfirmedAt: row.ConfirmedAt}
}

// acceptanceScope is the stored form of biz.AcceptanceScope.
type acceptanceScope struct {
	Requirements []scopeRequirement `json:"requirements"`
	Exclusions   []scopeExclusion   `json:"exclusions"`
}

type scopeRequirement struct {
	RequirementID string                `json:"requirement_id"`
	AreaID        string                `json:"business_area_id"`
	AreaName      string                `json:"business_area_name"`
	Reference     string                `json:"reference"`
	Title         string                `json:"title"`
	Description   string                `json:"description"`
	Priority      biz.BusinessPriority  `json:"priority"`
	Criteria      []acceptanceCriterion `json:"criteria"`
	Source        string                `json:"source,omitempty"`
	Basis         biz.SuggestionBasis   `json:"basis,omitempty"`
}

type scopeExclusion struct {
	RequirementID string `json:"requirement_id"`
	Reference     string `json:"reference"`
	Description   string `json:"description"`
}

func newScopeRequirement(q biz.ScopeRequirement) scopeRequirement {
	criteria := make([]acceptanceCriterion, len(q.Criteria))
	for i, c := range q.Criteria {
		criteria[i] = acceptanceCriterion(c)
	}
	return scopeRequirement{RequirementID: q.RequirementID, AreaID: q.AreaID, AreaName: q.AreaName,
		Reference: q.Reference, Title: q.Title, Description: q.Description, Priority: q.Priority, Criteria: criteria,
		Source: q.Source, Basis: q.Basis}
}

func (q scopeRequirement) entity() biz.ScopeRequirement {
	criteria := make([]biz.AcceptanceCriterion, len(q.Criteria))
	for i, c := range q.Criteria {
		criteria[i] = biz.AcceptanceCriterion(c)
	}
	return biz.ScopeRequirement{RequirementID: q.RequirementID, AreaID: q.AreaID, AreaName: q.AreaName,
		Reference: q.Reference, Title: q.Title, Description: q.Description, Priority: q.Priority, Criteria: criteria,
		Source: q.Source, Basis: q.Basis}
}

func newAcceptanceScope(s biz.AcceptanceScope) acceptanceScope {
	// Empty, not null: the list counts the requirements in SQL.
	stored := acceptanceScope{Requirements: make([]scopeRequirement, len(s.Requirements)), Exclusions: make([]scopeExclusion, len(s.Exclusions))}
	for i, q := range s.Requirements {
		stored.Requirements[i] = newScopeRequirement(q)
	}
	for i, e := range s.Exclusions {
		stored.Exclusions[i] = scopeExclusion(e)
	}
	return stored
}

func (stored acceptanceScope) entity() biz.AcceptanceScope {
	s := biz.AcceptanceScope{Requirements: make([]biz.ScopeRequirement, len(stored.Requirements)), Exclusions: make([]biz.ScopeExclusion, len(stored.Exclusions))}
	for i, q := range stored.Requirements {
		s.Requirements[i] = q.entity()
	}
	for i, e := range stored.Exclusions {
		s.Exclusions[i] = biz.ScopeExclusion(e)
	}
	return s
}

func newAcceptanceReview(r biz.AcceptanceReview) acceptanceReview {
	return acceptanceReview{ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, ReleaseVersion: r.ReleaseVersion, Phase: r.Phase,
		DeliverySequence: r.Sequence, DeliveryOrder: r.Order, Draft: newAcceptanceScope(r.Scope),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version, FollowUpOf: optional(r.FollowUpOf)}
}

func (row acceptanceReview) delivery() biz.Delivery {
	return biz.Delivery{Name: row.Name, ReleaseVersion: row.ReleaseVersion, Phase: row.Phase, Sequence: row.DeliverySequence, Order: row.DeliveryOrder}
}

// AcceptanceReviews implements biz.AcceptanceReviewRepo.
func (s *Store) AcceptanceReviews(ctx context.Context, projectID string, offset, limit int) ([]biz.AcceptanceReviewSummary, int, error) {
	db := s.db.WithContext(ctx)
	var total int64
	if err := db.Model(&acceptanceReview{}).Where("project_id = ?", projectID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []struct {
		// Row is exported because gorm skips unexported fields.
		Row          acceptanceReview `gorm:"embedded"`
		Requirements int
		ConfirmedAt  *time.Time
	}
	err := db.Raw(`SELECT r.id, r.project_id, r.name, r.release_version, r.phase, r.delivery_sequence, r.delivery_order, r.created_at, r.updated_at, r.follow_up_of, r.completed_at,
			jsonb_array_length(COALESCE(latest.scope, r.draft)->'requirements') AS requirements, original.confirmed_at
		FROM acceptance_reviews r
		LEFT JOIN acceptance_agreements original ON original.review_id = r.id AND original.revision = 1
		LEFT JOIN LATERAL (SELECT scope FROM acceptance_agreements WHERE review_id = r.id ORDER BY revision DESC LIMIT 1) latest ON true
		WHERE r.project_id = ?
		ORDER BY LOWER(r.delivery_sequence), r.delivery_order, r.id
		LIMIT ? OFFSET ?`, projectID, limit, offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	reviews := make([]biz.AcceptanceReviewSummary, len(rows))
	for i, row := range rows {
		reviews[i] = biz.AcceptanceReviewSummary{ID: row.Row.ID, ProjectID: row.Row.ProjectID, Delivery: row.Row.delivery(),
			Requirements: row.Requirements, CreatedAt: row.Row.CreatedAt, UpdatedAt: row.Row.UpdatedAt}
		if row.ConfirmedAt != nil {
			reviews[i].ConfirmedAt = *row.ConfirmedAt
		}
		if row.Row.CompletedAt != nil {
			reviews[i].CompletedAt = *row.Row.CompletedAt
		}
		reviews[i].FollowUpOf = value(row.Row.FollowUpOf)
	}
	return reviews, int(total), nil
}

// AcceptanceReview implements biz.AcceptanceReviewRepo.
func (s *Store) AcceptanceReview(ctx context.Context, projectID, id string) (biz.AcceptanceReview, error) {
	db := s.db.WithContext(ctx)
	var row acceptanceReview
	err := db.Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.AcceptanceReview{}, biz.NotFound
	}
	if err != nil {
		return biz.AcceptanceReview{}, err
	}
	var agreements []acceptanceAgreement
	if err := db.Where("project_id = ? AND review_id = ?", projectID, id).Order("revision").Find(&agreements).Error; err != nil {
		return biz.AcceptanceReview{}, err
	}
	r := biz.AcceptanceReview{ID: row.ID, ProjectID: row.ProjectID, Delivery: row.delivery(), Scope: row.Draft.entity(),
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version, FollowUpOf: value(row.FollowUpOf)}
	if row.CompletedAt != nil {
		r.Completion = &biz.Completion{By: biz.UserRef{ID: value(row.CompletedBy), Name: value(row.CompletedByName)}, At: *row.CompletedAt}
	}
	if len(agreements) > 0 {
		original, latest := agreements[0].entity(), agreements[len(agreements)-1]
		r.Original, r.Scope, r.Revision = &original, latest.entity().Scope, latest.Revision
	}
	return r, nil
}

// AcceptanceAgreements implements biz.AcceptanceReviewRepo.
func (s *Store) AcceptanceAgreements(ctx context.Context, projectID, reviewID string) ([]biz.AcceptanceAgreement, error) {
	var rows []acceptanceAgreement
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("revision").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	agreements := make([]biz.AcceptanceAgreement, len(rows))
	for i, row := range rows {
		agreements[i] = row.entity()
	}
	return agreements, nil
}

// InsertAcceptanceReview implements biz.AcceptanceReviewRepo.
func (s *Store) InsertAcceptanceReview(ctx context.Context, r biz.AcceptanceReview) error {
	row := newAcceptanceReview(r)
	err := s.db.WithContext(ctx).Create(&row).Error
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return biz.NotFound // The Project is gone.
	}
	return err
}

// UpdateDraftReview implements biz.AcceptanceReviewRepo.
func (s *Store) UpdateDraftReview(ctx context.Context, r biz.AcceptanceReview) (bool, error) {
	return updateReview(s.db.WithContext(ctx), r, "name", "release_version", "phase", "delivery_sequence", "delivery_order", "draft")
}

// ConfirmAcceptanceReview implements biz.AcceptanceReviewRepo.
func (s *Store) ConfirmAcceptanceReview(ctx context.Context, r biz.AcceptanceReview, a biz.AcceptanceAgreement) (bool, error) {
	var saved bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Moving the version on holds the row, so that no change to the draft
		// lands beside the agreement.
		var err error
		if saved, err = updateReview(tx, r); err != nil || !saved {
			return err
		}
		return tx.Create(newAcceptanceAgreement(r.ProjectID, r.ID, a)).Error
	})
	return saved && err == nil, err
}

// updateReview stores the named columns of r, its update time and the next
// version, unless the review is not at the version of r any more.
func updateReview(db *gorm.DB, r biz.AcceptanceReview, columns ...string) (bool, error) {
	known := r.Version
	r.Version++
	row := newAcceptanceReview(r)
	result := db.Model(&acceptanceReview{}).Where("project_id = ? AND id = ? AND version = ?", r.ProjectID, r.ID, known).
		Select("updated_at", append([]string{"version"}, columns...)).Updates(&row)
	return result.RowsAffected == 1, result.Error
}
