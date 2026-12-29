package data

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type testRun struct {
	ID, ProjectID          string
	EnvironmentID          *string
	EnvironmentName        string
	WebBaseURL, APIBaseURL string
	LaunchedBy             *string
	// LaunchedByName comes from the users table.
	LaunchedByName    *string `gorm:"->"`
	ChatThreadID      *string
	RunPresetID       *string
	RunPresetName     string
	ScheduledRunID    *string
	ScheduledRunName  string
	Mode              biz.PlaywrightMode
	Files             []string `gorm:"serializer:json"`
	Tags              []string `gorm:"serializer:json"`
	Retries           int
	Refs              []testRunRef `gorm:"serializer:json"`
	AssetsCommit      string
	Status            biz.TestRunStatus
	Preview           biz.PreviewState
	SlowMotionMs      int64
	AuthStateID       *string
	AuthStateLabel    string
	TimeLimitAt       *time.Time
	PausedMs          int64
	Trace             biz.CaptureMode
	Video             biz.CaptureMode
	Screenshots       biz.CaptureMode
	FailureCode       biz.TestRunFailureCode
	FailureDetail     string
	Total             int
	Passed            int
	Failed            int
	Skipped           int
	Flaky             int
	ResultsTruncated  bool
	OmittedCount      int
	Omitted           []biz.OmittedArtifact `gorm:"serializer:json"`
	CreatedAt         time.Time
	WaitingSince      *time.Time
	StartedAt         *time.Time
	CancelRequestedAt *time.Time
	FinishedAt        *time.Time
}

// testRunRef is a biz.RepositoryRef as stored in a run.
type testRunRef struct {
	RepositoryID   string        `json:"repositoryId"`
	RepositoryName string        `json:"repositoryName"`
	Ref            string        `json:"ref"`
	Source         biz.RefSource `json:"source"`
	Status         biz.RefStatus `json:"status"`
	Commit         string        `json:"commit"`
}

func (row testRun) entity() biz.TestRun {
	refs := make([]biz.RepositoryRef, len(row.Refs))
	for i, r := range row.Refs {
		refs[i] = biz.RepositoryRef(r)
	}
	return biz.TestRun{ID: row.ID, ProjectID: row.ProjectID,
		Environment: biz.TargetEnvironment{ID: value(row.EnvironmentID), ProjectID: row.ProjectID, Name: row.EnvironmentName,
			WebBaseURL: row.WebBaseURL, APIBaseURL: row.APIBaseURL},
		LaunchedBy: biz.UserRef{ID: value(row.LaunchedBy), Name: value(row.LaunchedByName)}, ChatThreadID: value(row.ChatThreadID),
		Preset: biz.RunSource{ID: value(row.RunPresetID), Name: row.RunPresetName}, Schedule: biz.RunSource{ID: value(row.ScheduledRunID), Name: row.ScheduledRunName},
		Selection: biz.TestSelection{Mode: row.Mode, Files: row.Files, Tags: row.Tags, Retries: row.Retries,
			SlowMotion: time.Duration(row.SlowMotionMs) * time.Millisecond, AuthStateID: value(row.AuthStateID),
			Capture: biz.CaptureSettings{Trace: row.Trace, Video: row.Video, Screenshots: row.Screenshots}},
		AuthStateLabel: row.AuthStateLabel, TimeLimitAt: row.TimeLimitAt, Paused: time.Duration(row.PausedMs) * time.Millisecond,
		Refs: refs, AssetsCommit: row.AssetsCommit, Status: row.Status, Preview: row.Preview,
		Failure:          biz.TestRunFailure{Code: row.FailureCode, Detail: row.FailureDetail},
		Counts:           biz.TestCounts{Total: row.Total, Passed: row.Passed, Failed: row.Failed, Skipped: row.Skipped, Flaky: row.Flaky},
		ResultsTruncated: row.ResultsTruncated, Omitted: biz.OmittedArtifacts{Count: row.OmittedCount, Named: row.Omitted},
		CreatedAt: row.CreatedAt, WaitingSince: row.WaitingSince, StartedAt: row.StartedAt, CancelRequestedAt: row.CancelRequestedAt, FinishedAt: row.FinishedAt}
}

// notNil keeps an empty list from being stored as null.
func notNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// InsertTestRun implements biz.TestRunRepo.
func (s *Store) InsertTestRun(ctx context.Context, r biz.TestRun) error {
	refs := make([]testRunRef, len(r.Refs))
	for i, ref := range r.Refs {
		refs[i] = testRunRef(ref)
	}
	err := s.db.WithContext(ctx).Create(&testRun{ID: r.ID, ProjectID: r.ProjectID,
		EnvironmentID: optional(r.Environment.ID), EnvironmentName: r.Environment.Name, WebBaseURL: r.Environment.WebBaseURL, APIBaseURL: r.Environment.APIBaseURL,
		LaunchedBy: optional(r.LaunchedBy.ID), ChatThreadID: optional(r.ChatThreadID),
		RunPresetID: optional(r.Preset.ID), RunPresetName: r.Preset.Name, ScheduledRunID: optional(r.Schedule.ID), ScheduledRunName: r.Schedule.Name,
		Trace: r.Selection.Capture.Trace, Video: r.Selection.Capture.Video, Screenshots: r.Selection.Capture.Screenshots,
		Mode: r.Selection.Mode, Files: notNil(r.Selection.Files), Tags: notNil(r.Selection.Tags), Retries: r.Selection.Retries,
		SlowMotionMs: r.Selection.SlowMotion.Milliseconds(), AuthStateID: optional(r.Selection.AuthStateID), AuthStateLabel: r.AuthStateLabel, Refs: refs, Status: r.Status, Preview: r.Preview, Omitted: []biz.OmittedArtifact{}, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt}).Error
	switch {
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return biz.NotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.ErrTestRunExists
	}
	return err
}

