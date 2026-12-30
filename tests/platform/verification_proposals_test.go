package platform_test

import (
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type citation struct {
	Kind, ID, Name, Status, TestRunID string
	Available                         bool
}

// proposal is what an attempt says beyond a manual check.
type proposedAttempt struct {
	ID, Origin, State, Observer string
	RecordedBy                  struct{ ID string }
	Rejection                   *struct {
		Reason     string
		RejectedBy struct{ ID string }
	}
	References []citation
}

func proposals(t *testing.T, c checkout) (all []proposedAttempt, outcome string) {
	t.Helper()
	var v struct {
		Requirements []struct{ Outcome string }
		Attempts     []proposedAttempt
	}
	c.srv.Do(t, "GET", c.path("/verification"), c.by.AccessToken, nil).Want(t, 200, &v)
	return v.Attempts, v.Requirements[0].Outcome
}

func (c checkout) reject(reason string, ids ...string) support.Response {
	c.t.Helper()
	return c.srv.Do(c.t, "POST", c.path("/verification-attempts/reject"), c.by.AccessToken,
		map[string]any{"attemptIds": ids, "reason": reason})
}

func TestResultsCiteRunsAndFindingsOfTheProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	dev := tr.environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}"), writeStep("test-results/a/shot.txt", "x")}})
	first := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	second := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	shot := dev.artifacts(t, first.ID)[0]
	finding := tr.report(t, map[string]any{"testRunId": first.ID})
	area := createArea(t, srv, tr.account, tr.project, "Payments")
	q := createRequirement(t, srv, tr.account, tr.project, requirementInput(area.ID, map[string]any{"criteria": []acceptanceCriterion{
		{Text: "The customer is refunded in full", Mandatory: true},
	}}))
	draft := createReview(t, srv, tr.account, tr.project, map[string]any{"requirementIds": []string{q.ID}})
	c := checkout{t, srv, tr.account, tr.project, confirmReview(t, srv, tr.account, tr.project, draft)}

	cited := c.record(0, "met", map[string]any{"testRunIds": []string{first.ID, second.ID}, "artifactIds": []string{shot.ID},
		"findingIds": []string{finding.ID}})
	manual := c.record(0, "met", nil)
	if _, outcome := proposals(t, c); outcome != "in_review" {
		t.Errorf("outcome before confirmation = %q", outcome)
	}
	c.confirm(cited, manual).Want(t, 200, nil)

	// What was cited stays after it expired; only its availability changes.
	if err := stack.Artifacts(t).Delete(t.Context(), shot.ID); err != nil {
		t.Fatal(err)
	}
	all, outcome := proposals(t, c)
	want := []citation{
		{"test_run", first.ID, "api_only", first.Status, first.ID, true},
		{"test_run", second.ID, "api_only", second.Status, second.ID, true},
		{"test_artifact", shot.ID, shot.Name, shot.Kind, first.ID, false},
		{"qa_finding", finding.ID, finding.Title, "open", "", true},
	}
	if outcome != "meets_expectations" || len(all) != 2 || !slices.Equal(all[0].References, want) || all[0].State != "confirmed" ||
		all[0].Origin != "manual" || len(all[1].References) != 0 {
		t.Errorf("attempts = %q %+v, want %+v", outcome, all, want)
	}

	// Nothing outside the Project or no longer stored can be cited.
	other := newCheckout(t, srv, tr.account, "other", true)
	for field, id := range map[string]string{"testRunIds": first.ID, "artifactIds": dev.artifacts(t, second.ID)[0].ID, "findingIds": finding.ID} {
		wantFieldError(t, srv.Do(t, "POST", other.path("/verification-attempts"), tr.account.AccessToken,
			other.input(0, "met", map[string]any{field: []string{id}})), field+".0")
	}
	wantFieldError(t, srv.Do(t, "POST", c.path("/verification-attempts"), tr.account.AccessToken,
		c.input(0, "met", map[string]any{"artifactIds": []string{shot.ID}})), "artifactIds.0")

	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "user_acceptance:read", "user_acceptance:create")
	for field, id := range map[string]string{"testRunIds": first.ID, "findingIds": finding.ID} {
		srv.Do(t, "POST", c.path("/verification-attempts"), tr.account.AccessToken,
			c.input(0, "met", map[string]any{field: []string{id}})).WantError(t, 403, "AUTH_FORBIDDEN")
	}
}

func TestRejectedAndStaleProposalsNeverCount(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "rejected", true)
	wrong, other := c.record(0, "met", nil), c.record(1, "met", nil)

	c.reject("", wrong.ID).Want(t, 400, nil)
	c.reject("Wrong account", wrong.ID, other.ID).Want(t, 200, nil)
	c.confirm(wrong).WantError(t, 409, "VERIFICATION_REJECTED")
	c.reject("Again", wrong.ID).WantError(t, 409, "VERIFICATION_REJECTED")
	all, outcome := proposals(t, c)
	if outcome != "awaiting_verification" || all[0].State != "rejected" || all[0].Rejection == nil ||
		all[0].Rejection.Reason != "Wrong account" || all[0].Rejection.RejectedBy.ID != qa.ID {
		t.Errorf("after rejection = %q %+v", outcome, all)
	}

	confirmed := c.check(0, "met", nil)
	c.reject("Too late", confirmed.ID).WantError(t, 409, "VERIFICATION_CONFIRMED")

	overtaken := c.record(0, "met", nil)
	srv.Do(t, "POST", c.path("/reverifications"), qa.AccessToken, map[string]any{"agreementRevision": c.review.AgreementRevision,
		"requirementId": c.requirement().RequirementID, "criterionId": c.requirement().Criteria[0].ID, "reason": "Changed"}).Want(t, 201, nil)
	all, _ = proposals(t, c)
	if last := all[len(all)-1]; last.ID != overtaken.ID || last.State != "stale" {
		t.Errorf("proposal before a Reverification = %+v", last)
	}
	c.confirm(overtaken).WantError(t, 409, "VERIFICATION_OUTDATED")
}

