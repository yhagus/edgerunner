package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type businessArea struct {
	ID, ProjectID, Name  string
	CreatedAt, UpdatedAt time.Time
}

func (row businessArea) entity() biz.BusinessArea {
	return biz.BusinessArea{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
}

type businessRequirement struct {
	ID, ProjectID, BusinessAreaID string
	Reference, Title, Description string
	Priority                      biz.BusinessPriority
	Criteria                      []acceptanceCriterion `gorm:"serializer:json"`
	Source                        string
	Basis                         biz.SuggestionBasis
	CreatedAt, UpdatedAt          time.Time
	Version                       int
}

type acceptanceCriterion struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Mandatory bool   `json:"mandatory"`
	// WordingRevision is stored in an Agreed Scope only.
	WordingRevision int `json:"wording_revision,omitempty"`
}

func newBusinessRequirement(r biz.BusinessRequirement) businessRequirement {
	row := businessRequirement{ID: r.ID, ProjectID: r.ProjectID, BusinessAreaID: r.Area.ID, Reference: r.Reference, Title: r.Title,
		Description: r.Description, Priority: r.Priority, Criteria: make([]acceptanceCriterion, len(r.Criteria)),
		Source: r.Source, Basis: r.Basis, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version}
	for i, c := range r.Criteria {
		row.Criteria[i] = acceptanceCriterion(c)
	}
	return row
}

// businessRequirementInArea is a requirement read with the name of its area.
type businessRequirementInArea struct {
	// Row is exported because gorm skips unexported fields.
	Row      businessRequirement `gorm:"embedded"`
	AreaName string
}

func (read businessRequirementInArea) entity() biz.BusinessRequirement {
	row := read.Row
	r := biz.BusinessRequirement{ID: row.ID, ProjectID: row.ProjectID,
		Area:      biz.BusinessArea{ID: row.BusinessAreaID, ProjectID: row.ProjectID, Name: read.AreaName},
		Reference: row.Reference, Title: row.Title, Description: row.Description, Priority: row.Priority,
		Criteria: make([]biz.AcceptanceCriterion, len(row.Criteria)), Source: row.Source, Basis: row.Basis, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version}
	for i, c := range row.Criteria {
		r.Criteria[i] = biz.AcceptanceCriterion(c)
	}
	return r
}

// BusinessAreas implements biz.BusinessRequirementRepo.
func (s *Store) BusinessAreas(ctx context.Context, projectID string) ([]biz.BusinessArea, error) {
	var rows []businessArea
	if err := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("LOWER(name), id").Find(&rows).Error; err != nil {
		return nil, err
	}
	areas := make([]biz.BusinessArea, len(rows))
	for i, row := range rows {
		areas[i] = row.entity()
	}
	return areas, nil
}

// BusinessArea implements biz.BusinessRequirementRepo.
func (s *Store) BusinessArea(ctx context.Context, projectID, id string) (biz.BusinessArea, error) {
	var row businessArea
	err := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.BusinessArea{}, biz.NotFound
	}
	if err != nil {
		return biz.BusinessArea{}, err
	}
	return row.entity(), nil
}

// InsertBusinessArea implements biz.BusinessRequirementRepo.
func (s *Store) InsertBusinessArea(ctx context.Context, a biz.BusinessArea) error {
	row := businessArea{ID: a.ID, ProjectID: a.ProjectID, Name: a.Name, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
	return businessAreaError(s.db.WithContext(ctx).Create(&row).Error)
}

// RenameBusinessArea implements biz.BusinessRequirementRepo.
func (s *Store) RenameBusinessArea(ctx context.Context, a biz.BusinessArea) error {
	result := s.db.WithContext(ctx).Model(&businessArea{}).Where("project_id = ? AND id = ?", a.ProjectID, a.ID).
		Updates(map[string]any{"name": a.Name, "updated_at": a.UpdatedAt})
	if result.Error != nil {
		return businessAreaError(result.Error)
	}
	return deleted(result) // NotFound when no row matched.
}

func businessAreaError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.BusinessAreaNameTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound // The Project is gone.
	}
	return err
}

// requirements selects the requirements of a Project with their area names.
func (s *Store) requirements(ctx context.Context, projectID string) *gorm.DB {
	return s.db.WithContext(ctx).Table("business_requirements r").
		Joins("JOIN business_areas a ON a.id = r.business_area_id").Where("r.project_id = ?", projectID)
}

