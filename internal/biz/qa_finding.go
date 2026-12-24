package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"edgerunner/internal/redact"
)

// Limits of a QA Finding. qa_finding.proto repeats those of a request.
const (
	maxFindingTitle       = 200 // characters
	maxFindingDescription = 10_000
	maxFindingStep        = 2000
	maxFindingSteps       = 50
	maxFindingReferences  = 20
	// findingUpdateAttempts is how often a change starts over because another
	// one was faster.
	findingUpdateAttempts = 5
)

// QAFinding is a defect or edge case of a Project with what shows it. It keeps
// what it says about its environment, Test Run, Test Artifacts and code when
// they are gone. Its texts are untrusted plain text.
type QAFinding struct {
	ID, ProjectID      string
	Title, Description string
	Severity           FindingSeverity
	Status             FindingStatus
	// Steps reproduce the finding, in order.
	Steps []string
	// Environment is what the Target Environment was when it was linked: zero
	// without one, and without an ID after it was deleted.
	Environment TargetEnvironment
	// TestRun is zero without one. Artifacts belong to it.
	TestRun        FindingTestRun
	Artifacts      []FindingArtifact
	CodeReferences []CodeReference
	Origin         FindingOrigin
	// ChatThreadID and ChatTurnID say where the agent drafted the finding. They
	// are empty for any other one, and after the thread was deleted.
	ChatThreadID, ChatTurnID string
	// CreatedBy has no ID after the user was deleted.
	CreatedBy            FindingUser
	CreatedAt, UpdatedAt time.Time
	// Version counts the changes.
	Version int
}

// FindingUser is the author of a QA Finding, or the user whose prompt made the
// agent draft it.
type FindingUser struct{ ID, Name string }

// FindingSeverity says how bad a QA Finding is.
type FindingSeverity string

// The severities.
const (
	SeverityCritical FindingSeverity = "critical"
	SeverityHigh     FindingSeverity = "high"
	SeverityMedium   FindingSeverity = "medium"
	SeverityLow      FindingSeverity = "low"
)

var findingSeverities = []FindingSeverity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow}

// FindingStatus is the state of a QA Finding.
type FindingStatus string

// The statuses.
const (
	// FindingDraft waits for a user to review it.
	FindingDraft      FindingStatus = "draft"
	FindingOpen       FindingStatus = "open"
	FindingInProgress FindingStatus = "in_progress"
	FindingResolved   FindingStatus = "resolved"
	FindingDismissed  FindingStatus = "dismissed"
)

// FindingOrigin says who wrote a QA Finding first.
type FindingOrigin string

// The origins.
const (
	FindingByUser  FindingOrigin = "user"
	FindingByAgent FindingOrigin = "agent"
)

// FindingTestRun is the Test Run that shows a QA Finding, as last known.
type FindingTestRun struct {
	ID        string
	Mode      PlaywrightMode
	Status    TestRunStatus
	CreatedAt time.Time
	// Available reports whether the run still exists. Only
	// QAFindingUsecase.Find sets it, here and below.
	Available bool
}

// FindingArtifact is a Test Artifact that shows a QA Finding.
type FindingArtifact struct {
	ID        string
	Kind      ArtifactKind
	Name      string
	Available bool
}

// QAFindingSummary is a QA Finding in a list.
type QAFindingSummary struct {
	ID, ProjectID, Title  string
	Severity              FindingSeverity
	Status                FindingStatus
	Origin                FindingOrigin
	EnvironmentName       string
	TestRunID             string
	Artifacts, References int
	CreatedBy             FindingUser
	CreatedAt, UpdatedAt  time.Time
}

// QAFindingFilter selects QA Findings. Empty fields match every finding.
type QAFindingFilter struct {
	Severity FindingSeverity
	Status   FindingStatus
	// Search is a part of the title, ignoring case.
	Search string
}

// QAFindingPatch lists the changes to a QA Finding; nil fields stay as they
// are.
type QAFindingPatch struct {
	Title, Description *string
	Severity           *FindingSeverity
	Status             *FindingStatus
	Steps              *[]string
	// EnvironmentID and TestRunID remove the link when they are empty. A Test
	// Run brings its environment, and no other one is accepted with it.
	EnvironmentID, TestRunID *string
	ArtifactIDs              *[]string
	CodeReferences           *[]CodeLocation
}

