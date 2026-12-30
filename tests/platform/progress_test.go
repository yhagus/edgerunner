package platform_test

import (
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type measure struct {
	Count   int
	Percent *float64
}

type measures struct {
	Total                    int
	Delivered, Verified, Met measure
}

// figures are the counts with their percentages, "-" without a denominator.
func (m measures) figures() string {
	text := fmt.Sprint(m.Total)
	for _, one := range []measure{m.Delivered, m.Verified, m.Met} {
		percent := "-"
		if one.Percent != nil {
			percent = fmt.Sprint(*one.Percent)
		}
		text += fmt.Sprintf(" %d/%s", one.Count, percent)
	}
	return text
}

type recommendation struct {
	Status, Summary string
	NextActions     []string
	RecordedBy      struct{ Name string }
	Outdated        bool
}

type progress struct {
	ReviewID, EffectiveAt string
	AgreementRevision     int
	Overall               measures
	Areas                 []struct {
		BusinessAreaName string
		Measures         measures
	}
	Priorities []struct {
		Priority string
		Measures measures
	}
	Readiness struct {
		Status  string
		Reasons []struct{ Code, RequirementID, Reference, Priority, NextAction string }
	}
	Recommendation  *recommendation
	Recommendations []recommendation
	History         []struct {
		At                string
		AgreementRevision int
		Measures          measures
		Causes            []struct{ Kind, RequirementID, Detail string }
		Changes           []struct {
			RequirementID, Measure string
			Added                  bool
		}
	}
}

func readProgress(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview, query url.Values) progress {
	t.Helper()
	var got progress
	srv.Do(t, "GET", reviewPath(p, r)+"/progress?"+query.Encode(), by.AccessToken, nil).Want(t, 200, &got)
	return got
}

// ledger records checks of a confirmed review whose requirements have one
// mandatory criterion each. Its methods take the indexes of requirements.
type ledger struct{ checkout }

func (l ledger) progress() progress {
	l.t.Helper()
	return readProgress(l.t, l.srv, l.by, l.p, l.review, nil)
}

func (l ledger) deliver(from, to int) {
	l.t.Helper()
	for _, q := range l.review.Scope.Requirements[from:to] {
		l.srv.Do(l.t, "POST", l.path("/delivery-updates"), l.by.AccessToken, map[string]any{"requirementId": q.RequirementID,
			"status": "delivered", "representative": "Sam", "reportedOn": "2026-03-01"}).Want(l.t, 201, nil)
	}
}

func (l ledger) input(i int, fields map[string]any) map[string]any {
	q := l.review.Scope.Requirements[i]
	input := map[string]any{"agreementRevision": l.review.AgreementRevision, "requirementId": q.RequirementID,
		"criterionId": q.Criteria[0].ID}
	for name, value := range fields {
		input[name] = value
	}
	return input
}

// confirmAll records result for each requirement and confirms them together.
func (l ledger) confirmAll(from, to int, result string) {
	l.t.Helper()
	var attempts []attempt
	for i := from; i < to; i++ {
		var a attempt
		l.srv.Do(l.t, "POST", l.path("/verification-attempts"), l.by.AccessToken, l.input(i, map[string]any{"result": result,
			"observer": "Dana", "observedOn": "2026-03-02", "observation": "Checked"})).Want(l.t, 201, &a)
		attempts = append(attempts, a)
	}
	l.confirm(attempts...).Want(l.t, 200, nil)
}

func (l ledger) reverify(i int) support.Response {
	l.t.Helper()
	return l.srv.Do(l.t, "POST", l.path("/reverifications"), l.by.AccessToken, l.input(i, map[string]any{"reason": "The provider changed"}))
}

func (l ledger) recommend(status string) support.Response {
	l.t.Helper()
	return l.srv.Do(l.t, "POST", l.path("/readiness-recommendations"), l.by.AccessToken, map[string]any{
		"agreementRevision": l.review.AgreementRevision, "status": status, "summary": "Customers may be charged twice",
		"nextActions": []string{"Check repeat payments"}})
}

// requirements adds n requirements of a priority to the library of p, each
// with one mandatory criterion.
func requirements(t *testing.T, srv *support.Server, by support.Account, p project, area, priority string, n int) []string {
	t.Helper()
	a := createArea(t, srv, by, p, area)
	ids := make([]string, n)
	for i := range ids {
		ids[i] = createRequirement(t, srv, by, p, requirementInput(a.ID, map[string]any{"priority": priority,
			"criteria": []acceptanceCriterion{{Text: "It works", Mandatory: true}}})).ID
	}
	return ids
}

func agreedLedger(t *testing.T, srv *support.Server, by support.Account, p project, order int, ids []string) ledger {
	t.Helper()
	draft := createReview(t, srv, by, p, map[string]any{"deliveryOrder": order, "requirementIds": ids})
	return ledger{checkout{t, srv, by, p, confirmReview(t, srv, by, p, draft)}}
}

func TestProgressMatchesTheWorkedCases(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "figures")
	payments := requirements(t, srv, qa, p, "Payments", "essential", 40)
	orders := requirements(t, srv, qa, p, "Orders", "important", 60)
	growth := requirements(t, srv, qa, p, "Gifts", "desirable", 20)
	l := agreedLedger(t, srv, qa, p, 1, slices.Concat(payments, orders))

	l.deliver(0, 90)
	l.confirmAll(0, 78, "met")
	l.confirmAll(78, 85, "failed")
	first := l.progress()
	if got := first.Overall.figures(); got != "100 90/90 85/85 78/78" {
		t.Errorf("after first checks = %s", got)
	}
	var breakdown []string
	for _, a := range first.Areas {
		breakdown = append(breakdown, a.BusinessAreaName+": "+a.Measures.figures())
	}
	for _, q := range first.Priorities {
		breakdown = append(breakdown, q.Priority+": "+q.Measures.figures())
	}
	if want := []string{"Payments: 40 40/100 40/100 40/100", "Orders: 60 50/83.3 45/75 38/63.3",
		"essential: 40 40/100 40/100 40/100", "important: 60 50/83.3 45/75 38/63.3", "desirable: 0 0/- 0/- 0/-",
	}; !reflect.DeepEqual(breakdown, want) {
		t.Errorf("breakdown = %q, want %q", breakdown, want)
	}

	// Scope growth is not lost functionality.
	l.confirmAll(85, 87, "met")
	before := l.progress()
	change := propose(t, srv, qa, p, l.review, map[string]any{"additions": growth})
	if got := l.progress(); got.Overall.figures() != before.Overall.figures() {
		t.Errorf("with a pending change = %s", got.Overall.figures())
	}
	decide(t, srv, qa, p, l.review, change, "approved").Want(t, 200, nil)
	grown := l.progress()
	if got := grown.Overall.figures(); got != "120 90/75 87/72.5 80/66.7" || grown.AgreementRevision != 2 {
		t.Errorf("after scope growth = %s", got)
	}
	last := grown.History[len(grown.History)-1]
	scope := 0
	for _, c := range last.Changes {
		if c.Measure == "scope" && c.Added {
			scope++
		}
	}
	if scope != 20 || len(last.Changes) != 20 || last.Causes[0].Kind != "scope_change_approved" || last.Measures.figures() != grown.Overall.figures() {
		t.Errorf("growth = %+v", last)
	}
	// Earlier measurements stay as they were.
	if got := grown.History[:len(before.History)]; !reflect.DeepEqual(got, before.History) {
		t.Errorf("history was rewritten: %+v", got)
	}
	then := readProgress(t, srv, qa, p, l.review, url.Values{"at": {before.History[len(before.History)-1].At}})
	if then.Overall.figures() != before.Overall.figures() || then.AgreementRevision != 1 {
		t.Errorf("at the earlier date = %+v", then.Overall)
	}

	l = agreedLedger(t, srv, qa, p, 2, slices.Concat(payments, orders))
	l.confirmAll(0, 90, "met")
	l.confirmAll(0, 18, "failed")
	if got := l.progress().Overall.figures(); got != "100 0/0 90/90 72/72" {
		t.Errorf("after failures = %s", got)
	}
	l.confirmAll(90, 100, "met")
	for i := 18; i < 38; i++ {
		l.reverify(i).Want(t, 201, nil)
	}
	withdrawn := l.progress()
	if got := withdrawn.Overall.figures(); got != "100 0/0 80/80 62/62" {
		t.Errorf("after withdrawal = %s", got)
	}
	cause := withdrawn.History[len(withdrawn.History)-1]
	if cause.Causes[0].Kind != "reverification_required" || cause.Causes[0].Detail != "The provider changed" || len(cause.Changes) != 2 ||
		cause.Changes[0].Added || cause.Changes[0].Measure != "verified" || cause.Changes[1].Measure != "met" {
		t.Errorf("withdrawal = %+v", cause)
	}
}

