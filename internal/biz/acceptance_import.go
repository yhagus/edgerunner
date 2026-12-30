package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of an Acceptance Import. acceptance_import.proto repeats those of a
// request.
const (
	maxImportSuggestions = 100
	maxSuggestionSource  = 500 // characters
)

// AcceptanceImport holds what the agent proposed in one chat turn from source
// material, for the user who sent the prompt to review. Its texts are untrusted
// plain text.
type AcceptanceImport struct {
	ID, ProjectID string
	// CreatedBy is the only user who can reach the import. Nobody can when it is
	// empty, because the account was deleted.
	CreatedBy string
	// ChatThreadID is empty after the thread was deleted.
	ChatThreadID, ChatTurnID string
	Suggestions              []AcceptanceSuggestion
	CreatedAt, UpdatedAt     time.Time
	// Version counts the changes.
	Version int
}

// AcceptanceSuggestion is a proposed Business Requirement or exclusion.
type AcceptanceSuggestion struct {
	ID     string
	Kind   SuggestionKind
	Basis  SuggestionBasis
	Status SuggestionStatus
	// Source says where the expectation comes from.
	Source, AreaName, Reference, Title, Description string
	Priority                                        BusinessPriority
	Criteria                                        []AcceptanceCriterion
	// RequirementID names what an applied requirement became.
	RequirementID string

	// MissingFields and DuplicateReference flag a pending suggestion for review.
	// They are set when an import is read, not stored.
	MissingFields      []string
	DuplicateReference DuplicateReference
}

// SuggestionKind says what a suggestion proposes.
type SuggestionKind string

// The kinds of suggestions.
const (
	SuggestRequirement SuggestionKind = "requirement"
	SuggestExclusion   SuggestionKind = "exclusion"
)

// SuggestionBasis tells documented expectations from inferred ones.
type SuggestionBasis string

// The bases. An inferred suggestion comes from how the product behaves now, so
// nobody promised it.
const (
	BasisDocumented SuggestionBasis = "documented"
	BasisInferred   SuggestionBasis = "inferred"
)

// SuggestionStatus says what the user decided about a suggestion.
type SuggestionStatus string

// The statuses. Applied and rejected are final.
const (
	SuggestionPending  SuggestionStatus = "pending"
	SuggestionApplied  SuggestionStatus = "applied"
	SuggestionRejected SuggestionStatus = "rejected"
)

// DuplicateReference says who else has the reference of a suggestion; empty is
// nobody.
type DuplicateReference string

// Where a duplicate reference is.
const (
	DuplicateInLibrary DuplicateReference = "library"
	DuplicateInImport  DuplicateReference = "import"
)

// SelectedRequirement is a suggested requirement as the user wants it in the
// library.
type SelectedRequirement struct {
	SuggestionID, AreaName, Reference, Title, Description string
	Priority                                              BusinessPriority
	Criteria                                              []AcceptanceCriterion
}

// SelectedExclusion is a suggested exclusion as the user wants it in the draft.
type SelectedExclusion struct{ SuggestionID, Description string }

// ImportSelection is what a user applies of an import to a draft review.
type ImportSelection struct {
	ReviewID     string
	DraftVersion int
	Requirements []SelectedRequirement
	Exclusions   []SelectedExclusion
}

// AcceptanceImportApplication is everything that applying a selection stores.
type AcceptanceImportApplication struct {
	// Import has the new statuses.
	Import AcceptanceImport
	// Areas and Requirements are new in the library. A requirement without a
	// Reference gets a generated one.
	Areas        []BusinessArea
	Requirements []BusinessRequirement
	// Review is the draft with the selection in its scope. The stored copies of
	// Requirements take their final references.
	Review AcceptanceReview
}

