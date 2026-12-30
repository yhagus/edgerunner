package biz

import (
	"context"
	"slices"
	"time"
)

// Trend compares the dated measures of a review with its plan and explains how
// a period moved them. It uses what was recorded until To and forecasts nothing.
type Trend struct {
	ReviewID string
	// From is zero for a period that starts with the review.
	From, To time.Time
	// Plan is that recorded last until To; nil for none.
	Plan *DeliveryPlan
	// Points are the actual measures over the period, oldest first: at From,
	// after each change, and at To.
	Points []TrendPoint
	// Checkpoints are those of the Plan, by date.
	Checkpoints []CheckpointResult
	Movement    Movement
}

// TrendPoint is the measures from a moment on.
type TrendPoint struct {
	At                time.Time
	AgreementRevision int
	Measures          Measures
}

// CheckpointResult is a Planned Checkpoint beside what was reached.
type CheckpointResult struct {
	Planned PlannedCheckpoint
	// Actual is that at the end of the date, or at To when that is earlier; nil
	// while the date is after To.
	Actual *Measures
}

// Movement explains how a period changed the measures. Events are listed each
// time they happened; Summary counts each requirement once.
type Movement struct {
	Start, End Measures
	// Changes is what entered or left a measure between Start and End.
	Changes []MeasureChange
	// ScopeChanges are the approved ones.
	ScopeChanges []ScopeMovement
	// WithdrawnEvidence are the Reverifications required. Regressions,
	// Recoveries from them and NewFailures, which are no Regressions, are
	// confirmed results. All are by time.
	WithdrawnEvidence, Regressions, Recoveries, NewFailures []CriterionEvent
	// Problems are the Regressions open at the end.
	Problems []OpenProblem
	// Summary is that at the end, but Restored has only what recovered in the
	// period.
	Summary RegressionSummary
}

// ScopeMovement is what one approved Scope Change did to the Agreed Scope.
type ScopeMovement struct {
	At       time.Time
	Revision int
	// Revised differ in title, description, priority or criteria.
	Added, Removed, Revised []ScopeRequirement
}

// CriterionEvent is a moment at which evidence about a criterion changed.
type CriterionEvent struct {
	At                              time.Time
	RequirementID, Reference, Title string
	Priority                        BusinessPriority
	CriterionID, CriterionText      string
	Mandatory                       bool
	// Kind is that of a failure or recovery.
	Kind FailureKind
	// Reason is why evidence was withdrawn, BusinessImpact what a failure
	// costs.
	Reason, BusinessImpact string
}

// OpenProblem is a Regression without a confirmed recovery.
type OpenProblem struct {
	RequirementID, Reference, Title string
	Priority                        BusinessPriority
	CriterionID, CriterionText      string
	Mandatory                       bool
	Status                          RegressionStatus
	BusinessImpact                  string
	// Since is when it was confirmed.
	Since time.Time
	// Regressions is how often the criterion has regressed.
	Regressions int
}

