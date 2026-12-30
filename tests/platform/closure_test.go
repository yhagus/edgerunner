package platform_test

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type acceptanceSummary struct {
	Review            completedReview
	Agreements        []acceptanceAgreement
	ScopeChanges      []scopeChange
	Verification      struct{ Attempts []attempt }
	Progress          struct{ EffectiveAt string }
	Decisions         closureDecisions
	OutstandingCommit []commitment `json:"outstandingCommitments"`
}

type completedReview struct {
	ID, Name, FollowUpOfReviewID, CompletedAt string
	CompletedBy                               *struct{ ID string }
}

type closureDecisions struct {
	Overall   struct{ Status string }
	Decisions []struct{ ID, Outcome, SupersedesPriorID, Reason string }
	Prior     []struct {
		ReviewID, CompletedAt string
		Overall               struct{ Status string }
		Decisions             []struct{ ID, Outcome string }
	}
}

type commitment struct {
	ConditionID, ReviewID, ReviewName, DecisionID, DecisionMaker, Commitment, Owner, DueOn, SupersededByDecisionID string
	Overdue                                                                                                        bool
}

func commitments(t *testing.T, srv *support.Server, by support.Account, p project) []commitment {
	t.Helper()
	var got struct{ Items []commitment }
	srv.Do(t, "GET", "/api/v1/projects/"+url.PathEscape(p.ID)+"/acceptance-commitments?page=1&limit=50", by.AccessToken, nil).
		Want(t, 200, &got)
	return got.Items
}

// complete closes the review of s and returns its summary as sent.
func (s signOff) complete() support.Response {
	s.t.Helper()
	return s.srv.Do(s.t, "POST", s.path("/complete"), s.by.AccessToken,
		map[string]any{"agreementRevision": s.review.AgreementRevision})
}

func TestCompletionFreezesTheReview(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "closure")
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))
	a := s.assigned("Dana", "decision_maker", "")
	s.decide(a, "accepted_with_conditions")
	pending := propose(t, srv, owner, p, s.review, map[string]any{"removals": []string{s.review.Scope.Requirements[0].RequirementID}})
	if got := commitments(t, srv, owner, p); len(got) != 0 {
		t.Errorf("commitments of an open review = %+v", got)
	}

	s.srv.Do(t, "POST", s.path("/complete"), owner.AccessToken, map[string]any{"agreementRevision": 2}).
		WantError(t, 409, "ACCEPTANCE_REVIEW_CHANGED")
	var summary acceptanceSummary
	completed := s.complete()
	completed.Want(t, 200, &summary)
	if summary.Review.CompletedAt == "" || summary.Review.CompletedBy == nil || summary.Review.CompletedBy.ID != owner.ID ||
		summary.Decisions.Overall.Status != "accepted_with_conditions" || len(summary.Agreements) != 1 ||
		len(summary.ScopeChanges) != 1 || summary.Progress.EffectiveAt != summary.Review.CompletedAt ||
		len(summary.OutstandingCommit) != 1 {
		t.Errorf("summary = %+v", summary)
	}

	s.complete().WantError(t, 409, "ACCEPTANCE_REVIEW_COMPLETED")
	requirement := s.review.Scope.Requirements[0]
	criterion := requirement.Criteria[0]
	for suffix, body := range map[string]map[string]any{
		"/delivery-updates": {"requirementId": requirement.RequirementID, "status": "delivered", "representative": "Sam",
			"reportedOn": "2026-03-01"},
		"/verification-attempts": {"agreementRevision": 1, "requirementId": requirement.RequirementID, "criterionId": criterion.ID,
			"result": "failed", "observer": "Sam", "observedOn": "2026-03-01", "observation": "Charged twice"},
		"/plan":                                 {"version": 0, "targetDate": "2026-05-01"},
		"/readiness-recommendations":            {"agreementRevision": 1, "status": "not_ready", "summary": "Later"},
		"/responsibilities":                     {"participant": "Eve", "responsibility": "decision_maker"},
		"/responsibilities/" + a.ID + "/revoke": {},
		"/decisions":                            s.decision(a, "changes_required"),
		"/scope-changes":                        proposal(s.review, map[string]any{"removals": []string{requirement.RequirementID}}),
		"/scope-changes/" + pending.ID + "/decision": {"outcome": "approved", "evidence": "Email", "decidedOn": "2026-03-04"},
	} {
		srv.Do(t, "POST", s.path(suffix), owner.AccessToken, body).WantError(t, 409, "ACCEPTANCE_REVIEW_COMPLETED")
	}

	if again := srv.Do(t, "GET", s.path("/summary"), owner.AccessToken, nil); string(again.Body) != string(completed.Body) {
		t.Errorf("summary changed:\n%s\nwas\n%s", again.Body, completed.Body)
	}
	got := commitments(t, srv, owner, p)
	if len(got) != 1 || got[0].ReviewID != s.review.ID || got[0].DecisionMaker != "Dana" || got[0].Owner != "Sam" ||
		got[0].DueOn != "2026-04-01" || !got[0].Overdue {
		t.Errorf("commitments = %+v", got)
	}
}