// BusinessRequirements implements biz.BusinessRequirementRepo.
func (s *Store) BusinessRequirements(ctx context.Context, projectID string, filter biz.BusinessRequirementFilter, offset, limit int) ([]biz.BusinessRequirement, int, error) {
	q := s.requirements(ctx, projectID)
	if filter.AreaID != "" {
		q = q.Where("r.business_area_id = ?", filter.AreaID)
	}
	if filter.Priority != "" {
		q = q.Where("r.priority = ?", filter.Priority)
	}
	if filter.Search != "" {
		q = q.Where("POSITION(LOWER(?) IN LOWER(r.reference)) > 0 OR POSITION(LOWER(?) IN LOWER(r.title)) > 0", filter.Search, filter.Search)
	}
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []businessRequirementInArea
	if err := q.Select("r.*, a.name AS area_name").Order("LOWER(r.reference)").Offset(offset).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	requirements := make([]biz.BusinessRequirement, len(rows))
	for i, row := range rows {
		requirements[i] = row.entity()
	}
	return requirements, int(total), nil
}

// BusinessRequirement implements biz.BusinessRequirementRepo.
func (s *Store) BusinessRequirement(ctx context.Context, projectID, id string) (biz.BusinessRequirement, error) {
	var rows []businessRequirementInArea
	if err := s.requirements(ctx, projectID).Where("r.id = ?", id).Select("r.*, a.name AS area_name").Scan(&rows).Error; err != nil {
		return biz.BusinessRequirement{}, err
	}
	if len(rows) == 0 {
		return biz.BusinessRequirement{}, biz.NotFound
	}
	return rows[0].entity(), nil
}

// BusinessRequirementsByID implements biz.RequirementSource.
func (s *Store) BusinessRequirementsByID(ctx context.Context, projectID string, ids []string) ([]biz.BusinessRequirement, error) {
	var rows []businessRequirementInArea
	if err := s.requirements(ctx, projectID).Where("r.id IN ?", ids).Select("r.*, a.name AS area_name").Scan(&rows).Error; err != nil {
		return nil, err
	}
	requirements := make([]biz.BusinessRequirement, len(rows))
	for i, row := range rows {
		requirements[i] = row.entity()
	}
	return requirements, nil
}

// InsertBusinessRequirement implements biz.BusinessRequirementRepo.
func (s *Store) InsertBusinessRequirement(ctx context.Context, r biz.BusinessRequirement) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := insertRequirement(tx, r)
		return err
	})
}

// insertRequirement stores r in the transaction tx and returns its reference,
// which it generates when r has none.
func insertRequirement(tx *gorm.DB, r biz.BusinessRequirement) (string, error) {
	row := newBusinessRequirement(r)
	if row.Reference == "" {
		reference, err := nextRequirementReference(tx, r.ProjectID)
		if err != nil {
			return "", err
		}
		row.Reference = reference
	}
	err := tx.Create(&row).Error
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return "", biz.RequirementReferenceTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return "", biz.NotFound // The Project is gone.
	}
	return row.Reference, err
}

// nextRequirementReference returns the next generated reference that the
// Project does not have. Counting locks the Project until tx ends, so that
// simultaneous calls get different ones.
func nextRequirementReference(tx *gorm.DB, projectID string) (string, error) {
	for {
		var numbers []int
		err := tx.Raw("UPDATE projects SET requirement_sequence = requirement_sequence + 1 WHERE id = ? RETURNING requirement_sequence", projectID).
			Scan(&numbers).Error
		if err != nil {
			return "", err
		}
		if len(numbers) == 0 {
			return "", biz.NotFound
		}
		reference := fmt.Sprintf("REQ-%03d", numbers[0])
		var taken int64
		if err := tx.Model(&businessRequirement{}).Where("project_id = ? AND LOWER(reference) = LOWER(?)", projectID, reference).Count(&taken).Error; err != nil {
			return "", err
		}
		if taken == 0 {
			return reference, nil
		}
	}
}

// UpdateBusinessRequirement implements biz.BusinessRequirementRepo.
func (s *Store) UpdateBusinessRequirement(ctx context.Context, r biz.BusinessRequirement) (bool, error) {
	known := r.Version
	r.Version++
	row := newBusinessRequirement(r)
	result := s.db.WithContext(ctx).Model(&businessRequirement{}).Where("project_id = ? AND id = ? AND version = ?", r.ProjectID, r.ID, known).
		Select("business_area_id", "title", "description", "priority", "criteria", "updated_at", "version").Updates(&row)
	return result.RowsAffected == 1, result.Error
}