const resultsTool = "record_verification_results"

type checkPlan struct {
	ReviewID, ReviewName string
	Checks               []struct {
		CriterionID, State, Coverage string
		PendingProposals             int
	}
}

func (a assistance) plan(t *testing.T, mode string) checkPlan {
	t.Helper()
	var plan checkPlan
	a.srv.Do(t, "GET", reviewPath(a.project, a.review)+"/check-plan?mode="+mode, a.account.AccessToken, nil).Want(t, 200, &plan)
	return plan
}

func TestAgentProposesResultsOnlyForSelectedChecks(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	thread := a.thread(t)
	c := checkout{t, a.srv, a.account, a.project, a.review}
	dev := environment{tracker: a.tracker, id: a.environment}
	a.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}")}})
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)

	outstanding := a.plan(t, "outstanding")
	if outstanding.ReviewID != a.review.ID || len(outstanding.Checks) != 4 || len(a.plan(t, "issues").Checks) != 0 {
		t.Fatalf("plan = %+v", outstanding)
	}
	q := a.review.Scope.Requirements[0]
	result := func(j int, fields map[string]any) map[string]any {
		r := map[string]any{"requirementId": q.RequirementID, "criterionId": q.Criteria[j].ID, "result": "met",
			"observation": "Saw the refund", "testRunIds": []string{run.ID}}
		for name, value := range fields {
			r[name] = value
		}
		return map[string]any{"results": []any{r}}
	}
	refused := func(input map[string]any, want string) {
		t.Helper()
		if status, output := a.call(t, thread.ID, resultsTool, input); status != "failed" || !strings.Contains(output, want) {
			t.Errorf("%v = %s %s, want %q", input, status, output, want)
		}
	}

	a.selectFocus(t, thread.ID, nil)
	refused(result(0, nil), "results.0.criterionId: ")
	a.srv.Do(t, "PUT", a.focusPath(thread.ID), a.account.AccessToken,
		map[string]any{"reviewId": a.review.ID, "checkCriterionIds": []string{unknownID}}).Want(t, 400, nil)
	a.selectFocus(t, thread.ID, map[string]any{"checkCriterionIds": []string{q.Criteria[0].ID}})
	refused(result(1, nil), "results.0.criterionId: ")
	refused(result(0, map[string]any{"testRunIds": []string{unknownID}}), "results.0.testRunIds.0: ")

	for i, want := range []string{"Recorded 1 proposals; 0", "Recorded 0 proposals; 1"} {
		if status, output := a.call(t, thread.ID, resultsTool, result(0, nil)); status != "succeeded" || !strings.Contains(output, want) {
			t.Fatalf("call %d = %s %s, want %q", i, status, output, want)
		}
	}
	all, outcome := proposals(t, c)
	if outcome != "awaiting_verification" || len(all) != 1 || all[0].Origin != "agent" || all[0].State != "proposed" ||
		all[0].RecordedBy.ID != a.account.ID || len(all[0].References) != 1 || all[0].References[0].ID != run.ID {
		t.Fatalf("proposed = %q %+v", outcome, all)
	}
	if pending := a.plan(t, "outstanding").Checks[0]; pending.PendingProposals != 1 || pending.State != "awaiting_verification" {
		t.Errorf("plan with a proposal = %+v", pending)
	}

	c.confirm(attempt{ID: all[0].ID}).Want(t, 200, nil)
	c.check(1, "failed", nil)
	issues := a.plan(t, "issues")
	if got := a.plan(t, "outstanding"); len(got.Checks) != 2 || len(issues.Checks) != 1 || issues.Checks[0].CriterionID != q.Criteria[1].ID {
		t.Errorf("plan after confirmation = %+v, issues = %+v", got, issues)
	}

	// A revised wording has to be selected again.
	wording := q
	wording.Criteria = slices.Clone(q.Criteria)
	wording.Criteria[0].Text = "Refunded within a day"
	change := propose(t, a.srv, a.account, a.project, a.review, map[string]any{"revisions": []any{edit(wording)}})
	decide(t, a.srv, a.account, a.project, a.review, change, "approved").Want(t, 200, nil)
	var view struct {
		Focus struct{ CheckCriterionIDs, OutdatedCheckCriterionIDs []string }
	}
	a.srv.Do(t, "GET", a.focusPath(thread.ID), a.account.AccessToken, nil).Want(t, 200, &view)
	if len(view.Focus.CheckCriterionIDs) != 0 || !slices.Equal(view.Focus.OutdatedCheckCriterionIDs, []string{q.Criteria[0].ID}) {
		t.Errorf("selection after the revision = %+v", view.Focus)
	}
	refused(result(0, nil), "results.0.criterionId: ")
}
