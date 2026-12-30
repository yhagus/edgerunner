package biz

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of verification records. verification.proto repeats them.
const (
	maxDeliveryNote      = 2000 // characters
	maxObservation       = 10_000
	maxConfirmedAttempts = 200
	// maxReverificationReason is repeated by verification.proto.
	maxReverificationReason = 2000 // characters
	// maxBusinessImpact is repeated by verification.proto.
	maxBusinessImpact = 2000 // characters
)

// RequirementDeliveryStatus says how much of a requirement is available to check.
type RequirementDeliveryStatus string

const (
	AwaitingDelivery   RequirementDeliveryStatus = "awaiting_delivery"
	PartiallyDelivered RequirementDeliveryStatus = "partially_delivered"
	Delivered          RequirementDeliveryStatus = "delivered"
)

var deliveryStatuses = []RequirementDeliveryStatus{AwaitingDelivery, PartiallyDelivered, Delivered}

// DeliveryUpdate records what a Delivery Representative reported. The latest
// recorded one of a requirement is its Delivery Status.
type DeliveryUpdate struct {
	ID, ProjectID, ReviewID, RequirementID string
	Status                                 RequirementDeliveryStatus
	Representative                         string
	// ReportedOn is a date, at midnight UTC.
	ReportedOn time.Time
	Note       string
	RecordedBy UserRef
	RecordedAt time.Time
}

// VerificationResult is what one check of a criterion found.
type VerificationResult string

const (
	ResultMet    VerificationResult = "met"
	ResultFailed VerificationResult = "failed"
	// ResultBlocked is a check that could not be performed.
	ResultBlocked VerificationResult = "blocked"
	// ResultIncomplete is a check that is underway. It is never confirmed.
	ResultIncomplete VerificationResult = "incomplete"
)

var verificationResults = []VerificationResult{ResultMet, ResultFailed, ResultBlocked, ResultIncomplete}

// VerificationAttempt is one check of an Acceptance Criterion for the delivery
// of a review. It never changes; only its Confirmation is added.
type VerificationAttempt struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	// CriterionText and WordingRevision say what was checked.
	CriterionText   string
	WordingRevision int
	// AgreementRevision and DeliveryStatus are those at the time of recording.
	AgreementRevision int
	DeliveryStatus    RequirementDeliveryStatus
	Result            VerificationResult
	// Observer is who checked, who need not be a user.
	Observer string
	// ObservedOn is a date, at midnight UTC.
	ObservedOn  time.Time
	Observation string
	// BusinessImpact is what a failure costs the business; empty for none.
	BusinessImpact string
	// Files are the supporting documents. Their Data is loaded only by
	// VerificationRepo.EvidenceFile.
	Files []EvidenceFile
	// CorrectsID names an attempt on the same criterion that this one replaces
	// once confirmed; SourceID the earlier success that this one reconfirms.
	CorrectsID, SourceID string
	RecordedBy           UserRef
	RecordedAt           time.Time
	// Origin says whether a person or the agent recorded it.
	Origin AttemptOrigin
	// References are what the attempt cites as evidence.
	References []EvidenceReference
	// Confirmation is nil while the result is only proposed.
	Confirmation *Confirmation
	// Rejection is nil unless QA refused the proposal.
	Rejection *Rejection
	// Stale marks an unconfirmed result that the agreement or a Reverification
	// has overtaken. Only VerificationUsecase.Verification sets it.
	Stale bool
}

// Confirmation is QA's confirmation of a result.
type Confirmation struct {
	By UserRef
	At time.Time
}

// EvidenceFile is a supporting document or screenshot of an attempt. It is
// stored apart from the private attachments of Chat Threads.
type EvidenceFile struct {
	ID string
	ChatAttachment
}

// Reverification is QA withdrawing the evidence of a criterion: what was
// checked before it no longer says whether the expectation is met. Attempts stay
// as recorded.
type Reverification struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	// CriterionText and WordingRevision say which wording needs fresh evidence.
	CriterionText   string
	WordingRevision int
	// AgreementRevision is that at the time of recording.
	AgreementRevision int
	Reason            string
	RecordedBy        UserRef
	RecordedAt        time.Time
}

