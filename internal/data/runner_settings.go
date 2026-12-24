package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

// runnerSettings is the only row of its table.
type runnerSettings struct {
	Singleton          bool `gorm:"primaryKey"`
	MaxConcurrent      int
	TurnTimeoutSeconds int
	RunTimeoutSeconds  int
	IdleTimeoutSeconds int
	MaxPromptTurns     int
	MaxPromptBudgetUSD float64   `gorm:"column:max_prompt_budget_usd"`
	UpdatedAt          time.Time `gorm:"autoUpdateTime:false"`
}

func (runnerSettings) TableName() string { return "runner_settings" }

func runnerSettingsRow(s biz.RunnerSettings, now time.Time) runnerSettings {
	return runnerSettings{Singleton: true, MaxConcurrent: s.MaxConcurrent, TurnTimeoutSeconds: int(s.TurnTimeout / time.Second),
		RunTimeoutSeconds: int(s.RunTimeout / time.Second), IdleTimeoutSeconds: int(s.IdleTimeout / time.Second),
		MaxPromptTurns: s.MaxPromptTurns, MaxPromptBudgetUSD: s.MaxPromptBudgetUSD, UpdatedAt: now}
}

func (row runnerSettings) entity() biz.RunnerSettings {
	return biz.RunnerSettings{MaxConcurrent: row.MaxConcurrent, TurnTimeout: time.Duration(row.TurnTimeoutSeconds) * time.Second,
		RunTimeout: time.Duration(row.RunTimeoutSeconds) * time.Second, IdleTimeout: time.Duration(row.IdleTimeoutSeconds) * time.Second,
		MaxPromptTurns: row.MaxPromptTurns, MaxPromptBudgetUSD: row.MaxPromptBudgetUSD, UpdatedAt: &row.UpdatedAt}
}

// RunnerSettings implements biz.RunnerSettingsRepo.
func (s *Store) RunnerSettings(ctx context.Context, defaults biz.RunnerSettings) (biz.RunnerSettings, error) {
	var row runnerSettings
	err := s.db.WithContext(ctx).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaults, nil
	}
	if err != nil {
		return biz.RunnerSettings{}, err
	}
	return row.entity(), nil
}

// UpdateRunnerSettings implements biz.RunnerSettingsRepo.
func (s *Store) UpdateRunnerSettings(ctx context.Context, defaults biz.RunnerSettings, patch biz.RunnerSettingsPatch, now time.Time) (biz.RunnerSettings, error) {
	changes := map[string]any{"updated_at": now}
	for column, value := range map[string]*int{"max_concurrent": patch.MaxConcurrent, "max_prompt_turns": patch.MaxPromptTurns} {
		if value != nil {
			changes[column] = *value
		}
	}
	for column, value := range map[string]*time.Duration{"turn_timeout_seconds": patch.TurnTimeout, "run_timeout_seconds": patch.RunTimeout,
		"idle_timeout_seconds": patch.IdleTimeout} {
		if value != nil {
			changes[column] = int(*value / time.Second)
		}
	}
	if patch.MaxPromptBudgetUSD != nil {
		changes["max_prompt_budget_usd"] = *patch.MaxPromptBudgetUSD
	}
	var stored runnerSettings
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		first := runnerSettingsRow(defaults, now)
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&first).Error; err != nil {
			return err
		}
		if err := tx.Model(&runnerSettings{}).Where("singleton").Updates(changes).Error; err != nil {
			return err
		}
		return tx.Take(&stored).Error
	})
	if err != nil {
		return biz.RunnerSettings{}, err
	}
	return stored.entity(), nil
}
