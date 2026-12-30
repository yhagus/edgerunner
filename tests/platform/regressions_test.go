package platform_test

import (
	"net/url"
	"reflect"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type evidenceRecord struct {
	ReviewName string
	Attempt    struct {
		ID, ReviewID, ObservedOn, Result, BusinessImpact string
		Confirmation                                     *struct{ ConfirmedAt string }
	}
}

type failureHistory struct {
	RequirementID, Priority, CriterionID, CriterionText, Status string
	Mandatory                                                   bool
	Failures                                                    []struct {
		Kind         string
		PriorSuccess *evidenceRecord
		Failed       []evidenceRecord
		Recovery     *evidenceRecord
	}
}

type failureReport struct {
	Failures    []failureHistory
	Regressions struct {
		OutstandingRequirementIds, RestoredRequirementIds, RecurringRequirementIds, AffectedEssentialRequirementIds []string
	}
	Readiness struct{ Status string }
	History   []struct{ At string }
}

func readFailures(t *testing.T, c checkout, query url.Values) failureReport {
	t.Helper()
	var got failureReport
	c.srv.Do(t, "GET", c.path("/progress")+"?"+query.Encode(), c.by.AccessToken, nil).Want(t, 200, &got)
	return got
}

// labels are the status and the kinds of each criterion with a failure, by
// criterion text.
func (r failureReport) labels() map[string][]string {
	labels := map[string][]string{}
	for _, h := range r.Failures {
		entry := []string{h.Status}
		for _, f := range h.Failures {
			entry = append(entry, f.Kind)
		}
		labels[h.CriterionText] = entry
	}
	return labels
}

// counts are the requirements that are outstanding, restored, recurring and
// affected Essential ones.
func (r failureReport) counts() [4]int {
	s := r.Regressions
	return [4]int{len(s.OutstandingRequirementIds), len(s.RestoredRequirementIds), len(s.RecurringRequirementIds),
		len(s.AffectedEssentialRequirementIds)}
}

// nextDelivery is a confirmed review of the same requirement.
func (c checkout) nextDelivery(name string, order int, sequence string) checkout {
	c.t.Helper()
	draft := createReview(c.t, c.srv, c.by, c.p, map[string]any{"name": name, "deliveryOrder": order, "deliverySequence": sequence,
		"requirementIds": []string{c.requirement().RequirementID}})
	c.review = confirmReview(c.t, c.srv, c.by, c.p, draft)
	return c
}

func TestPaymentRegressionThroughRecurrence(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	const refund, receipt = "The customer is refunded in full", "A receipt is emailed"

	first := newCheckout(t, srv, qa, "payments", true) // Essential.
	first.check(0, "met", nil)
	first.check(1, "met", nil)

	second := first.nextDelivery("1.1", 2, "")
	if got := readFailures(t, second, nil); len(got.Failures) != 0 || got.counts() != [4]int{} {
		t.Fatalf("before any check = %+v", got)
	}
	second.check(0, "met", nil)
	second.check(1, "met", nil)
	before := readFailures(t, second, nil)

	broken := second.check(0, "failed", map[string]any{"businessImpact": "Customers are charged twice"})
	got := readFailures(t, second, nil)
	if want := (map[string][]string{refund: {"previously_working", "regression"}}); !reflect.DeepEqual(got.labels(), want) {
		t.Errorf("after the duplicate charge = %v, want %v", got.labels(), want)
	}
	if got.Readiness.Status != "not_ready" || got.counts() != [4]int{1, 0, 0, 1} {
		t.Errorf("after the duplicate charge = %s %v", got.Readiness.Status, got.counts())
	}
	failure := got.Failures[0].Failures[0]
	if failure.PriorSuccess == nil || failure.PriorSuccess.ReviewName != "1.1" || failure.Recovery != nil || len(failure.Failed) != 1 ||
		failure.Failed[0].Attempt.ID != broken.ID || failure.Failed[0].Attempt.BusinessImpact != "Customers are charged twice" ||
		failure.Failed[0].Attempt.ObservedOn != "2026-03-02" || failure.Failed[0].Attempt.Confirmation == nil {
		t.Errorf("failure = %+v", failure)
	}
	then := readFailures(t, second, url.Values{"at": {before.History[len(before.History)-1].At}})
	if len(then.Failures) != 0 || then.counts() != [4]int{} {
		t.Errorf("at the earlier date = %+v", then)
	}

	// Recovery restores only the confirmed criterion.
	second.check(1, "failed", nil)
	fix := second.check(0, "met", nil)
	got = readFailures(t, second, nil)
	want := map[string][]string{refund: {"restored", "regression"}, receipt: {"previously_working", "regression"}}
	if !reflect.DeepEqual(got.labels(), want) || got.Readiness.Status != "not_ready" || got.counts() != [4]int{1, 0, 0, 1} {
		t.Errorf("one of two corrected = %v %s %v", got.labels(), got.Readiness.Status, got.counts())
	}
	second.check(1, "met", nil)
	got = readFailures(t, second, nil)
	if got.Readiness.Status != "ready" || got.counts() != [4]int{0, 1, 0, 1} {
		t.Errorf("both corrected = %s %v", got.Readiness.Status, got.counts())
	}
	i := slices.IndexFunc(got.Failures, func(h failureHistory) bool { return h.CriterionText == refund })
	if r := got.Failures[i].Failures[0].Recovery; r == nil || r.Attempt.ID != fix.ID {
		t.Errorf("recovery = %+v", r)
	}

	second.check(0, "failed", nil)
	second.check(1, "failed", nil)
	got = readFailures(t, second, nil)
	want = map[string][]string{refund: {"recurring_issue", "regression", "regression"},
		receipt: {"recurring_issue", "regression", "regression"}}
	// Both criteria belong to one requirement, counted once per measure.
	if !reflect.DeepEqual(got.labels(), want) || got.counts() != [4]int{1, 0, 1, 1} {
		t.Errorf("recurrence = %v %v", got.labels(), got.counts())
	}
	var v struct{ Failures []failureHistory }
	srv.Do(t, "GET", second.path("/verification"), qa.AccessToken, nil).Want(t, 200, &v)
	if !reflect.DeepEqual(v.Failures, got.Failures) {
		t.Errorf("verification failures = %+v, want %+v", v.Failures, got.Failures)
	}

	// The earlier delivery does not know what happened later.
	if got := readFailures(t, first, nil); len(got.Failures) != 0 {
		t.Errorf("first delivery = %+v", got.Failures)
	}

	// A later delivery keeps every occurrence; nothing is confirmed there yet.
	third := second.nextDelivery("1.2", 3, "")
	got = readFailures(t, third, nil)
	if want := (map[string][]string{refund: {"", "regression", "regression"}, receipt: {"", "regression", "regression"}}); !reflect.DeepEqual(got.labels(), want) || got.counts() != [4]int{0, 0, 1, 1} {
		t.Errorf("unchecked delivery = %v %v", got.labels(), got.counts())
	}
}

func TestNewFailuresAreNotRegressions(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	const refund = "The customer is refunded in full"

	c := newCheckout(t, srv, qa, "new-failures", true)
	c.check(0, "failed", nil)
	got := readFailures(t, c, nil)
	if want := (map[string][]string{refund: {"", "previously_undetected"}}); !reflect.DeepEqual(got.labels(), want) || got.counts() != [4]int{} {
		t.Errorf("first check fails = %v %v, want %v", got.labels(), got.counts(), want)
	}
	// Fixed, it works for the first time; breaking again is a Regression.
	c.check(0, "met", nil)
	c.check(0, "failed", nil)
	got = readFailures(t, c, nil)
	if want := (map[string][]string{refund: {"previously_working", "previously_undetected", "regression"}}); !reflect.DeepEqual(got.labels(), want) {
		t.Errorf("after a fix = %v, want %v", got.labels(), want)
	}

	// A success on a parallel release says nothing about this one.
	c.check(0, "met", nil)
	parallel := c.nextDelivery("Hotfix", 5, "hotfix")
	parallel.check(0, "failed", nil)
	got = readFailures(t, parallel, nil)
	if want := (map[string][]string{refund: {"", "previously_undetected"}}); !reflect.DeepEqual(got.labels(), want) {
		t.Errorf("parallel release = %v, want %v", got.labels(), want)
	}

	// An expectation agreed by a Scope Change is newly introduced.
	area := createArea(t, srv, qa, c.p, "Gifts")
	added := createRequirement(t, srv, qa, c.p, requirementInput(area.ID, map[string]any{"reference": "GIFT-1",
		"criteria": []acceptanceCriterion{{Text: "Gifts are wrapped", Mandatory: true}}}))
	change := propose(t, srv, qa, c.p, c.review, map[string]any{"additions": []string{added.ID}})
	decide(t, srv, qa, c.p, c.review, change, "approved").Want(t, 200, nil)
	c.review = readReview(t, srv, qa, c.p, c.review)
	i := slices.IndexFunc(c.review.Scope.Requirements, func(q scopeRequirement) bool { return q.RequirementID == added.ID })
	q := c.review.Scope.Requirements[i]
	c.check(0, "failed", map[string]any{"requirementId": q.RequirementID, "criterionId": q.Criteria[0].ID})
	got = readFailures(t, c, nil)
	if label := got.labels()["Gifts are wrapped"]; !slices.Equal(label, []string{"", "new_expectation"}) {
		t.Errorf("added expectation = %q", label)
	}

	// Only a failure has a business impact.
	c.srv.Do(t, "POST", c.path("/verification-attempts"), qa.AccessToken, c.input(0, "met", map[string]any{"businessImpact": "None"})).
		WantError(t, 400, "VALIDATION_FAILED")
}