func TestFollowUpReviewSupersedesWithoutChangingTheAcceptance(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	engineer, outsider := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "followup")
	srv.Share(t, p.ID, engineer)
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))
	accepted := s.decide(s.assigned("Dana", "decision_maker", ""), "accepted_with_conditions")
	later := map[string]any{"name": "Duplicate charge", "deliveryOrder": 2}

	srv.Do(t, "POST", s.path("/follow-ups"), owner.AccessToken, later).WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_COMPLETED")
	var original acceptanceSummary
	completed := s.complete()
	completed.Want(t, 200, &original)
	srv.Do(t, "POST", s.path("/follow-ups"), outsider.AccessToken, later).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", s.path("/summary"), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	var draft acceptanceReview
	srv.Do(t, "POST", s.path("/follow-ups"), engineer.AccessToken, later).Want(t, 201, &draft)
	if len(draft.Scope.Requirements) != 2 || draft.Status != "draft" {
		t.Fatalf("follow-up = %+v", draft)
	}
	f := signOff{t: t, srv: srv, by: engineer, p: p, review: confirmReview(t, srv, engineer, p, draft)}
	supersede := func(a assignment) map[string]any {
		input := f.decision(a, "changes_required")
		input["supersedesDecisionId"], input["reason"] = accepted.ID, "Customers are charged twice"
		return input
	}
	// QA cannot name a Decision Maker, and without one nothing is withdrawn.
	f.assign(engineer, "Eve", "decision_maker", "").WantError(t, 403, "AUTH_FORBIDDEN")
	f.by = owner
	advisor := f.assigned("Ana", "advisory_reviewer", "")
	narrow := f.assigned("Omar", "decision_maker", f.review.Scope.Requirements[0].BusinessAreaID)
	dana := f.assigned("Dana", "decision_maker", "")
	f.by = engineer
	for name, a := range map[string]assignment{"an advisory reviewer": advisor, "one area of a whole decision": narrow} {
		if res := f.record(supersede(a)); res.Status != 400 {
			t.Errorf("%s supersedes: %d %s", name, res.Status, res.Body)
		}
	}
	noReason := supersede(dana)
	delete(noReason, "reason")
	f.record(noReason).WantError(t, 400, "VALIDATION_FAILED")
	f.record(supersede(dana)).Want(t, 201, nil)

	var record closureDecisions
	srv.Do(t, "GET", f.path("/decisions"), engineer.AccessToken, nil).Want(t, 200, &record)
	if len(record.Decisions) != 1 || record.Decisions[0].SupersedesPriorID != accepted.ID ||
		record.Decisions[0].Reason != "Customers are charged twice" || len(record.Prior) != 1 ||
		record.Prior[0].ReviewID != s.review.ID || record.Prior[0].CompletedAt != original.Review.CompletedAt ||
		record.Prior[0].Overall.Status != "accepted_with_conditions" || len(record.Prior[0].Decisions) != 1 {
		t.Errorf("follow-up record = %+v", record)
	}
	if again := srv.Do(t, "GET", s.path("/summary"), owner.AccessToken, nil); string(again.Body) != string(completed.Body) {
		t.Errorf("original changed:\n%s\nwas\n%s", again.Body, completed.Body)
	}
	if got := commitments(t, srv, owner, p); len(got) != 1 || got[0].SupersededByDecisionID != record.Decisions[0].ID {
		t.Errorf("commitments = %+v", got)
	}
}