func TestReverificationWithdrawsASuccessUntilFreshEvidence(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "stale-evidence", true)
	reverify := func(i int) support.Response {
		input := c.input(i, "", map[string]any{"reason": "The provider changed"})
		for _, extra := range []string{"result", "observer", "observedOn", "observation"} {
			delete(input, extra)
		}
		return srv.Do(t, "POST", c.path("/reverifications"), qa.AccessToken, input)
	}

	reverify(0).WantError(t, 400, "VALIDATION_FAILED") // Nothing verified yet.
	c.check(0, "met", nil)
	c.check(1, "met", nil)
	proposed := c.record(0, "met", nil)
	reverify(0).Want(t, 201, nil)
	v := c.read()
	if got := v.Requirements[0]; got.Outcome != "reverification_required" || got.Criteria[0].State != "reverification_required" ||
		len(v.Attempts) != 3 || v.Attempts[0].Confirmation == nil {
		t.Errorf("withdrawn = %+v", v)
	}
	// A check from before the request is not fresh.
	c.confirm(proposed).WantError(t, 409, "VERIFICATION_OUTDATED")
	// Another mandatory failure takes precedence.
	c.check(1, "failed", nil)
	if got := c.outcome(); got != "changes_required" {
		t.Errorf("outcome with a failure = %s", got)
	}
	c.check(1, "met", nil)
	c.check(0, "blocked", nil)
	if got := c.outcome(); got != "reverification_required" {
		t.Errorf("outcome after a blocked retry = %s", got)
	}
	c.check(0, "met", nil)
	if got := c.outcome(); got != "meets_expectations" {
		t.Errorf("outcome with fresh evidence = %s", got)
	}
}

