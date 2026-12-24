package biz

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// MaxRunPresets is how many Run Presets a Project can have.
const MaxRunPresets = 100

// RunPreset is a saved Test Run configuration of a Project.
type RunPreset struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	// Name is unique in the Project.
	Name, Description string
	// EnvironmentID is empty after the Target Environment was deleted.
	EnvironmentID, EnvironmentName string
	// Selection is that of the runs. Its SlowMotion counts only for a run whose
	// browser can be watched, whatever the mode is here.
	Selection TestSelection
	// AuthStateLabel is that of Selection.AuthStateID. It stays when the Browser
	// Auth State is deleted: then the preset cannot be launched until somebody
	// chooses another state, or none.
	AuthStateLabel string
}

// RunPresetPatch lists the changes to a Run Preset; nil fields stay as they
// are.
type RunPresetPatch struct {
	Name, Description, EnvironmentID *string
	Mode                             *PlaywrightMode
	Files, Tags                      *[]string
	Retries                          *int
	SlowMotion                       *time.Duration
	Capture                          *CaptureSettings
	// AuthStateID chooses a Browser Auth State of the Target Environment, or none
	// when it is empty.
	AuthStateID *string
}

func (patch RunPresetPatch) apply(p *RunPreset) {
	set(&p.Name, patch.Name)
	set(&p.Description, patch.Description)
	set(&p.EnvironmentID, patch.EnvironmentID)
	set(&p.Selection.Mode, patch.Mode)
	set(&p.Selection.Files, patch.Files)
	set(&p.Selection.Tags, patch.Tags)
	set(&p.Selection.Retries, patch.Retries)
	set(&p.Selection.SlowMotion, patch.SlowMotion)
	set(&p.Selection.Capture, patch.Capture)
	p.Selection.Capture = p.Selection.Capture.complete()
	if patch.AuthStateID != nil {
		p.Selection.AuthStateID, p.AuthStateLabel = *patch.AuthStateID, ""
	}
}

