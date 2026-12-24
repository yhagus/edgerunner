package data

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type webhookDelivery struct {
	RunID          string `gorm:"primaryKey"`
	ScheduledRunID string
	Status         biz.DeliveryStatus
	Attempts       int
	NextAttemptAt  time.Time
	AttemptedAt    *time.Time
	ResponseStatus int
	Failure        biz.WebhookFailure
	CreatedAt      time.Time
}

func (row webhookDelivery) entity() biz.WebhookDelivery {
	return biz.WebhookDelivery{RunID: row.RunID, ScheduleID: row.ScheduledRunID, Status: row.Status, Attempts: row.Attempts,
		NextAttemptAt: row.NextAttemptAt, AttemptedAt: row.AttemptedAt, ResponseStatus: row.ResponseStatus, Failure: row.Failure}
}

// addDelivery stores the message about a run that failed, if its schedule has a
// webhook. It belongs into the transaction that ends the run. Older messages of
// the schedule that need no attempt any more go: only the latest one is shown.
func addDelivery(tx *gorm.DB, runID string, at time.Time) error {
	var schedule struct{ ID string }
	err := tx.Table("scheduled_runs").Select("scheduled_runs.id").Joins("JOIN test_runs ON test_runs.scheduled_run_id = scheduled_runs.id").
		Where("test_runs.id = ? AND scheduled_runs.webhook_kind <> ''", runID).Limit(1).Scan(&schedule).Error
	if err != nil || schedule.ID == "" {
		return err
	}
	if err := deleteDeliveries(tx, schedule.ID, true); err != nil {
		return err
	}
	return tx.Create(&webhookDelivery{RunID: runID, ScheduledRunID: schedule.ID, Status: biz.DeliveryPending, NextAttemptAt: at, CreatedAt: at}).Error
}

// deleteDeliveries removes the messages of a schedule, or only those that are
// settled.
func deleteDeliveries(tx *gorm.DB, scheduleID string, settled bool) error {
	q := tx.Where("scheduled_run_id = ?", scheduleID)
	if settled {
		q = q.Where("status <> ?", biz.DeliveryPending)
	}
	return q.Delete(&webhookDelivery{}).Error
}

// DueDeliveries implements biz.WebhookRepo.
func (s *Store) DueDeliveries(ctx context.Context, now time.Time, limit int) ([]string, error) {
	var ids []string
	err := s.db.WithContext(ctx).Model(&webhookDelivery{}).Where("status = ? AND next_attempt_at <= ?", biz.DeliveryPending, now).
		Order("next_attempt_at, run_id").Limit(limit).Pluck("run_id", &ids).Error
	return ids, err
}

// ClaimDelivery implements biz.WebhookRepo.
func (s *Store) ClaimDelivery(ctx context.Context, runID string, now, until time.Time) (biz.WebhookDelivery, bool, error) {
	var row webhookDelivery
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).
		Where("run_id = ? AND status = ? AND next_attempt_at <= ?", runID, biz.DeliveryPending, now).
		Updates(map[string]any{"attempts": gorm.Expr("attempts + 1"), "attempted_at": now, "next_attempt_at": until})
	return row.entity(), result.RowsAffected == 1, result.Error
}

// SettleDelivery implements biz.WebhookRepo.
func (s *Store) SettleDelivery(ctx context.Context, d biz.WebhookDelivery) error {
	return s.db.WithContext(ctx).Model(&webhookDelivery{}).Where("run_id = ? AND status = ? AND attempts = ?", d.RunID, biz.DeliveryPending, d.Attempts).
		Updates(map[string]any{"status": d.Status, "next_attempt_at": d.NextAttemptAt, "response_status": d.ResponseStatus, "failure": d.Failure}).Error
}
