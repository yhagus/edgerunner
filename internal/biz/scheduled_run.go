package biz

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	// MaxScheduledRuns is how many Scheduled Runs a Project can have.
	MaxScheduledRuns = 50
	// dispatchInterval is how often due schedules are looked for.
	dispatchInterval = 10 * time.Second
	// maxDispatch is how many schedules one dispatch handles. The next one
	// takes the rest.
	maxDispatch = 200
	// launchPatience is how long a due time is tried again when the platform
	// itself is the obstacle.
	launchPatience = time.Hour
	// scheduleUpdateAttempts is how often a change starts over because another
	// one was faster.
	scheduleUpdateAttempts = 5
)

// ScheduledRun launches the Test Runs of a Run Preset at recurring times.
type ScheduledRun struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	// Name is unique in the Project.
	Name   string
	Preset RunSource
	// Cron and TimeZone were checked by ParseCron.
	Cron, TimeZone string
	Enabled        bool
	// Suspended says why the platform disabled the schedule. It is empty for one
	// that is enabled or that a user paused, and stays until somebody enables it.
	Suspended SuspensionReason
	// Owner is the user the runs act for: the one who saved the schedule last.
	// It is zero after the account was deleted.
	Owner UserRef
	// NextRunAt is nil while the schedule is disabled.
	NextRunAt *time.Time
	// Pending is the due time that is being handled, or nil.
	Pending *PendingRun
	// Latest is what came of the latest due time, zero before the first one.
	Latest DueResult
	// LastRun is the latest Test Run of the schedule, or nil.
	LastRun *ScheduledTestRun
	Webhook Webhook
	// LastDelivery is the latest message of the webhook, or nil.
	LastDelivery *WebhookDelivery
	// Version counts the changes.
	Version int
}

// PendingRun is a due time that a worker took.
type PendingRun struct {
	// RunID is the ID that its Test Run has or will get.
	RunID string
	DueAt time.Time
	// Since is when the worker took it.
	Since time.Time
}

// DueResult is what came of a due time.
type DueResult struct {
	DueAt   time.Time
	Outcome DueOutcome
	// Reason is empty when a run was launched.
	Reason DueReason
}

// DueOutcome says what a schedule did at a due time.
type DueOutcome string

// The outcomes.
const (
	DueLaunched DueOutcome = "launched"
	DueSkipped  DueOutcome = "skipped"
	// DueFailed means that no Test Run could be created.
	DueFailed DueOutcome = "failed"
)

// DueReason says why a due time has no Test Run.
type DueReason string

// The reasons.
const (
	DuePreviousActive     DueReason = "PREVIOUS_RUN_ACTIVE"
	DueOwnerDeleted       DueReason = "OWNER_DELETED"
	DueOwnerDeactivated   DueReason = "OWNER_DEACTIVATED"
	DueOwnerNotPermitted  DueReason = "OWNER_NOT_PERMITTED"
	DueEnvironmentMissing DueReason = "ENVIRONMENT_MISSING"
	DueAuthStateMissing   DueReason = "AUTH_STATE_MISSING"
	// DueInternal is tried again for launchPatience.
	DueInternal DueReason = "INTERNAL"
)

var dueReasonMessages = map[DueReason]string{
	DuePreviousActive:     "The previous Test Run of the schedule was still going on.",
	DueOwnerDeleted:       "The account the schedule acts for was deleted. Save the schedule to take it over.",
	DueOwnerDeactivated:   "The account the schedule acts for is deactivated. Save the schedule to take it over.",
	DueOwnerNotPermitted:  "The user the schedule acts for may no longer launch Test Runs, or not with the Browser Auth State of the Run Preset. Save the schedule to take it over.",
	DueEnvironmentMissing: "The Target Environment of the Run Preset was deleted. Choose another one.",
	DueAuthStateMissing:   "The Browser Auth State of the Run Preset was deleted. Choose another one, or none to test signed out.",
	DueInternal:           "The Test Run could not be created. See the server logs.",
}