// CriterionState is the current position of one criterion.
type CriterionState string

const (
	CriterionMet    CriterionState = "met"
	CriterionFailed CriterionState = "failed"
	// CriterionReverificationRequired is a verified criterion that QA wants
	// fresh evidence for.
	CriterionReverificationRequired CriterionState = "reverification_required"
	CriterionBlocked                CriterionState = "blocked"
	CriterionInReview               CriterionState = "in_review"
	CriterionAwaitingVerification   CriterionState = "awaiting_verification"
)

// RequirementOutcome is the assessment of a requirement.
type RequirementOutcome string

const (
	ChangesRequired        RequirementOutcome = "changes_required"
	ReverificationRequired RequirementOutcome = "reverification_required"
	MeetsExpectations      RequirementOutcome = "meets_expectations"
	UnableToVerify         RequirementOutcome = "unable_to_verify"
	InReview               RequirementOutcome = "in_review"
	AwaitingVerification   RequirementOutcome = "awaiting_verification"
)

// CriterionAssessment is a criterion in scope with its current position.
type CriterionAssessment struct {
	AcceptanceCriterion
	State CriterionState
	// CurrentAttemptID names the confirmed attempt that gives State, or is
	// empty.
	CurrentAttemptID string
	// ReverificationID names the Reverification that gives State, or is empty.
	ReverificationID string
}

// RequirementAssessment is a requirement in scope with its current position.
type RequirementAssessment struct {
	ScopeRequirement
	DeliveryStatus RequirementDeliveryStatus
	Outcome        RequirementOutcome
	Criteria       []CriterionAssessment
}

// outcomeOf applies the first matching rule of the outcome table.
func outcomeOf(criteria []CriterionAssessment) RequirementOutcome {
	var mandatory, met, blocked int
	var failed, stale, started bool
	for _, c := range criteria {
		started = started || c.State != CriterionAwaitingVerification
		if !c.Mandatory {
			continue
		}
		mandatory++
		switch c.State {
		case CriterionFailed:
			failed = true
		case CriterionReverificationRequired:
			stale = true
		case CriterionMet:
			met++
		case CriterionBlocked:
			blocked++
		}
	}
	switch {
	case failed:
		return ChangesRequired
	case stale:
		return ReverificationRequired
	case mandatory > 0 && met == mandatory:
		return MeetsExpectations
	case blocked > 0 && met+blocked == mandatory:
		return UnableToVerify
	case started:
		return InReview
	}
	return AwaitingVerification
}

// assessCriterion gives the position of c from the attempts and Reverifications
// on its current wording, oldest first. The latest observed confirmed success or
// failure counts, so that a blocked retry hides neither. After a
// Reverification only what was recorded later counts.
func assessCriterion(c AcceptanceCriterion, attempts []VerificationAttempt, reverifications []Reverification) CriterionAssessment {
	var stale Reverification
	if n := len(reverifications); n > 0 {
		stale = reverifications[n-1]
	}
	corrected := map[string]bool{}
	for _, a := range attempts {
		if a.Confirmation != nil && a.CorrectsID != "" {
			corrected[a.CorrectsID] = true
		}
	}
	var verdict, blocked *VerificationAttempt
	later := func(a, than *VerificationAttempt) bool {
		return than == nil || cmp.Or(a.ObservedOn.Compare(than.ObservedOn), strings.Compare(a.ID, than.ID)) > 0
	}
	for i := range attempts {
		a := &attempts[i]
		switch {
		case a.Confirmation == nil || corrected[a.ID] || !a.RecordedAt.After(stale.RecordedAt):
		case a.Result == ResultBlocked:
			if later(a, blocked) {
				blocked = a
			}
		case later(a, verdict):
			verdict = a
		}
	}
	assessed := CriterionAssessment{AcceptanceCriterion: c, State: CriterionAwaitingVerification}
	switch {
	case verdict != nil:
		assessed.State, assessed.CurrentAttemptID = CriterionFailed, verdict.ID
		if verdict.Result == ResultMet {
			assessed.State = CriterionMet
		}
	case stale.ID != "":
		assessed.State, assessed.ReverificationID = CriterionReverificationRequired, stale.ID
	case blocked != nil:
		assessed.State, assessed.CurrentAttemptID = CriterionBlocked, blocked.ID
	case slices.ContainsFunc(attempts, startsVerification):
		assessed.State = CriterionInReview
	}
	return assessed
}