// AcceptanceImportRepo stores the Acceptance Imports. What belongs to another
// Project or user is NotFound.
type AcceptanceImportRepo interface {
	ProjectAccessReader

	// AcceptanceImports returns a page of a user's imports in a Project, newest
	// first, with the number of all. An empty threadID matches every thread.
	AcceptanceImports(ctx context.Context, projectID, userID, threadID string, offset, limit int) ([]AcceptanceImport, int, error)
	AcceptanceImport(ctx context.Context, projectID, userID, id string) (AcceptanceImport, error)
	// ProposeSuggestions stores i, or adds its suggestions to the import of the
	// same turn. ok is false, and nothing stored, when the turn would then have
	// more than limit. It returns NotFound when the turn is gone.
	ProposeSuggestions(ctx context.Context, i AcceptanceImport, limit int) (ok bool, err error)
	// UpdateAcceptanceImport stores the suggestions of i. ok is false, and
	// nothing stored, when it is not the version of i any more.
	UpdateAcceptanceImport(ctx context.Context, i AcceptanceImport) (ok bool, err error)
	// ApplyAcceptanceImport stores all of a or nothing. It returns
	// AcceptanceImportChanged or AcceptanceReviewChanged when one is not at its
	// version any more, BusinessAreaNameTaken or RequirementReferenceTaken.
	ApplyAcceptanceImport(ctx context.Context, a AcceptanceImportApplication) error
	// TakenReferences returns those of references, which are in lower case, that
	// requirements of the Project have, in lower case.
	TakenReferences(ctx context.Context, projectID string, references []string) ([]string, error)
}

// AcceptanceImportUsecase records what the agent proposes and applies what a
// user selects of it. It never confirms a scope or records a result.
type AcceptanceImportUsecase struct {
	Repo    AcceptanceImportRepo
	Reviews AcceptanceReviewRepo
	Library BusinessRequirementRepo
	Audit   *Auditor
}

// List returns a page of the user's imports, without flags.
func (uc AcceptanceImportUsecase) List(ctx context.Context, projectID, userID, threadID string, offset, limit int) ([]AcceptanceImport, int, error) {
	return uc.Repo.AcceptanceImports(ctx, projectID, userID, CanonicalID(threadID), offset, limit)
}

// Get returns an import of the user with its flags.
func (uc AcceptanceImportUsecase) Get(ctx context.Context, projectID, userID, id string) (AcceptanceImport, error) {
	i, err := uc.Repo.AcceptanceImport(ctx, projectID, userID, id)
	if err != nil {
		return AcceptanceImport{}, err
	}
	return i, uc.flag(ctx, &i)
}

// flag marks what the user should look at in the pending suggestions.
func (uc AcceptanceImportUsecase) flag(ctx context.Context, i *AcceptanceImport) error {
	uses := map[string]int{} // By reference in lower case.
	for _, s := range i.Suggestions {
		if s.Status != SuggestionRejected && s.Reference != "" {
			uses[strings.ToLower(s.Reference)]++
		}
	}
	var references []string
	for reference := range uses {
		references = append(references, reference)
	}
	taken, err := uc.Repo.TakenReferences(ctx, i.ProjectID, references)
	if err != nil {
		return err
	}
	for n := range i.Suggestions {
		s := &i.Suggestions[n]
		if s.Status != SuggestionPending {
			continue
		}
		s.MissingFields = missingFields(*s)
		switch reference := strings.ToLower(s.Reference); {
		case slices.Contains(taken, reference):
			s.DuplicateReference = DuplicateInLibrary
		case uses[reference] > 1:
			s.DuplicateReference = DuplicateInImport
		}
	}
	return nil
}

func missingFields(s AcceptanceSuggestion) []string {
	requirement := s.Kind == SuggestRequirement
	var missing []string
	for _, field := range []struct {
		name    string
		missing bool
	}{
		{"source", s.Source == ""},
		{"businessArea", requirement && s.AreaName == ""},
		{"reference", requirement && s.Reference == ""},
		{"priority", requirement && s.Priority == ""},
		{"criteria", requirement && !slices.ContainsFunc(s.Criteria, func(c AcceptanceCriterion) bool { return c.Mandatory })},
	} {
		if field.missing {
			missing = append(missing, field.name)
		}
	}
	return missing
}