// Message explains the reason to a user.
func (r DueReason) Message() string { return dueReasonMessages[r] }

// SuspensionReason says why the platform disabled a schedule.
type SuspensionReason string

const (
	// SuspendedOwnerRemoved means that the user the schedule acted for was removed
	// from the Project.
	SuspendedOwnerRemoved SuspensionReason = "OWNER_REMOVED"
	// SuspendedOwnerWithoutAccess means that the user the schedule acted for had no
	// access when existing Projects became private. Only migration 00179 sets it.
	SuspendedOwnerWithoutAccess SuspensionReason = "OWNER_WITHOUT_ACCESS"
)

var suspensionMessages = map[SuspensionReason]string{
	SuspendedOwnerRemoved:       "The user the schedule acted for was removed from the Project. Enable the schedule to go on with it.",
	SuspendedOwnerWithoutAccess: "The Project became private, and the user the schedule acted for was not a member. Enable the schedule to go on with it.",
}

// Message explains the reason to a user.
func (r SuspensionReason) Message() string { return suspensionMessages[r] }

// ScheduledTestRun is what a schedule shows of its latest Test Run.
type ScheduledTestRun struct {
	ID         string
	Status     TestRunStatus
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// ScheduledRunPatch lists the changes to a Scheduled Run; nil fields stay as
// they are.
type ScheduledRunPatch struct {
	Name, PresetID, Cron, TimeZone *string
	Enabled                        *bool
}

// onlyDisables reports whether the patch does nothing but stop the schedule.
func (patch ScheduledRunPatch) onlyDisables() bool {
	return patch.Name == nil && patch.PresetID == nil && patch.Cron == nil && patch.TimeZone == nil && patch.Enabled != nil && !*patch.Enabled
}

// ScheduledRunRepo stores Scheduled Runs. One of another Project is NotFound,
// the same as one that does not exist.
//
// None that is enabled is stored for an owner who does not take part in the
// Project: it is suspended with SuspendedOwnerRemoved instead, also when the
// owner is removed at the same moment.
type ScheduledRunRepo interface {
	// ScheduledRuns returns the Scheduled Run with the given ID, or all of the
	// Project ordered by name when id is empty. An empty projectID stands for
	// any Project, but not both can be empty. It returns NotFound for an unknown
	// Project.
	ScheduledRuns(ctx context.Context, projectID, id string) ([]ScheduledRun, error)
	// InsertScheduledRun returns ScheduledRunNameTaken, and
	// ScheduledRunLimitReached when the Project already has limit schedules.
	InsertScheduledRun(ctx context.Context, s ScheduledRun, limit int) error
	// UpdateScheduledRun stores s except for its Latest. A disabled schedule
	// drops its Pending. ok is false, and nothing stored, when the schedule is
	// not at the version of s any more.
	UpdateScheduledRun(ctx context.Context, s ScheduledRun) (ok bool, err error)
	DeleteScheduledRun(ctx context.Context, projectID, id string) error

	// DueScheduledRuns returns the schedules with a NextRunAt that is not after
	// now, or with a Pending.
	DueScheduledRuns(ctx context.Context, now time.Time, limit int) ([]ScheduledRun, error)
	// TakeDueTime replaces the NextRunAt of s by next and makes pending its
	// Pending. ok is false when the schedule is not at the version of s any more,
	// so that only one worker takes a due time.
	TakeDueTime(ctx context.Context, s ScheduledRun, pending PendingRun, next time.Time) (ok bool, err error)
	// SettleDueTime stores the result of the schedule's due time with that
	// runID, and with done also ends it. It does nothing for another one. The
	// end of a time that is DueFailed is stored together with a WebhookDelivery,
	// if the schedule has a webhook that did not get its reason since a run was
	// launched.
	SettleDueTime(ctx context.Context, id, runID string, result DueResult, done bool, now time.Time) error
	// ActiveScheduledRun returns the ID of a Test Run of the schedule that has
	// not ended, or empty.
	ActiveScheduledRun(ctx context.Context, id string) (string, error)
}

// ScheduledRunUsecase manages Scheduled Runs and launches them when they are
// due.
type ScheduledRunUsecase struct {
	Repo    ScheduledRunRepo
	Presets RunPresetUsecase
	Users   ProjectAccessReader
	Cipher  *SecretCipher
	Audit   *Auditor
	// AllowLocalWebhooks accepts webhooks on a loopback address, for tests.
	AllowLocalWebhooks bool
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
}

func (uc ScheduledRunUsecase) now() time.Time {
	if uc.Now != nil {
		return uc.Now()
	}
	return time.Now().UTC()
}

// Create adds a Scheduled Run to the Project, which acts for the user by.
// webhook is nil without one.
func (uc ScheduledRunUsecase) Create(ctx context.Context, by Profile, projectID string, in ScheduledRunPatch, webhook *NewWebhook) (_ ScheduledRun, err error) {
	event := projectEvent(AuditScheduledRunCreate, TargetScheduledRun, projectID, "")
	defer func() { uc.Audit.Result(ctx, event, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return ScheduledRun{}, err
	}
	now := uc.now()
	s := ScheduledRun{ID: id.String(), ProjectID: projectID, CreatedAt: now, UpdatedAt: now, Version: 1}
	if err := uc.apply(ctx, by, &s, in); err != nil {
		return ScheduledRun{}, err
	}
	event.TargetID, event.Details["name"], event.Details["run_preset_id"] = s.ID, s.Name, s.Preset.ID
	if webhook != nil {
		if s.Webhook, err = uc.sealWebhook(s.ID, "webhook.", *webhook); err != nil {
			return ScheduledRun{}, err
		}
		event.Details["webhook"] = string(webhook.Kind)
	}
	if err := uc.Repo.InsertScheduledRun(ctx, s, MaxScheduledRuns); err != nil {
		return ScheduledRun{}, err
	}
	return uc.Find(ctx, projectID, s.ID)
}

// Update applies patch to a Scheduled Run for the user by, who becomes its
// owner unless the patch only disables it. Otherwise a user could make a
// schedule do something with the rights of somebody else.
func (uc ScheduledRunUsecase) Update(ctx context.Context, by Profile, projectID, id string, patch ScheduledRunPatch) (_ ScheduledRun, err error) {
	event := projectEvent(AuditScheduledRunUpdate, TargetScheduledRun, projectID, id)
	event.Details["changed"] = setFields(patchField{"name", patch.Name != nil}, patchField{"run_preset", patch.PresetID != nil}, patchField{"cron", patch.Cron != nil},
		patchField{"time_zone", patch.TimeZone != nil}, patchField{"enabled", patch.Enabled != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.change(ctx, projectID, id, func(s *ScheduledRun) error { return uc.apply(ctx, by, s, patch) })
}

// change stores what do makes of a Scheduled Run.
func (uc ScheduledRunUsecase) change(ctx context.Context, projectID, id string, do func(s *ScheduledRun) error) (ScheduledRun, error) {
	for range scheduleUpdateAttempts {
		s, err := uc.Find(ctx, projectID, id)
		if err != nil {
			return ScheduledRun{}, err
		}
		if err := do(&s); err != nil {
			return ScheduledRun{}, err
		}
		s.UpdatedAt = uc.now()
		saved, err := uc.Repo.UpdateScheduledRun(ctx, s)
		if err != nil {
			return ScheduledRun{}, err
		}
		if saved {
			return uc.Find(ctx, projectID, id)
		}
	}
	return ScheduledRun{}, Unavailable
}

// apply changes s as patch says, for the user by.
func (uc ScheduledRunUsecase) apply(ctx context.Context, by Profile, s *ScheduledRun, patch ScheduledRunPatch) error {
	if !patch.onlyDisables() {
		if !by.May(PermissionLaunchRun) {
			return Forbidden
		}
		s.Owner = by.Ref()
	}
	if patch.PresetID != nil && *patch.PresetID != s.Preset.ID {
		preset, err := uc.Presets.Find(ctx, s.ProjectID, *patch.PresetID)
		if errors.Is(err, NotFound) {
			return &InvalidField{Code: InvalidScheduledRun, Field: "runPresetId", Reason: "Must be a Run Preset of the Project"}
		}
		if err != nil {
			return err
		}
		s.Preset = RunSource{ID: preset.ID, Name: preset.Name}
	}
	wasEnabled := s.Enabled
	set(&s.Name, patch.Name)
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
		s.NextRunAt = new(schedule.Next(uc.now()))
	}
	return nil
}

// Delete removes a Scheduled Run with its webhook. Its Test Runs stay.
func (uc ScheduledRunUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditScheduledRunDelete, TargetScheduledRun, projectID, id), err)
	}()
	return uc.Repo.DeleteScheduledRun(ctx, projectID, id)
}

