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

// Limits of an Acceptance Review. acceptance_review.proto repeats them.
const (
	maxReviewName           = 200 // characters
	maxDeliveryLabel        = 100
	maxDeliveryOrder        = 10_000
	maxScopeRequirements    = 500
	maxScopeExclusions      = 500
	maxExclusionDescription = 2000
)

// AcceptanceReview is a Project's assessment of one delivery. It is a draft
// until its Agreed Scope is confirmed. Its texts are untrusted plain text.
type AcceptanceReview struct {
	ID, ProjectID string
	Delivery
	// Scope is what the review has in scope now: the draft, or the scope of the
	// latest agreement.
	Scope AcceptanceScope
	// Original is the agreement as first confirmed; nil for a draft.
	Original *AcceptanceAgreement
	// Revision is that of the current agreement; 0 for a draft.
	Revision             int
	CreatedAt, UpdatedAt time.Time
	// Version counts the changes.
	Version int
	// FollowUpOf is the completed review that a Follow-up Review is linked to,
	// or empty.
	FollowUpOf string
	// Completion is nil until the review is completed, which freezes it.
	Completion *Completion
}

// Confirmed reports whether the review has an Agreed Scope, which verification
// needs.
func (r AcceptanceReview) Confirmed() bool { return r.Original != nil }

// Delivery names a review and places its delivery among the others.
type Delivery struct {
	Name, ReleaseVersion, Phase string
	// Sequence names a line of successive deliveries, so that parallel releases
	// have separate ones. Empty is the Project's main one.
	Sequence string
	// Order is the place in the sequence; higher is later.
	Order int
}

// AcceptanceAgreement is one revision of the Agreed Scope: as confirmed, or as
// an approved Scope Change left it. It never changes.
type AcceptanceAgreement struct {
	// Revision is 1 for the original agreement.
	Revision    int
	Scope       AcceptanceScope
	ConfirmedBy UserRef
	ConfirmedAt time.Time
}

// AcceptanceScope is what a review checks and what it leaves out.
type AcceptanceScope struct {
	Requirements []ScopeRequirement
	Exclusions   []ScopeExclusion
}

// ScopeRequirement is the copy of a Business Requirement that a review holds.
// RequirementID, Reference and the IDs of the Criteria lead back to the library.
type ScopeRequirement struct {
	RequirementID, AreaID, AreaName string
	Reference, Title, Description   string
	Priority                        BusinessPriority
	Criteria                        []AcceptanceCriterion
	// Source and Basis are those of the library requirement when copied.
	Source string
	Basis  SuggestionBasis
}

// ScopeExclusion is something that a review deliberately does not cover.
type ScopeExclusion struct {
	// RequirementID and Reference name the excluded library requirement; both
	// are empty for anything else.
	RequirementID, Reference, Description string
}

// ScopeSelection names requirements to copy into a draft: from the library, or
// from the scope of the review SourceReviewID. A source without RequirementIDs
// gives all of its scope, exclusions included.
type ScopeSelection struct {
	RequirementIDs []string
	SourceReviewID string
}

// AcceptanceReviewPatch lists the changes to a draft; nil fields stay as they
// are.
type AcceptanceReviewPatch struct {
	Name, ReleaseVersion, Phase, Sequence *string
	Order                                 *int
	// Requirements replaces those of the draft. Each names one the draft has and
	// gives its Title, Description, Priority and Criteria; the rest stays.
	Requirements *[]ScopeRequirement
	// Exclusions replaces those of the draft. Their Reference is ignored.
	Exclusions *[]ScopeExclusion
}

// AcceptanceReviewSummary is a review as the list shows it.
type AcceptanceReviewSummary struct {
	ID, ProjectID string
	Delivery
	Requirements int
	// ConfirmedAt is zero for a draft, CompletedAt until completion.
	ConfirmedAt, CompletedAt time.Time
	FollowUpOf               string
	CreatedAt, UpdatedAt     time.Time
}