// Trend returns the trend of a review over the period after from until to, each
// an RFC 3339 time. An empty from starts with the review and an empty to ends
// now.
func (uc ProgressUsecase) Trend(ctx context.Context, projectID, reviewID, from, to string) (Trend, error) {
	t := Trend{ReviewID: reviewID}
	var err error
	if t.From, err = timeOr("from", from, time.Time{}); err != nil {
		return Trend{}, err
	}
	if t.To, err = timeOr("to", to, databaseNow()); err != nil {
		return Trend{}, err
	}
	if t.From.After(t.To) {
		return Trend{}, invalidVerification("from", "Must not be after to")
	}
	review, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return Trend{}, err
	}
	agreements, records, err := uc.records(ctx, projectID, reviewID)
	if err != nil {
		return Trend{}, err
	}
	earlier, err := uc.Repo.EarlierDeliveries(ctx, projectID, reviewID)
	if err != nil {
		return Trend{}, err
	}
	plans, err := uc.Repo.DeliveryPlans(ctx, projectID, reviewID)
	if err != nil {
		return Trend{}, err
	}

	history, end := replay(agreements, records, t.To)
	_, start := replay(agreements, records, t.From)
	t.Points = trendPoints(history, t.From, start, t.To, end)
	for _, p := range slices.Backward(plans) {
		if !p.RecordedAt.After(t.To) {
			t.Plan = &p
			t.Checkpoints = checkpointResults(p.Checkpoints, history, t.To)
			break
		}
	}

	current := DeliveryRecord{ReviewID: reviewID, ReviewName: review.Name, Order: review.Order, Agreements: agreements,
		Attempts: records.attempts}
	deliveries := asOf(append(earlier, current), t.To)
	agreed := slices.DeleteFunc(slices.Clone(agreements), func(a AcceptanceAgreement) bool { return a.ConfirmedAt.After(t.To) })
	period := period{t.From, t.To}

	m := &t.Movement
	m.Start, m.End = MeasureProgress(start.requirements), MeasureProgress(end.requirements)
	m.Changes = measureChanges(start.requirements, end.requirements)
	m.ScopeChanges = scopeMovements(agreed, period)
	everAgreed := everAgreed(agreed)
	m.WithdrawnEvidence = withdrawnEvidence(everAgreed, records.reverifications, period)
	m.Regressions, m.Recoveries, m.NewFailures = failureEvents(reviewID, traceFailures(everAgreed, deliveries), period)
	inScope := traceFailures(end.requirements, deliveries)
	m.Problems = openProblems(inScope)
	m.Summary = summarizeRegressions(inScope)
	m.Summary.Restored = slices.DeleteFunc(m.Summary.Restored, func(id string) bool {
		return !slices.ContainsFunc(m.Recoveries, func(e CriterionEvent) bool { return e.RequirementID == id })
	})
	return t, nil
}

// period is the time after from until to.
type period struct{ from, to time.Time }

func (p period) has(at time.Time) bool { return at.After(p.from) && !at.After(p.to) }

func trendPoints(history []Measurement, from time.Time, start position, to time.Time, end position) []TrendPoint {
	var points []TrendPoint
	if !from.IsZero() {
		points = append(points, TrendPoint{from, start.agreement.Revision, MeasureProgress(start.requirements)})
	}
	for _, m := range history {
		if m.At.After(from) {
			points = append(points, TrendPoint{m.At, m.AgreementRevision, m.Measures})
		}
	}
	if n := len(points); n == 0 || !points[n-1].At.Equal(to) {
		points = append(points, TrendPoint{to, end.agreement.Revision, MeasureProgress(end.requirements)})
	}
	return points
}

// checkpointResults reads the measures of each checkpoint from history, which
// goes until to.
func checkpointResults(checkpoints []PlannedCheckpoint, history []Measurement, to time.Time) []CheckpointResult {
	results := make([]CheckpointResult, len(checkpoints))
	for i, c := range checkpoints {
		results[i].Planned = c
		if c.Date.After(to) {
			continue
		}
		dayEnd := c.Date.AddDate(0, 0, 1).Add(-time.Microsecond)
		var actual Measures
		for _, m := range history {
			if !m.At.After(dayEnd) {
				actual = m.Measures
			}
		}
		results[i].Actual = &actual
	}
	return results
}

// scopeMovements compares each agreement of the period with the one before.
// agreements are by revision.
func scopeMovements(agreements []AcceptanceAgreement, in period) []ScopeMovement {
	var movements []ScopeMovement
	for i := 1; i < len(agreements); i++ {
		a := agreements[i]
		if !in.has(a.ConfirmedAt) {
			continue
		}
		before := map[string]ScopeRequirement{}
		for _, q := range agreements[i-1].Scope.Requirements {
			before[q.RequirementID] = q
		}
		m := ScopeMovement{At: a.ConfirmedAt, Revision: a.Revision}
		for _, q := range a.Scope.Requirements {
			was, known := before[q.RequirementID]
			switch {
			case !known:
				m.Added = append(m.Added, q)
			case was.Title != q.Title || was.Description != q.Description || was.Priority != q.Priority ||
				!slices.Equal(was.Criteria, q.Criteria):
				m.Revised = append(m.Revised, q)
			}
			delete(before, q.RequirementID)
		}
		for _, q := range agreements[i-1].Scope.Requirements {
			if _, removed := before[q.RequirementID]; removed {
				m.Removed = append(m.Removed, q)
			}
		}
		movements = append(movements, m)
	}
	return movements
}