// Find returns a Scheduled Run of the Project, or NotFound.
func (uc ScheduledRunUsecase) Find(ctx context.Context, projectID, id string) (ScheduledRun, error) {
	schedules, err := uc.Repo.ScheduledRuns(ctx, projectID, id)
	if err != nil {
		return ScheduledRun{}, err
	}
	return schedules[0], nil
}

// DispatchJob returns the periodic job that runs Dispatch.
func (uc ScheduledRunUsecase) DispatchJob() PeriodicJob {
	return PeriodicJob{Name: "scheduled_runs.dispatch", Every: dispatchInterval, Run: uc.Dispatch}
}

// Dispatch launches the Test Runs of all due schedules. Any number of workers
// may do so at the same time, and one may stop at any point: each due time gets
// at most one run, and none is forgotten.
//
// However many times a schedule missed, for example because no worker ran, it
// launches one run and goes on with the next time in the future.
func (uc ScheduledRunUsecase) Dispatch(ctx context.Context) error {
	due, err := uc.Repo.DueScheduledRuns(ctx, uc.now(), maxDispatch)
	if err != nil {
		return fmt.Errorf("list due scheduled runs: %w", err)
	}
	var failed error
	for _, s := range due {
		if ctx.Err() != nil {
			break // The next dispatch goes on.
		}
		if err := uc.dispatch(ctx, s); err != nil {
			failed = errors.Join(failed, fmt.Errorf("scheduled run %s: %w", s.ID, err))
		}
	}
	return failed
}

