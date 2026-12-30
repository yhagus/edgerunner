package platform_test

import (
	"crypto/rand"
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

const (
	contextTool  = "get_acceptance_context"
	coverageTool = "record_coverage_assessment"

	availabilityScenario = "scenarios/availability.md"
	availabilitySpec     = "tests/api/availability.spec.ts"
)

type acceptanceFocus struct {
	ReviewID, ReviewName, BusinessAreaID, BusinessAreaName, TestingFocus string
	AgreementRevision                                                    int
	BusinessAreaInScope                                                  bool
}

type acceptanceCoverage struct {
	AgreementRevision int
	Requirements      []struct {
		RequirementID, Reference, Priority, BusinessAreaID string
		Criteria                                           []coveredCriterion
	}
	Risks []struct{ ID, Description, Reason string }
}

type coveredCriterion struct {
	CriterionID, Text, State string
	Confirmed, Proposal      *coverageEntry
}

type coverageEntry struct {
	ID, Coverage, Note, ProposedByName, ConfirmedByName string
	Assets                                              []linkedAsset
}

// agentContext is what get_acceptance_context answers.
type agentContext struct {
	Review struct {
		ID                string
		AgreementRevision int
	}
	BusinessArea, TestingFocus string
	Requirements               []struct {
		RequirementID, Reference, Priority, Outcome string
		Criteria                                    []struct {
			CriterionID, Text, State, Coverage string
			LatestEvidence                     *struct{ Result, Observation string }
		}
	}
	Exclusions     []string
	OpenConditions []struct{ Commitment, Owner, DueOn string }
	Regressions    []struct{ Reference, Status string }
}

// assistance is a chat stage with a confirmed review of PAY-001 and PAY-002,
// each in an area of its own.
type assistance struct {
	chatStage
	review acceptanceReview
}

func newAssistance(t *testing.T) assistance {
	t.Helper()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	first, second := libraryRequirement(t, c.srv, c.account, c.project, "PAY-001"), libraryRequirement(t, c.srv, c.account, c.project, "PAY-002")
	draft := createReview(t, c.srv, c.account, c.project, map[string]any{"requirementIds": []string{first.ID, second.ID}})
	return assistance{c, confirmReview(t, c.srv, c.account, c.project, draft)}
}

func (a assistance) focusPath(thread string) string {
	return a.threads() + "/" + thread + "/acceptance-focus"
}

func (a assistance) selectFocus(t *testing.T, thread string, fields map[string]any) acceptanceFocus {
	t.Helper()
	body := map[string]any{"reviewId": a.review.ID}
	for name, value := range fields {
		body[name] = value
	}
	var view struct{ Focus acceptanceFocus }
	a.srv.Do(t, "PUT", a.focusPath(thread), a.account.AccessToken, body).Want(t, 200, &view)
	return view.Focus
}

func (a assistance) coveragePath() string {
	return reviewPath(a.project, a.review) + "/coverage"
}

func (a assistance) coverage(t *testing.T, by support.Account) acceptanceCoverage {
	t.Helper()
	var read acceptanceCoverage
	a.srv.Do(t, "GET", a.coveragePath(), by.AccessToken, nil).Want(t, 200, &read)
	return read
}

func states(c acceptanceCoverage) []string {
	var got []string
	for _, q := range c.Requirements {
		for _, criterion := range q.Criteria {
			got = append(got, criterion.State)
		}
	}
	return got
}

// call runs a turn in which the agent makes one tool call and returns it.
func (a assistance) call(t *testing.T, thread, name string, input map[string]any) (status, output string) {
	t.Helper()
	// The script is matched against the prompt, which is new for each call.
	prompt := "Assess " + rand.Text()
	a.stack.ScriptRunner(t, fake.Script{Match: prompt, Turn: []fake.Step{platformTool(name, input)}})
	turn := a.ask(t, thread, a.account, prompt)
	if turn.Status != "completed" || len(turn.Items) != 1 {
		t.Fatalf("turn = %+v", turn)
	}
	return turn.Items[0].Tool.Status, turn.Items[0].Tool.Output
}

func (a assistance) context(t *testing.T, thread string) agentContext {
	t.Helper()
	status, output := a.call(t, thread, contextTool, map[string]any{})
	var read agentContext
	if status != "succeeded" || json.Unmarshal([]byte(output), &read) != nil {
		t.Fatalf("%s = %s %s", contextTool, status, output)
	}
	return read
}

func (a assistance) assessed(i, j int, coverage string, assets ...string) map[string]any {
	q := a.review.Scope.Requirements[i]
	return map[string]any{"requirementId": q.RequirementID, "criterionId": q.Criteria[j].ID, "coverage": coverage, "assets": assets}
}

func (a assistance) references(read agentContext) []string {
	var got []string
	for _, q := range read.Requirements {
		got = append(got, q.Reference)
	}
	return got
}

func TestSelectionKeepsTheAgentOnTheCurrentAgreement(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	thread := a.thread(t)

	var none struct{ Focus *acceptanceFocus }
	a.srv.Do(t, "GET", a.focusPath(thread.ID), a.account.AccessToken, nil).Want(t, 200, &none)
	if none.Focus != nil {
		t.Errorf("focus = %+v, want none", none.Focus)
	}
	if status, output := a.call(t, thread.ID, contextTool, map[string]any{}); status != "failed" || !strings.Contains(output, "No Acceptance Review is selected") {
		t.Errorf("without a selection: %s %s", status, output)
	}

	refunds := a.review.Scope.Requirements[1]
	focus := a.selectFocus(t, thread.ID, map[string]any{"businessAreaId": refunds.BusinessAreaID, "testingFocus": "  Refund edge cases "})
	want := acceptanceFocus{ReviewID: a.review.ID, ReviewName: "Checkout", BusinessAreaID: refunds.BusinessAreaID, BusinessAreaName: refunds.BusinessAreaName,
		TestingFocus: "Refund edge cases", AgreementRevision: 1, BusinessAreaInScope: true}
	if focus != want {
		t.Errorf("focus = %+v, want %+v", focus, want)
	}
	read := a.context(t, thread.ID)
	if read.BusinessArea != refunds.BusinessAreaName || read.TestingFocus != "Refund edge cases" || !slices.Equal(a.references(read), []string{"PAY-002"}) ||
		read.Requirements[0].Priority == "" || read.Requirements[0].Criteria[0].State != "awaiting_verification" || read.Requirements[0].Criteria[0].Coverage != "unassessed" {
		t.Errorf("context = %+v", read)
	}

	// A pending Scope Change stays out; once approved it applies.
	change := propose(t, a.srv, a.account, a.project, a.review, map[string]any{"removals": []string{refunds.RequirementID}})
	a.selectFocus(t, thread.ID, nil)
	if got := a.references(a.context(t, thread.ID)); !slices.Equal(got, []string{"PAY-001", "PAY-002"}) {
		t.Errorf("with a pending change: %v", got)
	}
	a.selectFocus(t, thread.ID, map[string]any{"businessAreaId": refunds.BusinessAreaID})
	decide(t, a.srv, a.account, a.project, a.review, change, "approved").Want(t, 200, nil)
	if read := a.context(t, thread.ID); read.Review.AgreementRevision != 2 || len(read.Requirements) != 0 {
		t.Errorf("after the approval: %+v", read)
	}
	var stale struct{ Focus acceptanceFocus }
	a.srv.Do(t, "GET", a.focusPath(thread.ID), a.account.AccessToken, nil).Want(t, 200, &stale)
	if stale.Focus.BusinessAreaInScope || stale.Focus.BusinessAreaName != refunds.BusinessAreaName || stale.Focus.AgreementRevision != 2 {
		t.Errorf("stale focus = %+v", stale.Focus)
	}
	a.srv.Do(t, "PUT", a.focusPath(thread.ID), a.account.AccessToken, map[string]any{"reviewId": a.review.ID, "businessAreaId": refunds.BusinessAreaID}).
		WantError(t, 400, "VALIDATION_FAILED")

	a.srv.Do(t, "DELETE", a.focusPath(thread.ID), a.account.AccessToken, nil).Want(t, 204, nil)
	a.srv.Do(t, "GET", a.focusPath(thread.ID), a.account.AccessToken, nil).Want(t, 200, &none)
	if none.Focus != nil {
		t.Errorf("focus = %+v, want none", none.Focus)
	}

	draft := createReview(t, a.srv, a.account, a.project, map[string]any{"name": "Next", "deliveryOrder": 2})
	a.srv.Do(t, "PUT", a.focusPath(thread.ID), a.account.AccessToken, map[string]any{"reviewId": draft.ID}).WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_CONFIRMED")
	a.srv.Do(t, "PUT", a.focusPath(thread.ID), a.account.AccessToken, map[string]any{"reviewId": unknownID}).WantError(t, 404, "NOT_FOUND")
}

func TestContextCarriesEvidenceAndOpenConditions(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	c := checkout{t: t, srv: a.srv, by: a.account, p: a.project, review: a.review}
	c.check(0, "met", nil)
	c.check(0, "failed", map[string]any{"observation": "Charged twice"})
	var assigned struct{ ID string }
	a.srv.Do(t, "POST", c.path("/responsibilities"), a.account.AccessToken,
		map[string]any{"responsibility": "decision_maker", "participant": "Dana, Finance"}).Want(t, 201, &assigned)
	a.srv.Do(t, "POST", c.path("/decisions"), a.account.AccessToken, map[string]any{"assignmentId": assigned.ID, "agreementRevision": 1,
		"outcome": "accepted_with_conditions", "decidedOn": "2026-03-04", "evidence": "Email",
		"conditions": []map[string]any{{"commitment": "Send receipts", "owner": "Sam", "dueOn": "2026-04-01"}}}).Want(t, 201, nil)
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)

	read := a.context(t, thread.ID)
	first := read.Requirements[0]
	if first.Outcome != "changes_required" || first.Criteria[0].LatestEvidence == nil || first.Criteria[0].LatestEvidence.Observation != "Charged twice" {
		t.Errorf("first = %+v", first)
	}
	if len(read.Regressions) != 1 || read.Regressions[0].Reference != "PAY-001" || read.Regressions[0].Status != "previously_working" {
		t.Errorf("regressions = %+v", read.Regressions)
	}
	if len(read.OpenConditions) != 1 || read.OpenConditions[0].Commitment != "Send receipts" || read.OpenConditions[0].DueOn != "2026-04-01" {
		t.Errorf("conditions = %+v", read.OpenConditions)
	}
}

