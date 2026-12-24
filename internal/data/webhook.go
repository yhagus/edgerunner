package data

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type webhookDelivery struct {
	ID             string
	ScheduledRunID string
	TestRunID      *string
	DueAt          *time.Time
	DueReason      biz.DueReason
	Status         biz.DeliveryStatus
	Attempts       int
	NextAttemptAt  time.Time
	AttemptedAt    *time.Time
	ResponseStatus int
	Failure        biz.WebhookFailure
	CreatedAt      time.Time
}

func (row webhookDelivery) entity() biz.WebhookDelivery {
	d := biz.WebhookDelivery{ID: row.ID, RunID: value(row.TestRunID), ScheduleID: row.ScheduledRunID, Status: row.Status, Attempts: row.Attempts,
		NextAttemptAt: row.NextAttemptAt, AttemptedAt: row.AttemptedAt, ResponseStatus: row.ResponseStatus, Failure: row.Failure}
	if row.DueAt != nil {
		d.Due = biz.DueResult{DueAt: *row.DueAt, Outcome: biz.DueFailed, Reason: row.DueReason}
	}
	return d
}

// addRunDelivery stores the message about a run that failed, if its schedule has
// a webhook. It belongs into the transaction that ends the run.
func addRunDelivery(tx *gorm.DB, runID string, at time.Time) error {
	var schedule struct{ ID string }
	err := tx.Table("scheduled_runs").Select("scheduled_runs.id").Joins("JOIN test_runs ON test_runs.scheduled_run_id = scheduled_runs.id").
		Where("test_runs.id = ? AND scheduled_runs.webhook_kind <> ''", runID).Limit(1).Scan(&schedule).Error
	if err != nil || schedule.ID == "" {
		return err
	}
	return addDelivery(tx, webhookDelivery{ID: runID, ScheduledRunID: schedule.ID, TestRunID: &runID}, at)
}

// addDueDelivery stores the message about a due time of the schedule that failed
// without a run, if the schedule has a webhook that did not get the reason yet.
// It belongs into the transaction that settles the due time, and id is that of
// the run that was not launched.
func addDueDelivery(tx *gorm.DB, id, scheduleID string, due biz.DueResult, at time.Time) error {
	reason := string(due.Reason)
	result := tx.Exec(`UPDATE scheduled_runs SET reported_reasons = reported_reasons || to_jsonb(?::text)
		WHERE id = ? AND webhook_kind <> '' AND NOT reported_reasons @> to_jsonb(?::text)`, reason, scheduleID, reason)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	return addDelivery(tx, webhookDelivery{ID: id, ScheduledRunID: scheduleID, DueAt: &due.DueAt, DueReason: due.Reason}, at)
}

// addDelivery stores a message to send from the given time on. Older messages of
// the schedule that need no attempt any more go: only the latest one is shown.
func addDelivery(tx *gorm.DB, d webhookDelivery, at time.Time) error {
	if err := deleteDeliveries(tx, d.ScheduledRunID, true); err != nil {
		return err
	}
	d.Status, d.NextAttemptAt, d.CreatedAt = biz.DeliveryPending, at, at
	return tx.Create(&d).Error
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
		Order("next_attempt_at, id").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

// ClaimDelivery implements biz.WebhookRepo.
func (s *Store) ClaimDelivery(ctx context.Context, id string, now, until time.Time) (biz.WebhookDelivery, bool, error) {
	var row webhookDelivery
	result := s.db.WithContext(ctx).Model(&row).Clauses(clause.Returning{}).
		Where("id = ? AND status = ? AND next_attempt_at <= ?", id, biz.DeliveryPending, now).
		Updates(map[string]any{"attempts": gorm.Expr("attempts + 1"), "attempted_at": now, "next_attempt_at": until})
	return row.entity(), result.RowsAffected == 1, result.Error
}

// SettleDelivery implements biz.WebhookRepo.
func (s *Store) SettleDelivery(ctx context.Context, d biz.WebhookDelivery) error {
	return s.db.WithContext(ctx).Model(&webhookDelivery{}).Where("id = ? AND status = ? AND attempts = ?", d.ID, biz.DeliveryPending, d.Attempts).
		Updates(map[string]any{"status": d.Status, "next_attempt_at": d.NextAttemptAt, "response_status": d.ResponseStatus, "failure": d.Failure}).Error
}
