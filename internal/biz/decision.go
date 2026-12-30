package biz

import (
	"cmp"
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

// Limits of assignments and decisions. decision.proto repeats them.
const (
	maxConditions = 50
	maxCommitment = 2000 // characters
)

// Responsibility is what somebody does for an Acceptance Review.
type Responsibility string

// The responsibilities. A decision_maker is mandatory: the Overall Decision
// waits for them.
const (
	DecisionMaker          Responsibility = "decision_maker"
	AdvisoryReviewer       Responsibility = "advisory_reviewer"
	BusinessReviewer       Responsibility = "business_reviewer"
	DeliveryRepresentative Responsibility = "delivery_representative"
	BusinessRepresentative Responsibility = "business_representative"
)

var responsibilities = []Responsibility{DecisionMaker, AdvisoryReviewer, BusinessReviewer, DeliveryRepresentative, BusinessRepresentative}

// decides reports whether holders of r give Acceptance Decisions.
func (r Responsibility) decides() bool { return r == DecisionMaker || r == AdvisoryReviewer }

// DecisionOutcome is what a Decision Maker concludes.
type DecisionOutcome string

// The outcomes.
const (
	DecisionAccepted               DecisionOutcome = "accepted"
	DecisionAcceptedWithConditions DecisionOutcome = "accepted_with_conditions"
	DecisionChangesRequired        DecisionOutcome = "changes_required"
	DecisionDeferred               DecisionOutcome = "decision_deferred"
)

var decisionOutcomes = []DecisionOutcome{DecisionAccepted, DecisionAcceptedWithConditions, DecisionChangesRequired, DecisionDeferred}

// DecisionAwaiting is the Overall Decision while a required response is
// missing. No single Decision Maker concludes it.
const DecisionAwaiting DecisionOutcome = "awaiting_outstanding_decisions"

// ResponsibilityAssignment names a person responsible for a review or one of
// its Business Areas. It gives no access to the Project.
type ResponsibilityAssignment struct {
	ID, ProjectID, ReviewID string
	// Participant is untrusted plain text; they need no account.
	Participant    string
	Responsibility Responsibility
	// AreaID and AreaName are empty for the whole review.
	AreaID, AreaName string
	AssignedBy       UserRef
	AssignedAt       time.Time
	// Revocation is nil while the assignment holds.
	Revocation *Revocation
}

// Revocation says who ended an assignment, and when.
type Revocation struct {
	By UserRef
	At time.Time
}

// AcceptanceDecision is what somebody decided, as QA documented it. It is never
// changed. Its texts are untrusted plain text.
type AcceptanceDecision struct {
	ID, ProjectID, ReviewID, AssignmentID string
	// DecisionMaker, Responsibility and the area are those of the assignment.
	DecisionMaker    string
	Responsibility   Responsibility
	AreaID, AreaName string
	// AgreementRevision is that of the agreement decided on.
	AgreementRevision int
	Outcome           DecisionOutcome
	// DecidedOn is a date, at midnight UTC.
	DecidedOn  time.Time
	Evidence   string
	Conditions []AcceptanceCondition
	// SupersedesID is the decision of the assignment before this one, or empty.
	SupersedesID string
	// SupersedesPriorID is the decision of an earlier, completed review that
	// this one supersedes, and Reason says why; both empty otherwise.
	SupersedesPriorID, Reason string
	RecordedBy                UserRef
	RecordedAt                time.Time
}

// AcceptanceCondition is a commitment of an accepted_with_conditions decision.
type AcceptanceCondition struct {
	ID, Commitment, Owner string
	// DueOn is a date, at midnight UTC.
	DueOn time.Time
}

// ConditionInput is what a condition is recorded with; DueOn is YYYY-MM-DD.
type ConditionInput struct{ Commitment, Owner, DueOn string }

// ReviewArea is a Business Area in the scope of a review.
type ReviewArea struct{ ID, Name string }

// OverallDecision combines the current decisions of the mandatory assignments.
type OverallDecision struct {
	Status DecisionOutcome
	// Awaiting are the mandatory assignments in scope without a current decision.
	Awaiting []string
	// Uncovered are the areas in scope that no mandatory assignment covers.
	Uncovered []ReviewArea
}

// DecisionRecord is the assignments and decisions of a review with what they
// amount to.
type DecisionRecord struct {
	// Revision is that of the current agreement; 0 for a draft.
	Revision    int
	Areas       []ReviewArea
	Assignments []ResponsibilityAssignment
	// Decisions are all of them, oldest first.
	Decisions []AcceptanceDecision
	Overall   OverallDecision
	// Prior is what the completed reviews behind a Follow-up Review accepted,
	// the nearest first.
	Prior []PriorAcceptance
}

// PriorAcceptance is what was decided on a completed review.
type PriorAcceptance struct {
	ReviewID, ReviewName string
	CompletedAt          time.Time
	Overall              OverallDecision
	// Decisions are those that counted at completion.
	Decisions []AcceptanceDecision
}

// InScope reports whether a is for the whole review or an area in scope.
func (r DecisionRecord) InScope(a ResponsibilityAssignment) bool {
	return a.AreaID == "" || slices.ContainsFunc(r.Areas, func(area ReviewArea) bool { return area.ID == a.AreaID })
}

// Current returns the decision of an assignment that counts: its latest, if
// given on the current agreement.
func (r DecisionRecord) Current(assignmentID string) (AcceptanceDecision, bool) {
	for _, d := range slices.Backward(r.Decisions) {
		if d.AssignmentID == assignmentID {
			return d, d.AgreementRevision == r.Revision
		}
	}
	return AcceptanceDecision{}, false
}

// asOf returns r as it was at a time, when agreement was the current one.
func (r DecisionRecord) asOf(at time.Time, agreement AcceptanceAgreement) DecisionRecord {
	r.Revision, r.Areas = agreement.Revision, reviewAreas(agreement.Scope)
	r.Assignments = slices.DeleteFunc(slices.Clone(r.Assignments), func(a ResponsibilityAssignment) bool {
		return a.AssignedAt.After(at)
	})
	for i, a := range r.Assignments {
		if a.Revocation != nil && a.Revocation.At.After(at) {
			r.Assignments[i].Revocation = nil
		}
	}
	r.Decisions = slices.DeleteFunc(slices.Clone(r.Decisions), func(d AcceptanceDecision) bool { return d.RecordedAt.After(at) })
	return r
}

// overall applies the precedence of ADR-0010 to the mandatory assignments of r.
// Nothing is accepted while a mandatory assignment or response is missing.
func (r DecisionRecord) overall() OverallDecision {
	var o OverallDecision
	covered := map[string]bool{}
	given := map[DecisionOutcome]bool{}
	mandatory := 0
	for _, a := range r.Assignments {
		if a.Responsibility != DecisionMaker || a.Revocation != nil || !r.InScope(a) {
			continue
		}
		mandatory++
		covered[a.AreaID] = true
		if d, ok := r.Current(a.ID); ok {
			given[d.Outcome] = true
		} else {
			o.Awaiting = append(o.Awaiting, a.ID)
		}
	}
	if !covered[""] {
		for _, area := range r.Areas {
			if !covered[area.ID] {
				o.Uncovered = append(o.Uncovered, area)
			}
		}
	}
	missing := mandatory == 0 || len(o.Awaiting) > 0 || len(o.Uncovered) > 0 || r.Revision == 0 || len(r.Areas) == 0
	switch {
	case given[DecisionChangesRequired]:
		o.Status = DecisionChangesRequired
	case given[DecisionDeferred]:
		o.Status = DecisionDeferred
	case missing:
		o.Status = DecisionAwaiting
	case given[DecisionAcceptedWithConditions]:
		o.Status = DecisionAcceptedWithConditions
	default:
		o.Status = DecisionAccepted
	}
	return o
}

// DecisionRepo stores assignments and decisions. Decisions are append-only.
// What belongs to another Project or review is NotFound.
type DecisionRepo interface {
	// Assignments returns those of a review, revoked ones included, oldest
	// first.
	Assignments(ctx context.Context, projectID, reviewID string) ([]ResponsibilityAssignment, error)
	// InsertAssignment returns ResponsibilityAssigned when the participant
	// holds the responsibility there already.
	InsertAssignment(ctx context.Context, a ResponsibilityAssignment) error
	// RevokeAssignment returns NotFound when there is no such assignment that
	// still holds.
	RevokeAssignment(ctx context.Context, projectID, reviewID, id string, by Revocation) error
	// AcceptanceDecisions returns those of a review, oldest first.
	AcceptanceDecisions(ctx context.Context, projectID, reviewID string) ([]AcceptanceDecision, error)
	// InsertAcceptanceDecision stores d and returns it with SupersedesID set. It
	// stores nothing and returns DecisionOutdated when the agreement is not at
	// d.AgreementRevision any more, and NotFound when the assignment no longer
	// holds.
	InsertAcceptanceDecision(ctx context.Context, d AcceptanceDecision) (AcceptanceDecision, error)
}

// DecisionUsecase records responsibilities and external decisions.
type DecisionUsecase struct {
	Repo    DecisionRepo
	Reviews AcceptanceReviewRepo
	Audit   *Auditor
}

// Decisions returns the decision record of a review.
func (uc DecisionUsecase) Decisions(ctx context.Context, projectID, reviewID string) (DecisionRecord, error) {
	review, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return DecisionRecord{}, err
	}
	record, err := uc.record(ctx, review)
	if err != nil {
		return DecisionRecord{}, err
	}
	if record.Prior, err = uc.prior(ctx, review); err != nil {
		return DecisionRecord{}, err
	}
	return record, nil
}

