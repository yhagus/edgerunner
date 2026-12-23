package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type targetEnvironment struct {
	CreatedAt, UpdatedAt   time.Time
	ID, ProjectID          string
	Name                   string
	WebBaseURL, APIBaseURL string
	IsDefault              bool
}

func (e targetEnvironment) entity() biz.TargetEnvironment {
	return biz.TargetEnvironment{ID: e.ID, ProjectID: e.ProjectID, Name: e.Name, WebBaseURL: e.WebBaseURL, APIBaseURL: e.APIBaseURL,
		IsDefault: e.IsDefault, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
}

func targetEnvironmentError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.TargetEnvironmentNameTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound // The Project does not exist, or no longer.
	default:
		return err
	}
}

func (s *Store) TargetEnvironments(ctx context.Context, projectID, id string) ([]biz.TargetEnvironment, error) {
	q := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("name, id")
	if id != "" {
		q = q.Where("id = ?", id)
	}
	var rows []targetEnvironment
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if id != "" {
			return nil, biz.NotFound
		}
		if _, err := s.Projects(ctx, projectID); err != nil {
			return nil, err
		}
	}
	environments := make([]biz.TargetEnvironment, len(rows))
	for i, row := range rows {
		environments[i] = row.entity()
	}
	return environments, nil
}

func (s *Store) InsertTargetEnvironment(ctx context.Context, e biz.TargetEnvironment) (biz.TargetEnvironment, error) {
	row := targetEnvironment{ID: e.ID, ProjectID: e.ProjectID, Name: e.Name, WebBaseURL: e.WebBaseURL, APIBaseURL: e.APIBaseURL, IsDefault: e.IsDefault}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e.IsDefault {
			if err := clearDefaultEnvironment(tx, e.ProjectID); err != nil {
				return err
			}
		}
		return targetEnvironmentError(tx.Create(&row).Error)
	})
	if err != nil {
		return biz.TargetEnvironment{}, err
	}
	return row.entity(), nil
}

func (s *Store) UpdateTargetEnvironment(ctx context.Context, projectID, id string, patch biz.TargetEnvironmentPatch) (biz.TargetEnvironment, error) {
	changes := map[string]any{"updated_at": time.Now().UTC()}
	for column, value := range map[string]*string{"name": patch.Name, "web_base_url": patch.WebBaseURL, "api_base_url": patch.APIBaseURL} {
		if value != nil {
			changes[column] = *value
		}
	}
	if patch.IsDefault != nil {
		changes["is_default"] = *patch.IsDefault
	}
	var row targetEnvironment
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if patch.IsDefault != nil && *patch.IsDefault {
			if err := clearDefaultEnvironment(tx, projectID); err != nil {
				return err
			}
		}
		result := tx.Model(&row).Clauses(clause.Returning{}).Where("project_id = ? AND id = ?", projectID, id).Updates(changes)
		if result.Error != nil {
			return targetEnvironmentError(result.Error)
		}
		if result.RowsAffected == 0 {
			return biz.NotFound
		}
		return nil
	})
	if err != nil {
		return biz.TargetEnvironment{}, err
	}
	return row.entity(), nil
}

// clearDefaultEnvironment leaves the Project without a default Target
// Environment, for the caller to save the next one in the same transaction.
// It holds the Project's row until then, so simultaneous choices take turns.
func clearDefaultEnvironment(tx *gorm.DB, projectID string) error {
	var row project
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", projectID).Take(&row).Error; err != nil {
		return projectError(err)
	}
	return tx.Model(&targetEnvironment{}).Where("project_id = ? AND is_default", projectID).UpdateColumn("is_default", false).Error
}

func (s *Store) DeleteTargetEnvironment(ctx context.Context, projectID, id string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&targetEnvironment{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}