// checkKey is one wording of a criterion, which evidence is about.
type checkKey struct {
	requirementID, criterionID string
	wordingRevision            int
}

// assessScope derives the position of each requirement in scope from the records
// of its review.
func assessScope(scope []ScopeRequirement, records verificationRecords) []RequirementAssessment {
	attempts := map[checkKey][]VerificationAttempt{}
	for _, a := range records.attempts {
		key := checkKey{a.RequirementID, a.CriterionID, a.WordingRevision}
		attempts[key] = append(attempts[key], a)
	}
	reverifications := map[checkKey][]Reverification{}
	for _, r := range records.reverifications {
		key := checkKey{r.RequirementID, r.CriterionID, r.WordingRevision}
		reverifications[key] = append(reverifications[key], r)
	}
	delivery := map[string]RequirementDeliveryStatus{}
	for _, u := range records.deliveryUpdates {
		delivery[u.RequirementID] = u.Status
	}
	assessments := make([]RequirementAssessment, len(scope))
	for i, q := range scope {
		assessed := RequirementAssessment{ScopeRequirement: q, DeliveryStatus: cmp.Or(delivery[q.RequirementID], AwaitingDelivery)}
		for _, c := range q.Criteria {
			key := checkKey{q.RequirementID, c.ID, c.WordingRevision}
			assessed.Criteria = append(assessed.Criteria, assessCriterion(c, attempts[key], reverifications[key]))
		}
		assessed.Outcome = outcomeOf(assessed.Criteria)
		assessments[i] = assessed
	}
	return assessments
}

// verificationRecords is what the position of a review derives from, each kind
// oldest first.
type verificationRecords struct {
	deliveryUpdates []DeliveryUpdate
	attempts        []VerificationAttempt
	reverifications []Reverification
}

// Verification is the current position of a review with its whole history.
type Verification struct {
	// Revision is that of the agreement assessed; 0 for a draft.
	Revision        int
	Requirements    []RequirementAssessment
	DeliveryUpdates []DeliveryUpdate
	Attempts        []VerificationAttempt
	Reverifications []Reverification
	PriorEvidence   []PriorEvidence
	Failures        []FailureHistory
}

// PriorEvidence is a confirmed attempt on a criterion in scope that does not
// count for it: of another review, or of an earlier wording.
type PriorEvidence struct {
	Attempt    VerificationAttempt
	ReviewName string
	// Reusable marks a success for the wording in scope.
	Reusable bool
}

// ConfirmedAttempt is a confirmed attempt with the name of its review.
type ConfirmedAttempt struct {
	VerificationAttempt
	ReviewName string
}

// VerificationRepo stores delivery updates, Verification Attempts and
// Reverifications, all append-only. What belongs to another Project or review is NotFound.
type VerificationRepo interface {
	// DeliveryUpdates returns those of a review, oldest first.
	DeliveryUpdates(ctx context.Context, projectID, reviewID string) ([]DeliveryUpdate, error)
	InsertDeliveryUpdate(ctx context.Context, u DeliveryUpdate) error
	// VerificationAttempts returns those of a review, oldest first.
	VerificationAttempts(ctx context.Context, projectID, reviewID string) ([]VerificationAttempt, error)
	// ConfirmedAttempts returns those of all reviews of a Project on the
	// requirements, oldest first.
	ConfirmedAttempts(ctx context.Context, projectID string, requirementIDs []string) ([]ConfirmedAttempt, error)
	DeliveryHistory
	// InsertAttempts stores attempts of one review and agreement revision, with
	// their files and any confirmation. It returns VerificationOutdated, and
	// stores nothing, when the agreement is not at that revision any more.
	InsertAttempts(ctx context.Context, attempts []VerificationAttempt) error
	// ConfirmAttempts confirms all of ids or none. It returns
	// VerificationOutdated when the agreement is not at revision any more,
	// VerificationConfirmed when one is confirmed already and
	// VerificationRejected when one is rejected.
	ConfirmAttempts(ctx context.Context, projectID, reviewID string, revision int, ids []string, by Confirmation) error
	// RejectAttempts rejects all of ids or none, with the errors and the
	// revision of ConfirmAttempts.
	RejectAttempts(ctx context.Context, projectID, reviewID string, revision int, ids []string, by Rejection) error
	// EvidenceReferences returns, of the references named by Kind and ID, those
	// that the Project has and can be cited, with their details.
	EvidenceReferences(ctx context.Context, projectID string, refs []EvidenceReference) ([]EvidenceReference, error)
	// Reverifications returns those of a review, oldest first.
	Reverifications(ctx context.Context, projectID, reviewID string) ([]Reverification, error)
	// InsertReverification stores r. It returns VerificationOutdated, and
	// stores nothing, when the review's agreement is not at
	// r.AgreementRevision any more.
	InsertReverification(ctx context.Context, r Reverification) error
	// EvidenceFile returns a file of an attempt with its Data.
	EvidenceFile(ctx context.Context, projectID, reviewID, attemptID, id string) (EvidenceFile, error)
}