// DeleteTestRun implements biz.TestRunRepo.
func (s *Store) DeleteTestRun(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var run testRun
		if err := tx.Select("project_id").Where("id = ?", id).Take(&run).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		var p project
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", run.ProjectID).Take(&p).Error; err != nil {
			return projectError(err)
		}
		if err := withdrawShares(tx, "share_links", "project_id = ? AND test_run_id = ?", "test_run_deleted", run.ProjectID, id); err != nil {
			return err
		}
		if err := withdrawShares(tx, "finding_share_links", "project_id = ? AND (origin_run_id = ? OR related_run_id::text = ?)", "test_run_deleted", run.ProjectID, id, id); err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&testRun{}).Error
	})
}

// testRunsWithUsers selects runs with the name of the user behind each.
func (s *Store) testRunsWithUsers(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&testRun{}).Select("test_runs.*, users.name AS launched_by_name").
		Joins("LEFT JOIN users ON users.id = test_runs.launched_by")
}

func testRunsToBiz(rows []testRun) []biz.TestRun {
	runs := make([]biz.TestRun, len(rows))
	for i, row := range rows {
		runs[i] = row.entity()
	}
	return runs
}

// TestRun implements biz.TestRunRepo.
func (s *Store) TestRun(ctx context.Context, projectID, id string) (biz.TestRun, error) {
	q := s.testRunsWithUsers(ctx).Where("test_runs.id = ?", id)
	if projectID != "" {
		q = q.Where("test_runs.project_id = ?", projectID)
	}
	var row testRun
	if err := q.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return biz.TestRun{}, biz.NotFound
		}
		return biz.TestRun{}, err
	}
	return row.entity(), nil
}

// TestRuns implements biz.TestRunRepo.
func (s *Store) TestRuns(ctx context.Context, projectID string, filter biz.TestRunFilter, offset, limit int) ([]biz.TestRun, int, error) {
	matching := func(q *gorm.DB) *gorm.DB {
		q = q.Where("test_runs.project_id = ?", projectID)
		for column, value := range map[string]string{"status": string(filter.Status), "mode": string(filter.Mode),
			"environment_id": filter.EnvironmentID, "chat_thread_id": filter.ChatThreadID,
			"run_preset_id": filter.PresetID, "scheduled_run_id": filter.ScheduleID} {
			if value != "" {
				q = q.Where(clause.Eq{Column: clause.Column{Table: "test_runs", Name: column}, Value: value})
			}
		}
		return q
	}
	var total int64
	if err := matching(s.db.WithContext(ctx).Model(&testRun{})).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		_, err := s.Projects(ctx, projectID)
		return nil, 0, err
	}
	var rows []testRun
	err := matching(s.testRunsWithUsers(ctx)).Order("test_runs.created_at DESC, test_runs.id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return testRunsToBiz(rows), int(total), err
}

// UnfinishedTestRuns implements biz.TestRunRepo.
func (s *Store) UnfinishedTestRuns(ctx context.Context, status biz.TestRunStatus, createdBefore time.Time) ([]biz.TestRun, error) {
	var rows []testRun
	err := s.db.WithContext(ctx).Where("status = ? AND finished_at IS NULL AND created_at < ?", status, createdBefore).Order("created_at, id").Find(&rows).Error
	return testRunsToBiz(rows), err
}

// changeTestRun applies changes to a run that has the given status.
func changeTestRun(db *gorm.DB, id string, status biz.TestRunStatus, changes map[string]any) (bool, error) {
	result := db.Model(&testRun{}).Where("id = ? AND status = ?", id, status).Updates(changes)
	return result.RowsAffected == 1, result.Error
}

// StartTestRun implements biz.TestRunRepo.
func (s *Store) StartTestRun(ctx context.Context, id string, environment biz.TargetEnvironment, at time.Time) (bool, error) {
	return changeTestRun(s.db.WithContext(ctx), id, biz.TestRunQueued, map[string]any{"status": biz.TestRunRunning, "started_at": at,
		"environment_name": environment.Name, "web_base_url": environment.WebBaseURL, "api_base_url": environment.APIBaseURL})
}

// SetTestRunAssets implements biz.TestRunRepo.
func (s *Store) SetTestRunAssets(ctx context.Context, id, commit string) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunRunning, map[string]any{"assets_commit": commit})
	return err
}

