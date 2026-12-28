package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type scheduledRun struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	RunPresetID          string
	Name                 string
	Cron, TimeZone       string
	Enabled              bool
	SuspendedReason      biz.SuspensionReason
	OwnerID              *string
	// RunPresetName and OwnerName come from other tables.
	RunPresetName      string  `gorm:"->"`
	OwnerName          *string `gorm:"->"`
	NextRunAt          *time.Time
	PendingRunID       *string
	PendingDueAt       *time.Time
	PendingSince       *time.Time
	LastDueAt          *time.Time
	LastOutcome        biz.DueOutcome
	LastReason         biz.DueReason
	WebhookKind        biz.WebhookKind
	WebhookURL         []byte
	WebhookHeaders     []byte
	WebhookHeaderNames []string `gorm:"serializer:json"`
	Version            int
}

func newScheduledRun(s biz.ScheduledRun) scheduledRun {
	row := scheduledRun{ID: s.ID, ProjectID: s.ProjectID, RunPresetID: s.Preset.ID, Name: s.Name, Cron: s.Cron, TimeZone: s.TimeZone, Enabled: s.Enabled,
		SuspendedReason: s.Suspended, OwnerID: optional(s.Owner.ID), NextRunAt: s.NextRunAt, WebhookKind: s.Webhook.Kind, WebhookURL: s.Webhook.SealedURL, WebhookHeaders: s.Webhook.SealedHeaders,
		WebhookHeaderNames: notNil(s.Webhook.HeaderNames), CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, Version: s.Version}
	if s.Pending != nil {
		row.PendingRunID, row.PendingDueAt, row.PendingSince = &s.Pending.RunID, &s.Pending.DueAt, &s.Pending.Since
	}
	return row
}

func (row scheduledRun) entity() biz.ScheduledRun {
	s := biz.ScheduledRun{ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Preset: biz.RunSource{ID: row.RunPresetID, Name: row.RunPresetName},
		Cron: row.Cron, TimeZone: row.TimeZone, Enabled: row.Enabled, Suspended: row.SuspendedReason, Owner: biz.UserRef{ID: value(row.OwnerID), Name: value(row.OwnerName)},
		NextRunAt: row.NextRunAt, Webhook: biz.Webhook{Kind: row.WebhookKind, SealedURL: row.WebhookURL, SealedHeaders: row.WebhookHeaders, HeaderNames: row.WebhookHeaderNames},
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version}
	if row.PendingRunID != nil {
		s.Pending = &biz.PendingRun{RunID: *row.PendingRunID, DueAt: *row.PendingDueAt, Since: *row.PendingSince}
	}
	if row.LastDueAt != nil {
		s.Latest = biz.DueResult{DueAt: *row.LastDueAt, Outcome: row.LastOutcome, Reason: row.LastReason}
	}
	return s
}

func scheduledRunError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.ScheduledRunNameTaken
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound // Something it refers to was deleted just now.
	default:
		return err
	}
}

// scheduledRunsWithNames selects schedules with the names of what they refer
// to.
func (s *Store) scheduledRunsWithNames(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&scheduledRun{}).Select("scheduled_runs.*, run_presets.name AS run_preset_name, users.name AS owner_name").
		Joins("JOIN run_presets ON run_presets.id = scheduled_runs.run_preset_id").Joins("LEFT JOIN users ON users.id = scheduled_runs.owner_id")
}

