package biz

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// DeliveryRecord is what one Acceptance Review agreed and checked, which
// Regressions are traced across.
type DeliveryRecord struct {
	ReviewID, ReviewName string
	// Order is the place of the delivery in its sequence.
	Order int
	// Agreements are by revision, Attempts oldest first, proposed ones included.
	Agreements []AcceptanceAgreement
	Attempts   []VerificationAttempt
}

// DeliveryHistory reads the deliveries that came before a review.
type DeliveryHistory interface {
	// EarlierDeliveries returns the other reviews of the same delivery sequence
	// whose order is not higher than that of reviewID, by order. Parallel
	// sequences are independent. For a completed review only what was confirmed
	// by its completion is there.
	EarlierDeliveries(ctx context.Context, projectID, reviewID string) ([]DeliveryRecord, error)
}

// FailureKind says what a confirmed failure means against what was known.
type FailureKind string

const (
	// FailureRegression is a loss of what was confirmed to work.
	FailureRegression FailureKind = "regression"
	// FailureNewExpectation is a first failure of an expectation that a Scope
	// Change introduced.
	FailureNewExpectation FailureKind = "new_expectation"
	// FailurePreviouslyUndetected is any other first failure.
	FailurePreviouslyUndetected FailureKind = "previously_undetected"
)

// RegressionStatus is how stakeholders see a criterion that has regressed.
type RegressionStatus string

const (
	PreviouslyWorking RegressionStatus = "previously_working"
	RecurringIssue    RegressionStatus = "recurring_issue"
	Restored          RegressionStatus = "restored"
)

// FailureEpisode lasts from a confirmed failure until a confirmed success.
type FailureEpisode struct {
	Kind FailureKind
	// PriorSuccess is what a Regression lost; nil for the other kinds.
	PriorSuccess *ConfirmedAttempt
	// Failed has the confirmed failures, oldest first.
	Failed []ConfirmedAttempt
	// Recovery is nil while no success is confirmed.
	Recovery *ConfirmedAttempt
}

// FailureHistory is every Failure of one agreed wording of a criterion, oldest
// first.
type FailureHistory struct {
	RequirementID, Reference, Title string
	Priority                        BusinessPriority
	CriterionID, CriterionText      string
	Mandatory                       bool
	// Status is that in the delivery assessed; empty when nothing is confirmed
	// there, or what is confirmed is no Regression or recovery from one.
	Status   RegressionStatus
	Failures []FailureEpisode
}

func (h FailureHistory) regressions() int {
	n := 0
	for _, f := range h.Failures {
		if f.Kind == FailureRegression {
			n++
		}
	}
	return n
}

// open reports whether a Regression has no confirmed recovery.
func (h FailureHistory) open() bool {
	n := len(h.Failures)
	return n > 0 && h.Failures[n-1].Kind == FailureRegression && h.Failures[n-1].Recovery == nil
}

// status labels h for a delivery where the criterion is in state.
func (h FailureHistory) status(state CriterionState) RegressionStatus {
	last := h.Failures[len(h.Failures)-1]
	switch {
	case last.Kind != FailureRegression:
		return ""
	case state == CriterionFailed && last.Recovery == nil:
		if h.regressions() > 1 {
			return RecurringIssue
		}
		return PreviouslyWorking
	case state == CriterionMet && last.Recovery != nil:
		return Restored
	}
	return ""
}

// wording is one agreed text of a criterion with the title and description of
// its requirement, which is the same expectation in every delivery that has it.
// WordingRevision numbers the changes of one review only.
type wording struct{ requirementID, criterionID, title, description, text string }

func expectationOf(q ScopeRequirement, c AcceptanceCriterion) wording {
	return wording{q.RequirementID, c.ID, q.Title, q.Description, c.Text}
}

// checkedWordings are the wordings that the attempts of d name by their
// WordingRevision.
func checkedWordings(d DeliveryRecord) map[checkKey]wording {
	wordings := map[checkKey]wording{}
	for _, a := range d.Agreements {
		for _, q := range a.Scope.Requirements {
			for _, c := range q.Criteria {
				wordings[checkKey{q.RequirementID, c.ID, c.WordingRevision}] = expectationOf(q, c)
			}
		}
	}
	return wordings
}

// asOf returns the deliveries with what was agreed and confirmed until at.
func asOf(deliveries []DeliveryRecord, at time.Time) []DeliveryRecord {
	out := slices.Clone(deliveries)
	for i, d := range out {
		out[i].Agreements = slices.DeleteFunc(slices.Clone(d.Agreements), func(a AcceptanceAgreement) bool {
			return a.ConfirmedAt.After(at)
		})
		out[i].Attempts = slices.DeleteFunc(slices.Clone(d.Attempts), func(a VerificationAttempt) bool {
			return a.Confirmation == nil || a.Confirmation.At.After(at)
		})
	}
	return out
}

