package biz

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a Scope Change. acceptance_review.proto repeats them.
const (
	maxChangeReason      = 2000 // characters
	maxPersonName        = 200
	maxResponsiblePeople = 20
	maxDecisionEvidence  = 10_000
)

// ScopeChangeStatus says where a Scope Change stands.
type ScopeChangeStatus string

// The statuses. Only a pending change can be decided or superseded.
const (
	ScopeChangePending    ScopeChangeStatus = "pending"
	ScopeChangeApproved   ScopeChangeStatus = "approved"
	ScopeChangeRejected   ScopeChangeStatus = "rejected"
	ScopeChangeSuperseded ScopeChangeStatus = "superseded"
)

// ScopeChange is a proposed addition, removal or revision to the Agreed Scope
// of a review. Its texts are untrusted plain text.
type ScopeChange struct {
	ID, ProjectID, ReviewID string
	// BaseRevision is the agreement revision it was proposed against.
	BaseRevision int
	Status       ScopeChangeStatus
	// Outdated marks a pending change whose BaseRevision is not current. It
	// cannot be approved any more.
	Outdated bool
	Reason   string
	// Representative is the designated business representative who decides;
	// they need no account.
	Representative    string
	ResponsiblePeople []string
	// RaisedOn is a date, at midnight UTC.
	RaisedOn    time.Time
	Differences []ScopeDifference
	// SupersedesID is the change this one replaced, or empty.
	SupersedesID string
	ProposedBy   UserRef
	CreatedAt    time.Time
	// Decision is nil until the change is approved or rejected.
	Decision *ScopeDecision
}

// ScopeDifference is one requirement before and after a Scope Change. Before is
// nil for an addition and After for a removal.
type ScopeDifference struct {
	Before, After *ScopeRequirement
}

// ScopeDecision is the external decision on a Scope Change. Its outcome is the
// status of the change.
type ScopeDecision struct {
	Evidence string
	// DecidedOn is a date, at midnight UTC.
	DecidedOn  time.Time
	RecordedBy UserRef
	RecordedAt time.Time
	// Revision is that of the agreement the approval made; 0 for a rejection.
	Revision int
}

// ScopeProposal is what a Scope Change is proposed with.
type ScopeProposal struct {
	BaseRevision           int
	Reason, Representative string
	ResponsiblePeople      []string
	RaisedOn               string // YYYY-MM-DD
	Additions, Removals    []string
	// Revisions give the new wording, priority and criteria of requirements in
	// scope, as AcceptanceReviewPatch.Requirements does.
	Revisions    []ScopeRequirement
	SupersedesID string
}

// Agreements returns every revision of the Agreed Scope of a review, the
// original first.
func (uc AcceptanceReviewUsecase) Agreements(ctx context.Context, projectID, reviewID string) ([]AcceptanceAgreement, error) {
	if _, err := uc.Repo.AcceptanceReview(ctx, projectID, reviewID); err != nil {
		return nil, err
	}
	return uc.Repo.AcceptanceAgreements(ctx, projectID, reviewID)
}