// QAFindingRepo stores QA Findings, and finds what they link to.
type QAFindingRepo interface {
	// QAFindings returns a page of a Project's findings, latest first, with the
	// number of all that match. It returns NotFound for an unknown Project.
	QAFindings(ctx context.Context, projectID string, filter QAFindingFilter, offset, limit int) ([]QAFindingSummary, int, error)
	// QAFinding returns NotFound for a finding of another Project.
	QAFinding(ctx context.Context, projectID, id string) (QAFinding, error)
	// InsertQAFinding returns NotFound for an unknown Project.
	InsertQAFinding(ctx context.Context, f QAFinding) error
	// InsertQAFindingDraft is InsertQAFinding for a draft of the agent. ok is
	// false, and nothing stored, when the turn already has limit findings. It
	// returns NotFound when the turn is gone.
	InsertQAFindingDraft(ctx context.Context, f QAFinding, limit int) (ok bool, err error)
	// UpdateQAFinding replaces the finding with f. ok is false, and nothing
	// stored, when it is not the version of f any more.
	UpdateQAFinding(ctx context.Context, f QAFinding) (ok bool, err error)
	DeleteQAFinding(ctx context.Context, projectID, id string) error

	TestRun(ctx context.Context, projectID, id string) (TestRun, error)
	TargetEnvironments(ctx context.Context, projectID, id string) ([]TargetEnvironment, error)
	TrackedRepositories(ctx context.Context, projectID, id string) ([]TrackedRepository, error)
	Profile(ctx context.Context, userID string) (Profile, error)
}

// QAFindingUsecase manages the QA Findings of a Project.
type QAFindingUsecase struct {
	Repo      QAFindingRepo
	Code      RepositoryOpener
	Artifacts *ArtifactStore
	Audit     *Auditor
	// Dashboard is the address of the web dashboard without a final slash.
	// Exported reports link to it.
	Dashboard string
}

// Create adds a finding of the user by to a Project. Its status is
// FindingOpen unless in says otherwise.
func (uc QAFindingUsecase) Create(ctx context.Context, by Profile, projectID string, in QAFindingPatch) (_ QAFinding, err error) {
	f := QAFinding{ProjectID: projectID, Status: FindingOpen, Origin: FindingByUser, CreatedBy: FindingUser{ID: by.ID, Name: by.Name}}
	defer func() { uc.auditCreate(ctx, f, err) }()
	if err := uc.complete(ctx, by, &f, in, nothingHidden); err != nil {
		return QAFinding{}, err
	}
	if err := uc.Repo.InsertQAFinding(ctx, f); err != nil {
		return QAFinding{}, err
	}
	return uc.Find(ctx, projectID, f.ID)
}

// nothingHidden is for the texts of users, who write what they want.
var nothingHidden = (&redact.Redactor{}).Strict()

// complete makes f a new finding with the content of in.
func (uc QAFindingUsecase) complete(ctx context.Context, by Profile, f *QAFinding, in QAFindingPatch, hide redact.Strict) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if in.Title == nil {
		in.Title = new(string) // Reports the missing title.
	}
	if err := uc.apply(ctx, by, f, in, hide); err != nil {
		return err
	}
	f.ID, f.CreatedAt, f.Version = id.String(), findingNow(), 1
	f.UpdatedAt = f.CreatedAt
	return nil
}