// AcceptanceReviewRepo stores the Acceptance Reviews of Projects. What belongs
// to another Project is NotFound.
type AcceptanceReviewRepo interface {
	// AcceptanceReviews returns a page of a Project's reviews by sequence and
	// order, with the number of all.
	AcceptanceReviews(ctx context.Context, projectID string, offset, limit int) ([]AcceptanceReviewSummary, int, error)
	AcceptanceReview(ctx context.Context, projectID, id string) (AcceptanceReview, error)
	InsertAcceptanceReview(ctx context.Context, r AcceptanceReview) error
	// UpdateDraftReview stores the delivery and scope of r. ok is false, and
	// nothing stored, when it is not the version of r any more.
	UpdateDraftReview(ctx context.Context, r AcceptanceReview) (ok bool, err error)
	// ConfirmAcceptanceReview stores a as an agreement of r. ok is false, and
	// nothing stored, when it is not the version of r any more.
	ConfirmAcceptanceReview(ctx context.Context, r AcceptanceReview, a AcceptanceAgreement) (ok bool, err error)
	// AcceptanceAgreements returns the revisions of a review's agreement, the
	// original first.
	AcceptanceAgreements(ctx context.Context, projectID, reviewID string) ([]AcceptanceAgreement, error)

	// ScopeChanges returns the changes of a review, oldest first.
	ScopeChanges(ctx context.Context, projectID, reviewID string) ([]ScopeChange, error)
	ScopeChange(ctx context.Context, projectID, reviewID, id string) (ScopeChange, error)
	// InsertScopeChange stores c and marks the change it supersedes. It returns
	// ScopeChangeDecided, and stores nothing, when that one is not pending.
	InsertScopeChange(ctx context.Context, c ScopeChange) error
	// DecideScopeChange stores the decision of c and, unless a is nil, the
	// agreement revision it makes. It stores nothing and returns
	// ScopeChangeDecided when c is not pending any more, or ScopeChangeOutdated
	// when the review has a revision a.Revision already.
	DecideScopeChange(ctx context.Context, c ScopeChange, a *AcceptanceAgreement) error
}

// RequirementSource reads the requirement library.
type RequirementSource interface {
	// BusinessRequirementsByID returns those of ids that the Project has.
	BusinessRequirementsByID(ctx context.Context, projectID string, ids []string) ([]BusinessRequirement, error)
}

// AcceptanceReviewUsecase prepares and confirms Acceptance Reviews.
type AcceptanceReviewUsecase struct {
	Repo    AcceptanceReviewRepo
	Library RequirementSource
	Audit   *Auditor
}

// Create starts a draft review of a Project with the selected requirements.
func (uc AcceptanceReviewUsecase) Create(ctx context.Context, projectID string, delivery Delivery, selection ScopeSelection) (AcceptanceReview, error) {
	return uc.create(ctx, AcceptanceReview{ProjectID: projectID, Version: 1}, delivery, selection)
}

// FollowUp starts a draft linked to the completed review sourceID, with the
// named requirements of its scope or else all of it.
func (uc AcceptanceReviewUsecase) FollowUp(ctx context.Context, projectID, sourceID string, delivery Delivery, requirementIDs []string) (AcceptanceReview, error) {
	source, err := uc.Repo.AcceptanceReview(ctx, projectID, sourceID)
	if err != nil {
		return AcceptanceReview{}, err
	}
	if source.Completion == nil {
		return AcceptanceReview{}, AcceptanceReviewNotCompleted
	}
	return uc.create(ctx, AcceptanceReview{ProjectID: projectID, Version: 1, FollowUpOf: sourceID}, delivery,
		ScopeSelection{SourceReviewID: sourceID, RequirementIDs: requirementIDs})
}

