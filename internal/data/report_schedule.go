package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type reportSchedule struct {
	ID, ProjectID, ReviewID string
	Template                biz.ReportTemplate
	Cron, TimeZone          string
	Enabled                 bool
	SuspendedReason         biz.SuspensionReason
	OwnerID                 *string
	// ReviewName, OwnerName and LatestReportID come from other tables.
	ReviewName      string  `gorm:"->"`
	OwnerName       *string `gorm:"->"`
	LatestReportID  *string `gorm:"->"`
	NextRunAt       *time.Time
	PendingReportID *string
	PendingDueAt    *time.Time
	PendingSince    *time.Time
	LastDueAt       *time.Time
	LastOutcome     biz.DueOutcome
	LastReason      biz.DueReason
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int
}

func newReportSchedule(s biz.ReportSchedule) reportSchedule {
	row := reportSchedule{ID: s.ID, ProjectID: s.ProjectID, ReviewID: s.ReviewID, Template: s.Template, Cron: s.Cron,
		TimeZone: s.TimeZone, Enabled: s.Enabled, SuspendedReason: s.Suspended, OwnerID: optional(s.Owner.ID),
		NextRunAt: s.NextRunAt, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, Version: s.Version}
	if s.Pending != nil {
		row.PendingReportID, row.PendingDueAt, row.PendingSince = &s.Pending.ReportID, &s.Pending.DueAt, &s.Pending.Since
	}
	return row
}

func (row reportSchedule) entity() biz.ReportSchedule {
	s := biz.ReportSchedule{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, ReviewName: row.ReviewName,
		Template: row.Template, Cron: row.Cron, TimeZone: row.TimeZone, Enabled: row.Enabled, Suspended: row.SuspendedReason,
		Owner: biz.UserRef{ID: value(row.OwnerID), Name: value(row.OwnerName)}, NextRunAt: row.NextRunAt,
		LatestReportID: value(row.LatestReportID), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Version: row.Version}
	if row.PendingReportID != nil {
		s.Pending = &biz.PendingReport{ReportID: *row.PendingReportID, DueAt: *row.PendingDueAt, Since: *row.PendingSince}
	}
	if row.LastDueAt != nil {
		s.Latest = biz.DueResult{DueAt: *row.LastDueAt, Outcome: row.LastOutcome, Reason: row.LastReason}
	}
	return s
}

// reportSchedulesWithNames selects schedules with the names of what they refer
// to and their latest draft.
func (s *Store) reportSchedulesWithNames(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&reportSchedule{}).
		Select(`report_schedules.*, acceptance_reviews.name AS review_name, users.name AS owner_name,
			(SELECT id FROM acceptance_reports WHERE schedule_id = report_schedules.id
				ORDER BY scheduled_for DESC LIMIT 1) AS latest_report_id`).
		Joins("JOIN acceptance_reviews ON acceptance_reviews.id = report_schedules.review_id").
		Joins("LEFT JOIN users ON users.id = report_schedules.owner_id")
}

func findReportSchedules(q *gorm.DB) ([]biz.ReportSchedule, error) {
	var rows []reportSchedule
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	schedules := make([]biz.ReportSchedule, len(rows))
	for i, row := range rows {
		schedules[i] = row.entity()
	}
	return schedules, nil
}

// ReportSchedules implements biz.ReportScheduleRepo.
func (s *Store) ReportSchedules(ctx context.Context, projectID, reviewID string) ([]biz.ReportSchedule, error) {
	q := s.reportSchedulesWithNames(ctx).Where("report_schedules.project_id = ?", projectID).
		Order("acceptance_reviews.name, report_schedules.review_id, report_schedules.template")
	if reviewID != "" {
		q = q.Where("report_schedules.review_id = ?", reviewID)
	}
	return findReportSchedules(q)
}

// ReportSchedule implements biz.ReportScheduleRepo.
func (s *Store) ReportSchedule(ctx context.Context, projectID, id string) (biz.ReportSchedule, error) {
	schedules, err := findReportSchedules(s.reportSchedulesWithNames(ctx).
		Where("report_schedules.project_id = ? AND report_schedules.id = ?", projectID, id))
	if err != nil {
		return biz.ReportSchedule{}, err
	}
	if len(schedules) == 0 {
		return biz.ReportSchedule{}, biz.NotFound
	}
	return schedules[0], nil
}

func reportScheduleError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.ReportScheduleExists
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound // Something it refers to was deleted just now.
	default:
		return err
	}
}

