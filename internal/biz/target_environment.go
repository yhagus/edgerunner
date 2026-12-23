package biz

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TargetEnvironment is a published deployment of a Project that tests run
// against.
type TargetEnvironment struct {
	CreatedAt, UpdatedAt time.Time
	ID, ProjectID        string
	Name                 string
	// WebBaseURL and APIBaseURL are checked by normalizeTestTarget.
	WebBaseURL, APIBaseURL string
	// IsDefault marks at most one environment of a Project.
	IsDefault bool
}

// TargetEnvironmentPatch lists the changes to a Target Environment; nil
// fields stay as they are.
type TargetEnvironmentPatch struct {
	Name, WebBaseURL, APIBaseURL *string
	IsDefault                    *bool
}

// TargetEnvironmentRepo stores Target Environments. One of another Project
// is NotFound, the same as one that does not exist.
type TargetEnvironmentRepo interface {
	// TargetEnvironments returns the Project's Target Environment with the
	// given ID, or all of them ordered by name when id is empty. It returns
	// NotFound for an unknown Project.
	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
	// InsertTargetEnvironment, like UpdateTargetEnvironment, takes the default
	// from the Project's other environments when it saves a default one. Both
	// return TargetEnvironmentNameTaken for a name the Project already uses.
	InsertTargetEnvironment(ctx context.Context, e TargetEnvironment) (TargetEnvironment, error)
	UpdateTargetEnvironment(ctx context.Context, projectID, id string, patch TargetEnvironmentPatch) (TargetEnvironment, error)
	// DeleteTargetEnvironment also deletes everything stored for it.
	DeleteTargetEnvironment(ctx context.Context, projectID, id string) error
}

// TargetEnvironmentUsecase manages the Target Environments of a Project.
type TargetEnvironmentUsecase struct {
	Repo  TargetEnvironmentRepo
	Audit *Auditor
}

// Create adds e to its Project. It sets the ID and times of e.
func (uc TargetEnvironmentUsecase) Create(ctx context.Context, e TargetEnvironment) (_ TargetEnvironment, err error) {
	event := targetEnvironmentEvent(AuditTargetEnvironmentCreate, e.ProjectID, "")
	event.Details["name"], event.Details["is_default"] = e.Name, e.IsDefault
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if e.WebBaseURL, err = normalizeTestTarget("webBaseUrl", e.WebBaseURL); err != nil {
		return TargetEnvironment{}, err
	}
	if e.APIBaseURL, err = normalizeTestTarget("apiBaseUrl", e.APIBaseURL); err != nil {
		return TargetEnvironment{}, err
	}
	event.Details["web_base_url"], event.Details["api_base_url"] = e.WebBaseURL, e.APIBaseURL
	id, err := uuid.NewV7()
	if err != nil {
		return TargetEnvironment{}, err
	}
	e.ID, event.TargetID = id.String(), id.String()
	return uc.Repo.InsertTargetEnvironment(ctx, e)
}

// Update applies patch to a Target Environment.
func (uc TargetEnvironmentUsecase) Update(ctx context.Context, projectID, id string, patch TargetEnvironmentPatch) (_ TargetEnvironment, err error) {
	event := targetEnvironmentEvent(AuditTargetEnvironmentUpdate, projectID, id)
	event.Details["changed"] = setFields(patchField{"name", patch.Name != nil}, patchField{"web_base_url", patch.WebBaseURL != nil},
		patchField{"api_base_url", patch.APIBaseURL != nil}, patchField{"is_default", patch.IsDefault != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	for _, url := range []struct {
		field, detail string
		value         **string
	}{{"webBaseUrl", "web_base_url", &patch.WebBaseURL}, {"apiBaseUrl", "api_base_url", &patch.APIBaseURL}} {
		if *url.value == nil {
			continue
		}
		normalized, err := normalizeTestTarget(url.field, **url.value)
		if err != nil {
			return TargetEnvironment{}, err
		}
		*url.value, event.Details[url.detail] = &normalized, normalized
	}
	return uc.Repo.UpdateTargetEnvironment(ctx, projectID, id, patch)
}

// Delete removes a Target Environment with everything stored for it.
func (uc TargetEnvironmentUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	event := targetEnvironmentEvent(AuditTargetEnvironmentDelete, projectID, id)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.DeleteTargetEnvironment(ctx, projectID, id)
}

// targetEnvironmentEvent starts the audit event of an operation on a Target
// Environment or on something stored for it. Add a URL to its details only
// once validated: before that it may contain credentials.
func targetEnvironmentEvent(action AuditAction, projectID, id string) AuditEvent {
	return AuditEvent{Action: action, TargetType: TargetTargetEnvironment, TargetID: id, Details: map[string]any{"project_id": projectID}}
}