// record returns the decision record of review without its prior acceptances.
func (uc DecisionUsecase) record(ctx context.Context, review AcceptanceReview) (_ DecisionRecord, err error) {
	projectID, reviewID := review.ProjectID, review.ID
	record := DecisionRecord{Revision: review.Revision, Areas: reviewAreas(review.Scope)}
	if record.Assignments, err = uc.Repo.Assignments(ctx, projectID, reviewID); err != nil {
		return DecisionRecord{}, err
	}
	if record.Decisions, err = uc.Repo.AcceptanceDecisions(ctx, projectID, reviewID); err != nil {
		return DecisionRecord{}, err
	}
	record.Overall = record.overall()
	return record, nil
}

// prior returns what the reviews that review follows up on accepted.
func (uc DecisionUsecase) prior(ctx context.Context, review AcceptanceReview) ([]PriorAcceptance, error) {
	var prior []PriorAcceptance
	// A follow-up is only made of an existing review, so the links end.
	for id := review.FollowUpOf; id != ""; {
		earlier, err := uc.Reviews.AcceptanceReview(ctx, review.ProjectID, id)
		if err != nil {
			return nil, err
		}
		record, err := uc.record(ctx, earlier)
		if err != nil {
			return nil, err
		}
		p := PriorAcceptance{ReviewID: earlier.ID, ReviewName: earlier.Name, Overall: record.Overall}
		if earlier.Completion != nil {
			p.CompletedAt = earlier.Completion.At
		}
		for _, a := range record.Assignments {
			if d, ok := record.Current(a.ID); ok && a.Revocation == nil {
				p.Decisions = append(p.Decisions, d)
			}
		}
		prior = append(prior, p)
		id = earlier.FollowUpOf
	}
	return prior, nil
}