// ScheduledRuns implements biz.ScheduledRunRepo.
func (s *Store) ScheduledRuns(ctx context.Context, projectID, id string) ([]biz.ScheduledRun, error) {
	q := s.scheduledRunsWithNames(ctx).Order("scheduled_runs.name, scheduled_runs.id")
	if projectID != "" {
		q = q.Where("scheduled_runs.project_id = ?", projectID)
	}
	if id != "" {
		q = q.Where("scheduled_runs.id = ?", id)
	}
	var rows []scheduledRun
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if id != "" {
			return nil, biz.NotFound
		}
		_, err := s.Projects(ctx, projectID)
		return nil, err
	}
	ids := make([]string, len(rows))
	schedules := make([]biz.ScheduledRun, len(rows))
	position := map[string]int{}
	for i, row := range rows {
		ids[i], schedules[i], position[row.ID] = row.ID, row.entity(), i
	}
	var runs []testRun
	err := s.db.WithContext(ctx).Raw(`SELECT DISTINCT ON (scheduled_run_id) scheduled_run_id, id, status, created_at, finished_at
		FROM test_runs WHERE scheduled_run_id IN ? ORDER BY scheduled_run_id, created_at DESC, id DESC`, ids).Scan(&runs).Error
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		schedules[position[*run.ScheduledRunID]].LastRun = &biz.ScheduledTestRun{ID: run.ID, Status: run.Status, CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt}
	}
	var deliveries []webhookDelivery
	err = s.db.WithContext(ctx).Raw(`SELECT DISTINCT ON (scheduled_run_id) * FROM webhook_deliveries
		WHERE scheduled_run_id IN ? ORDER BY scheduled_run_id, created_at DESC, id DESC`, ids).Scan(&deliveries).Error
	for _, d := range deliveries {
		schedules[position[d.ScheduledRunID]].LastDelivery = new(d.entity())
	}
	return schedules, err
}

// InsertScheduledRun implements biz.ScheduledRunRepo.
func (s *Store) InsertScheduledRun(ctx context.Context, r biz.ScheduledRun, limit int) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		full, err := projectHas(tx, r.ProjectID, &scheduledRun{}, limit)
		if err != nil {
			return err
		}
		if full {
			return biz.ScheduledRunLimitReached
		}
		if err := suspendForOutsider(tx, &r); err != nil {
			return err
		}
		row := newScheduledRun(r)
		return scheduledRunError(tx.Create(&row).Error)
	})
}

// UpdateScheduledRun implements biz.ScheduledRunRepo.
func (s *Store) UpdateScheduledRun(ctx context.Context, r biz.ScheduledRun) (bool, error) {
	saved := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := suspendForOutsider(tx, &r); err != nil {
			return err
		}
		known := r.Version
		r.Version++
		row := newScheduledRun(r)
		columns := []string{"run_preset_id", "name", "cron", "time_zone", "enabled", "suspended_reason", "owner_id", "next_run_at",
			"webhook_kind", "webhook_url", "webhook_headers", "webhook_header_names", "updated_at", "version"}
		if !r.Enabled {
			columns = append(columns, "pending_run_id", "pending_due_at", "pending_since")
		}
		// A new receiver does not know what the one before was told. Sealing the
		// same URL again gives other bytes.
		err := tx.Model(&scheduledRun{}).Where("project_id = ? AND id = ? AND version = ? AND webhook_url IS DISTINCT FROM ?", r.ProjectID, r.ID, known, row.WebhookURL).
			UpdateColumn("reported_reasons", gorm.Expr("'[]'")).Error
		if err != nil {
			return err
		}
		result := tx.Model(&scheduledRun{}).Where("project_id = ? AND id = ? AND version = ?", r.ProjectID, r.ID, known).Select(columns).Updates(&row)
		saved = result.RowsAffected == 1
		if result.Error != nil || !saved || r.Webhook.Kind != "" {
			return scheduledRunError(result.Error)
		}
		return deleteDeliveries(tx, r.ID, false)
	})
	return saved && err == nil, err
}

// suspendForOutsider suspends r, which is about to be stored in tx, if it is
// enabled for a user who does not take part in the Project. One who does cannot
// be removed until tx ends, and the removal then finds the schedule.
func suspendForOutsider(tx *gorm.DB, r *biz.ScheduledRun) error {
	if !r.Enabled || r.Owner.ID == "" {
		return nil
	}
	participates, err := lockParticipant(tx, r.ProjectID, r.Owner.ID)
	if err != nil || participates {
		return err
	}
	r.Enabled, r.Suspended, r.NextRunAt, r.Pending = false, biz.SuspendedOwnerRemoved, nil, nil
	return nil
}

