package data

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type browserAuthState struct {
	ID, ProjectID, EnvironmentID string
	Label                        string
	StateCiphertext              []byte
	Cookies, Origins             int
	CapturedBy                   *string
	// CapturedByName comes from the users table.
	CapturedByName *string `gorm:"->"`
	CapturedAt     time.Time
}

func (s browserAuthState) entity() biz.BrowserAuthState {
	return biz.BrowserAuthState{ID: s.ID, ProjectID: s.ProjectID, EnvironmentID: s.EnvironmentID, Label: s.Label, SealedState: s.StateCiphertext,
		Cookies: s.Cookies, Origins: s.Origins, CapturedBy: biz.TestRunUser{ID: value(s.CapturedBy), Name: value(s.CapturedByName)}, CapturedAt: s.CapturedAt}
}

// browserAuthStates selects the states of an environment with the names of the
// users who captured them.
func (s *Store) browserAuthStates(ctx context.Context, projectID, environmentID, columns string) *gorm.DB {
	return s.db.WithContext(ctx).Model(&browserAuthState{}).Select(columns+", users.name AS captured_by_name").
		Joins("LEFT JOIN users ON users.id = browser_auth_states.captured_by").
		Where("browser_auth_states.project_id = ? AND browser_auth_states.environment_id = ?", projectID, environmentID)
}

// BrowserAuthStates implements biz.BrowserAuthStateRepo.
func (s *Store) BrowserAuthStates(ctx context.Context, projectID, environmentID string) ([]biz.BrowserAuthState, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(environmentID) != nil {
		return nil, biz.NotFound
	}
	var rows []browserAuthState
	const metadata = "browser_auth_states.id, project_id, environment_id, label, cookies, origins, captured_by, captured_at"
	if err := s.browserAuthStates(ctx, projectID, environmentID, metadata).Order("label").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if _, err := s.TargetEnvironments(ctx, projectID, environmentID); err != nil {
			return nil, err
		}
	}
	states := make([]biz.BrowserAuthState, len(rows))
	for i, row := range rows {
		states[i] = row.entity()
	}
	return states, nil
}

// BrowserAuthState implements biz.BrowserAuthStateRepo.
func (s *Store) BrowserAuthState(ctx context.Context, projectID, environmentID, id string) (biz.BrowserAuthState, error) {
	var row browserAuthState
	err := s.browserAuthStates(ctx, projectID, environmentID, "browser_auth_states.*").Where("browser_auth_states.id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = biz.NotFound
	}
	return row.entity(), err
}

// SaveBrowserAuthState implements biz.BrowserAuthStateRepo.
func (s *Store) SaveBrowserAuthState(ctx context.Context, state biz.BrowserAuthState, seal func(id string) []byte, replace bool) (string, error) {
	row := browserAuthState{ID: state.ID, ProjectID: state.ProjectID, EnvironmentID: state.EnvironmentID, Label: state.Label,
		Cookies: state.Cookies, Origins: state.Origins, CapturedBy: optional(state.CapturedBy.ID), CapturedAt: state.CapturedAt}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing browserAuthState
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("project_id = ? AND environment_id = ? AND label = ?", state.ProjectID, state.EnvironmentID, state.Label).Take(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row.StateCiphertext = seal(row.ID)
			return tx.Create(&row).Error
		}
		if err != nil {
			return err
		}
		if !replace {
			return biz.BrowserAuthStateLabelTaken
		}
		row.ID = existing.ID
		row.StateCiphertext = seal(row.ID)
		return tx.Model(&row).Select("state_ciphertext", "cookies", "origins", "captured_by", "captured_at").Updates(&row).Error
	})
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey): // Saved at the same moment.
		err = biz.BrowserAuthStateLabelTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		err = biz.NotFound
	}
	return row.ID, err
}

// DeleteBrowserAuthState implements biz.BrowserAuthStateRepo.
func (s *Store) DeleteBrowserAuthState(ctx context.Context, projectID, environmentID, id string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND environment_id = ? AND id = ?", projectID, environmentID, id).Delete(&browserAuthState{})
	if result.Error == nil && result.RowsAffected == 0 {
		return biz.NotFound
	}
	return result.Error
}
