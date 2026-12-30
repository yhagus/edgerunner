package biz

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// permissionPrepareReport is what the owner of a report schedule needs.
const permissionPrepareReport = "user_acceptance:create"

// ReportSchedule prepares Progress Report drafts of an Acceptance Review at
// recurring times.
type ReportSchedule struct {
	ID, ProjectID, ReviewID string
	// ReviewName is read with the schedule.
	ReviewName string
	Template   ReportTemplate
	// Cron and TimeZone were checked by ParseCron.
	Cron, TimeZone string
	Enabled        bool
	// Suspended and Owner are as those of a ScheduledRun.
	Suspended SuspensionReason
	Owner     UserRef
	// NextRunAt is nil while the schedule is disabled.
	NextRunAt *time.Time
	// Pending is the due time that is being handled, or nil.
	Pending *PendingReport
	// Latest is what came of the latest due time, zero before the first one.
	Latest DueResult
	// LatestReportID is the latest draft of the schedule, or empty.
	LatestReportID       string
	CreatedAt, UpdatedAt time.Time
	// Version counts the changes.
	Version int
}

// PendingReport is a due time that a worker took.
type PendingReport struct {
	// ReportID is the ID that its draft has or will get.
	ReportID string
	DueAt    time.Time
	// Since is when the worker took it.
	Since time.Time
}

// DuePrepared is the DueOutcome of a due time with a draft.
const DuePrepared DueOutcome = "prepared"

var reportDueMessages = map[DueReason]string{
	DueOwnerDeleted:      "The account the schedule prepares for was deleted. Save the schedule to take it over.",
	DueOwnerDeactivated:  "The account the schedule prepares for is deactivated. Save the schedule to take it over.",
	DueOwnerNotPermitted: "The user the schedule prepares for may no longer prepare reports. Save the schedule to take it over.",
	DueInternal:          "The draft could not be prepared. See the server logs.",
}

// ReportDueMessage explains to a user why a report schedule prepared no draft.
func ReportDueMessage(r DueReason) string { return reportDueMessages[r] }

// ReportSchedulePatch lists the changes to a report schedule; nil fields stay
// as they are.
type ReportSchedulePatch struct {
	Template       *ReportTemplate
	Cron, TimeZone *string
	Enabled        *bool
}

// onlyDisables reports whether the patch does nothing but stop the schedule.
func (patch ReportSchedulePatch) onlyDisables() bool {
	return patch.Template == nil && patch.Cron == nil && patch.TimeZone == nil && patch.Enabled != nil && !*patch.Enabled
}

// ReportScheduleRepo stores report schedules. One of another Project is
// NotFound.
//
// As with ScheduledRunRepo, none that is enabled is stored for an owner who
// does not take part in the Project: it is suspended instead.
type ReportScheduleRepo interface {
	// ReportSchedules returns the schedules of a Project, or of one review, by
	// review name and template.
	ReportSchedules(ctx context.Context, projectID, reviewID string) ([]ReportSchedule, error)
	ReportSchedule(ctx context.Context, projectID, id string) (ReportSchedule, error)
	// InsertReportSchedule returns ReportScheduleExists when the review has one
	// with that template.
	InsertReportSchedule(ctx context.Context, s ReportSchedule) error
	// UpdateReportSchedule stores s except for its Latest, with the errors of
	// InsertReportSchedule. A disabled schedule drops its Pending. ok is false,
	// and nothing stored, when the schedule is not at the version of s any more.
	UpdateReportSchedule(ctx context.Context, s ReportSchedule) (ok bool, err error)
	DeleteReportSchedule(ctx context.Context, projectID, id string) error

	// DueReportSchedules returns the schedules with a NextRunAt that is not
	// after now, or with a Pending.
	DueReportSchedules(ctx context.Context, now time.Time, limit int) ([]ReportSchedule, error)
	// TakeReportDueTime replaces the NextRunAt of s by next and makes pending its
	// Pending. ok is false when the schedule is not at the version of s any more.
	TakeReportDueTime(ctx context.Context, s ReportSchedule, pending PendingReport, next time.Time) (ok bool, err error)
	// SettleReportDueTime stores the result of the due time with that reportID,
	// and with done also ends it. It does nothing for another one.
	SettleReportDueTime(ctx context.Context, id, reportID string, result DueResult, done bool) error
}