// Reject discards pending suggestions.
func (uc AcceptanceImportUsecase) Reject(ctx context.Context, projectID, userID, id string, suggestionIDs []string) (_ AcceptanceImport, err error) {
	event := projectEvent(AuditAcceptanceImportReject, TargetAcceptanceImport, projectID, id)
	event.Details["suggestions"] = len(suggestionIDs)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if !namedOnce(suggestionIDs) {
		return AcceptanceImport{}, invalidImport("suggestionIds", "Name each suggestion once")
	}
	i, err := uc.Repo.AcceptanceImport(ctx, projectID, userID, id)
	if err != nil {
		return AcceptanceImport{}, err
	}
	for n, suggestionID := range suggestionIDs {
		s, err := pendingSuggestion(&i, "suggestionIds."+strconv.Itoa(n), suggestionID, "")
		if err != nil {
			return AcceptanceImport{}, err
		}
		s.Status = SuggestionRejected
	}
	i.UpdatedAt = databaseNow()
	saved, err := uc.Repo.UpdateAcceptanceImport(ctx, i)
	if err != nil {
		return AcceptanceImport{}, err
	}
	if !saved {
		return AcceptanceImport{}, AcceptanceImportChanged
	}
	return uc.Get(ctx, projectID, userID, id)
}

// namedOnce reports whether the suggestion IDs are all different.
func namedOnce(ids []string) bool {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		seen[CanonicalID(id)] = true
	}
	return len(seen) == len(ids)
}

// pendingSuggestion returns the suggestion of i with the ID, which has to be of
// the kind unless that is empty.
func pendingSuggestion(i *AcceptanceImport, field, id string, kind SuggestionKind) (*AcceptanceSuggestion, error) {
	id = CanonicalID(id)
	n := slices.IndexFunc(i.Suggestions, func(s AcceptanceSuggestion) bool { return s.ID == id })
	switch {
	case n < 0 || kind != "" && i.Suggestions[n].Kind != kind:
		return nil, invalidImport(field, "Must be a suggestion of the import of this kind")
	case i.Suggestions[n].Status != SuggestionPending:
		return nil, AcceptanceImportChanged
	}
	return &i.Suggestions[n], nil
}

// Apply adds the selection to the draft review, and its requirements to the
// library. It stores all of it or nothing.
//
// It returns an *InvalidField, AcceptanceImportChanged,
// AcceptanceReviewChanged, AcceptanceReviewConfirmed or
// RequirementReferenceTaken.
func (uc AcceptanceImportUsecase) Apply(ctx context.Context, projectID, userID, id string, selection ImportSelection) (_ AcceptanceImport, err error) {
	event := projectEvent(AuditAcceptanceImportApply, TargetAcceptanceImport, projectID, id)
	event.Details["review_id"] = selection.ReviewID
	event.Details["requirements"], event.Details["exclusions"] = len(selection.Requirements), len(selection.Exclusions)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if len(selection.Requirements)+len(selection.Exclusions) == 0 {
		return AcceptanceImport{}, invalidImport("requirements", "Select at least one suggestion")
	}
	var ids []string
	for _, r := range selection.Requirements {
		ids = append(ids, r.SuggestionID)
	}
	for _, e := range selection.Exclusions {
		ids = append(ids, e.SuggestionID)
	}
	if !namedOnce(ids) {
		return AcceptanceImport{}, invalidImport("requirements", "Name each suggestion once")
	}
	i, err := uc.Repo.AcceptanceImport(ctx, projectID, userID, id)
	if err != nil {
		return AcceptanceImport{}, err
	}
	reviews := AcceptanceReviewUsecase{Repo: uc.Reviews}
	review, err := reviews.draft(ctx, projectID, selection.ReviewID, selection.DraftVersion)
	if err != nil {
		return AcceptanceImport{}, err
	}
	application := AcceptanceImportApplication{}
	if err := uc.selectRequirements(ctx, &i, &application, &review, selection.Requirements); err != nil {
		return AcceptanceImport{}, err
	}
	exclusions := make([]ScopeExclusion, len(selection.Exclusions))
	for n, selected := range selection.Exclusions {
		s, err := pendingSuggestion(&i, "exclusions."+strconv.Itoa(n)+".suggestionId", selected.SuggestionID, SuggestExclusion)
		if err != nil {
			return AcceptanceImport{}, err
		}
		s.Status = SuggestionApplied
		exclusions[n] = ScopeExclusion{Description: selected.Description}
	}
	if exclusions, err = reviews.reviseExclusions(ctx, projectID, review.Scope, exclusions); err != nil {
		return AcceptanceImport{}, err
	}
	review.Scope.Exclusions = append(review.Scope.Exclusions, exclusions...)
	if err := checkScope(review.Scope); err != nil {
		return AcceptanceImport{}, err
	}
	review.UpdatedAt = databaseNow()
	i.UpdatedAt = review.UpdatedAt
	application.Import, application.Review = i, review
	if err := uc.Repo.ApplyAcceptanceImport(ctx, application); err != nil {
		return AcceptanceImport{}, err
	}
	return uc.Get(ctx, projectID, userID, id)
}

