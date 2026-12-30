package biz

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Limits of a readiness recommendation. progress.proto repeats them.
const (
	maxReadinessSummary = 2000 // characters
	maxNextActions      = 20
	maxNextAction       = 500
)

// Measures counts how far the agreed requirements are, each once. Overall
// Project completion includes work that no agreement covers.
type Measures struct {
	// Total is the denominator of the three counts.
	Total int
	// Delivered counts Delivery Status Delivered; Verified the outcomes Meets
	// expectations and Changes required; Met those with every mandatory
	// criterion satisfied.
	Delivered, Verified, Met int
}

// Percent is count of the total with one decimal. ok is false for an empty
// scope.
func (m Measures) Percent(count int) (percent float64, ok bool) {
	if m.Total == 0 {
		return 0, false
	}
	return math.Round(float64(count)*1000/float64(m.Total)) / 10, true
}

// MeasureProgress is the one calculation of the measures. requirements must
// name each agreed requirement once.
func MeasureProgress(requirements []RequirementAssessment) Measures {
	m := Measures{Total: len(requirements)}
	for _, q := range requirements {
		for _, measure := range reached(q) {
			switch measure {
			case MeasureDelivered:
				m.Delivered++
			case MeasureVerified:
				m.Verified++
			case MeasureMet:
				m.Met++
			}
		}
	}
	return m
}

// ProgressMeasure names a set of requirements that a measurement counts.
type ProgressMeasure string

const (
	MeasureScope     ProgressMeasure = "scope"
	MeasureDelivered ProgressMeasure = "delivered"
	MeasureVerified  ProgressMeasure = "verified"
	MeasureMet       ProgressMeasure = "met"
)

var progressMeasures = []ProgressMeasure{MeasureScope, MeasureDelivered, MeasureVerified, MeasureMet}

// reached returns the measures that count q, in the order of progressMeasures.
func reached(q RequirementAssessment) []ProgressMeasure {
	measures := []ProgressMeasure{MeasureScope}
	if q.DeliveryStatus == Delivered {
		measures = append(measures, MeasureDelivered)
	}
	if q.Outcome == MeetsExpectations || q.Outcome == ChangesRequired {
		measures = append(measures, MeasureVerified)
	}
	if q.Outcome == MeetsExpectations {
		measures = append(measures, MeasureMet)
	}
	return measures
}

// AreaProgress is the measures of one Business Area.
type AreaProgress struct {
	AreaID, AreaName string
	Measures         Measures
}

// PriorityProgress is the measures of one priority.
type PriorityProgress struct {
	Priority BusinessPriority
	Measures Measures
}

// ReadinessStatus says whether the business can use a delivery.
type ReadinessStatus string

const (
	Ready                ReadinessStatus = "ready"
	ReadyWithConditions  ReadinessStatus = "ready_with_conditions"
	NotReady             ReadinessStatus = "not_ready"
	InsufficientEvidence ReadinessStatus = "insufficient_evidence"
)

var readinessStatuses = []ReadinessStatus{Ready, ReadyWithConditions, NotReady, InsufficientEvidence}

// Codes of readiness reasons that are not a requirement outcome.
const (
	reasonNoAgreedScope        = "no_agreed_scope"
	reasonNoMandatoryCriterion = "no_mandatory_criterion"
)

// nextActions has the step that each reason calls for.
var nextActions = map[string]string{
	reasonNoAgreedScope:            "Confirm the Agreed Scope",
	reasonNoMandatoryCriterion:     "Agree a mandatory criterion through a Scope Change",
	string(ChangesRequired):        "Correct what failed and verify it again",
	string(ReverificationRequired): "Confirm fresh evidence for the withdrawn criteria",
	string(UnableToVerify):         "Remove what blocks the check and verify the requirement",
	string(InReview):               "Complete and confirm the checks",
	string(AwaitingVerification):   "Verify the mandatory criteria",
}

// Readiness is the Business Readiness that the evidence supports.
type Readiness struct {
	Status ReadinessStatus
	// Reasons names what is not met, Essential requirements first.
	Reasons []ReadinessReason
}

// ReadinessReason is one gap and the step that closes it.
type ReadinessReason struct {
	// Code is a RequirementOutcome, no_mandatory_criterion or no_agreed_scope.
	Code                            string
	RequirementID, Reference, Title string
	Priority                        BusinessPriority
	NextAction                      string
}