// ReportScheduleUsecase manages report schedules and prepares their drafts when
// they are due.
type ReportScheduleUsecase struct {
	Repo    ReportScheduleRepo
	Reports ReportUsecase
	Users   ProjectAccessReader
	Audit   *Auditor
}

// List is ReportScheduleRepo.ReportSchedules; an empty reviewID lists all of
// the Project's.
func (uc ReportScheduleUsecase) List(ctx context.Context, projectID, reviewID string) ([]ReportSchedule, error) {
	if reviewID != "" && uuid.Validate(reviewID) != nil {
		return nil, invalidReport("reviewId", "Must be a UUID")
	}
	return uc.Repo.ReportSchedules(ctx, projectID, reviewID)
}

// Find returns a report schedule of the Project, or NotFound.
func (uc ReportScheduleUsecase) Find(ctx context.Context, projectID, id string) (ReportSchedule, error) {
	return uc.Repo.ReportSchedule(ctx, projectID, id)
}

// Create adds a schedule for a confirmed review, which prepares drafts for the
// user by. An empty template stands for ExecutiveSummary.
func (uc ReportScheduleUsecase) Create(ctx context.Context, by Profile, projectID, reviewID string, in ReportSchedulePatch) (_ ReportSchedule, err error) {
	event := projectEvent(AuditReportScheduleCreate, TargetReportSchedule, projectID, "")
	defer func() { uc.Audit.Result(ctx, event, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return ReportSchedule{}, err
	}
	review, err := uc.Reports.Progress.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if errors.Is(err, NotFound) {
		return ReportSchedule{}, invalidReport("reviewId", "Must be an Acceptance Review of the Project")
	}
	if err != nil {
		return ReportSchedule{}, err
	}
	if !review.Confirmed() {
		return ReportSchedule{}, AcceptanceReviewNotConfirmed
	}
	now := databaseNow()
	s := ReportSchedule{ID: id.String(), ProjectID: projectID, ReviewID: review.ID, Template: ExecutiveSummary,
		CreatedAt: now, UpdatedAt: now, Version: 1}
	if err := s.apply(by, in, now); err != nil {
		return ReportSchedule{}, err
	}
	event.TargetID = s.ID
	if err := uc.Repo.InsertReportSchedule(ctx, s); err != nil {
		return ReportSchedule{}, err
	}
	return uc.Find(ctx, projectID, s.ID)
}

// Update applies patch for the user by, who becomes the owner unless the patch
// only disables the schedule.
func (uc ReportScheduleUsecase) Update(ctx context.Context, by Profile, projectID, id string, patch ReportSchedulePatch) (_ ReportSchedule, err error) {
	event := projectEvent(AuditReportScheduleUpdate, TargetReportSchedule, projectID, id)
	event.Details["changed"] = setFields(patchField{"template", patch.Template != nil}, patchField{"cron", patch.Cron != nil},
		patchField{"time_zone", patch.TimeZone != nil}, patchField{"enabled", patch.Enabled != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	for range scheduleUpdateAttempts {
		s, err := uc.Find(ctx, projectID, id)
		if err != nil {
			return ReportSchedule{}, err
		}
		now := databaseNow()
		if err := s.apply(by, patch, now); err != nil {
			return ReportSchedule{}, err
		}
		s.UpdatedAt = now
		saved, err := uc.Repo.UpdateReportSchedule(ctx, s)
		if err != nil {
			return ReportSchedule{}, err
		}
		if saved {
			return uc.Find(ctx, projectID, id)
		}
	}
	return ReportSchedule{}, Unavailable
}

// apply changes s as patch says, for the user by.
func (s *ReportSchedule) apply(by Profile, patch ReportSchedulePatch, now time.Time) error {
	if !patch.onlyDisables() {
		if !by.May(permissionPrepareReport) {
			return Forbidden
		}
		s.Owner = by.Ref()
	}
	wasEnabled := s.Enabled
	set(&s.Template, patch.Template)
	set(&s.Cron, patch.Cron)
	set(&s.TimeZone, patch.TimeZone)
	set(&s.Enabled, patch.Enabled)
	schedule, err := ParseCron(s.Cron, s.TimeZone)
	if err != nil {
		return err
	}
	if s.Enabled {
		s.Suspended = ""
	}
	switch {
	case !s.Enabled:
		s.NextRunAt, s.Pending = nil, nil
	case !wasEnabled || patch.Cron != nil || patch.TimeZone != nil:
		// From now on: times that passed while it was disabled don't count.
		s.NextRunAt = new(schedule.Next(now))
	}
	return nil
}

// Delete removes a schedule. Its drafts stay.
func (uc ReportScheduleUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditReportScheduleDelete, TargetReportSchedule, projectID, id), err)
	}()
	return uc.Repo.DeleteReportSchedule(ctx, projectID, id)
}