// everAgreed returns each requirement of the agreements as last agreed, with
// every wording its criteria have had, so that the history of what was removed
// or reworded stays explained.
func everAgreed(agreements []AcceptanceAgreement) []RequirementAssessment {
	var requirements []RequirementAssessment
	index := map[string]int{}
	for _, a := range agreements {
		for _, q := range a.Scope.Requirements {
			i, known := index[q.RequirementID]
			if !known {
				i = len(requirements)
				index[q.RequirementID] = i
				requirements = append(requirements, RequirementAssessment{})
			}
			criteria := requirements[i].Criteria
			for _, c := range q.Criteria {
				same := func(o CriterionAssessment) bool { return o.ID == c.ID && o.Text == c.Text }
				if j := slices.IndexFunc(criteria, same); j >= 0 {
					criteria[j].AcceptanceCriterion = c
				} else {
					criteria = append(criteria, CriterionAssessment{AcceptanceCriterion: c})
				}
			}
			requirements[i] = RequirementAssessment{ScopeRequirement: q, Criteria: criteria}
		}
	}
	return requirements
}

func withdrawnEvidence(requirements []RequirementAssessment, reverifications []Reverification, in period) []CriterionEvent {
	var events []CriterionEvent
	for _, r := range reverifications {
		i := slices.IndexFunc(requirements, func(q RequirementAssessment) bool { return q.RequirementID == r.RequirementID })
		if i < 0 || !in.has(r.RecordedAt) {
			continue
		}
		q := requirements[i]
		mandatory := slices.ContainsFunc(q.Criteria, func(c CriterionAssessment) bool { return c.ID == r.CriterionID && c.Mandatory })
		events = append(events, CriterionEvent{At: r.RecordedAt, RequirementID: q.RequirementID, Reference: q.Reference,
			Title: q.Title, Priority: q.Priority, CriterionID: r.CriterionID, CriterionText: r.CriterionText,
			Mandatory: mandatory, Reason: r.Reason})
	}
	return events
}

// failureEvents lists what the results confirmed on reviewID did in the period.
func failureEvents(reviewID string, histories []FailureHistory, in period) (regressions, recoveries, newFailures []CriterionEvent) {
	for _, h := range histories {
		event := func(f FailureEpisode, a ConfirmedAttempt) CriterionEvent {
			return CriterionEvent{At: a.Confirmation.At, RequirementID: h.RequirementID, Reference: h.Reference, Title: h.Title,
				Priority: h.Priority, CriterionID: h.CriterionID, CriterionText: h.CriterionText, Mandatory: h.Mandatory, Kind: f.Kind}
		}
		for _, f := range h.Failures {
			i := slices.IndexFunc(f.Failed, func(a ConfirmedAttempt) bool { return a.ReviewID == reviewID })
			if i >= 0 && in.has(f.Failed[i].Confirmation.At) {
				failed := event(f, f.Failed[i])
				failed.BusinessImpact = f.Failed[i].BusinessImpact
				if f.Kind == FailureRegression {
					regressions = append(regressions, failed)
				} else {
					newFailures = append(newFailures, failed)
				}
			}
			if r := f.Recovery; f.Kind == FailureRegression && r != nil && r.ReviewID == reviewID && in.has(r.Confirmation.At) {
				recoveries = append(recoveries, event(f, *r))
			}
		}
	}
	for _, events := range [][]CriterionEvent{regressions, recoveries, newFailures} {
		slices.SortStableFunc(events, func(a, b CriterionEvent) int { return a.At.Compare(b.At) })
	}
	return regressions, recoveries, newFailures
}

// openProblems are the Regressions that histories have open in the delivery.
func openProblems(histories []FailureHistory) []OpenProblem {
	var problems []OpenProblem
	for _, h := range histories {
		if h.Status != PreviouslyWorking && h.Status != RecurringIssue {
			continue
		}
		last := h.Failures[len(h.Failures)-1]
		p := OpenProblem{RequirementID: h.RequirementID, Reference: h.Reference, Title: h.Title, Priority: h.Priority,
			CriterionID: h.CriterionID, CriterionText: h.CriterionText, Mandatory: h.Mandatory, Status: h.Status,
			Since: last.Failed[0].Confirmation.At, Regressions: h.regressions()}
		for _, a := range last.Failed {
			if a.BusinessImpact != "" {
				p.BusinessImpact = a.BusinessImpact
			}
		}
		problems = append(problems, p)
	}
	return problems
}