// assessReadiness applies the first matching rule: an Essential failure is Not
// ready; an Essential or Important requirement without a current verdict is
// Insufficient evidence; any other gap is Ready with conditions.
func assessReadiness(requirements []RequirementAssessment) Readiness {
	if len(requirements) == 0 {
		return Readiness{Status: InsufficientEvidence,
			Reasons: []ReadinessReason{{Code: reasonNoAgreedScope, NextAction: nextActions[reasonNoAgreedScope]}}}
	}
	ordered := slices.SortedStableFunc(slices.Values(requirements), func(a, b RequirementAssessment) int {
		return cmp.Compare(slices.Index(businessPriorities, a.Priority), slices.Index(businessPriorities, b.Priority))
	})
	var failed, unknown bool
	var reasons []ReadinessReason
	for _, q := range ordered {
		if q.Outcome == MeetsExpectations {
			continue
		}
		code := string(q.Outcome)
		if !slices.ContainsFunc(q.Criteria, func(c CriterionAssessment) bool { return c.Mandatory }) {
			code = reasonNoMandatoryCriterion
		}
		reasons = append(reasons, ReadinessReason{Code: code, RequirementID: q.RequirementID, Reference: q.Reference, Title: q.Title,
			Priority: q.Priority, NextAction: nextActions[code]})
		failed = failed || q.Priority == PriorityEssential && q.Outcome == ChangesRequired
		unknown = unknown || q.Priority != PriorityDesirable && q.Outcome != ChangesRequired
	}
	status := Ready
	switch {
	case failed:
		status = NotReady
	case unknown:
		status = InsufficientEvidence
	case len(reasons) > 0:
		status = ReadyWithConditions
	}
	return Readiness{Status: status, Reasons: reasons}
}

// ReadinessRecommendation is QA's advice on a delivery. It is not an
// Acceptance Decision, and it never changes.
type ReadinessRecommendation struct {
	ID, ProjectID, ReviewID string
	// AgreementRevision is that the advice was given on.
	AgreementRevision int
	Status            ReadinessStatus
	// Summary gives the reasons and risks.
	Summary     string
	NextActions []string
	RecordedBy  UserRef
	RecordedAt  time.Time
	// Outdated marks advice that results or the scope have changed since.
	Outdated bool
}

// ProgressCause is why a measurement was taken.
type ProgressCause string

const (
	CauseAgreementConfirmed     ProgressCause = "agreement_confirmed"
	CauseScopeChangeApproved    ProgressCause = "scope_change_approved"
	CauseDeliveryUpdate         ProgressCause = "delivery_update"
	CauseResultConfirmed        ProgressCause = "result_confirmed"
	CauseReverificationRequired ProgressCause = "reverification_required"
)

// MeasurementCause is one record behind a measurement.
type MeasurementCause struct {
	Kind ProgressCause
	// RequirementID and Reference are empty for a change of the agreement.
	RequirementID, Reference string
	// Detail is the Delivery Status, the Verification Result or the reason of a
	// Reverification.
	Detail string
}

// MeasureChange is a requirement that entered or left a measure.
type MeasureChange struct {
	RequirementID, Reference string
	Measure                  ProgressMeasure
	Added                    bool
}

// Measurement is the dated measures after a change.
type Measurement struct {
	At                time.Time
	AgreementRevision int
	Measures          Measures
	Causes            []MeasurementCause
	Changes           []MeasureChange
}

// Progress is the position of a review at a date.
type Progress struct {
	ReviewID    string
	EffectiveAt time.Time
	// AgreementRevision is that in effect then; 0 before the Agreed Scope.
	AgreementRevision int
	Overall           Measures
	// Areas are in the order of the scope; Priorities has all three.
	Areas      []AreaProgress
	Priorities []PriorityProgress
	Readiness  Readiness
	// Recommendations are QA's until then, oldest first.
	Recommendations []ReadinessRecommendation
	// History has a Measurement per agreement and per change of a measure,
	// oldest first.
	History []Measurement
	// Failures and Regressions are those known at EffectiveAt.
	Failures    []FailureHistory
	Regressions RegressionSummary
}