// suspendReportForOutsider is suspendForOutsider for a report schedule.
func suspendReportForOutsider(tx *gorm.DB, r *biz.ReportSchedule) error {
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

// InsertReportSchedule implements biz.ReportScheduleRepo.
func (s *Store) InsertReportSchedule(ctx context.Context, r biz.ReportSchedule) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := suspendReportForOutsider(tx, &r); err != nil {
			return err
		}
		row := newReportSchedule(r)
		return reportScheduleError(tx.Create(&row).Error)
	})
}

// UpdateReportSchedule implements biz.ReportScheduleRepo.
func (s *Store) UpdateReportSchedule(ctx context.Context, r biz.ReportSchedule) (bool, error) {
	saved := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := suspendReportForOutsider(tx, &r); err != nil {
			return err
		}
		known := r.Version
		r.Version++
		row := newReportSchedule(r)
		columns := []string{"template", "cron", "time_zone", "enabled", "suspended_reason", "owner_id", "next_run_at",
			"updated_at", "version"}
		if !r.Enabled {
			columns = append(columns, "pending_report_id", "pending_due_at", "pending_since")
		}
		result := tx.Model(&reportSchedule{}).Where("project_id = ? AND id = ? AND version = ?", r.ProjectID, r.ID, known).
			Select(columns).Updates(&row)
		saved = result.RowsAffected == 1
		return reportScheduleError(result.Error)
	})
	return saved && err == nil, err
}

// DeleteReportSchedule implements biz.ReportScheduleRepo.
func (s *Store) DeleteReportSchedule(ctx context.Context, projectID, id string) error {
	result := s.db.WithContext(ctx).Where("project_id = ? AND id = ?", projectID, id).Delete(&reportSchedule{})
	if result.Error == nil && result.RowsAffected == 0 {
		return biz.NotFound
	}
	return result.Error
}

// DueReportSchedules implements biz.ReportScheduleRepo.
func (s *Store) DueReportSchedules(ctx context.Context, now time.Time, limit int) ([]biz.ReportSchedule, error) {
	return findReportSchedules(s.reportSchedulesWithNames(ctx).
		Where("(report_schedules.enabled AND report_schedules.next_run_at <= ?) OR report_schedules.pending_report_id IS NOT NULL", now).
		Order("LEAST(report_schedules.next_run_at, report_schedules.pending_since), report_schedules.id").Limit(limit))
}

// TakeReportDueTime implements biz.ReportScheduleRepo.
func (s *Store) TakeReportDueTime(ctx context.Context, r biz.ReportSchedule, pending biz.PendingReport, next time.Time) (bool, error) {
	result := s.db.WithContext(ctx).Model(&reportSchedule{}).Where("id = ? AND version = ? AND enabled", r.ID, r.Version).
		UpdateColumns(map[string]any{"next_run_at": next, "pending_report_id": pending.ReportID, "pending_due_at": pending.DueAt,
			"pending_since": pending.Since, "version": gorm.Expr("version + 1")})
	return result.RowsAffected == 1, result.Error
}

// SettleReportDueTime implements biz.ReportScheduleRepo.
func (s *Store) SettleReportDueTime(ctx context.Context, id, reportID string, result biz.DueResult, done bool) error {
	changes := map[string]any{"last_due_at": result.DueAt, "last_outcome": result.Outcome, "last_reason": result.Reason}
	if done {
		changes["pending_report_id"], changes["pending_due_at"], changes["pending_since"] = nil, nil, nil
	}
	return s.db.WithContext(ctx).Model(&reportSchedule{}).Where("id = ? AND pending_report_id = ?", id, reportID).
		UpdateColumns(changes).Error
}

// suspendSchedules disables the Scheduled Runs and report schedules in the
// Project that act for the user, unless they take part in it.
func suspendSchedules(tx *gorm.DB, projectID, userID string) error {
	if err := suspendScheduledRuns(tx, projectID, userID); err != nil {
		return err
	}
	return outsiders(tx.Model(&reportSchedule{}), "report_schedules.project_id", "report_schedules.owner_id", projectID, userID).
		Where("enabled").UpdateColumns(map[string]any{"enabled": false, "suspended_reason": biz.SuspendedOwnerRemoved,
		"next_run_at": nil, "pending_report_id": nil, "pending_due_at": nil, "pending_since": nil,
		"updated_at": time.Now().UTC(), "version": gorm.Expr("version + 1")}).Error
}