func (uc AcceptanceReviewUsecase) create(ctx context.Context, r AcceptanceReview, delivery Delivery, selection ScopeSelection) (_ AcceptanceReview, err error) {
	projectID := r.ProjectID
	defer func() {
		event := projectEvent(AuditAcceptanceReviewCreate, TargetAcceptanceReview, projectID, r.ID)
		if r.FollowUpOf != "" {
			event.Details["follow_up_of_review_id"] = r.FollowUpOf
		}
		uc.Audit.Result(ctx, event, err)
	}()
	if r.Delivery, err = cleanDelivery(delivery); err != nil {
		return AcceptanceReview{}, err
	}
	if err := uc.selectInto(ctx, &r, selection); err != nil {
		return AcceptanceReview{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceReview{}, err
	}
	r.ID, r.CreatedAt = id.String(), databaseNow()
	r.UpdatedAt = r.CreatedAt
	if err := uc.Repo.InsertAcceptanceReview(ctx, r); err != nil {
		return AcceptanceReview{}, err
	}
	return uc.Repo.AcceptanceReview(ctx, projectID, r.ID)
}

// Update applies patch to the draft that is at version.
func (uc AcceptanceReviewUsecase) Update(ctx context.Context, projectID, id string, version int, patch AcceptanceReviewPatch) (_ AcceptanceReview, err error) {
	event := projectEvent(AuditAcceptanceReviewUpdate, TargetAcceptanceReview, projectID, id)
	event.Details["changed"] = setFields(patchField{"name", patch.Name != nil}, patchField{"release_version", patch.ReleaseVersion != nil},
		patchField{"phase", patch.Phase != nil}, patchField{"delivery_sequence", patch.Sequence != nil}, patchField{"delivery_order", patch.Order != nil},
		patchField{"requirements", patch.Requirements != nil}, patchField{"exclusions", patch.Exclusions != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.changeDraft(ctx, projectID, id, version, func(r *AcceptanceReview) error {
		delivery := r.Delivery
		for _, field := range []struct{ from, to *string }{
			{patch.Name, &delivery.Name}, {patch.ReleaseVersion, &delivery.ReleaseVersion},
			{patch.Phase, &delivery.Phase}, {patch.Sequence, &delivery.Sequence},
		} {
			if field.from != nil {
				*field.to = *field.from
			}
		}
		if patch.Order != nil {
			delivery.Order = *patch.Order
		}
		var err error
		if r.Delivery, err = cleanDelivery(delivery); err != nil {
			return err
		}
		if patch.Requirements != nil {
			if r.Scope.Requirements, err = reviseScope("requirements", r.Scope.Requirements, *patch.Requirements); err != nil {
				return invalidReviewFrom(err)
			}
		}
		if patch.Exclusions != nil {
			if r.Scope.Exclusions, err = uc.reviseExclusions(ctx, projectID, r.Scope, *patch.Exclusions); err != nil {
				return err
			}
		}
		return checkScope(r.Scope)
	})
}

// AddRequirements copies the selected requirements into the draft that is at
// version.
func (uc AcceptanceReviewUsecase) AddRequirements(ctx context.Context, projectID, id string, version int, selection ScopeSelection) (_ AcceptanceReview, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReviewUpdate, TargetAcceptanceReview, projectID, id), err)
	}()
	return uc.changeDraft(ctx, projectID, id, version, func(r *AcceptanceReview) error {
		if len(selection.RequirementIDs) == 0 && selection.SourceReviewID == "" {
			return invalidReview("requirementIds", "Name requirements or a review to copy from")
		}
		return uc.selectInto(ctx, r, selection)
	})
}

// Confirm freezes the draft that is at version as the Agreed Scope.
func (uc AcceptanceReviewUsecase) Confirm(ctx context.Context, projectID, id string, version int, by UserRef) (_ AcceptanceReview, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReviewConfirm, TargetAcceptanceReview, projectID, id), err)
	}()
	r, err := uc.draft(ctx, projectID, id, version)
	if err != nil {
		return AcceptanceReview{}, err
	}
	if len(r.Scope.Requirements) == 0 {
		return AcceptanceReview{}, invalidReview("requirements", "An Agreed Scope needs at least one requirement")
	}
	r.UpdatedAt = databaseNow()
	agreement := AcceptanceAgreement{Revision: 1, Scope: agreedWording(AcceptanceScope{}, r.Scope, 1), ConfirmedBy: by, ConfirmedAt: r.UpdatedAt}
	saved, err := uc.Repo.ConfirmAcceptanceReview(ctx, r, agreement)
	if err != nil {
		return AcceptanceReview{}, err
	}
	if !saved {
		return AcceptanceReview{}, AcceptanceReviewChanged
	}
	return uc.Repo.AcceptanceReview(ctx, projectID, id)
}

// draft returns the review if it is a draft at version.
func (uc AcceptanceReviewUsecase) draft(ctx context.Context, projectID, id string, version int) (AcceptanceReview, error) {
	r, err := uc.Repo.AcceptanceReview(ctx, projectID, id)
	switch {
	case err != nil:
		return AcceptanceReview{}, err
	case r.Confirmed():
		return AcceptanceReview{}, AcceptanceReviewConfirmed
	case r.Version != version:
		return AcceptanceReview{}, AcceptanceReviewChanged
	}
	return r, nil
}