func TestOpenConditionsAreThoseThatStillHold(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	s := signOff{t: t, srv: a.srv, by: a.account, p: a.project, review: a.review}
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)
	open := func() int {
		t.Helper()
		return len(a.context(t, thread.ID).OpenConditions)
	}

	dana := s.assigned("Dana", "decision_maker", "")
	accepted := s.decide(dana, "accepted_with_conditions")
	if got := open(); got != 1 {
		t.Fatalf("after the decision: %d conditions", got)
	}
	s.srv.Do(t, "POST", s.path("/responsibilities/"+dana.ID+"/revoke"), a.account.AccessToken, map[string]any{}).Want(t, 200, nil)
	if got := open(); got != 0 {
		t.Errorf("revoked assignment: %d conditions", got)
	}

	eve := s.assigned("Eve", "decision_maker", "")
	accepted = s.decide(eve, "accepted_with_conditions")
	s.complete().Want(t, 200, nil)
	var draft acceptanceReview
	a.srv.Do(t, "POST", s.path("/follow-ups"), a.account.AccessToken, map[string]any{"name": "Later", "deliveryOrder": 2}).
		Want(t, 201, &draft)
	f := signOff{t: t, srv: a.srv, by: a.account, p: a.project, review: confirmReview(t, a.srv, a.account, a.project, draft)}
	input := f.decision(f.assigned("Eve", "decision_maker", ""), "changes_required")
	input["supersedesDecisionId"], input["reason"] = accepted.ID, "Customers are charged twice"
	if got := open(); got != 1 {
		t.Fatalf("completed review: %d conditions", got)
	}
	f.record(input).Want(t, 201, nil)
	if got := open(); got != 0 {
		t.Errorf("superseded decision: %d conditions", got)
	}
}