// traceFailures returns the history of each criterion of requirements that has
// failed. The confirmed results count in the order of the deliveries, and
// within one order as observed; blocked checks and corrected records do not.
func traceFailures(requirements []RequirementAssessment, deliveries []DeliveryRecord) []FailureHistory {
	type verdict struct {
		order int
		ConfirmedAttempt
	}
	verdicts := map[wording][]verdict{}
	for _, d := range deliveries {
		corrected := map[string]bool{}
		for _, a := range d.Attempts {
			if a.Confirmation != nil && a.CorrectsID != "" {
				corrected[a.CorrectsID] = true
			}
		}
		wordings := checkedWordings(d)
		for _, a := range d.Attempts {
			if a.Confirmation != nil && !corrected[a.ID] && a.Result != ResultBlocked {
				key := wordings[checkKey{a.RequirementID, a.CriterionID, a.WordingRevision}]
				verdicts[key] = append(verdicts[key], verdict{d.Order, ConfirmedAttempt{VerificationAttempt: a, ReviewName: d.ReviewName}})
			}
		}
	}
	introduced := newExpectations(deliveries)

	var histories []FailureHistory
	for _, q := range requirements {
		for _, c := range q.Criteria {
			key := expectationOf(q.ScopeRequirement, c.AcceptanceCriterion)
			ordered := slices.SortedFunc(slices.Values(verdicts[key]), func(a, b verdict) int {
				return cmp.Or(cmp.Compare(a.order, b.order), a.ObservedOn.Compare(b.ObservedOn), strings.Compare(a.ID, b.ID))
			})
			h := FailureHistory{RequirementID: q.RequirementID, Reference: q.Reference, Title: q.Title, Priority: q.Priority,
				CriterionID: c.ID, CriterionText: c.Text, Mandatory: c.Mandatory}
			var success *ConfirmedAttempt
			failing := false
			for _, v := range ordered {
				switch {
				case v.Result == ResultMet:
					if failing {
						h.Failures[len(h.Failures)-1].Recovery = &v.ConfirmedAttempt
					}
					success, failing = &v.ConfirmedAttempt, false
				case failing:
					f := &h.Failures[len(h.Failures)-1]
					f.Failed = append(f.Failed, v.ConfirmedAttempt)
				default:
					f := FailureEpisode{Kind: FailurePreviouslyUndetected, Failed: []ConfirmedAttempt{v.ConfirmedAttempt}}
					switch {
					case success != nil:
						f.Kind, f.PriorSuccess = FailureRegression, success
					case introduced[key]:
						f.Kind = FailureNewExpectation
					}
					h.Failures, failing = append(h.Failures, f), true
				}
			}
			if len(h.Failures) > 0 {
				h.Status = h.status(c.State)
				histories = append(histories, h)
			}
		}
	}
	return histories
}

// newExpectations are the wordings that a Scope Change introduced: first agreed
// by a later revision, or for a requirement already agreed without them.
func newExpectations(deliveries []DeliveryRecord) map[wording]bool {
	ordered := slices.SortedStableFunc(slices.Values(deliveries), func(a, b DeliveryRecord) int {
		return cmp.Compare(a.Order, b.Order)
	})
	introduced := map[wording]bool{}
	agreed := map[string]bool{}
	for _, d := range ordered {
		for _, a := range d.Agreements {
			for _, q := range a.Scope.Requirements {
				known := agreed[q.RequirementID]
				for _, c := range q.Criteria {
					key := expectationOf(q, c)
					if _, seen := introduced[key]; !seen {
						introduced[key] = known || a.Revision > 1
					}
				}
			}
			for _, q := range a.Scope.Requirements {
				agreed[q.RequirementID] = true
			}
		}
	}
	return introduced
}

// RegressionSummary names the requirements that have had a Regression of a
// mandatory criterion, each once per list, in the order of the scope.
type RegressionSummary struct {
	// Outstanding have a Regression confirmed in the delivery; Restored have a
	// confirmed recovery and no Regression left without one.
	Outstanding, Restored []string
	// Recurring have had a problem return; AffectedEssential are the Essential
	// ones with any Regression.
	Recurring, AffectedEssential []string
}

// summarizeRegressions counts histories, which are grouped by requirement.
func summarizeRegressions(histories []FailureHistory) RegressionSummary {
	var s RegressionSummary
	for len(histories) > 0 {
		n := 1
		for n < len(histories) && histories[n].RequirementID == histories[0].RequirementID {
			n++
		}
		var outstanding, restored, open, recurring, regressed bool
		for _, h := range histories[:n] {
			if !h.Mandatory {
				continue
			}
			outstanding = outstanding || h.Status == PreviouslyWorking || h.Status == RecurringIssue
			restored = restored || h.Status == Restored
			open = open || h.open()
			recurring = recurring || h.regressions() > 1
			regressed = regressed || h.regressions() > 0
		}
		id := histories[0].RequirementID
		for _, list := range []struct {
			into *[]string
			in   bool
		}{
			{&s.Outstanding, outstanding},
			{&s.Restored, restored && !open},
			{&s.Recurring, recurring},
			{&s.AffectedEssential, regressed && histories[0].Priority == PriorityEssential},
		} {
			if list.in {
				*list.into = append(*list.into, id)
			}
		}
		histories = histories[n:]
	}
	return s
}
