package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type project struct {
	CreatedAt, UpdatedAt    time.Time
	ID                      string
	Slug, Name, Description string
}

func (p project) entity() biz.Project {
	return biz.Project{ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func projectError(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return biz.ProjectSlugTaken
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.NotFound
	}
	return err
}

func (s *Store) Projects(ctx context.Context, id string) ([]biz.Project, error) {
	q := s.db.WithContext(ctx).Order("name, id")
	if id != "" {
		q = q.Where("id = ?", id)
	}
	var rows []project
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if id != "" && len(rows) == 0 {
		return nil, biz.NotFound
	}
	projects := make([]biz.Project, len(rows))
	for i, row := range rows {
		projects[i] = row.entity()
	}
	return projects, nil
}

func (s *Store) InsertProject(ctx context.Context, p biz.Project, provision func() error) (biz.Project, error) {
	row := project{ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return projectError(err)
		}
		return provision()
	})
	if err != nil {
		return biz.Project{}, err
	}
	return row.entity(), nil
}

func (s *Store) UpdateProject(ctx context.Context, id string, patch biz.ProjectPatch) (biz.Project, error) {
	changes := map[string]any{"updated_at": time.Now().UTC()}
	for column, value := range map[string]*string{"slug": patch.Slug, "name": patch.Name, "description": patch.Description} {
		if value != nil {
			changes[column] = *value
		}
	}
	var row project
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).Where("id = ?", id).Updates(changes)
	if result.Error != nil {
		return biz.Project{}, projectError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.Project{}, biz.NotFound
	}
	return row.entity(), nil
}

func (s *Store) DeleteProject(ctx context.Context, id string) ([]string, error) {
	var repositoryIDs []string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Holding the row keeps a Tracked Repository from being added after
		// the list below.
		var row project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", id).Take(&row).Error; err != nil {
			return projectError(err)
		}
		if err := tx.Model(&trackedRepository{}).Where("project_id = ?", id).Pluck("id", &repositoryIDs).Error; err != nil {
			return err
		}
		if err := expireTestRunArtifacts(tx, id); err != nil {
			return err
		}
		return tx.Delete(&row).Error
	})
	return repositoryIDs, err
}

// projectLockTimeout bounds how long one change may hold a Project.
const projectLockTimeout = time.Minute

// LockProject runs critical while no other process changes the QA Assets of
// the Project or deletes it. It returns NotFound when the Project is gone.
// Once started, critical gets a context that outlives ctx, because its work
// must not go on after the lock is lost.
func (s *Store) LockProject(ctx context.Context, id string, critical func(ctx context.Context) error) error {
	held, cancel := context.WithTimeout(context.WithoutCancel(ctx), projectLockTimeout)
	defer cancel()
	finished := false
	err := s.db.WithContext(held).Transaction(func(tx *gorm.DB) error {
		// This strength lets others add records that reference the Project.
		var row project
		err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", id).Take(&row).Error
		if err != nil {
			return projectError(err)
		}
		if err := critical(held); err != nil {
			return err
		}
		finished = true
		return nil
	})
	if finished {
		return nil // The transaction wrote nothing, so its end cannot undo critical.
	}
	return err
}