func TestOpenConditionsNeedTheCurrentAgreement(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	s := signOff{t: t, srv: a.srv, by: a.account, p: a.project, review: a.review}
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)
	s.decide(s.assigned("Dana", "decision_maker", ""), "accepted_with_conditions")
	change := propose(t, a.srv, a.account, a.project, a.review,
		map[string]any{"removals": []string{a.review.Scope.Requirements[1].RequirementID}})
	decide(t, a.srv, a.account, a.project, a.review, change, "approved").Want(t, 200, nil)
	if got := a.context(t, thread.ID).OpenConditions; len(got) != 0 {
		t.Errorf("conditions of a decision on an earlier agreement = %+v", got)
	}
}

func TestCoverageNeedsMappedChecksAndQAConfirmation(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)

	if got := states(a.coverage(t, a.account)); !slices.Equal(got, []string{"unassessed", "unassessed", "unassessed", "unassessed"}) {
		t.Errorf("states = %v", got)
	}

	// Refused calls record nothing.
	for _, refused := range []struct {
		input map[string]any
		want  string
	}{
		{map[string]any{}, "criteria: "},
		{map[string]any{"criteria": []any{a.assessed(0, 0, "covered")}}, "criteria.0.assets: "},
		{map[string]any{"criteria": []any{a.assessed(0, 0, "covered", "tests/api/gone.spec.ts")}}, "criteria.0.assets: "},
		{map[string]any{"criteria": []any{a.assessed(0, 0, "passed")}}, "criteria.0.coverage: "},
		{map[string]any{"criteria": []any{map[string]any{"requirementId": unknownID, "criterionId": unknownID, "coverage": "missing"}}}, "criteria.0.criterionId: "},
	} {
		if status, output := a.call(t, thread.ID, coverageTool, refused.input); status != "failed" || !strings.Contains(output, refused.want) {
			t.Errorf("%v = %s %s, want %q", refused.input, status, output, refused.want)
		}
	}

	status, output := a.call(t, thread.ID, coverageTool, map[string]any{
		"criteria": []any{
			a.assessed(0, 0, "covered", availabilitySpec, availabilityScenario),
			a.assessed(0, 1, "manual"),
			a.assessed(1, 0, "missing"),
		},
		"outOfScope": []any{map[string]any{"description": "Gift cards can be refunded twice", "reason": "Seen in the code"}},
	})
	if status != "succeeded" {
		t.Fatalf("%s = %s %s", coverageTool, status, output)
	}
	proposed := a.coverage(t, a.account)
	if got := states(proposed); !slices.Equal(got, []string{"unassessed", "unassessed", "unassessed", "unassessed"}) {
		t.Errorf("states of proposals = %v", got)
	}
	first := proposed.Requirements[0].Criteria[0].Proposal
	if first == nil || first.Coverage != "covered" || !reflect.DeepEqual(first.Assets, []linkedAsset{{availabilityScenario, true}, {availabilitySpec, true}}) ||
		len(proposed.Risks) != 1 || proposed.Risks[0].Description != "Gift cards can be refunded twice" {
		t.Fatalf("proposed = %+v", proposed)
	}
	// Risks are no part of the scope.
	if len(proposed.Requirements) != 2 {
		t.Errorf("requirements = %+v", proposed.Requirements)
	}

	// Another member sees neither the proposals, the risks nor the selection.
	member := a.srv.NewAccount(t, biz.RoleQAEngineer)
	a.srv.Share(t, a.project.ID, member)
	theirs := a.coverage(t, member)
	if theirs.Requirements[0].Criteria[0].Proposal != nil || len(theirs.Risks) != 0 {
		t.Errorf("another member sees %+v", theirs)
	}
	a.srv.Do(t, "GET", a.focusPath(thread.ID), member.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "PUT", a.focusPath(thread.ID), member.AccessToken, map[string]any{"reviewId": a.review.ID}).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "DELETE", a.focusPath(thread.ID), member.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", member.AccessToken, map[string]any{"entryIds": []string{first.ID}}).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "DELETE", a.coveragePath()+"/proposals/"+first.ID, member.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	a.srv.Do(t, "DELETE", a.coveragePath()+"/proposals/"+proposed.Risks[0].ID, a.account.AccessToken, nil).Want(t, 204, nil)
	entries := []string{first.ID, proposed.Requirements[0].Criteria[1].Proposal.ID, proposed.Requirements[1].Criteria[0].Proposal.ID}
	var confirmed acceptanceCoverage
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", a.account.AccessToken, map[string]any{"entryIds": entries}).Want(t, 200, &confirmed)
	want := []string{"covered", "manual", "missing", "unassessed"}
	if got := states(confirmed); !slices.Equal(got, want) || len(confirmed.Risks) != 0 {
		t.Errorf("states = %v, want %v; risks %+v", got, want, confirmed.Risks)
	}
	if got := states(a.coverage(t, member)); !slices.Equal(got, want) {
		t.Errorf("another member sees %v, want %v", got, want)
	}
	read := a.context(t, thread.ID)
	if got := read.Requirements[0].Criteria[0].Coverage; got != "covered" {
		t.Errorf("context coverage = %q", got)
	}

	// Confirmed coverage with a deleted file is a gap.
	removeAsset(t, a.srv, a.account, a.project, availabilitySpec)
	if got := a.coverage(t, a.account).Requirements[0].Criteria[0]; got.State != "partial" || got.Confirmed.Assets[1].Exists {
		t.Errorf("after one file went: %+v %+v", got, got.Confirmed)
	}
	removeAsset(t, a.srv, a.account, a.project, availabilityScenario)
	if got := a.coverage(t, a.account).Requirements[0].Criteria[0].State; got != "missing" {
		t.Errorf("after both files went: %q", got)
	}
}