// changeDraft stores what change does to the draft that is at version.
func (uc AcceptanceReviewUsecase) changeDraft(ctx context.Context, projectID, id string, version int, change func(*AcceptanceReview) error) (AcceptanceReview, error) {
	r, err := uc.draft(ctx, projectID, id, version)
	if err != nil {
		return AcceptanceReview{}, err
	}
	if err := change(&r); err != nil {
		return AcceptanceReview{}, err
	}
	r.UpdatedAt = databaseNow()
	saved, err := uc.Repo.UpdateDraftReview(ctx, r)
	if err != nil {
		return AcceptanceReview{}, err
	}
	if !saved {
		return AcceptanceReview{}, AcceptanceReviewChanged
	}
	return uc.Repo.AcceptanceReview(ctx, projectID, id)
}

// selectInto adds the selected requirements that r does not have, and with a
// whole source review its exclusions.
func (uc AcceptanceReviewUsecase) selectInto(ctx context.Context, r *AcceptanceReview, selection ScopeSelection) error {
	ids := selection.RequirementIDs
	var available []ScopeRequirement
	var exclusions []ScopeExclusion
	if selection.SourceReviewID != "" {
		source, err := uc.Repo.AcceptanceReview(ctx, r.ProjectID, selection.SourceReviewID)
		if errors.Is(err, NotFound) {
			return invalidReview("sourceReviewId", "Must be an Acceptance Review of the Project")
		}
		if err != nil {
			return err
		}
		available = source.Scope.Requirements
		// A copy is not agreed, so its wording has no revision yet.
		for _, q := range available {
			for i := range q.Criteria {
				q.Criteria[i].WordingRevision = 0
			}
		}
		if len(ids) == 0 {
			for _, q := range available {
				ids = append(ids, q.RequirementID)
			}
			exclusions = source.Scope.Exclusions
		}
	} else if len(ids) > 0 {
		library, err := uc.Library.BusinessRequirementsByID(ctx, r.ProjectID, ids)
		if err != nil {
			return err
		}
		for _, q := range library {
			available = append(available, scopeCopy(q))
		}
	}
	byID := scopeByID(available)
	present := scopeByID(r.Scope.Requirements)
	for _, id := range ids {
		if _, ok := present[id]; ok {
			continue
		}
		q, ok := byID[id]
		if !ok {
			return invalidReview("requirementIds", "Must be requirements of the Project or of the review to copy from")
		}
		present[id] = q
		r.Scope.Requirements = append(r.Scope.Requirements, q)
	}
	// What the draft already decided about a requirement wins over the source.
	for _, e := range exclusions {
		_, included := present[e.RequirementID]
		excluded := slices.ContainsFunc(r.Scope.Exclusions, func(have ScopeExclusion) bool {
			return have.RequirementID == e.RequirementID && (e.RequirementID != "" || have.Description == e.Description)
		})
		if !included && !excluded {
			r.Scope.Exclusions = append(r.Scope.Exclusions, e)
		}
	}
	return checkScope(r.Scope)
}

// reviseExclusions returns next with the references of the requirements they
// name, which the draft scope or else the library knows.
func (uc AcceptanceReviewUsecase) reviseExclusions(ctx context.Context, projectID string, scope AcceptanceScope, next []ScopeExclusion) ([]ScopeExclusion, error) {
	references := map[string]string{}
	for _, e := range scope.Exclusions {
		references[e.RequirementID] = e.Reference
	}
	for _, q := range scope.Requirements {
		references[q.RequirementID] = q.Reference
	}
	var unknown []string
	revised := slices.Clone(next)
	for i := range revised {
		e := &revised[i]
		e.Description = strings.TrimSpace(cleanText(e.Description))
		if e.Description == "" || utf8.RuneCountInString(e.Description) > maxExclusionDescription {
			return nil, invalidReview("exclusions."+strconv.Itoa(i)+".description",
				fmt.Sprintf("Must have between 1 and %d visible characters", maxExclusionDescription))
		}
		if _, ok := references[e.RequirementID]; !ok && e.RequirementID != "" {
			unknown = append(unknown, e.RequirementID)
		}
	}
	if len(unknown) > 0 {
		library, err := uc.Library.BusinessRequirementsByID(ctx, projectID, unknown)
		if err != nil {
			return nil, err
		}
		for _, q := range library {
			references[q.ID] = q.Reference
		}
	}
	for i := range revised {
		e := &revised[i]
		reference, ok := references[e.RequirementID]
		if !ok && e.RequirementID != "" {
			return nil, invalidReview("exclusions."+strconv.Itoa(i)+".requirementId", "Must be a requirement of the Project")
		}
		e.Reference = reference
	}
	return revised, nil
}