func TestReadinessAndTheQARecommendation(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "readiness")
	srv.Share(t, p.ID, viewer)
	ids := slices.Concat(requirements(t, srv, qa, p, "Payments", "essential", 1),
		requirements(t, srv, qa, p, "Orders", "desirable", 1))

	draft := ledger{checkout{t, srv, qa, p, createReview(t, srv, qa, p, map[string]any{"requirementIds": ids})}}
	empty := draft.progress()
	if empty.Overall.figures() != "0 0/- 0/- 0/-" || empty.Readiness.Status != "insufficient_evidence" ||
		empty.Readiness.Reasons[0].Code != "no_agreed_scope" || len(empty.History) != 0 {
		t.Errorf("draft = %+v", empty)
	}

	l := agreedLedger(t, srv, qa, p, 2, ids)
	want := func(status string, codes ...string) {
		t.Helper()
		got := l.progress().Readiness
		var found []string
		for _, r := range got.Reasons {
			found = append(found, r.Code)
			if r.NextAction == "" {
				t.Errorf("reason %s has no next action", r.Code)
			}
		}
		if got.Status != status || !slices.Equal(found, codes) {
			t.Errorf("readiness = %s %q, want %s %q", got.Status, found, status, codes)
		}
	}
	want("insufficient_evidence", "awaiting_verification", "awaiting_verification")
	l.confirmAll(0, 1, "met")
	want("ready_with_conditions", "awaiting_verification")
	l.confirmAll(1, 2, "met")
	want("ready")
	l.recommend("ready").Want(t, 201, nil)
	if got := l.progress().Recommendation; got == nil || got.Status != "ready" || got.Outdated || got.RecordedBy.Name == "" ||
		!slices.Equal(got.NextActions, []string{"Check repeat payments"}) {
		t.Errorf("recommendation = %+v", got)
	}

	l.reverify(0).Want(t, 201, nil)
	want("insufficient_evidence", "reverification_required")
	if got := l.progress().Recommendation; !got.Outdated {
		t.Errorf("recommendation after withdrawal = %+v", got)
	}
	l.recommend("ready").WantError(t, 400, "VALIDATION_FAILED")
	l.recommend("insufficient_evidence").Want(t, 201, nil)
	l.confirmAll(0, 1, "failed")
	want("not_ready", "changes_required")
	l.recommend("ready_with_conditions").WantError(t, 400, "VALIDATION_FAILED")
	l.recommend("not_ready").Want(t, 201, nil)
	if got := l.progress(); len(got.Recommendations) != 3 || got.Recommendation.Status != "not_ready" {
		t.Errorf("recommendations = %+v", got.Recommendations)
	}

	srv.Do(t, "GET", l.path("/progress"), viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", l.path("/progress"), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", l.path("/reverifications"), viewer.AccessToken, l.input(1, map[string]any{"reason": "x"})).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", l.path("/progress?at=yesterday"), qa.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	l.review.AgreementRevision = 9
	l.reverify(1).WantError(t, 409, "VERIFICATION_OUTDATED")
	l.recommend("not_ready").WantError(t, 409, "VERIFICATION_OUTDATED")
}