// set replaces field unless value is nil.
func set[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// RunPresetRepo stores Run Presets. One of another Project is NotFound, the
// same as one that does not exist.
type RunPresetRepo interface {
	// RunPresets returns the Project's Run Preset with the given ID, or all of
	// them ordered by name when id is empty. It returns NotFound for an unknown
	// Project.
	RunPresets(ctx context.Context, projectID, id string) ([]RunPreset, error)
	// InsertRunPreset returns RunPresetNameTaken, and RunPresetLimitReached when
	// the Project already has limit presets.
	InsertRunPreset(ctx context.Context, p RunPreset, limit int) error
	// UpdateRunPreset stores what change makes of the Run Preset. Changes of one
	// preset take turns. It returns the error of change, which prevents it, and
	// RunPresetNameTaken for a name in use.
	UpdateRunPreset(ctx context.Context, projectID, id string, change func(p *RunPreset) error) error
	// DeleteRunPreset returns RunPresetInUse while a Scheduled Run uses it.
	DeleteRunPreset(ctx context.Context, projectID, id string) error

	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
}

// RunPresetUsecase manages the Run Presets of a Project and launches them.
type RunPresetUsecase struct {
	Repo  RunPresetRepo
	Runs  TestRunUsecase
	Audit *Auditor
}

// Create adds a preset with the values of in to the Project, for the user by.
func (uc RunPresetUsecase) Create(ctx context.Context, by Profile, projectID string, in RunPresetPatch) (_ RunPreset, err error) {
	event := runPresetEvent(AuditRunPresetCreate, projectID, "")
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.check(ctx, by, projectID, in); err != nil {
		return RunPreset{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return RunPreset{}, err
	}
	now := time.Now().UTC()
	p := RunPreset{ID: id.String(), ProjectID: projectID, CreatedAt: now, UpdatedAt: now}
	in.apply(&p)
	if err := uc.checkAuthState(ctx, &p, in); err != nil {
		return RunPreset{}, err
	}
	event.TargetID, event.Details["name"] = p.ID, p.Name
	if err := uc.Repo.InsertRunPreset(ctx, p, MaxRunPresets); err != nil {
		return RunPreset{}, err
	}
	return uc.Find(ctx, projectID, p.ID)
}

// Update applies patch to a preset, for the user by.
func (uc RunPresetUsecase) Update(ctx context.Context, by Profile, projectID, id string, patch RunPresetPatch) (_ RunPreset, err error) {
	event := runPresetEvent(AuditRunPresetUpdate, projectID, id)
	event.Details["changed"] = setFields(patchField{"name", patch.Name != nil}, patchField{"description", patch.Description != nil},
		patchField{"environment", patch.EnvironmentID != nil}, patchField{"mode", patch.Mode != nil}, patchField{"files", patch.Files != nil},
		patchField{"tags", patch.Tags != nil}, patchField{"retries", patch.Retries != nil}, patchField{"slow_motion", patch.SlowMotion != nil},
		patchField{"capture", patch.Capture != nil}, patchField{"auth_state", patch.AuthStateID != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.check(ctx, by, projectID, patch); err != nil {
		return RunPreset{}, err
	}
	err = uc.Repo.UpdateRunPreset(ctx, projectID, id, func(p *RunPreset) error {
		patch.apply(p)
		p.UpdatedAt = time.Now().UTC()
		return uc.checkAuthState(ctx, p, patch)
	})
	if err != nil {
		return RunPreset{}, err
	}
	return uc.Find(ctx, projectID, id)
}

// check returns an *InvalidField for a value that no preset of the Project can
// have, and Forbidden for a Browser Auth State that by may not use.
func (uc RunPresetUsecase) check(ctx context.Context, by Profile, projectID string, patch RunPresetPatch) error {
	if patch.AuthStateID != nil && *patch.AuthStateID != "" && !may(by, PermissionUseAuthState) {
		return Forbidden
	}
	if patch.Files != nil {
		if err := checkFiles(*patch.Files); err != nil {
			return err
		}
	}
	if patch.EnvironmentID == nil {
		return nil
	}
	_, err := uc.Repo.TargetEnvironments(ctx, projectID, *patch.EnvironmentID)
	if errors.Is(err, NotFound) {
		return &InvalidField{Code: InvalidRunPreset, Field: "targetEnvironmentId", Reason: "Must be a Target Environment of the Project"}
	}
	return err
}

// checkAuthState fills in the label of the Browser Auth State that patch gave
// p. A state belongs to one Target Environment, so p needs another one, or
// none, together with another environment.
func (uc RunPresetUsecase) checkAuthState(ctx context.Context, p *RunPreset, patch RunPresetPatch) error {
	if p.Selection.AuthStateID == "" || patch.AuthStateID == nil && patch.EnvironmentID == nil {
		return nil
	}
	state, err := uc.Runs.AuthStates.Find(ctx, p.ProjectID, p.EnvironmentID, p.Selection.AuthStateID)
	p.AuthStateLabel = state.Label
	return err
}

// Delete removes a preset. Its Test Runs stay.
func (uc RunPresetUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	defer func() { uc.Audit.Result(ctx, runPresetEvent(AuditRunPresetDelete, projectID, id), err) }()
	return uc.Repo.DeleteRunPreset(ctx, projectID, id)
}

// Find returns a preset of the Project, or NotFound.
func (uc RunPresetUsecase) Find(ctx context.Context, projectID, id string) (RunPreset, error) {
	presets, err := uc.Repo.RunPresets(ctx, projectID, id)
	if err != nil {
		return RunPreset{}, err
	}
	return presets[0], nil
}

// RunPresetLaunch is what may differ from the preset in one launch.
type RunPresetLaunch struct {
	// Mode replaces that of the preset unless it is empty.
	Mode PlaywrightMode
	// BranchOverrides are those of NewTestRun.
	BranchOverrides map[string]string
	LaunchedBy      string
}

// Launch queues a Test Run of a preset. Besides the failures of
// TestRunUsecase.Create it returns RunPresetEnvironmentMissing and
// RunPresetAuthStateMissing.
func (uc RunPresetUsecase) Launch(ctx context.Context, projectID, id string, launch RunPresetLaunch) (TestRun, error) {
	p, err := uc.Find(ctx, projectID, id)
	if err != nil {
		return TestRun{}, err
	}
	run, err := p.newRun(launch.Mode)
	if err != nil {
		return TestRun{}, err
	}
	run.BranchOverrides, run.LaunchedBy = launch.BranchOverrides, launch.LaunchedBy
	return uc.Runs.Create(ctx, run)
}

// newRun returns a run as p describes it, in the given mode or, when that is
// empty, in the preset's own.
func (p RunPreset) newRun(mode PlaywrightMode) (NewTestRun, error) {
	if p.EnvironmentID == "" {
		return NewTestRun{}, RunPresetEnvironmentMissing
	}
	if p.AuthStateLabel != "" && p.Selection.AuthStateID == "" {
		return NewTestRun{}, RunPresetAuthStateMissing
	}
	run := NewTestRun{ProjectID: p.ProjectID, EnvironmentID: p.EnvironmentID, Selection: p.Selection, Preset: RunSource{ID: p.ID, Name: p.Name}}
	if mode != "" {
		run.Selection.Mode = mode
	}
	if !run.Selection.Mode.HasScreen() {
		run.Selection.SlowMotion = 0
	}
	return run, nil
}

func runPresetEvent(action AuditAction, projectID, id string) AuditEvent {
	return AuditEvent{Action: action, TargetType: TargetRunPreset, TargetID: id, Details: map[string]any{"project_id": projectID}}
}