// reviseScope returns next as revised requirements of current: each takes only
// its wording, priority and criteria from next. Invalid values are reported as
// *InvalidField below list, without a code.
func reviseScope(list string, current, next []ScopeRequirement) ([]ScopeRequirement, error) {
	known := scopeByID(current)
	revised := make([]ScopeRequirement, len(next))
	for i, edit := range next {
		field := list + "." + strconv.Itoa(i)
		q, ok := known[edit.RequirementID]
		if !ok {
			return nil, invalidScope(field+".requirementId", "Must be a requirement of the scope, named once")
		}
		delete(known, q.RequirementID)
		q.Title = singleLine(edit.Title)
		if q.Title == "" || utf8.RuneCountInString(q.Title) > maxRequirementTitle {
			return nil, invalidScope(field+".title", fmt.Sprintf("Must have between 1 and %d visible characters", maxRequirementTitle))
		}
		q.Description = strings.TrimSpace(cleanText(edit.Description))
		if utf8.RuneCountInString(q.Description) > maxRequirementDescription {
			return nil, invalidScope(field+".description", fmt.Sprintf("Must have at most %d characters", maxRequirementDescription))
		}
		if !slices.Contains(businessPriorities, edit.Priority) {
			return nil, invalidScope(field+".priority", "Must be essential, important or desirable")
		}
		q.Priority = edit.Priority
		criteria, err := reviseCriteria(q.Criteria, edit.Criteria)
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return nil, invalidScope(field+"."+invalid.Field, invalid.Reason)
		}
		if err != nil {
			return nil, err
		}
		q.Criteria = criteria
		revised[i] = q
	}
	return revised, nil
}

// checkScope rejects a scope that is too large or that both has and excludes a
// requirement.
func checkScope(s AcceptanceScope) error {
	if len(s.Requirements) > maxScopeRequirements {
		return invalidReview("requirements", fmt.Sprintf("Must have at most %d requirements", maxScopeRequirements))
	}
	if len(s.Exclusions) > maxScopeExclusions {
		return invalidReview("exclusions", fmt.Sprintf("Must have at most %d exclusions", maxScopeExclusions))
	}
	included := scopeByID(s.Requirements)
	for _, e := range s.Exclusions {
		if _, ok := included[e.RequirementID]; ok {
			return invalidReview("exclusions", e.Reference+" is in scope and cannot be excluded too")
		}
	}
	return nil
}

func scopeByID(requirements []ScopeRequirement) map[string]ScopeRequirement {
	byID := make(map[string]ScopeRequirement, len(requirements))
	for _, q := range requirements {
		byID[q.RequirementID] = q
	}
	return byID
}

func scopeCopy(r BusinessRequirement) ScopeRequirement {
	return ScopeRequirement{RequirementID: r.ID, AreaID: r.Area.ID, AreaName: r.Area.Name, Reference: r.Reference,
		Title: r.Title, Description: r.Description, Priority: r.Priority, Criteria: slices.Clone(r.Criteria),
		Source: r.Source, Basis: r.Basis}
}

func cleanDelivery(d Delivery) (Delivery, error) {
	d.Name = singleLine(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxReviewName {
		return Delivery{}, invalidReview("name", fmt.Sprintf("Must have between 1 and %d visible characters", maxReviewName))
	}
	for _, label := range []struct {
		field string
		value *string
	}{{"releaseVersion", &d.ReleaseVersion}, {"phase", &d.Phase}, {"deliverySequence", &d.Sequence}} {
		*label.value = singleLine(*label.value)
		if utf8.RuneCountInString(*label.value) > maxDeliveryLabel {
			return Delivery{}, invalidReview(label.field, fmt.Sprintf("Must have at most %d characters", maxDeliveryLabel))
		}
	}
	if d.Order < 1 || d.Order > maxDeliveryOrder {
		return Delivery{}, invalidReview("deliveryOrder", fmt.Sprintf("Must be between 1 and %d", maxDeliveryOrder))
	}
	return d, nil
}

func invalidReview(field, reason string) error {
	return &InvalidField{Code: InvalidAcceptanceReview, Field: field, Reason: reason}
}

// invalidScope rejects a value of a scope. The caller sets the code, see
// invalidReviewFrom.
func invalidScope(field, reason string) error { return &InvalidField{Field: field, Reason: reason} }

func invalidReviewFrom(err error) error {
	if invalid, ok := errors.AsType[*InvalidField](err); ok {
		return invalidReview(invalid.Field, invalid.Reason)
	}
	return err
}