// DispatchJob returns the periodic job that runs Dispatch.
func (uc ReportScheduleUsecase) DispatchJob() PeriodicJob {
	return PeriodicJob{Name: "report_schedules.dispatch", Every: dispatchInterval, Run: uc.Dispatch}
}

// Dispatch prepares the drafts of all due schedules. As
// ScheduledRunUsecase.Dispatch, it gives each due time at most one draft and
// forgets none, however many workers run it.
func (uc ReportScheduleUsecase) Dispatch(ctx context.Context) error {
	due, err := uc.Repo.DueReportSchedules(ctx, databaseNow(), maxDispatch)
	if err != nil {
		return fmt.Errorf("list due report schedules: %w", err)
	}
	var failed error
	for _, s := range due {
		if ctx.Err() != nil {
			break // The next dispatch goes on.
		}
		if err := uc.dispatch(ctx, s); err != nil {
			failed = errors.Join(failed, fmt.Errorf("report schedule %s: %w", s.ID, err))
		}
	}
	return failed
}

// dispatch takes the due time of s, unless one is pending already, and prepares
// its draft. A pending one that could not be prepared is tried again for
// launchPatience, also when the next one has come meanwhile.
func (uc ReportScheduleUsecase) dispatch(ctx context.Context, s ReportSchedule) error {
	now := databaseNow()
	if s.Pending == nil {
		if s.NextRunAt == nil || s.NextRunAt.After(now) {
			return nil
		}
		schedule, err := ParseCron(s.Cron, s.TimeZone)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		pending := PendingReport{ReportID: id.String(), DueAt: *s.NextRunAt, Since: now}
		taken, err := uc.Repo.TakeReportDueTime(ctx, s, pending, schedule.Next(now))
		if err != nil || !taken { // Another worker took it, or a user changed it.
			return err
		}
		s.Pending = &pending
	}
	result, err := uc.prepare(ctx, s)
	if err != nil {
		result = DueResult{Outcome: DueFailed, Reason: DueInternal}
	}
	result.DueAt = s.Pending.DueAt
	done := err == nil || now.Sub(s.Pending.Since) > launchPatience
	return errors.Join(err, uc.Repo.SettleReportDueTime(ctx, s.ID, s.Pending.ReportID, result, done))
}

// prepare drafts the report of the due time that is pending, unless it has one
// already. An error means that trying again may help.
func (uc ReportScheduleUsecase) prepare(ctx context.Context, s ReportSchedule) (DueResult, error) {
	prepared := DueResult{Outcome: DuePrepared}
	_, err := uc.Reports.Repo.AcceptanceReport(ctx, s.ProjectID, s.Pending.ReportID)
	if err == nil {
		return prepared, nil // By a worker that crashed afterwards.
	}
	if !errors.Is(err, NotFound) {
		return DueResult{}, err
	}
	reason, err := checkScheduleOwner(ctx, uc.Users, s.ProjectID, s.Owner.ID, permissionPrepareReport)
	if err != nil {
		return DueResult{}, err
	}
	if reason != "" {
		return DueResult{Outcome: DueFailed, Reason: reason}, nil
	}
	_, err = uc.Reports.Prepare(ctx, PrepareReport{ProjectID: s.ProjectID, ReviewID: s.ReviewID, Type: ProgressReport,
		Template: s.Template, By: s.Owner,
		Occurrence: &ReportOccurrence{ReportID: s.Pending.ReportID, ScheduleID: s.ID, DueAt: s.Pending.DueAt}})
	if err != nil && !errors.Is(err, ReportOccurrencePrepared) {
		return DueResult{}, err
	}
	return prepared, nil
}