func (uc ScheduledRunUsecase) dispatch(ctx context.Context, s ScheduledRun) error {
	now := uc.now()
	if s.NextRunAt != nil && !s.NextRunAt.After(now) {
		if err := uc.giveUp(ctx, s, now); err != nil {
			return err
		}
		schedule, err := ParseCron(s.Cron, s.TimeZone)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		pending := PendingRun{RunID: id.String(), DueAt: *s.NextRunAt, Since: now}
		taken, err := uc.Repo.TakeDueTime(ctx, s, pending, schedule.Next(now))
		if err != nil || !taken { // Another worker took it, or a user changed it.
			return err
		}
		s.Pending = &pending
	}
	if s.Pending == nil {
		return nil
	}
	result, err := uc.launch(ctx, s)
	if err != nil {
		result = DueResult{Outcome: DueFailed, Reason: DueInternal}
	}
	result.DueAt = s.Pending.DueAt
	done := err == nil || now.Sub(s.Pending.Since) > launchPatience
	return errors.Join(err, uc.Repo.SettleDueTime(ctx, s.ID, s.Pending.RunID, result, done, now))
}

// giveUp ends a due time that is still pending when the next one comes.
func (uc ScheduledRunUsecase) giveUp(ctx context.Context, s ScheduledRun, now time.Time) error {
	if s.Pending == nil {
		return nil
	}
	result := DueResult{DueAt: s.Pending.DueAt, Outcome: DueLaunched}
	_, err := uc.Presets.Runs.Find(ctx, s.ProjectID, s.Pending.RunID)
	if errors.Is(err, NotFound) {
		result.Outcome, result.Reason = DueFailed, DueInternal
	} else if err != nil {
		return err
	}
	return uc.Repo.SettleDueTime(ctx, s.ID, s.Pending.RunID, result, true, now)
}