// The writes of assessment and verification that could still change a review
// after its completion, by QA and by the agent.
func TestCompletionFreezesCoverageAndProposals(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	thread := a.thread(t)
	c := checkout{t, a.srv, a.account, a.project, a.review}
	q := a.review.Scope.Requirements[0]
	a.selectFocus(t, thread.ID, map[string]any{"checkCriterionIds": []string{q.Criteria[0].ID, q.Criteria[1].ID}})
	dev := environment{tracker: a.tracker, id: a.environment}
	a.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}")}})
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)

	assess := func(i, j int) map[string]any {
		return map[string]any{"criteria": []any{a.assessed(i, j, "manual")}}
	}
	status, output := a.call(t, thread.ID, coverageTool, map[string]any{
		"criteria":   []any{a.assessed(0, 0, "manual"), a.assessed(1, 0, "missing")},
		"outOfScope": []any{map[string]any{"description": "Gift cards can be refunded twice", "reason": "Seen in the code"}},
	})
	if status != "succeeded" {
		t.Fatalf("%s = %s %s", coverageTool, status, output)
	}
	proposed := a.coverage(t, a.account)
	pending := proposed.Requirements[1].Criteria[0].Proposal.ID
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", a.account.AccessToken,
		map[string]any{"entryIds": []string{proposed.Requirements[0].Criteria[0].Proposal.ID}}).Want(t, 200, nil)
	unconfirmed := c.record(0, "met", nil)
	c.check(1, "met", nil)

	signOff{t: t, srv: a.srv, by: a.account, p: a.project, review: a.review}.complete().Want(t, 200, nil)
	coverage := a.coverage(t, a.account)
	attempts, _ := proposals(t, c)

	const frozen = "ACCEPTANCE_REVIEW_COMPLETED"
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", a.account.AccessToken, map[string]any{"entryIds": []string{pending}}).
		WantError(t, 409, frozen)
	for _, id := range []string{pending, coverage.Risks[0].ID} {
		a.srv.Do(t, "DELETE", a.coveragePath()+"/proposals/"+id, a.account.AccessToken, nil).WantError(t, 409, frozen)
	}
	c.confirm(unconfirmed).WantError(t, 409, frozen)
	c.reject("Too late", unconfirmed.ID).WantError(t, 409, frozen)
	a.srv.Do(t, "POST", c.path("/reverifications"), a.account.AccessToken, map[string]any{"agreementRevision": 1,
		"requirementId": q.RequirementID, "criterionId": q.Criteria[1].ID, "reason": "Changed"}).WantError(t, 409, frozen)

	for name, input := range map[string]map[string]any{
		coverageTool: assess(0, 1),
		resultsTool: {"results": []any{map[string]any{"requirementId": q.RequirementID, "criterionId": q.Criteria[1].ID,
			"result": "failed", "observation": "Charged twice", "testRunIds": []string{run.ID}}}},
	} {
		if status, output := a.call(t, thread.ID, name, input); status != "failed" || !strings.Contains(output, "completed") {
			t.Errorf("%s after completion = %s %s", name, status, output)
		}
	}

	if got := a.coverage(t, a.account); !reflect.DeepEqual(got, coverage) {
		t.Errorf("coverage changed: %+v, was %+v", got, coverage)
	}
	if got, _ := proposals(t, c); !reflect.DeepEqual(got, attempts) {
		t.Errorf("attempts changed: %+v, were %+v", got, attempts)
	}
}