// findingNow returns the time as PostgreSQL stores it.
func findingNow() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// Update applies patch to a finding for the user by.
func (uc QAFindingUsecase) Update(ctx context.Context, by Profile, projectID, id string, patch QAFindingPatch) (_ QAFinding, err error) {
	event := findingEvent(AuditQAFindingUpdate, projectID, id)
	event.Details["changed"] = setFields(patchField{"title", patch.Title != nil}, patchField{"description", patch.Description != nil},
		patchField{"severity", patch.Severity != nil}, patchField{"status", patch.Status != nil}, patchField{"steps", patch.Steps != nil},
		patchField{"environment", patch.EnvironmentID != nil}, patchField{"test_run", patch.TestRunID != nil},
		patchField{"artifacts", patch.ArtifactIDs != nil}, patchField{"code_references", patch.CodeReferences != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	for range findingUpdateAttempts {
		f, err := uc.Repo.QAFinding(ctx, projectID, id)
		if err != nil {
			return QAFinding{}, err
		}
		if err := uc.apply(ctx, by, &f, patch, nothingHidden); err != nil {
			return QAFinding{}, err
		}
		f.UpdatedAt = findingNow()
		saved, err := uc.Repo.UpdateQAFinding(ctx, f)
		if err != nil {
			return QAFinding{}, err
		}
		if saved {
			return uc.Find(ctx, projectID, id)
		}
	}
	return QAFinding{}, Unavailable
}

// Delete removes a finding.
func (uc QAFindingUsecase) Delete(ctx context.Context, projectID, id string) (err error) {
	defer func() { uc.Audit.Result(ctx, findingEvent(AuditQAFindingDelete, projectID, id), err) }()
	return uc.Repo.DeleteQAFinding(ctx, projectID, id)
}

// Find returns a finding and tells which of its links still work.
func (uc QAFindingUsecase) Find(ctx context.Context, projectID, id string) (QAFinding, error) {
	f, err := uc.Repo.QAFinding(ctx, projectID, id)
	if err != nil {
		return QAFinding{}, err
	}
	if f.TestRun.ID != "" {
		run, err := uc.Repo.TestRun(ctx, projectID, f.TestRun.ID)
		switch {
		case err == nil:
			f.TestRun = findingTestRun(run)
			f.TestRun.Available = true
		case !errors.Is(err, NotFound):
			return QAFinding{}, err
		}
	}
	if len(f.Artifacts) > 0 {
		stored, err := uc.Artifacts.List(ctx, testRunOwner(f.TestRun.ID))
		if err != nil {
			return QAFinding{}, err
		}
		for i, a := range f.Artifacts {
			f.Artifacts[i].Available = slices.ContainsFunc(stored, func(s Artifact) bool { return s.ID == a.ID })
		}
	}
	if len(f.CodeReferences) > 0 {
		repositories, err := uc.Repo.TrackedRepositories(ctx, projectID, "")
		if err != nil {
			return QAFinding{}, err
		}
		for i, c := range f.CodeReferences {
			f.CodeReferences[i].Available = slices.ContainsFunc(repositories, func(r TrackedRepository) bool { return r.ID == c.RepositoryID })
		}
	}
	return f, nil
}

func findingTestRun(run TestRun) FindingTestRun {
	return FindingTestRun{ID: run.ID, Mode: run.Selection.Mode, Status: run.Status, CreatedAt: run.CreatedAt}
}

// apply changes f as patch says, for the user by. hide removes secrets from
// every text that is new in f.
func (uc QAFindingUsecase) apply(ctx context.Context, by Profile, f *QAFinding, patch QAFindingPatch, hide redact.Strict) error {
	if err := applyFindingTexts(f, patch, hide); err != nil {
		return err
	}
	if patch.TestRunID != nil {
		if err := uc.linkTestRun(ctx, by, f, *patch.TestRunID); err != nil {
			return err
		}
	}
	if patch.EnvironmentID != nil {
		if err := uc.linkEnvironment(ctx, by, f, *patch.EnvironmentID); err != nil {
			return err
		}
	}
	if patch.ArtifactIDs != nil {
		if err := uc.linkArtifacts(ctx, by, f, *patch.ArtifactIDs); err != nil {
			return err
		}
	}
	if patch.CodeReferences != nil {
		return uc.linkCode(ctx, by, f, *patch.CodeReferences, hide)
	}
	return nil
}

func applyFindingTexts(f *QAFinding, patch QAFindingPatch, hide redact.Strict) error {
	if patch.Severity != nil {
		if !slices.Contains(findingSeverities, *patch.Severity) {
			return invalidFinding("severity", "Must be critical, high, medium or low")
		}
		f.Severity = *patch.Severity
	}
	if patch.Status != nil {
		f.Status = *patch.Status
	}
	if patch.Title != nil {
		f.Title = hide.String(strings.Join(strings.Fields(cleanText(*patch.Title)), " "))
		if f.Title == "" || utf8.RuneCountInString(f.Title) > maxFindingTitle {
			return invalidFinding("title", fmt.Sprintf("Must have between 1 and %d visible characters", maxFindingTitle))
		}
	}
	if patch.Description != nil {
		f.Description = hide.String(strings.TrimSpace(cleanText(*patch.Description)))
		if utf8.RuneCountInString(f.Description) > maxFindingDescription {
			return invalidFinding("description", fmt.Sprintf("Must have at most %d characters", maxFindingDescription))
		}
	}
	if patch.Steps == nil {
		return nil
	}
	if len(*patch.Steps) > maxFindingSteps {
		return invalidFinding("steps", fmt.Sprintf("Must have at most %d steps", maxFindingSteps))
	}
	f.Steps = make([]string, len(*patch.Steps))
	for i, step := range *patch.Steps {
		f.Steps[i] = hide.String(strings.TrimSpace(cleanText(step)))
		if f.Steps[i] == "" || utf8.RuneCountInString(f.Steps[i]) > maxFindingStep {
			return invalidFinding("steps."+strconv.Itoa(i), fmt.Sprintf("Must have between 1 and %d visible characters", maxFindingStep))
		}
	}
	return nil
}

// linkTestRun makes the run with the ID the evidence of f, or none when id is
// empty.
func (uc QAFindingUsecase) linkTestRun(ctx context.Context, by Profile, f *QAFinding, id string) error {
	if sameID(id, f.TestRun.ID) {
		return nil
	}
	f.TestRun, f.Artifacts = FindingTestRun{}, nil
	if id == "" {
		return nil
	}
	if !may(by, "test_runs:read") {
		return Forbidden
	}
	unknown := invalidFinding("testRunId", "Must be a Test Run of the Project")
	if uuid.Validate(id) != nil {
		return unknown
	}
	run, err := uc.Repo.TestRun(ctx, f.ProjectID, strings.ToLower(id))
	if errors.Is(err, NotFound) {
		return unknown
	}
	if err != nil {
		return err
	}
	f.TestRun, f.Environment = findingTestRun(run), run.Environment
	return nil
}

func (uc QAFindingUsecase) linkEnvironment(ctx context.Context, by Profile, f *QAFinding, id string) error {
	switch {
	case sameID(id, f.Environment.ID) && (id != "" || f.TestRun.ID != ""):
		return nil
	case f.TestRun.ID != "":
		return invalidFinding("targetEnvironmentId", "Must be the Target Environment of the Test Run")
	case id == "":
		f.Environment = TargetEnvironment{}
		return nil
	case !may(by, "target_environments:read"):
		return Forbidden
	}
	environments, err := uc.Repo.TargetEnvironments(ctx, f.ProjectID, id)
	if errors.Is(err, NotFound) {
		return invalidFinding("targetEnvironmentId", "Must be a Target Environment of the Project")
	}
	if err != nil {
		return err
	}
	f.Environment = environments[0]
	return nil
}

// linkArtifacts makes the Test Artifacts with the IDs the evidence of f. One
// that f already has can stay after it expired.
func (uc QAFindingUsecase) linkArtifacts(ctx context.Context, by Profile, f *QAFinding, ids []string) error {
	linked := make([]FindingArtifact, 0, len(ids))
	var stored []Artifact
	for i, id := range ids {
		if kept := slices.IndexFunc(f.Artifacts, func(a FindingArtifact) bool { return sameID(id, a.ID) }); kept >= 0 {
			linked = append(linked, f.Artifacts[kept])
			continue
		}
		if f.TestRun.ID == "" {
			return invalidFinding("artifactIds."+strconv.Itoa(i), "Needs the Test Run it belongs to")
		}
		if !may(by, "test_runs:read") {
			return Forbidden
		}
		if stored == nil {
			var err error
			if stored, err = uc.Artifacts.List(ctx, testRunOwner(f.TestRun.ID)); err != nil {
				return err
			}
		}
		found := slices.IndexFunc(stored, func(a Artifact) bool { return sameID(id, a.ID) })
		if found < 0 {
			return invalidFinding("artifactIds."+strconv.Itoa(i), "Must be a stored Test Artifact of the Test Run")
		}
		linked = append(linked, FindingArtifact{ID: stored[found].ID, Kind: stored[found].Kind, Name: stored[found].Name})
	}
	f.Artifacts = linked
	return nil
}

func may(user Profile, permission string) bool { return slices.Contains(user.Permissions, permission) }

// sameID compares an ID from a request with a stored one.
func sameID(given, stored string) bool { return strings.EqualFold(given, stored) }

func invalidFinding(field, reason string) error {
	return &InvalidField{Code: InvalidQAFinding, Field: field, Reason: reason}
}

// cleanText returns text with line feeds as its only line breaks, and without
// characters that a reader cannot see but that change what is shown: control
// characters other than tabs, and those that reverse the direction of text.
func cleanText(text string) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\r':
			return '\n'
		case r == '\n' || r == '\t':
			return r
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, text)
}

func (uc QAFindingUsecase) auditCreate(ctx context.Context, f QAFinding, err error) {
	event := findingEvent(AuditQAFindingCreate, f.ProjectID, f.ID)
	event.ActorID = f.CreatedBy.ID
	event.Details["origin"], event.Details["severity"] = string(f.Origin), string(f.Severity)
	if f.ChatThreadID != "" {
		event.Details["chat_thread_id"], event.Details["chat_turn_id"] = f.ChatThreadID, f.ChatTurnID
	}
	uc.Audit.Result(ctx, event, err)
}

func findingEvent(action AuditAction, projectID, id string) AuditEvent {
	return AuditEvent{Action: action, TargetType: TargetQAFinding, TargetID: id, Details: map[string]any{"project_id": projectID}}
}