// VerificationUsecase records delivery and evidence and derives outcomes.
type VerificationUsecase struct {
	Repo    VerificationRepo
	Reviews AcceptanceReviewRepo
	Audit   *Auditor
}

// Verification returns the position of a review. A draft has no attempts, but
// the prior evidence for what it has in scope.
func (uc VerificationUsecase) Verification(ctx context.Context, projectID, reviewID string) (Verification, error) {
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return Verification{}, err
	}
	v := Verification{Revision: r.Revision}
	if v.DeliveryUpdates, err = uc.Repo.DeliveryUpdates(ctx, projectID, reviewID); err != nil {
		return Verification{}, err
	}
	if v.Attempts, err = uc.Repo.VerificationAttempts(ctx, projectID, reviewID); err != nil {
		return Verification{}, err
	}
	if v.Reverifications, err = uc.Repo.Reverifications(ctx, projectID, reviewID); err != nil {
		return Verification{}, err
	}
	requirementIDs := make([]string, len(r.Scope.Requirements))
	for i, q := range r.Scope.Requirements {
		requirementIDs[i] = q.RequirementID
	}
	confirmed, err := uc.priorAttempts(ctx, r, requirementIDs)
	if err != nil {
		return Verification{}, err
	}
	markStale(v.Attempts, r.Scope.Requirements, v.Reverifications)
	v.Requirements = assessScope(r.Scope.Requirements,
		verificationRecords{deliveryUpdates: v.DeliveryUpdates, attempts: v.Attempts, reverifications: v.Reverifications})
	replaced := replacedByCorrection(confirmed)
	for _, q := range r.Scope.Requirements {
		for _, c := range q.Criteria {
			for _, a := range confirmed {
				counts := a.ReviewID == r.ID && a.WordingRevision == c.WordingRevision
				if a.RequirementID == q.RequirementID && a.CriterionID == c.ID && !counts {
					v.PriorEvidence = append(v.PriorEvidence, PriorEvidence{Attempt: a.VerificationAttempt, ReviewName: a.ReviewName,
						Reusable: a.proves(c) && !replaced[a.ID]})
				}
			}
		}
	}
	if v.Failures, err = uc.failures(ctx, r, v); err != nil {
		return Verification{}, err
	}
	return v, nil
}

// failures traces what has failed among the requirements assessed in v.
func (uc VerificationUsecase) failures(ctx context.Context, r AcceptanceReview, v Verification) ([]FailureHistory, error) {
	if !r.Confirmed() {
		return nil, nil
	}
	earlier, err := uc.Repo.EarlierDeliveries(ctx, r.ProjectID, r.ID)
	if err != nil {
		return nil, err
	}
	agreements, err := uc.Reviews.AcceptanceAgreements(ctx, r.ProjectID, r.ID)
	if err != nil {
		return nil, err
	}
	current := DeliveryRecord{ReviewID: r.ID, ReviewName: r.Name, Order: r.Order, Agreements: agreements, Attempts: v.Attempts}
	return traceFailures(v.Requirements, append(earlier, current)), nil
}