// selectRequirements validates the selected requirements the way the library
// does, and adds them to the application and the scope of the review.
func (uc AcceptanceImportUsecase) selectRequirements(ctx context.Context, i *AcceptanceImport, application *AcceptanceImportApplication, review *AcceptanceReview, selected []SelectedRequirement) error {
	areas, err := uc.Library.BusinessAreas(ctx, i.ProjectID)
	if err != nil {
		return err
	}
	byName := make(map[string]BusinessArea, len(areas))
	for _, a := range areas {
		byName[strings.ToLower(a.Name)] = a
	}
	library := BusinessRequirementUsecase{Repo: uc.Library}
	now := databaseNow()
	for n, in := range selected {
		field := "requirements." + strconv.Itoa(n)
		s, err := pendingSuggestion(i, field+".suggestionId", in.SuggestionID, SuggestRequirement)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		r := BusinessRequirement{ID: id.String(), ProjectID: i.ProjectID, Reference: singleLine(in.Reference), Source: s.Source, Basis: s.Basis, CreatedAt: now, UpdatedAt: now, Version: 1}
		if utf8.RuneCountInString(r.Reference) > maxRequirementReference {
			return invalidImport(field+".reference", fmt.Sprintf("Must have at most %d characters", maxRequirementReference))
		}
		err = library.apply(ctx, &r, BusinessRequirementPatch{Title: &in.Title, Description: &in.Description, Priority: &in.Priority, Criteria: &in.Criteria})
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return invalidImport(field+"."+invalid.Field, invalid.Reason)
		}
		if err != nil {
			return err
		}
		name, err := areaName(in.AreaName)
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return invalidImport(field+".businessArea", invalid.Reason)
		}
		if err != nil {
			return err
		}
		area, known := byName[strings.ToLower(name)]
		if !known {
			areaID, err := uuid.NewV7()
			if err != nil {
				return err
			}
			area = BusinessArea{ID: areaID.String(), ProjectID: i.ProjectID, Name: name, CreatedAt: now, UpdatedAt: now}
			byName[strings.ToLower(name)] = area
			application.Areas = append(application.Areas, area)
		}
		r.Area = area
		s.Status, s.RequirementID = SuggestionApplied, r.ID
		application.Requirements = append(application.Requirements, r)
		review.Scope.Requirements = append(review.Scope.Requirements, scopeCopy(r))
	}
	return nil
}

func invalidImport(field, reason string) error {
	return &InvalidField{Code: InvalidAcceptanceImport, Field: field, Reason: reason}
}