// ProgressRepo reads the records that progress derives from and stores
// recommendations. What belongs to another Project or review is NotFound.
type ProgressRepo interface {
	DeliveryUpdates(ctx context.Context, projectID, reviewID string) ([]DeliveryUpdate, error)
	VerificationAttempts(ctx context.Context, projectID, reviewID string) ([]VerificationAttempt, error)
	Reverifications(ctx context.Context, projectID, reviewID string) ([]Reverification, error)
	// ReadinessRecommendations returns those of a review, oldest first.
	ReadinessRecommendations(ctx context.Context, projectID, reviewID string) ([]ReadinessRecommendation, error)
	DeliveryHistory
	// DeliveryPlans returns every version of the plan of a review, oldest first.
	DeliveryPlans(ctx context.Context, projectID, reviewID string) ([]DeliveryPlan, error)
	// InsertDeliveryPlan stores p. It returns DeliveryPlanChanged, and stores
	// nothing, when the review has a plan of p.Version already.
	InsertDeliveryPlan(ctx context.Context, p DeliveryPlan) error
	// InsertReadinessRecommendation stores r. It returns VerificationOutdated,
	// and stores nothing, when the review's agreement is not at
	// r.AgreementRevision any more.
	InsertReadinessRecommendation(ctx context.Context, r ReadinessRecommendation) error
}

// ProgressUsecase derives progress and readiness from the append-only records,
// so that the figures of an earlier date stay what they were.
type ProgressUsecase struct {
	Repo    ProgressRepo
	Reviews AcceptanceReviewRepo
	Audit   *Auditor
}

// Progress returns the position of a review at a date as RFC 3339, or now when
// at is empty.
func (uc ProgressUsecase) Progress(ctx context.Context, projectID, reviewID, at string) (Progress, error) {
	effective, err := timeOr("at", at, databaseNow())
	if err != nil {
		return Progress{}, err
	}
	review, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return Progress{}, err
	}
	return uc.progressAt(ctx, review, effective)
}

// timeOr parses text as RFC 3339, or returns fallback when it is empty.
func timeOr(field, text string, fallback time.Time) (time.Time, error) {
	if text == "" {
		return fallback, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, invalidVerification(field, "Must be a time as RFC 3339")
	}
	return parsed, nil
}

func (uc ProgressUsecase) progressAt(ctx context.Context, review AcceptanceReview, at time.Time) (Progress, error) {
	projectID, reviewID := review.ProjectID, review.ID
	agreements, records, err := uc.records(ctx, projectID, reviewID)
	if err != nil {
		return Progress{}, err
	}

	earlier, err := uc.Repo.EarlierDeliveries(ctx, projectID, reviewID)
	if err != nil {
		return Progress{}, err
	}
	current := DeliveryRecord{ReviewID: reviewID, ReviewName: review.Name, Order: review.Order, Agreements: agreements,
		Attempts: records.attempts}

	history, last := replay(agreements, records, at)
	p := Progress{ReviewID: reviewID, EffectiveAt: at, AgreementRevision: last.agreement.Revision, History: history,
		Overall: MeasureProgress(last.requirements), Readiness: assessReadiness(last.requirements)}
	p.Areas, p.Priorities = breakDown(last.requirements)
	p.Failures = traceFailures(last.requirements, asOf(append(earlier, current), at))
	p.Regressions = summarizeRegressions(p.Failures)
	if p.Recommendations, err = uc.recommendations(ctx, projectID, reviewID, at, last.verdictsChangedAt); err != nil {
		return Progress{}, err
	}
	return p, nil
}

// records reads the agreements of a review and what has been recorded on it.
func (uc ProgressUsecase) records(ctx context.Context, projectID, reviewID string) ([]AcceptanceAgreement, verificationRecords, error) {
	var records verificationRecords
	agreements, err := uc.Reviews.AcceptanceAgreements(ctx, projectID, reviewID)
	if err != nil {
		return nil, records, err
	}
	if records.deliveryUpdates, err = uc.Repo.DeliveryUpdates(ctx, projectID, reviewID); err != nil {
		return nil, records, err
	}
	if records.attempts, err = uc.Repo.VerificationAttempts(ctx, projectID, reviewID); err != nil {
		return nil, records, err
	}
	records.reverifications, err = uc.Repo.Reverifications(ctx, projectID, reviewID)
	return agreements, records, err
}