// suspendScheduledRuns disables the schedules that act for a user who does not
// take part in their Project. An empty projectID or userID stands for all. A due
// time that a worker is handling is given up.
func suspendScheduledRuns(tx *gorm.DB, projectID, userID string) error {
	return outsiders(tx.Model(&scheduledRun{}), "scheduled_runs.project_id", "scheduled_runs.owner_id", projectID, userID).Where("enabled").
		UpdateColumns(map[string]any{"enabled": false, "suspended_reason": biz.SuspendedOwnerRemoved, "next_run_at": nil,
			"pending_run_id": nil, "pending_due_at": nil, "pending_since": nil,
			"updated_at": time.Now().UTC(), "version": gorm.Expr("version + 1")}).Error
}

// DeleteScheduledRun implements biz.ScheduledRunRepo.
func (s *Store) DeleteScheduledRun(ctx context.Context, projectID, id string) error {
	return deleted(s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&scheduledRun{}))
}

// DueScheduledRuns implements biz.ScheduledRunRepo.
func (s *Store) DueScheduledRuns(ctx context.Context, now time.Time, limit int) ([]biz.ScheduledRun, error) {
	var rows []scheduledRun
	err := s.scheduledRunsWithNames(ctx).Where("(scheduled_runs.enabled AND scheduled_runs.next_run_at <= ?) OR scheduled_runs.pending_run_id IS NOT NULL", now).
		Order("LEAST(scheduled_runs.next_run_at, scheduled_runs.pending_since), scheduled_runs.id").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	schedules := make([]biz.ScheduledRun, len(rows))
	for i, row := range rows {
		schedules[i] = row.entity()
	}
	return schedules, nil
}

// TakeDueTime implements biz.ScheduledRunRepo.
func (s *Store) TakeDueTime(ctx context.Context, r biz.ScheduledRun, pending biz.PendingRun, next time.Time) (bool, error) {
	result := s.db.WithContext(ctx).Model(&scheduledRun{}).Where("id = ? AND version = ? AND enabled", r.ID, r.Version).
		UpdateColumns(map[string]any{"next_run_at": next, "pending_run_id": pending.RunID, "pending_due_at": pending.DueAt, "pending_since": pending.Since,
			"version": gorm.Expr("version + 1")})
	return result.RowsAffected == 1, result.Error
}

// SettleDueTime implements biz.ScheduledRunRepo.
func (s *Store) SettleDueTime(ctx context.Context, id, runID string, result biz.DueResult, done bool, now time.Time) error {
	changes := map[string]any{"last_due_at": result.DueAt, "last_outcome": result.Outcome, "last_reason": result.Reason}
	if done {
		changes["pending_run_id"], changes["pending_due_at"], changes["pending_since"] = nil, nil, nil
	}
	if result.Outcome == biz.DueLaunched {
		changes["reported_reasons"] = gorm.Expr("'[]'")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		settled := tx.Model(&scheduledRun{}).Where("id = ? AND pending_run_id = ?", id, runID).UpdateColumns(changes)
		if settled.Error != nil || settled.RowsAffected == 0 || !done || result.Outcome != biz.DueFailed {
			return settled.Error
		}
		return addDueDelivery(tx, runID, id, result, now)
	})
}

// ActiveScheduledRun implements biz.ScheduledRunRepo.
func (s *Store) ActiveScheduledRun(ctx context.Context, id string) (string, error) {
	var ids []string
	err := s.db.WithContext(ctx).Model(&testRun{}).Where("scheduled_run_id = ? AND finished_at IS NULL", id).
		Order("created_at DESC").Limit(1).Pluck("id", &ids).Error
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[0], nil
}