// launch creates the Test Run of the due time that is pending, unless there is
// one already. An error means that trying again may help.
func (uc ScheduledRunUsecase) launch(ctx context.Context, s ScheduledRun) (DueResult, error) {
	failed := func(reason DueReason) (DueResult, error) { return DueResult{Outcome: DueFailed, Reason: reason}, nil }
	launched := DueResult{Outcome: DueLaunched}
	_, err := uc.Presets.Runs.Find(ctx, s.ProjectID, s.Pending.RunID)
	if err == nil {
		return launched, nil // By a worker that crashed afterwards.
	}
	if !errors.Is(err, NotFound) {
		return DueResult{}, err
	}
	active, err := uc.Repo.ActiveScheduledRun(ctx, s.ID)
	if err != nil {
		return DueResult{}, err
	}
	switch active {
	case "":
	case s.Pending.RunID:
		return launched, nil
	default:
		return DueResult{Outcome: DueSkipped, Reason: DuePreviousActive}, nil
	}
	reason, err := checkScheduleOwner(ctx, uc.Users, s.ProjectID, s.Owner.ID, PermissionLaunchRun)
	if err != nil {
		return DueResult{}, err
	}
	if reason != "" {
		return failed(reason)
	}
	preset, err := uc.Presets.Find(ctx, s.ProjectID, s.Preset.ID)
	if err != nil {
		return DueResult{}, err
	}
	run, err := preset.newRun(scheduledMode(preset.Selection.Mode))
	if errors.Is(err, RunPresetEnvironmentMissing) {
		return failed(DueEnvironmentMissing)
	}
	if errors.Is(err, RunPresetAuthStateMissing) {
		return failed(DueAuthStateMissing)
	}
	if err != nil {
		return DueResult{}, err
	}
	// Nobody watches, so the recordings have to tell everything.
	run.Selection.Capture = captureAll
	run.ID, run.LaunchedBy, run.Schedule = s.Pending.RunID, s.Owner.ID, RunSource{ID: s.ID, Name: s.Name}
	_, err = uc.Presets.Runs.Create(ctx, run)
	switch {
	case errors.Is(err, Forbidden):
		return failed(DueOwnerNotPermitted)
	case errors.Is(err, UnknownBrowserAuthState): // Deleted a moment ago.
		return failed(DueAuthStateMissing)
	case err != nil:
		return DueResult{}, err
	}
	return launched, nil
}

// scheduledMode returns the mode of the scheduled runs of a preset: always
// without a screen.
func scheduledMode(mode PlaywrightMode) PlaywrightMode {
	if mode == PlaywrightAPI {
		return PlaywrightAPI
	}
	return PlaywrightHeadless
}

// checkScheduleOwner returns why a schedule of the Project may not act for the
// user now, who needs permission for it, or empty.
func checkScheduleOwner(ctx context.Context, users ProjectAccessReader, projectID, id, permission string) (DueReason, error) {
	if id == "" {
		return DueOwnerDeleted, nil
	}
	owner, err := users.Profile(ctx, id)
	switch {
	case errors.Is(err, NotFound):
		return DueOwnerDeleted, nil
	case err != nil:
		return "", err
	case !owner.Active():
		return DueOwnerDeactivated, nil
	}
	access, err := FindProjectAccess(ctx, users, owner, projectID)
	if errors.Is(err, NotFound) || err == nil && !access.May(permission) {
		return DueOwnerNotPermitted, nil
	}
	return "", err
}
