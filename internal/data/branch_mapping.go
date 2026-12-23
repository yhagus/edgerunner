package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type branchMapping struct {
	CreatedAt, UpdatedAt                   time.Time
	ProjectID, EnvironmentID, RepositoryID string
	Branch                                 string
}

func (s *Store) BranchMappings(ctx context.Context, projectID, environmentID string) (map[string]string, error) {
	var rows []branchMapping
	if err := s.db.WithContext(ctx).Where("project_id = ? AND environment_id = ?", projectID, environmentID).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if _, err := s.TargetEnvironments(ctx, projectID, environmentID); err != nil {
			return nil, err
		}
	}
	branches := make(map[string]string, len(rows))
	for _, row := range rows {
		branches[row.RepositoryID] = row.Branch
	}
	return branches, nil
}

func (s *Store) SetBranchMapping(ctx context.Context, projectID, environmentID, repositoryID, branch string) error {
	row := branchMapping{ProjectID: projectID, EnvironmentID: environmentID, RepositoryID: repositoryID, Branch: branch}
	// The key includes the Project, so a request through another Project
	// conflicts with no mapping and fails on the foreign keys.
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "environment_id"}, {Name: "repository_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"branch", "updated_at"}),
	}).Create(&row).Error
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return biz.NotFound
	}
	return err
}

func (s *Store) DeleteBranchMapping(ctx context.Context, projectID, environmentID, repositoryID string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND environment_id = ? AND repository_id = ?", projectID, environmentID, repositoryID).
		Delete(&branchMapping{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.NotFound
	}
	return nil
}