// ScopeChanges returns the Scope Changes of a review, oldest first.
func (uc AcceptanceReviewUsecase) ScopeChanges(ctx context.Context, projectID, reviewID string) ([]ScopeChange, error) {
	r, err := uc.Repo.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	changes, err := uc.Repo.ScopeChanges(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	for i := range changes {
		changes[i].Outdated = changes[i].Status == ScopeChangePending && changes[i].BaseRevision != r.Revision
	}
	return changes, nil
}

// Propose records a pending change to the Agreed Scope of a review.
func (uc AcceptanceReviewUsecase) Propose(ctx context.Context, projectID, reviewID string, proposal ScopeProposal, by UserRef) (_ ScopeChange, err error) {
	c := ScopeChange{ProjectID: projectID, ReviewID: reviewID, BaseRevision: proposal.BaseRevision, Status: ScopeChangePending,
		SupersedesID: proposal.SupersedesID, ProposedBy: by}
	defer func() {
		event := projectEvent(AuditScopeChangePropose, TargetScopeChange, projectID, c.ID)
		event.Details["review_id"] = reviewID
		uc.Audit.Result(ctx, event, err)
	}()
	r, err := uc.Repo.AcceptanceReview(ctx, projectID, reviewID)
	switch {
	case err != nil:
		return ScopeChange{}, err
	case !r.Confirmed():
		return ScopeChange{}, AcceptanceReviewNotConfirmed
	case r.Revision != proposal.BaseRevision:
		return ScopeChange{}, ScopeChangeOutdated
	}
	c.CreatedAt = databaseNow()
	if err := describeChange(&c, proposal); err != nil {
		return ScopeChange{}, err
	}
	if c.Differences, err = uc.differences(ctx, projectID, r.Scope, proposal); err != nil {
		return ScopeChange{}, err
	}
	if err := checkScope(applyDifferences(r.Scope, c.Differences)); err != nil {
		return ScopeChange{}, changeFrom(err)
	}
	if c.SupersedesID != "" {
		// Another review's change is not found rather than decided.
		if _, err := uc.Repo.ScopeChange(ctx, projectID, reviewID, c.SupersedesID); err != nil {
			return ScopeChange{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ScopeChange{}, err
	}
	c.ID = id.String()
	if err := uc.Repo.InsertScopeChange(ctx, c); err != nil {
		return ScopeChange{}, err
	}
	return c, nil
}

// Decide records the external decision on a pending change. outcome is
// ScopeChangeApproved, which makes the next agreement revision, or
// ScopeChangeRejected. decidedOn is a date as YYYY-MM-DD.
func (uc AcceptanceReviewUsecase) Decide(ctx context.Context, projectID, reviewID, id string, outcome ScopeChangeStatus, evidence, decidedOn string, by UserRef) (_ ScopeChange, err error) {
	defer func() {
		event := projectEvent(AuditScopeChangeDecide, TargetScopeChange, projectID, id)
		event.Details["review_id"], event.Details["outcome"] = reviewID, string(outcome)
		uc.Audit.Result(ctx, event, err)
	}()
	r, err := uc.Repo.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return ScopeChange{}, err
	}
	c, err := uc.Repo.ScopeChange(ctx, projectID, reviewID, id)
	if err != nil {
		return ScopeChange{}, err
	}
	if c.Status != ScopeChangePending {
		return ScopeChange{}, ScopeChangeDecided
	}
	if outcome != ScopeChangeApproved && outcome != ScopeChangeRejected {
		return ScopeChange{}, invalidChange("outcome", "Must be approved or rejected")
	}
	decision := ScopeDecision{RecordedBy: by, RecordedAt: databaseNow()}
	if decision.Evidence, err = changeText("evidence", evidence, maxDecisionEvidence); err != nil {
		return ScopeChange{}, err
	}
	if decision.DecidedOn, err = pastDate("decidedOn", decidedOn, decision.RecordedAt); err != nil {
		return ScopeChange{}, err
	}
	var agreement *AcceptanceAgreement
	if outcome == ScopeChangeApproved {
		if c.BaseRevision != r.Revision {
			return ScopeChange{}, ScopeChangeOutdated
		}
		decision.Revision = r.Revision + 1
		scope := agreedWording(r.Scope, applyDifferences(r.Scope, c.Differences), decision.Revision)
		agreement = &AcceptanceAgreement{Revision: decision.Revision, Scope: scope, ConfirmedBy: by, ConfirmedAt: decision.RecordedAt}
	}
	c.Status, c.Decision = outcome, &decision
	if err := uc.Repo.DecideScopeChange(ctx, c, agreement); err != nil {
		return ScopeChange{}, err
	}
	return c, nil
}

// describeChange sets on c the validated texts and date of proposal.
func describeChange(c *ScopeChange, proposal ScopeProposal) error {
	var err error
	if c.Reason, err = changeText("reason", proposal.Reason, maxChangeReason); err != nil {
		return err
	}
	if c.Representative, err = changeText("representative", singleLine(proposal.Representative), maxPersonName); err != nil {
		return err
	}
	if n := len(proposal.ResponsiblePeople); n == 0 || n > maxResponsiblePeople {
		return invalidChange("responsiblePeople", fmt.Sprintf("Must name between 1 and %d people", maxResponsiblePeople))
	}
	for i, name := range proposal.ResponsiblePeople {
		name, err = changeText("responsiblePeople."+strconv.Itoa(i), singleLine(name), maxPersonName)
		if err != nil {
			return err
		}
		c.ResponsiblePeople = append(c.ResponsiblePeople, name)
	}
	c.RaisedOn, err = pastDate("raisedOn", proposal.RaisedOn, c.CreatedAt)
	return err
}

// differences returns what proposal does to scope: revisions, removals and then
// additions.
func (uc AcceptanceReviewUsecase) differences(ctx context.Context, projectID string, scope AcceptanceScope, proposal ScopeProposal) ([]ScopeDifference, error) {
	revised, err := reviseScope("revisions", scope.Requirements, proposal.Revisions)
	if err != nil {
		return nil, changeFrom(err)
	}
	present := scopeByID(scope.Requirements)
	var differences []ScopeDifference
	for i, after := range revised {
		before := present[after.RequirementID]
		if reflect.DeepEqual(wordingOf(before), wordingOf(after)) {
			return nil, invalidChange("revisions."+strconv.Itoa(i), "Changes nothing")
		}
		differences = append(differences, ScopeDifference{Before: &before, After: &after})
	}
	revisedByID := scopeByID(revised)
	for i, id := range proposal.Removals {
		before, ok := present[id]
		if _, also := revisedByID[id]; !ok || also {
			return nil, invalidChange("removals."+strconv.Itoa(i), "Must be a requirement of the scope that is not revised, named once")
		}
		delete(present, id)
		differences = append(differences, ScopeDifference{Before: &before})
	}
	if len(proposal.Additions) > 0 {
		library, err := uc.Library.BusinessRequirementsByID(ctx, projectID, proposal.Additions)
		if err != nil {
			return nil, err
		}
		available := map[string]ScopeRequirement{}
		for _, q := range library {
			available[q.ID] = scopeCopy(q)
		}
		inScope := scopeByID(scope.Requirements)
		for i, id := range proposal.Additions {
			after, ok := available[id]
			if _, present := inScope[id]; !ok || present {
				return nil, invalidChange("additions."+strconv.Itoa(i), "Must be a requirement of the Project that is not in scope, named once")
			}
			inScope[id] = after
			differences = append(differences, ScopeDifference{After: &after})
		}
	}
	if len(differences) == 0 {
		return nil, invalidChange("changes", "Add, remove or revise at least one requirement")
	}
	return differences, nil
}

// wordingOf returns q without wording revisions, to compare what it says.
func wordingOf(q ScopeRequirement) ScopeRequirement {
	q.Criteria = slices.Clone(q.Criteria)
	for i := range q.Criteria {
		q.Criteria[i].WordingRevision = 0
	}
	if len(q.Criteria) == 0 {
		q.Criteria = nil
	}
	return q
}

// applyDifferences returns scope as differences leave it. An added requirement
// is not excluded any more.
func applyDifferences(scope AcceptanceScope, differences []ScopeDifference) AcceptanceScope {
	next := AcceptanceScope{Requirements: slices.Clone(scope.Requirements), Exclusions: slices.Clone(scope.Exclusions)}
	for _, d := range differences {
		switch {
		case d.Before == nil:
			next.Requirements = append(next.Requirements, *d.After)
			next.Exclusions = slices.DeleteFunc(next.Exclusions, func(e ScopeExclusion) bool { return e.RequirementID == d.After.RequirementID })
		case d.After == nil:
			next.Requirements = slices.DeleteFunc(next.Requirements, func(q ScopeRequirement) bool { return q.RequirementID == d.Before.RequirementID })
		default:
			i := slices.IndexFunc(next.Requirements, func(q ScopeRequirement) bool { return q.RequirementID == d.Before.RequirementID })
			if i >= 0 {
				next.Requirements[i] = *d.After
			}
		}
	}
	return next
}

// agreedWording returns next with the WordingRevision of every criterion, as
// the agreement revision that follows previous. A criterion keeps its revision
// only while its text and the title and description of its requirement stay.
func agreedWording(previous, next AcceptanceScope, revision int) AcceptanceScope {
	before := scopeByID(previous.Requirements)
	next.Requirements = slices.Clone(next.Requirements)
	for i := range next.Requirements {
		q := &next.Requirements[i]
		old, ok := before[q.RequirementID]
		same := ok && old.Title == q.Title && old.Description == q.Description
		q.Criteria = slices.Clone(q.Criteria)
		for j := range q.Criteria {
			c := &q.Criteria[j]
			c.WordingRevision = revision
			if same {
				if k := slices.IndexFunc(old.Criteria, func(o AcceptanceCriterion) bool { return o.ID == c.ID && o.Text == c.Text }); k >= 0 {
					c.WordingRevision = old.Criteria[k].WordingRevision
				}
			}
		}
	}
	return next
}

// changeText returns text without invisible characters, or rejects an empty or
// too long one.
func changeText(field, text string, limit int) (string, error) {
	text = strings.TrimSpace(cleanText(text))
	if text == "" || utf8.RuneCountInString(text) > limit {
		return "", invalidChange(field, fmt.Sprintf("Must have between 1 and %d visible characters", limit))
	}
	return text, nil
}

// pastDate parses a date that has begun somewhere on Earth by now.
func pastDate(field, text string, now time.Time) (time.Time, error) {
	// The furthest timezone is 14 hours ahead of UTC.
	date, err := time.Parse(time.DateOnly, text)
	if err != nil || date.After(now.Add(14*time.Hour)) {
		return time.Time{}, invalidChange(field, "Must be a date as YYYY-MM-DD that is not in the future")
	}
	return date, nil
}

func changeFrom(err error) error {
	if invalid, ok := errors.AsType[*InvalidField](err); ok {
		return invalidChange(invalid.Field, invalid.Reason)
	}
	return err
}

func invalidChange(field, reason string) error {
	return &InvalidField{Code: InvalidScopeChange, Field: field, Reason: reason}
}