// recommendations returns QA's advice until at, oldest first, marking what was
// given before the verdicts last changed.
func (uc ProgressUsecase) recommendations(ctx context.Context, projectID, reviewID string, at, verdictsChangedAt time.Time) ([]ReadinessRecommendation, error) {
	all, err := uc.Repo.ReadinessRecommendations(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	var until []ReadinessRecommendation
	for _, r := range all {
		if !r.RecordedAt.After(at) {
			r.Outdated = verdictsChangedAt.After(r.RecordedAt)
			until = append(until, r)
		}
	}
	return until, nil
}

// position is where a replay of the records ended.
type position struct {
	agreement    AcceptanceAgreement
	requirements []RequirementAssessment
	// verdictsChangedAt is when the scope or a result last changed.
	verdictsChangedAt time.Time
}

// event is one record that can move a measure.
type event struct {
	at    time.Time
	cause MeasurementCause
	// apply adds the record to what is known.
	apply func()
}

// replay goes through the records until at in the order they took effect: an
// agreement and a confirmation when confirmed, the others when recorded.
// Records of the same instant make one Measurement. A check that is recorded or
// refused moves no measure and causes none, but says whether verification has
// started, as startsVerification does.
func replay(agreements []AcceptanceAgreement, records verificationRecords, at time.Time) ([]Measurement, position) {
	var now position
	var known verificationRecords
	var events []event
	for _, a := range agreements {
		kind := CauseAgreementConfirmed
		if a.Revision > 1 {
			kind = CauseScopeChangeApproved
		}
		events = append(events, event{a.ConfirmedAt, MeasurementCause{Kind: kind}, func() { now.agreement = a }})
	}
	for _, u := range records.deliveryUpdates {
		events = append(events, event{u.RecordedAt,
			MeasurementCause{Kind: CauseDeliveryUpdate, RequirementID: u.RequirementID, Detail: string(u.Status)},
			func() { known.deliveryUpdates = append(known.deliveryUpdates, u) }})
	}
	for _, a := range records.attempts {
		proposed := a
		proposed.Confirmation, proposed.Rejection = nil, nil
		if startsVerification(proposed) {
			events = append(events, event{a.RecordedAt, MeasurementCause{},
				func() { known.attempts = append(known.attempts, proposed) }})
			if a.Rejection != nil {
				events = append(events, event{a.Rejection.At, MeasurementCause{}, func() {
					known.attempts = slices.DeleteFunc(known.attempts, func(o VerificationAttempt) bool { return o.ID == a.ID })
				}})
			}
		}
		if a.Confirmation == nil {
			continue
		}
		events = append(events, event{a.Confirmation.At,
			MeasurementCause{Kind: CauseResultConfirmed, RequirementID: a.RequirementID, Detail: string(a.Result)},
			func() { known.attempts = append(known.attempts, a) }})
	}
	for _, r := range records.reverifications {
		events = append(events, event{r.RecordedAt,
			MeasurementCause{Kind: CauseReverificationRequired, RequirementID: r.RequirementID, Detail: r.Reason},
			func() { known.reverifications = append(known.reverifications, r) }})
	}
	slices.SortStableFunc(events, func(a, b event) int { return a.at.Compare(b.at) })

	var history []Measurement
	for i := 0; i < len(events) && !events[i].at.After(at); {
		m := Measurement{At: events[i].at}
		agreed := false
		for ; i < len(events) && events[i].at.Equal(m.At); i++ {
			e := events[i]
			e.apply()
			if e.cause.Kind == "" {
				continue
			}
			m.Causes = append(m.Causes, e.cause)
			agreed = agreed || e.cause.RequirementID == ""
			if e.cause.Kind != CauseDeliveryUpdate {
				now.verdictsChangedAt = m.At
			}
		}
		before := now.requirements
		now.requirements = assessScope(now.agreement.Scope.Requirements, known)
		m.Changes = measureChanges(before, now.requirements)
		if !agreed && len(m.Changes) == 0 {
			continue
		}
		references := map[string]string{}
		for _, q := range now.requirements {
			references[q.RequirementID] = q.Reference
		}
		for j, c := range m.Causes {
			m.Causes[j].Reference = references[c.RequirementID]
		}
		m.AgreementRevision, m.Measures = now.agreement.Revision, MeasureProgress(now.requirements)
		history = append(history, m)
	}
	return history, now
}

// measureChanges lists what entered or left a measure, in the order of the
// scope after and then what left it.
func measureChanges(before, after []RequirementAssessment) []MeasureChange {
	counted := func(requirements []RequirementAssessment) map[string][]ProgressMeasure {
		by := make(map[string][]ProgressMeasure, len(requirements))
		for _, q := range requirements {
			by[q.RequirementID] = reached(q)
		}
		return by
	}
	was, is := counted(before), counted(after)
	var changes []MeasureChange
	compare := func(q RequirementAssessment) {
		for _, measure := range progressMeasures {
			added := slices.Contains(is[q.RequirementID], measure)
			if added != slices.Contains(was[q.RequirementID], measure) {
				changes = append(changes, MeasureChange{RequirementID: q.RequirementID, Reference: q.Reference,
					Measure: measure, Added: added})
			}
		}
	}
	for _, q := range after {
		compare(q)
	}
	for _, q := range before {
		if _, ok := is[q.RequirementID]; !ok {
			compare(q)
		}
	}
	return changes
}

// breakDown measures the requirements by Business Area and by priority.
func breakDown(requirements []RequirementAssessment) ([]AreaProgress, []PriorityProgress) {
	var areas []AreaProgress
	byArea := map[string][]RequirementAssessment{}
	byPriority := map[BusinessPriority][]RequirementAssessment{}
	for _, q := range requirements {
		if _, ok := byArea[q.AreaID]; !ok {
			areas = append(areas, AreaProgress{AreaID: q.AreaID, AreaName: q.AreaName})
		}
		byArea[q.AreaID] = append(byArea[q.AreaID], q)
		byPriority[q.Priority] = append(byPriority[q.Priority], q)
	}
	for i := range areas {
		areas[i].Measures = MeasureProgress(byArea[areas[i].AreaID])
	}
	priorities := make([]PriorityProgress, len(businessPriorities))
	for i, priority := range businessPriorities {
		priorities[i] = PriorityProgress{Priority: priority, Measures: MeasureProgress(byPriority[priority])}
	}
	return areas, priorities
}

// Recommend records QA's readiness advice. r has the IDs, the revision the
// caller saw, status, summary, next actions and who records it. Advice cannot
// be Ready without the evidence for it, nor anything but Not ready while an
// Essential requirement fails.
func (uc ProgressUsecase) Recommend(ctx context.Context, r ReadinessRecommendation) (_ ReadinessRecommendation, err error) {
	defer func() {
		event := projectEvent(AuditReadinessRecommend, TargetReadinessRecommendation, r.ProjectID, r.ID)
		event.Details["review_id"], event.Details["status"] = r.ReviewID, string(r.Status)
		uc.Audit.Result(ctx, event, err)
	}()
	review, err := uc.Reviews.AcceptanceReview(ctx, r.ProjectID, r.ReviewID)
	switch {
	case err != nil:
		return ReadinessRecommendation{}, err
	case !review.Confirmed():
		return ReadinessRecommendation{}, AcceptanceReviewNotConfirmed
	case review.Revision != r.AgreementRevision:
		return ReadinessRecommendation{}, VerificationOutdated
	}
	if r.Summary, err = verificationText("summary", r.Summary, maxReadinessSummary); err != nil {
		return ReadinessRecommendation{}, err
	}
	if len(r.NextActions) > maxNextActions {
		return ReadinessRecommendation{}, invalidVerification("nextActions", fmt.Sprintf("Must have at most %d", maxNextActions))
	}
	actions := make([]string, len(r.NextActions))
	for i, action := range r.NextActions {
		if actions[i], err = verificationText("nextActions."+strconv.Itoa(i), action, maxNextAction); err != nil {
			return ReadinessRecommendation{}, err
		}
	}
	r.NextActions, r.RecordedAt = actions, databaseNow()
	current, err := uc.progressAt(ctx, review, r.RecordedAt)
	if err != nil {
		return ReadinessRecommendation{}, err
	}
	supported := current.Readiness.Status
	switch {
	case !slices.Contains(readinessStatuses, r.Status):
		return ReadinessRecommendation{}, invalidVerification("status",
			"Must be ready, ready_with_conditions, not_ready or insufficient_evidence")
	case supported == NotReady && r.Status != NotReady:
		return ReadinessRecommendation{}, invalidVerification("status", "Must be not_ready while an Essential requirement fails")
	case supported == InsufficientEvidence && r.Status == Ready:
		return ReadinessRecommendation{}, invalidVerification("status", "Cannot be ready while evidence is missing")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ReadinessRecommendation{}, err
	}
	r.ID = id.String()
	if err := uc.Repo.InsertReadinessRecommendation(ctx, r); err != nil {
		return ReadinessRecommendation{}, err
	}
	return r, nil
}
