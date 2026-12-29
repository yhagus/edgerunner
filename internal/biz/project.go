package biz

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Project is the QA scope of one product under test.
type Project struct {
	CreatedAt, UpdatedAt    time.Time
	ID                      string
	Slug, Name, Description string
	// Owner is nobody, with an empty ID, until an administrator assigns the
	// Project to somebody.
	Owner UserRef
	// OwnerDeactivated tells that the account of the owner is deactivated.
	OwnerDeactivated bool
	SharingSettings  SharingSettings
	ReportBranding   ReportBranding
}

// OwnershipUnresolved reports whether nobody can act as the owner, so that an
// administrator may assign another one.
func (p Project) OwnershipUnresolved() bool { return p.Owner.ID == "" || p.OwnerDeactivated }

type ReportBranding struct{ OrganizationName, AccentColor, Footer, ConfidentialityNotice, LogoDataURL string }

// AddPublicationFields adds visible branding to the disclosure check.
func (b ReportBranding) AddPublicationFields(fields map[string]string) {
	fields["branding.organization"] = b.OrganizationName
	fields["branding.footer"] = b.Footer
	fields["branding.confidentiality"] = b.ConfidentialityNotice
}

// SharingSettings governs future publication in a Project.
type SharingSettings struct {
	Enabled, QAEngineersMayPublish, RequirePasswords bool
	DefaultExpiryDays, MaxExpiryDays                 int32
	AllowPermanent, AllowEvidence, AllowDownloads    bool
}

// Valid reports whether the expiry choices obey the Project limits.
func (s SharingSettings) Valid() bool {
	valid := func(n int32) bool { return n == 1 || n == 7 || n == 30 || n == 90 }
	return valid(s.DefaultExpiryDays) && valid(s.MaxExpiryDays) && s.DefaultExpiryDays <= s.MaxExpiryDays
}

// ProjectPatch lists the changes to a Project; nil fields stay as they are.
type ProjectPatch struct {
	Slug, Name, Description *string
	SharingSettings         *SharingSettings
	ReportBranding          *ReportBranding
}

// ProjectScope says which Projects a list is about.
type ProjectScope string

// The scopes of a list of Projects.
const (
	ProjectsAccessible ProjectScope = "accessible" // Those owned and those shared.
	ProjectsOwned      ProjectScope = "owned"
	ProjectsShared     ProjectScope = "shared" // Those of others that the user is a member of.
	ProjectsAll        ProjectScope = "all"    // Those of everybody, for administrators.
)

// ProjectFilter narrows a list of Projects.
type ProjectFilter struct {
	// Scope is ProjectsAccessible when empty.
	Scope ProjectScope
	// Search is a part of the name or slug in any case. An empty one matches
	// every Project.
	Search string
}

// RelatedProject is a Project with what a user is to it as stored:
// ProjectOwner, ProjectMember or, for anybody else, empty.
type RelatedProject struct {
	Project
	Relationship ProjectRelationship
}

// ProjectRepo stores Projects.
type ProjectRepo interface {
	ListManagedShares(context.Context, string, string) ([]ManagedShare, error)
	RevokeManagedShare(context.Context, string, string, string) error
	// Projects returns the Project with the given ID, or every Project
	// ordered by name when id is empty.
	Projects(ctx context.Context, id string) ([]Project, error)
	// ListProjects returns the Projects that match filter for the user, ordered
	// by name, from offset on and at most limit of them. It also returns how
	// many match in total. It does not check who may use the scope.
	ListProjects(ctx context.Context, userID string, filter ProjectFilter, offset, limit int) ([]RelatedProject, int, error)
	// InsertProject stores p and keeps it only if provision succeeds.
	InsertProject(ctx context.Context, p Project, provision func() error) (Project, error)
	// UpdateProject returns Forbidden unless ownerID owns the Project while it
	// is changed, and NotFound when the Project is gone.
	UpdateProject(ctx context.Context, id, ownerID string, patch ProjectPatch) (Project, error)
	// DeleteProject also deletes the Project's Tracked Repositories and
	// returns their IDs. It fails like UpdateProject.
	DeleteProject(ctx context.Context, id, ownerID string) (repositoryIDs []string, err error)
}

// AssetRepositories holds the internal Git repository of each Project's QA
// Assets.
type AssetRepositories interface {
	// Create also adds the files every Project starts with. It leaves nothing
	// behind when it fails.
	Create(projectID string, author AssetAuthor) error
	Remove(projectID string) error
}

// ProjectUsecase manages Projects together with their files on disk.
type ProjectUsecase struct {
	Repo   ProjectRepo
	Assets AssetRepositories
	// Mirrors holds the files of the Projects' Tracked Repositories.
	Mirrors MirrorRemover
	Audit   *Auditor
	Logger  *slog.Logger
}

// List returns one page of the Projects that match filter for user, and how many
// match in total. It returns Forbidden when anybody but an administrator asks
// for ProjectsAll.
func (uc ProjectUsecase) List(ctx context.Context, user Profile, filter ProjectFilter, offset, limit int) ([]RelatedProject, int, error) {
	if filter.Scope == ProjectsAll && !user.Administrator() {
		return nil, 0, Forbidden
	}
	return uc.Repo.ListProjects(ctx, user.ID, filter, offset, limit)
}

// Create stores a new Project and its QA Asset repository, both by creator, who
// owns the Project. When either fails, neither remains.
func (uc ProjectUsecase) Create(ctx context.Context, p Project, creator AssetAuthor) (_ Project, err error) {
	event := AuditEvent{Action: AuditProjectCreate, TargetType: TargetProject, Details: map[string]any{"slug": p.Slug, "name": p.Name}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	id, err := uuid.NewV7()
	if err != nil {
		return Project{}, err
	}
	p.ID, event.TargetID = id.String(), id.String()
	p.Owner = UserRef{ID: creator.UserID, Name: creator.Name}
	return uc.Repo.InsertProject(ctx, p, func() error { return uc.Assets.Create(p.ID, creator) })
}

// Update applies patch to the Project with the given ID for its owner.
func (uc ProjectUsecase) Update(ctx context.Context, id, ownerID string, patch ProjectPatch) (_ Project, err error) {
	event := AuditEvent{Action: AuditProjectUpdate, TargetType: TargetProject, TargetID: id, Details: map[string]any{}}
	if patch.Slug != nil {
		event.Details["slug"] = *patch.Slug
	}
	if patch.Name != nil {
		event.Details["name"] = *patch.Name
	}
	if patch.Description != nil {
		event.Details["description_changed"] = true
	}
	if patch.SharingSettings != nil {
		event.Details["sharing_enabled"] = patch.SharingSettings.Enabled
	}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.UpdateProject(ctx, id, ownerID, patch)
}

// Delete removes the Project with the given ID and everything it owns, for its
// owner. The records go first: files that cannot be removed are logged and
// unreachable.
func (uc ProjectUsecase) Delete(ctx context.Context, id, ownerID string) (err error) {
	event := AuditEvent{Action: AuditProjectDelete, TargetType: TargetProject, TargetID: id}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	repositoryIDs, err := uc.Repo.DeleteProject(ctx, id, ownerID)
	if err != nil {
		return err
	}
	for _, repositoryID := range repositoryIDs {
		removeMirror(ctx, uc.Mirrors, uc.Logger, repositoryID)
	}
	if err := uc.Assets.Remove(id); err != nil {
		uc.Logger.ErrorContext(ctx, "QA Asset repository not removed", "project_id", id, "error", err)
	}
	return nil
}
