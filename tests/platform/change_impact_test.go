package platform_test

import (
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const (
	baselinesTool = "get_change_baselines"
	impactTool    = "record_change_impact"
)

type changeImpactReport struct {
	Impacts []struct {
		ID, Reference, CriterionID, Priority, State, Reason string
		Outdated, Authorized                                bool
		Changes                                             []struct {
			RepositoryName, BaseCommit, HeadCommit string
			Files                                  []string
		}
		Prior *struct {
			AttemptID, Result string
			TestRuns          []struct {
				TestRunID string
				Commits   []struct{ RepositoryName, Ref, Commit string }
			}
		}
		TestSpecs []string
	}
	OutOfScope []struct{ ID, Description string }
}

type automaticResult struct {
	Started []struct {
		TestRunID, RuleID string
		CriterionIDs      []string
	}
	Excluded []struct{ CriterionID, Reason string }
}

type checkRuleList struct {
	Rules []struct {
		ID        string
		RevokedAt *string
		Checks    []struct{ TestRunID string }
	}
}

// changedDelivery is a confirmed review whose first criterion was met by a run
// of the commit base, and whose repository has moved on to head since.
type changedDelivery struct {
	assistance
	qa         checkout
	dev        environment
	base, head string
	thread     string
	run        testRun
}

func newChangedDelivery(t *testing.T) changedDelivery {
	t.Helper()
	stack := support.NewStack(t, localRemotes)
	c := newChatStage(t, stack, stack.Start(t))
	remote := support.NewRemote(t)
	base := remote.Commit(t, "main", "app/pay.txt", "one charge\n")
	repo := c.register(t, "Web", remote.URL, "")
	c.tracker.await(t, repo.ID, syncedAt(base))
	first, second := libraryRequirement(t, c.srv, c.account, c.project, "PAY-001"), libraryRequirement(t, c.srv, c.account, c.project, "PAY-002")
	draft := createReview(t, c.srv, c.account, c.project, map[string]any{"requirementIds": []string{first.ID, second.ID}})
	review := confirmReview(t, c.srv, c.account, c.project, draft)
	d := changedDelivery{assistance: assistance{c, review}, qa: checkout{t, c.srv, c.account, c.project, review},
		dev: environment{tracker: c.tracker, id: c.environment}, base: base}
	d.run = d.dev.awaitRun(t, d.dev.launch(t, nil).ID, finished)
	d.qa.check(0, "met", map[string]any{"testRunIds": []string{d.run.ID}})

	d.head = remote.Commit(t, "main", "app/pay.txt", "two charges\n")
	c.sync(t, repo.ID)
	c.tracker.await(t, repo.ID, syncedAt(d.head))

	d.thread = d.assistance.thread(t).ID
	d.selectFocus(t, d.thread, nil)
	if status, output := d.call(t, d.thread, coverageTool, map[string]any{"criteria": []any{
		d.assessed(0, 0, "covered", availabilitySpec),
	}}); status != "succeeded" {
		t.Fatalf("%s = %s %s", coverageTool, status, output)
	}
	proposal := d.coverage(t, d.account).Requirements[0].Criteria[0].Proposal
	d.srv.Do(t, "POST", d.coveragePath()+"/confirm", d.account.AccessToken,
		map[string]any{"entryIds": []string{proposal.ID}}).Want(t, 200, nil)
	return d
}

func (d changedDelivery) criterion(j int) string {
	return d.review.Scope.Requirements[0].Criteria[j].ID
}

func (d changedDelivery) do(t *testing.T, method, suffix string, body any) support.Response {
	t.Helper()
	return d.srv.Do(t, method, reviewPath(d.project, d.review)+suffix, d.account.AccessToken, body)
}

func (d changedDelivery) impact(j int, file string) map[string]any {
	q := d.review.Scope.Requirements[0]
	return map[string]any{
		"comparisons": []any{map[string]any{"repository": "Web", "base": d.base, "head": d.head}},
		"impacts": []any{map[string]any{"requirementId": q.RequirementID, "criterionId": d.criterion(j),
			"reason": "The payment code changed", "files": []any{map[string]any{"repository": "Web", "path": file}}}},
		"outOfScope": []any{map[string]any{"description": "Receipts may be sent twice"}},
	}
}

func (d changedDelivery) report(t *testing.T) changeImpactReport {
	t.Helper()
	var report changeImpactReport
	d.do(t, "GET", "/change-impact", nil).Want(t, 200, &report)
	return report
}

func (d changedDelivery) rule(t *testing.T, criteria ...string) string {
	t.Helper()
	var rule struct{ ID string }
	d.do(t, "POST", "/check-rules", map[string]any{"environmentId": d.dev.id, "criterionIds": criteria}).Want(t, 201, &rule)
	return rule.ID
}

func (d changedDelivery) automatic(t *testing.T, requestID string, criteria ...string) automaticResult {
	t.Helper()
	var result automaticResult
	d.do(t, "POST", "/automatic-checks", map[string]any{"criterionIds": criteria, "requestId": requestID}).Want(t, 200, &result)
	return result
}

func excluded(r automaticResult) []string {
	var got []string
	for _, e := range r.Excluded {
		got = append(got, e.Reason)
	}
	return got
}

func TestChangeImpactSuggestionsKeepConfirmedResults(t *testing.T) {
	t.Parallel()
	d := newChangedDelivery(t)

	status, output := d.call(t, d.thread, baselinesTool, map[string]any{})
	if status != "succeeded" || !strings.Contains(output, d.base) || !strings.Contains(output, "not proof") {
		t.Fatalf("%s = %s %s", baselinesTool, status, output)
	}
	if status, output := d.call(t, d.thread, impactTool, d.impact(0, "app/other.txt")); status != "failed" || !strings.Contains(output, "impacts.0.files.0") {
		t.Fatalf("unchanged file = %s %s", status, output)
	}
	if status, output := d.call(t, d.thread, impactTool, d.impact(0, "app/pay.txt")); status != "succeeded" {
		t.Fatalf("%s = %s %s", impactTool, status, output)
	}

	report := d.report(t)
	if len(report.Impacts) != 1 || len(report.OutOfScope) != 1 {
		t.Fatalf("report = %+v", report)
	}
	got := report.Impacts[0]
	if got.State != "met" || got.Authorized || got.Outdated || got.Reason != "The payment code changed" ||
		len(got.Changes) != 1 || got.Changes[0].BaseCommit != d.base || got.Changes[0].HeadCommit != d.head ||
		!slices.Equal(got.Changes[0].Files, []string{"app/pay.txt"}) || !slices.Equal(got.TestSpecs, []string{availabilitySpec}) ||
		got.Prior == nil || len(got.Prior.TestRuns) != 1 || got.Prior.TestRuns[0].TestRunID != d.run.ID ||
		len(got.Prior.TestRuns[0].Commits) != 1 || got.Prior.TestRuns[0].Commits[0].Commit != d.base {
		t.Errorf("impact = %+v", got)
	}

	// The suggestion is as private as the chat that made it.
	member := d.srv.NewAccount(t, biz.RoleQAEngineer)
	d.srv.Share(t, d.project.ID, member)
	var theirs changeImpactReport
	d.srv.Do(t, "GET", reviewPath(d.project, d.review)+"/change-impact", member.AccessToken, nil).Want(t, 200, &theirs)
	if len(theirs.Impacts) != 0 || len(theirs.OutOfScope) != 0 {
		t.Errorf("another member sees %+v", theirs)
	}

	d.do(t, "DELETE", "/change-impact/"+got.ID, nil).Want(t, 204, nil)
	if left := d.report(t); len(left.Impacts) != 0 {
		t.Errorf("after dismissal = %+v", left)
	}

	// A completed review takes no new rule and starts nothing under an old one.
	if status, output := d.call(t, d.thread, impactTool, d.impact(0, "app/pay.txt")); status != "succeeded" {
		t.Fatalf("%s = %s %s", impactTool, status, output)
	}
	kept := d.report(t).Impacts[0].ID
	d.rule(t, d.criterion(0))
	d.do(t, "POST", "/complete", map[string]any{"agreementRevision": d.review.AgreementRevision}).Want(t, 200, nil)
	d.do(t, "DELETE", "/change-impact/"+kept, nil).WantError(t, 409, "ACCEPTANCE_REVIEW_COMPLETED")
	d.do(t, "POST", "/check-rules", map[string]any{"environmentId": d.dev.id, "criterionIds": []string{d.criterion(0)}}).
		WantError(t, 409, "ACCEPTANCE_REVIEW_COMPLETED")
	d.do(t, "POST", "/automatic-checks", map[string]any{"criterionIds": []string{d.criterion(0)}}).
		WantError(t, 409, "ACCEPTANCE_REVIEW_COMPLETED")
	if status, output := d.call(t, d.thread, impactTool, d.impact(0, "app/pay.txt")); status != "failed" || !strings.Contains(output, "completed") {
		t.Errorf("record on a completed review = %s %s", status, output)
	}
}

func TestAutomaticChecksStayWithinCurrentAuthorization(t *testing.T) {
	t.Parallel()
	d := newChangedDelivery(t)
	covered, uncovered := d.criterion(0), d.criterion(1)

	if got := d.automatic(t, "", covered); len(got.Started) != 0 || !slices.Equal(excluded(got), []string{"NOT_AUTHORIZED"}) {
		t.Errorf("without a rule = %+v", got)
	}

	rule := d.rule(t, covered)
	got := d.automatic(t, "one", covered, uncovered)
	if len(got.Started) != 1 || got.Started[0].RuleID != rule || !slices.Equal(got.Started[0].CriterionIDs, []string{covered}) ||
		!slices.Equal(excluded(got), []string{"NOT_AUTHORIZED"}) {
		t.Fatalf("allowed and excluded = %+v", got)
	}
	run := d.dev.awaitRun(t, got.Started[0].TestRunID, finished)
	if run.LaunchedBy == nil || run.LaunchedBy.ID != d.account.ID || !slices.Equal(run.Files, []string{availabilitySpec}) {
		t.Errorf("run = %+v", run)
	}
	if again := d.automatic(t, "one", covered); len(again.Started) != 1 || again.Started[0].TestRunID != run.ID {
		t.Errorf("retried = %+v", again)
	}

	// The agent starts what the prompting user's rules allow, and no more.
	status, output := d.call(t, d.thread, impactTool, d.impact(0, "app/pay.txt"))
	var list checkRuleList
	d.do(t, "GET", "/check-rules", nil).Want(t, 200, &list)
	if status != "succeeded" || len(list.Rules) != 1 || len(list.Rules[0].Checks) != 2 ||
		!strings.Contains(output, list.Rules[0].Checks[1].TestRunID) || !d.report(t).Impacts[0].Authorized {
		t.Fatalf("automatic run = %s %s %+v", status, output, list)
	}

	// Another member does not run under the rule, nor own what it starts.
	member := d.srv.NewAccount(t, biz.RoleQAEngineer)
	d.srv.Share(t, d.project.ID, member)
	var theirs automaticResult
	d.srv.Do(t, "POST", reviewPath(d.project, d.review)+"/automatic-checks", member.AccessToken,
		map[string]any{"criterionIds": []string{covered}}).Want(t, 200, &theirs)
	if len(theirs.Started) != 0 || !slices.Equal(excluded(theirs), []string{"NOT_AUTHORIZED"}) {
		t.Errorf("another member = %+v", theirs)
	}

	d.do(t, "POST", "/check-rules/"+rule+"/revoke", map[string]any{}).Want(t, 200, nil)
	if got := d.automatic(t, "two", covered); len(got.Started) != 0 || !slices.Equal(excluded(got), []string{"REVOKED"}) {
		t.Errorf("revoked rule = %+v", got)
	}

	// Leaving the Project ends a member's rules.
	var theirRule struct{ ID string }
	d.srv.Do(t, "POST", reviewPath(d.project, d.review)+"/check-rules", member.AccessToken,
		map[string]any{"environmentId": d.dev.id, "criterionIds": []string{covered}}).Want(t, 201, &theirRule)
	d.srv.Do(t, "DELETE", membersPath(d.project.ID)+"/"+member.ID, d.account.AccessToken, nil).Want(t, 204, nil)
	d.do(t, "GET", "/check-rules", nil).Want(t, 200, &list)
	if len(list.Rules) != 2 || list.Rules[1].RevokedAt == nil {
		t.Errorf("rules after removal = %+v", list)
	}

	d.rule(t, covered)
	d.stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "user_acceptance:read", "user_acceptance:create", "user_acceptance:update")
	if got := d.automatic(t, "three", covered); len(got.Started) != 0 || !slices.Equal(excluded(got), []string{"FORBIDDEN"}) {
		t.Errorf("revoked permission = %+v", got)
	}

	// Neither the changes nor the runs touched the confirmed result, and a
	// correction keeps what failed.
	d.qa.check(0, "failed", nil)
	d.qa.check(0, "met", nil)
	all, _ := proposals(t, d.qa)
	if len(all) != 3 {
		t.Errorf("attempts = %+v", all)
	}
}