func TestOutdatedCoverageAndRevokedAccess(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)
	if status, output := a.call(t, thread.ID, coverageTool, map[string]any{"criteria": []any{a.assessed(1, 0, "missing")}}); status != "succeeded" {
		t.Fatalf("%s %s", status, output)
	}
	entry := a.coverage(t, a.account).Requirements[1].Criteria[0].Proposal.ID

	change := propose(t, a.srv, a.account, a.project, a.review, map[string]any{"removals": []string{a.review.Scope.Requirements[1].RequirementID}})
	decide(t, a.srv, a.account, a.project, a.review, change, "approved").Want(t, 200, nil)
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", a.account.AccessToken, map[string]any{"entryIds": []string{entry}}).WantError(t, 409, "COVERAGE_OUTDATED")
	if status, output := a.call(t, thread.ID, coverageTool, map[string]any{"criteria": []any{a.assessed(1, 0, "missing")}}); status != "failed" {
		t.Errorf("assessing a removed requirement: %s %s", status, output)
	}

	// A viewer reads coverage but changes nothing; a removed member sees nothing.
	viewer := a.srv.SignIn(t, biz.RoleViewer)
	a.srv.Share(t, a.project.ID, viewer)
	a.coverage(t, viewer)
	a.srv.Do(t, "POST", a.coveragePath()+"/confirm", viewer.AccessToken, map[string]any{"entryIds": []string{entry}}).WantError(t, 403, "AUTH_FORBIDDEN")
	a.srv.Unshare(t, a.project.ID, viewer)
	a.srv.Do(t, "GET", a.coveragePath(), viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// A thread and a review of different Projects don't mix.
	other := createProject(t, a.srv, a.account, "other")
	a.srv.Do(t, "GET", "/api/v1/projects/"+other.ID+"/chat-threads/"+thread.ID+"/acceptance-focus", a.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "GET", "/api/v1/projects/"+other.ID+"/acceptance-reviews/"+a.review.ID+"/coverage", a.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	a.srv.Do(t, "DELETE", a.threads()+"/"+thread.ID, a.account.AccessToken, nil).Want(t, 204, nil)
}

func removeAsset(t *testing.T, srv *support.Server, by support.Account, p project, path string) {
	t.Helper()
	files := "/api/v1/projects/" + p.ID + "/qa-assets/file?path=" + url.QueryEscape(path)
	var file struct{ SHA string }
	srv.Do(t, "GET", files, by.AccessToken, nil).Want(t, 200, &file)
	srv.Do(t, "DELETE", files+"&version="+file.SHA, by.AccessToken, nil).Want(t, 200, nil)
}