// checkSupersession validates what d, given under the assignment a, says about
// a decision of a prior acceptance. Only somebody who holds the same
// responsibility for at least the same area can supersede one.
func (uc DecisionUsecase) checkSupersession(ctx context.Context, review AcceptanceReview, a ResponsibilityAssignment, d *AcceptanceDecision) (err error) {
	if d.SupersedesPriorID == "" {
		if strings.TrimSpace(d.Reason) != "" {
			return invalidDecision("reason", "Is only for superseding a prior decision")
		}
		d.Reason = ""
		return nil
	}
	prior, err := uc.prior(ctx, review)
	if err != nil {
		return err
	}
	for _, p := range prior {
		for _, old := range p.Decisions {
			if old.ID != d.SupersedesPriorID {
				continue
			}
			if old.Responsibility != a.Responsibility || a.AreaID != "" && a.AreaID != old.AreaID {
				return invalidDecision("assignmentId", "Must have the responsibility and cover the area of the superseded decision")
			}
			d.Reason, err = decisionText("reason", d.Reason, maxChangeReason)
			return err
		}
	}
	return invalidDecision("supersedesDecisionId", "Must be a decision that counted on a review this one follows up on")
}

// reviewAreas returns the Business Areas of the requirements in scope, by name.
func reviewAreas(scope AcceptanceScope) []ReviewArea {
	var areas []ReviewArea
	for _, q := range scope.Requirements {
		areas = append(areas, ReviewArea{ID: q.AreaID, Name: q.AreaName})
	}
	slices.SortFunc(areas, func(a, b ReviewArea) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return slices.CompactFunc(areas, func(a, b ReviewArea) bool { return a.ID == b.ID })
}

// Assign stores an assignment. a has the IDs, participant, responsibility,
// AreaID and AssignedBy.
func (uc DecisionUsecase) Assign(ctx context.Context, a ResponsibilityAssignment) (_ ResponsibilityAssignment, err error) {
	defer func() {
		event := projectEvent(AuditResponsibilityAssign, TargetResponsibility, a.ProjectID, a.ID)
		event.Details["review_id"], event.Details["responsibility"] = a.ReviewID, string(a.Responsibility)
		uc.Audit.Result(ctx, event, err)
	}()
	review, err := uc.Reviews.AcceptanceReview(ctx, a.ProjectID, a.ReviewID)
	if err != nil {
		return ResponsibilityAssignment{}, err
	}
	if a.Participant, err = decisionText("participant", singleLine(a.Participant), maxPersonName); err != nil {
		return ResponsibilityAssignment{}, err
	}
	if !slices.Contains(responsibilities, a.Responsibility) {
		return ResponsibilityAssignment{}, invalidDecision("responsibility", "Is not a responsibility")
	}
	areas := reviewAreas(review.Scope)
	if a.AreaID != "" {
		i := slices.IndexFunc(areas, func(area ReviewArea) bool { return area.ID == a.AreaID })
		if i < 0 {
			return ResponsibilityAssignment{}, invalidDecision("businessAreaId", "Must be a Business Area in scope")
		}
		a.AreaName = areas[i].Name
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ResponsibilityAssignment{}, err
	}
	a.ID, a.AssignedAt = id.String(), databaseNow()
	if err := uc.Repo.InsertAssignment(ctx, a); err != nil {
		return ResponsibilityAssignment{}, err
	}
	return a, nil
}

// Revoke ends an assignment and returns the decision record as it is then.
func (uc DecisionUsecase) Revoke(ctx context.Context, projectID, reviewID, id string, by UserRef) (DecisionRecord, error) {
	err := uc.Repo.RevokeAssignment(ctx, projectID, reviewID, id, Revocation{By: by, At: databaseNow()})
	event := projectEvent(AuditResponsibilityRevoke, TargetResponsibility, projectID, id)
	event.Details["review_id"] = reviewID
	uc.Audit.Result(ctx, event, err)
	if err != nil {
		return DecisionRecord{}, err
	}
	return uc.Decisions(ctx, projectID, reviewID)
}

// Record documents a decision given outside Edgerunner. d has the IDs, the
// revision the Decision Maker saw, outcome, evidence and RecordedBy; decidedOn
// is a date as YYYY-MM-DD.
func (uc DecisionUsecase) Record(ctx context.Context, d AcceptanceDecision, decidedOn string, conditions []ConditionInput) (_ AcceptanceDecision, err error) {
	defer func() {
		event := projectEvent(AuditDecisionRecord, TargetAcceptanceDecision, d.ProjectID, d.ID)
		event.Details["review_id"], event.Details["assignment_id"] = d.ReviewID, d.AssignmentID
		event.Details["outcome"] = string(d.Outcome)
		uc.Audit.Result(ctx, event, err)
	}()
	review, err := uc.Reviews.AcceptanceReview(ctx, d.ProjectID, d.ReviewID)
	switch {
	case err != nil:
		return AcceptanceDecision{}, err
	case !review.Confirmed():
		return AcceptanceDecision{}, AcceptanceReviewNotConfirmed
	case review.Revision != d.AgreementRevision:
		return AcceptanceDecision{}, DecisionOutdated
	}
	assignments, err := uc.Repo.Assignments(ctx, d.ProjectID, d.ReviewID)
	if err != nil {
		return AcceptanceDecision{}, err
	}
	i := slices.IndexFunc(assignments, func(a ResponsibilityAssignment) bool { return a.ID == d.AssignmentID })
	record := DecisionRecord{Areas: reviewAreas(review.Scope)}
	if i < 0 || assignments[i].Revocation != nil || !assignments[i].Responsibility.decides() || !record.InScope(assignments[i]) {
		return AcceptanceDecision{}, invalidDecision("assignmentId", "Must be a Decision Maker or advisory reviewer of the current scope")
	}
	a := assignments[i]
	d.DecisionMaker, d.Responsibility, d.AreaID, d.AreaName = a.Participant, a.Responsibility, a.AreaID, a.AreaName
	if err := uc.checkSupersession(ctx, review, a, &d); err != nil {
		return AcceptanceDecision{}, err
	}
	if !slices.Contains(decisionOutcomes, d.Outcome) {
		return AcceptanceDecision{}, invalidDecision("outcome", "Must be accepted, accepted_with_conditions, changes_required or decision_deferred")
	}
	if d.Evidence, err = decisionText("evidence", d.Evidence, maxDecisionEvidence); err != nil {
		return AcceptanceDecision{}, err
	}
	d.RecordedAt = databaseNow()
	if d.DecidedOn, err = pastDate("decidedOn", decidedOn, d.RecordedAt); err != nil {
		return AcceptanceDecision{}, decisionFrom(err)
	}
	if d.Conditions, err = acceptanceConditions(d.Outcome, d.DecidedOn, conditions); err != nil {
		return AcceptanceDecision{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceDecision{}, err
	}
	d.ID = id.String()
	return uc.Repo.InsertAcceptanceDecision(ctx, d)
}

// acceptanceConditions validates the conditions of a decision. Only
// accepted_with_conditions has them, and it needs one.
func acceptanceConditions(outcome DecisionOutcome, decidedOn time.Time, inputs []ConditionInput) ([]AcceptanceCondition, error) {
	switch {
	case outcome != DecisionAcceptedWithConditions && len(inputs) > 0:
		return nil, invalidDecision("conditions", "Only accepted_with_conditions has conditions")
	case outcome == DecisionAcceptedWithConditions && (len(inputs) == 0 || len(inputs) > maxConditions):
		return nil, invalidDecision("conditions", fmt.Sprintf("Must have between 1 and %d conditions", maxConditions))
	}
	var conditions []AcceptanceCondition
	for i, input := range inputs {
		field := "conditions." + strconv.Itoa(i) + "."
		commitment := strings.TrimSpace(cleanText(input.Commitment))
		if commitment == "" || utf8.RuneCountInString(commitment) > maxCommitment {
			return nil, invalidDecision(field+"commitment", fmt.Sprintf("Must have between 1 and %d visible characters", maxCommitment))
		}
		owner, err := decisionText(field+"owner", singleLine(input.Owner), maxPersonName)
		if err != nil {
			return nil, err
		}
		due, err := time.Parse(time.DateOnly, input.DueOn)
		if err != nil || due.Before(decidedOn) {
			return nil, invalidDecision(field+"dueOn", "Must be a date as YYYY-MM-DD that is not before the decision")
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, AcceptanceCondition{ID: id.String(), Commitment: commitment, Owner: owner, DueOn: due})
	}
	return conditions, nil
}

// decisionText is changeText for assignments and decisions.
func decisionText(field, text string, limit int) (string, error) {
	text, err := changeText(field, text, limit)
	return text, decisionFrom(err)
}

func decisionFrom(err error) error {
	if invalid, ok := errors.AsType[*InvalidField](err); ok {
		return invalidDecision(invalid.Field, invalid.Reason)
	}
	return err
}

func invalidDecision(field, reason string) error {
	return &InvalidField{Code: InvalidAcceptanceDecision, Field: field, Reason: reason}
}