// SetTestRunWaiting implements biz.TestRunRepo.
func (s *Store) SetTestRunWaiting(ctx context.Context, id string, since time.Time) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunQueued, map[string]any{"waiting_since": since})
	return err
}

// SetTestRunPreview implements biz.TestRunRepo.
func (s *Store) SetTestRunPreview(ctx context.Context, id string, state biz.PreviewState) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunRunning, map[string]any{"preview": state})
	return err
}

// SetTestRunTimeLimit implements biz.TestRunRepo.
func (s *Store) SetTestRunTimeLimit(ctx context.Context, id string, at time.Time) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunRunning, map[string]any{"time_limit_at": at})
	return err
}

// AddTestRunPause implements biz.TestRunRepo.
func (s *Store) AddTestRunPause(ctx context.Context, id string, paused time.Duration) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunRunning, map[string]any{"paused_ms": gorm.Expr("paused_ms + ?", paused.Milliseconds())})
	return err
}

// RequestTestRunCancel implements biz.TestRunRepo.
func (s *Store) RequestTestRunCancel(ctx context.Context, id string, at time.Time) error {
	_, err := changeTestRun(s.db.WithContext(ctx), id, biz.TestRunRunning, map[string]any{"cancel_requested_at": at})
	return err
}

type testRunResult struct {
	RunID       string `gorm:"primaryKey"`
	TestID      string `gorm:"primaryKey"`
	Position    int
	Title, File string
	Line        int
	Status      biz.TestStatus
	Attempts    int
	DurationMs  int64
	Error       string
}

// SaveTestRunProgress implements biz.TestRunRepo.
func (s *Store) SaveTestRunProgress(ctx context.Context, id string, counts biz.TestCounts, truncated bool, results []biz.TestResult) (bool, error) {
	running := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		running, err = changeTestRun(tx, id, biz.TestRunRunning, map[string]any{"total": counts.Total, "passed": counts.Passed, "failed": counts.Failed,
			"skipped": counts.Skipped, "flaky": counts.Flaky, "results_truncated": truncated})
		if err != nil || !running || len(results) == 0 {
			return err
		}
		rows := make([]testRunResult, len(results))
		for i, r := range results {
			rows[i] = testRunResult{RunID: id, TestID: r.ID, Position: r.Position, Title: r.Title, File: r.File, Line: r.Line, Status: r.Status,
				Attempts: r.Attempts, DurationMs: r.Duration.Milliseconds(), Error: r.Error}
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "run_id"}, {Name: "test_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"title", "file", "status", "attempts", "duration_ms", "error"})}).CreateInBatches(rows, 500).Error
	})
	return running, err
}

// FinishTestRun implements biz.TestRunRepo.
func (s *Store) FinishTestRun(ctx context.Context, id string, from biz.TestRunStatus, end biz.TestRunEnd) (bool, error) {
	finished := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&testRun{}).Where("id = ? AND status = ?", id, from).
			Select("status", "failure_code", "failure_detail", "omitted_count", "omitted", "finished_at").
			Updates(&testRun{Status: end.Status, FailureCode: end.Failure.Code, FailureDetail: end.Failure.Detail,
				OmittedCount: end.Omitted.Count, Omitted: notNil(end.Omitted.Named), FinishedAt: &end.At})
		finished = result.RowsAffected == 1
		if result.Error != nil || !finished {
			return result.Error
		}
		if err := tx.Model(&testRun{}).Where("id = ? AND preview <> ?", id, biz.PreviewNone).Update("preview", biz.PreviewEnded).Error; err != nil {
			return err
		}
		if end.Status.Failed() {
			if err := addRunDelivery(tx, id, end.At); err != nil {
				return err
			}
		}
		return tx.Model(&testRunResult{}).Where("run_id = ? AND status = ?", id, biz.TestRunning).Update("status", biz.TestInterrupted).Error
	})
	return finished, err
}

// TestRunResults implements biz.TestRunRepo.
func (s *Store) TestRunResults(ctx context.Context, id string, status biz.TestStatus, offset, limit int) ([]biz.TestResult, int, error) {
	q := s.db.WithContext(ctx).Model(&testRunResult{}).Where("run_id = ?", id)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []testRunResult
	if err := q.Order("position").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	results := make([]biz.TestResult, len(rows))
	for i, r := range rows {
		results[i] = biz.TestResult{ID: r.TestID, Position: r.Position, Title: r.Title, File: r.File, Line: r.Line, Status: r.Status,
			Attempts: r.Attempts, Duration: time.Duration(r.DurationMs) * time.Millisecond, Error: r.Error}
	}
	return results, int(total), nil
}

// expireTestRunArtifacts stops serving the Test Artifacts of a Project's runs.
// It belongs into the transaction that deletes the Project, after which
// nothing tells whose they were. Retention removes them.
func expireTestRunArtifacts(tx *gorm.DB, projectID string) error {
	runs := tx.Model(&testRun{}).Select("id").Where("project_id = ?", projectID)
	return tx.Model(&artifact{}).Where("owner_type = ? AND owner_id IN (?)", biz.TestRunArtifacts, runs).
		Update("expires_at", time.Now().UTC()).Error
}