// priorAttempts are the confirmed ones on requirementIDs of review and of the
// deliveries that are not later than it.
func (uc VerificationUsecase) priorAttempts(ctx context.Context, review AcceptanceReview, requirementIDs []string) ([]ConfirmedAttempt, error) {
	confirmed, err := uc.Repo.ConfirmedAttempts(ctx, review.ProjectID, requirementIDs)
	if err != nil {
		return nil, err
	}
	summaries, _, err := uc.Reviews.AcceptanceReviews(ctx, review.ProjectID, 0, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	later := map[string]bool{}
	for _, s := range relatedTo(summaries, review).later {
		later[s.ID] = true
	}
	return slices.DeleteFunc(confirmed, func(a ConfirmedAttempt) bool { return later[a.ReviewID] }), nil
}

// proves reports whether a is a success for the text of c.
func (a ConfirmedAttempt) proves(c AcceptanceCriterion) bool {
	return a.Result == ResultMet && a.CriterionText == c.Text
}

// replacedByCorrection has the IDs of the attempts that a confirmed correction
// replaces.
func replacedByCorrection(confirmed []ConfirmedAttempt) map[string]bool {
	replaced := map[string]bool{}
	for _, a := range confirmed {
		if a.CorrectsID != "" {
			replaced[a.CorrectsID] = true
		}
	}
	return replaced
}

// deliveryStatus is that of the latest update of a requirement.
func deliveryStatus(updates []DeliveryUpdate, requirementID string) RequirementDeliveryStatus {
	for _, u := range slices.Backward(updates) {
		if u.RequirementID == requirementID {
			return u.Status
		}
	}
	return AwaitingDelivery
}

// RecordDelivery records the Delivery Status of a requirement in scope. u has
// the status, representative and note; reportedOn is a date as YYYY-MM-DD.
func (uc VerificationUsecase) RecordDelivery(ctx context.Context, u DeliveryUpdate, reportedOn string) (_ DeliveryUpdate, err error) {
	defer func() {
		event := projectEvent(AuditDeliveryRecord, TargetDeliveryUpdate, u.ProjectID, u.ID)
		event.Details["review_id"], event.Details["status"] = u.ReviewID, string(u.Status)
		uc.Audit.Result(ctx, event, err)
	}()
	r, err := uc.confirmedReview(ctx, u.ProjectID, u.ReviewID)
	if err != nil {
		return DeliveryUpdate{}, err
	}
	if _, ok := scopeByID(r.Scope.Requirements)[u.RequirementID]; !ok {
		return DeliveryUpdate{}, invalidVerification("requirementId", "Must be a requirement in scope")
	}
	if !slices.Contains(deliveryStatuses, u.Status) {
		return DeliveryUpdate{}, invalidVerification("status", "Must be awaiting_delivery, partially_delivered or delivered")
	}
	if u.Representative, err = verificationText("representative", singleLine(u.Representative), maxPersonName); err != nil {
		return DeliveryUpdate{}, err
	}
	u.Note = strings.TrimSpace(cleanText(u.Note))
	if utf8.RuneCountInString(u.Note) > maxDeliveryNote {
		return DeliveryUpdate{}, invalidVerification("note", fmt.Sprintf("Must have at most %d characters", maxDeliveryNote))
	}
	u.RecordedAt = databaseNow()
	if u.ReportedOn, err = verificationDate("reportedOn", reportedOn, u.RecordedAt); err != nil {
		return DeliveryUpdate{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return DeliveryUpdate{}, err
	}
	u.ID = id.String()
	if err := uc.Repo.InsertDeliveryUpdate(ctx, u); err != nil {
		return DeliveryUpdate{}, err
	}
	return u, nil
}

// Record stores one check of a criterion for user. a has the IDs, the revision
// the caller saw, result, observer, observation, files, CorrectsID and the Kind
// and ID of its References; observedOn is a date as YYYY-MM-DD. It returns
// Forbidden when user may not read what a cites.
func (uc VerificationUsecase) Record(ctx context.Context, user Profile, a VerificationAttempt, observedOn string) (_ VerificationAttempt, err error) {
	defer func() { uc.audit(ctx, AuditVerificationRecord, a, err) }()
	a.RecordedBy, a.Origin = user.Ref(), AttemptManual
	if a, err = uc.prepare(ctx, user, a, observedOn); err != nil {
		return a, err
	}
	err = uc.Repo.InsertAttempts(ctx, []VerificationAttempt{a})
	return a, err
}

// prepare checks a new check of a criterion and completes it, without storing it.
func (uc VerificationUsecase) prepare(ctx context.Context, user Profile, a VerificationAttempt, observedOn string) (VerificationAttempt, error) {
	criterion, err := uc.criterion(ctx, a)
	if err != nil {
		return a, err
	}
	if !slices.Contains(verificationResults, a.Result) {
		return a, invalidVerification("result", "Must be met, failed, blocked or incomplete")
	}
	if a.Observer, err = verificationText("observer", singleLine(a.Observer), maxPersonName); err != nil {
		return a, err
	}
	if a.Observation, err = verificationText("observation", a.Observation, maxObservation); err != nil {
		return a, err
	}
	if a.Files, err = evidenceFiles(a.Files); err != nil {
		return a, err
	}
	a.RecordedAt = databaseNow()
	if a.ObservedOn, err = verificationDate("observedOn", observedOn, a.RecordedAt); err != nil {
		return a, err
	}
	if a.CorrectsID != "" {
		attempts, err := uc.Repo.VerificationAttempts(ctx, a.ProjectID, a.ReviewID)
		if err != nil {
			return a, err
		}
		if !slices.ContainsFunc(attempts, func(o VerificationAttempt) bool {
			return o.ID == a.CorrectsID && o.RequirementID == a.RequirementID && o.CriterionID == a.CriterionID
		}) {
			return a, invalidVerification("correctsAttemptId", "Must be an attempt on this criterion")
		}
	}
	a.BusinessImpact = strings.TrimSpace(cleanText(a.BusinessImpact))
	switch {
	case utf8.RuneCountInString(a.BusinessImpact) > maxBusinessImpact:
		return a, invalidVerification("businessImpact", fmt.Sprintf("Must have at most %d characters", maxBusinessImpact))
	case a.BusinessImpact != "" && a.Result != ResultFailed:
		return a, invalidVerification("businessImpact", "Only a failure has a business impact")
	}
	if a.References, err = uc.cite(ctx, user, a.ProjectID, a.References); err != nil {
		return a, err
	}
	a.CriterionText, a.WordingRevision = criterion.Text, criterion.WordingRevision
	a.SourceID, a.Confirmation, a.Rejection = "", nil, nil
	return uc.identify(ctx, a)
}

// Reconfirm records that the confirmed success a.SourceID still applies, as an
// attempt of a.RecordedBy that is confirmed at once. a also has the IDs, the
// revision the caller saw and the observation.
func (uc VerificationUsecase) Reconfirm(ctx context.Context, a VerificationAttempt) (_ VerificationAttempt, err error) {
	defer func() { uc.audit(ctx, AuditVerificationReconfirm, a, err) }()
	criterion, err := uc.criterion(ctx, a)
	if err != nil {
		return VerificationAttempt{}, err
	}
	if a.Observation, err = verificationText("observation", a.Observation, maxObservation); err != nil {
		return VerificationAttempt{}, err
	}
	r, err := uc.Reviews.AcceptanceReview(ctx, a.ProjectID, a.ReviewID)
	if err != nil {
		return VerificationAttempt{}, err
	}
	confirmed, err := uc.priorAttempts(ctx, r, []string{a.RequirementID})
	if err != nil {
		return VerificationAttempt{}, err
	}
	replaced := replacedByCorrection(confirmed)
	reusable := slices.ContainsFunc(confirmed, func(o ConfirmedAttempt) bool {
		return o.ID == a.SourceID && o.CriterionID == a.CriterionID && o.proves(criterion) && !replaced[o.ID] &&
			(o.ReviewID != a.ReviewID || o.WordingRevision != criterion.WordingRevision)
	})
	if !reusable {
		return VerificationAttempt{}, invalidVerification("sourceAttemptId", "Must be an earlier confirmed success for this wording")
	}
	a.CriterionText, a.WordingRevision = criterion.Text, criterion.WordingRevision
	a.Result, a.Observer, a.CorrectsID, a.Files, a.BusinessImpact = ResultMet, a.RecordedBy.Name, "", nil, ""
	a.Origin, a.References = AttemptManual, nil
	a.RecordedAt = databaseNow()
	a.ObservedOn = a.RecordedAt.Truncate(24 * time.Hour)
	a.Confirmation = &Confirmation{By: a.RecordedBy, At: a.RecordedAt}
	if a, err = uc.identify(ctx, a); err != nil {
		return a, err
	}
	err = uc.Repo.InsertAttempts(ctx, []VerificationAttempt{a})
	return a, err
}

// Confirm makes the results of the attempts official, all or none. revision is
// that of the agreement the caller saw. It returns the confirmed attempts.
func (uc VerificationUsecase) Confirm(ctx context.Context, projectID, reviewID string, revision int, ids []string, by UserRef) (_ []VerificationAttempt, err error) {
	defer func() {
		for _, id := range ids {
			uc.audit(ctx, AuditVerificationConfirm, VerificationAttempt{ID: id, ProjectID: projectID, ReviewID: reviewID}, err)
		}
	}()
	r, err := uc.confirmedReview(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > maxConfirmedAttempts {
		return nil, invalidVerification("attemptIds", fmt.Sprintf("Must name between 1 and %d attempts", maxConfirmedAttempts))
	}
	attempts, err := uc.Repo.VerificationAttempts(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]VerificationAttempt, len(attempts))
	for _, a := range attempts {
		byID[a.ID] = a
	}
	reverifications, err := uc.Repo.Reverifications(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	requirements := scopeByID(r.Scope.Requirements)
	confirmation := Confirmation{By: by, At: databaseNow()}
	confirmed := make([]VerificationAttempt, len(ids))
	for i, id := range ids {
		a, ok := byID[id]
		if !ok {
			return nil, NotFound
		}
		current := slices.ContainsFunc(requirements[a.RequirementID].Criteria, func(c AcceptanceCriterion) bool {
			return c.ID == a.CriterionID && c.WordingRevision == a.WordingRevision
		})
		stale := a.predates(reverifications)
		switch {
		case a.Rejection != nil:
			return nil, VerificationRejected
		case r.Revision != revision || !current || stale && a.Confirmation == nil:
			return nil, VerificationOutdated
		case a.Confirmation != nil:
			return nil, VerificationConfirmed
		case a.Result == ResultIncomplete:
			return nil, invalidVerification("attemptIds."+strconv.Itoa(i), "An incomplete check has no result to confirm")
		}
		a.Confirmation = &confirmation
		confirmed[i] = a
	}
	if err := uc.Repo.ConfirmAttempts(ctx, projectID, reviewID, revision, ids, confirmation); err != nil {
		return nil, err
	}
	return confirmed, nil
}

// RequireReverification withdraws the confirmed result of a criterion. r has
// the IDs, the revision the caller saw, the reason and who records it.
func (uc VerificationUsecase) RequireReverification(ctx context.Context, r Reverification) (_ Reverification, err error) {
	defer func() {
		event := projectEvent(AuditReverificationRequire, TargetReverification, r.ProjectID, r.ID)
		event.Details["review_id"] = r.ReviewID
		uc.Audit.Result(ctx, event, err)
	}()
	criterion, err := uc.criterion(ctx, VerificationAttempt{ProjectID: r.ProjectID, ReviewID: r.ReviewID,
		AgreementRevision: r.AgreementRevision, RequirementID: r.RequirementID, CriterionID: r.CriterionID})
	if err != nil {
		return Reverification{}, err
	}
	if r.Reason, err = verificationText("reason", r.Reason, maxReverificationReason); err != nil {
		return Reverification{}, err
	}
	attempts, err := uc.Repo.VerificationAttempts(ctx, r.ProjectID, r.ReviewID)
	if err != nil {
		return Reverification{}, err
	}
	earlier, err := uc.Repo.Reverifications(ctx, r.ProjectID, r.ReviewID)
	if err != nil {
		return Reverification{}, err
	}
	assessed := assessScope([]ScopeRequirement{{RequirementID: r.RequirementID, Criteria: []AcceptanceCriterion{criterion}}},
		verificationRecords{attempts: attempts, reverifications: earlier})
	if state := assessed[0].Criteria[0].State; state != CriterionMet && state != CriterionFailed {
		return Reverification{}, invalidVerification("criterionId", "Must have a confirmed success or failure")
	}
	r.CriterionText, r.WordingRevision, r.RecordedAt = criterion.Text, criterion.WordingRevision, databaseNow()
	id, err := uuid.NewV7()
	if err != nil {
		return Reverification{}, err
	}
	r.ID = id.String()
	if err := uc.Repo.InsertReverification(ctx, r); err != nil {
		return Reverification{}, err
	}
	return r, nil
}

func (uc VerificationUsecase) audit(ctx context.Context, action AuditAction, a VerificationAttempt, err error) {
	event := projectEvent(action, TargetVerificationAttempt, a.ProjectID, a.ID)
	event.Details["review_id"] = a.ReviewID
	uc.Audit.Result(ctx, event, err)
}

// identify gives a new attempt its ID and the Delivery Status it checks.
func (uc VerificationUsecase) identify(ctx context.Context, a VerificationAttempt) (VerificationAttempt, error) {
	updates, err := uc.Repo.DeliveryUpdates(ctx, a.ProjectID, a.ReviewID)
	if err != nil {
		return a, err
	}
	a.DeliveryStatus = deliveryStatus(updates, a.RequirementID)
	id, err := uuid.NewV7()
	if err != nil {
		return a, err
	}
	a.ID = id.String()
	return a, nil
}

// confirmedReview returns the review if it has an Agreed Scope.
func (uc VerificationUsecase) confirmedReview(ctx context.Context, projectID, reviewID string) (AcceptanceReview, error) {
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err == nil && !r.Confirmed() {
		err = AcceptanceReviewNotConfirmed
	}
	return r, err
}

// criterion returns the agreed criterion that a checks, if a.AgreementRevision
// is current.
func (uc VerificationUsecase) criterion(ctx context.Context, a VerificationAttempt) (AcceptanceCriterion, error) {
	r, err := uc.confirmedReview(ctx, a.ProjectID, a.ReviewID)
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	if r.Revision != a.AgreementRevision {
		return AcceptanceCriterion{}, VerificationOutdated
	}
	q, ok := scopeByID(r.Scope.Requirements)[a.RequirementID]
	if !ok {
		return AcceptanceCriterion{}, invalidVerification("requirementId", "Must be a requirement in scope")
	}
	i := slices.IndexFunc(q.Criteria, func(c AcceptanceCriterion) bool { return c.ID == a.CriterionID })
	if i < 0 {
		return AcceptanceCriterion{}, invalidVerification("criterionId", "Must be a criterion of the requirement")
	}
	return q.Criteria[i], nil
}

// evidenceFiles returns the files with their media types and sizes, under the
// rules of chat attachments.
func evidenceFiles(files []EvidenceFile) ([]EvidenceFile, error) {
	checked := make([]ChatAttachment, len(files))
	for i, f := range files {
		checked[i] = f.ChatAttachment
	}
	if err := validateAttachments(checked); err != nil {
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return nil, invalidVerification("files", invalid.Reason)
		}
		return nil, err
	}
	out := make([]EvidenceFile, len(checked))
	for i, f := range checked {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		out[i] = EvidenceFile{ID: id.String(), ChatAttachment: f}
	}
	return out, nil
}

func verificationText(field, text string, limit int) (string, error) {
	text = strings.TrimSpace(cleanText(text))
	if text == "" || utf8.RuneCountInString(text) > limit {
		return "", invalidVerification(field, fmt.Sprintf("Must have between 1 and %d visible characters", limit))
	}
	return text, nil
}

func verificationDate(field, text string, now time.Time) (time.Time, error) {
	date, err := pastDate(field, text, now)
	if invalid, ok := errors.AsType[*InvalidField](err); ok {
		return time.Time{}, invalidVerification(invalid.Field, invalid.Reason)
	}
	return date, err
}

func invalidVerification(field, reason string) error {
	return &InvalidField{Code: InvalidVerification, Field: field, Reason: reason}
}
