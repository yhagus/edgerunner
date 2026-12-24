package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type runPreset struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	Name, Description    string
	EnvironmentID        *string
	// EnvironmentName comes from the target_environments table.
	EnvironmentName           *string `gorm:"->"`
	Mode                      biz.PlaywrightMode
	Files                     []string `gorm:"serializer:json"`
	Tags                      []string `gorm:"serializer:json"`
	Retries                   int
	SlowMotionMs              int64
	Trace, Video, Screenshots biz.CaptureMode
	AuthStateID               *string
	AuthStateLabel            string
}

func newRunPreset(p biz.RunPreset) runPreset {
	return runPreset{ID: p.ID, ProjectID: p.ProjectID, Name: p.Name, Description: p.Description, EnvironmentID: optional(p.EnvironmentID),
		Mode: p.Selection.Mode, Files: notNil(p.Selection.Files), Tags: notNil(p.Selection.Tags), Retries: p.Selection.Retries,
		SlowMotionMs: p.Selection.SlowMotion.Milliseconds(), Trace: p.Selection.Capture.Trace, Video: p.Selection.Capture.Video,
		Screenshots: p.Selection.Capture.Screenshots, AuthStateID: optional(p.Selection.AuthStateID), AuthStateLabel: p.AuthStateLabel,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func (row runPreset) entity() biz.RunPreset {
	return biz.RunPreset{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Description: row.Description,
		EnvironmentID: value(row.EnvironmentID), EnvironmentName: value(row.EnvironmentName),
		Selection: biz.TestSelection{Mode: row.Mode, Files: row.Files, Tags: row.Tags, Retries: row.Retries,
			SlowMotion: time.Duration(row.SlowMotionMs) * time.Millisecond, AuthStateID: value(row.AuthStateID),
			Capture: biz.CaptureSettings{Trace: row.Trace, Video: row.Video, Screenshots: row.Screenshots}},
		AuthStateLabel: row.AuthStateLabel,
		CreatedAt:      row.CreatedAt, UpdatedAt: row.UpdatedAt}
}

func runPresetError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.RunPresetNameTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated), errors.Is(err, gorm.ErrRecordNotFound):
		return biz.NotFound
	default:
		return err
	}
}

// RunPresets implements biz.RunPresetRepo.
func (s *Store) RunPresets(ctx context.Context, projectID, id string) ([]biz.RunPreset, error) {
	q := s.db.WithContext(ctx).Model(&runPreset{}).Select("run_presets.*, target_environments.name AS environment_name").
		Joins("LEFT JOIN target_environments ON target_environments.id = run_presets.environment_id").
		Where("run_presets.project_id = ?", projectID).Order("run_presets.name, run_presets.id")
	if id != "" {
		q = q.Where("run_presets.id = ?", id)
	}
	var rows []runPreset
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
	presets := make([]biz.RunPreset, len(rows))
	for i, row := range rows {
		presets[i] = row.entity()
	}
	return presets, nil
}

// InsertRunPreset implements biz.RunPresetRepo.
func (s *Store) InsertRunPreset(ctx context.Context, p biz.RunPreset, limit int) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		full, err := projectHas(tx, p.ProjectID, &runPreset{}, limit)
		if err != nil {
			return err
		}
		if full {
			return biz.RunPresetLimitReached
		}
		row := newRunPreset(p)
		return runPresetError(tx.Create(&row).Error)
	})
}

// projectHas reports whether the Project already has limit rows of model. It
// holds the Project's row, so that simultaneous insertions take turns.
func projectHas(tx *gorm.DB, projectID string, model any, limit int) (bool, error) {
	var row project
	if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Where("id = ?", projectID).Take(&row).Error; err != nil {
		return false, projectError(err)
	}
	var count int64
	err := tx.Model(model).Where("project_id = ?", projectID).Count(&count).Error
	return count >= int64(limit), err
}

// UpdateRunPreset implements biz.RunPresetRepo.
func (s *Store) UpdateRunPreset(ctx context.Context, projectID, id string, change func(p *biz.RunPreset) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row runPreset
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
		if err != nil {
			return runPresetError(err)
		}
		p := row.entity()
		if err := change(&p); err != nil {
			return err
		}
		row = newRunPreset(p)
		return runPresetError(tx.Select("*").Updates(&row).Error)
	})
}

// DeleteRunPreset implements biz.RunPresetRepo.
func (s *Store) DeleteRunPreset(ctx context.Context, projectID, id string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&runPreset{})
	if errors.Is(result.Error, gorm.ErrForeignKeyViolated) {
		return biz.RunPresetInUse
	}
	if result.Error == nil && result.RowsAffected == 0 {
		return biz.NotFound
	}
	return result.Error
}
