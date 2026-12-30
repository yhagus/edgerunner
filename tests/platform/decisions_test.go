package platform_test

import (
	"reflect"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// decisionRecord is what the decisions of an Acceptance Review look like.
type decisionRecord struct {
	ReviewID          string
	AgreementRevision int
	Overall           struct {
		Status                string
		AwaitingAssignmentIDs []string
		UncoveredAreas        []struct{ ID, Name string }
	}
	Assignments []assignment
	Decisions   []acceptanceDecision
}

type assignment struct {
	ID, Participant, Responsibility, BusinessAreaID, BusinessAreaName, CurrentDecisionID string
	InScope                                                                              bool
	AssignedBy                                                                           struct{ ID string }
	RevokedBy                                                                            *struct{ ID string }
}

type acceptanceDecision struct {
	ID, AssignmentID, DecisionMaker, Responsibility, BusinessAreaName, Outcome, DecidedOn, Evidence, SupersedesID string
	AgreementRevision                                                                                             int
	RecordedBy                                                                                                    struct{ ID string }
	Conditions                                                                                                    []struct{ ID, Commitment, Owner, DueOn string }
}

// signOff is a confirmed review of one requirement in each of the Business
// Areas Finance and Operations.
type signOff struct {
	t       *testing.T
	srv     *support.Server
	by      support.Account
	p       project
	review  acceptanceReview
	finance string
	ops     string
}

func newSignOff(t *testing.T, srv *support.Server, by support.Account, p project, ids []string) signOff {
	t.Helper()
	draft := createReview(t, srv, by, p, map[string]any{"requirementIds": ids})
	s := signOff{t: t, srv: srv, by: by, p: p, review: confirmReview(t, srv, by, p, draft)}
	for _, q := range s.review.Scope.Requirements {
		switch q.BusinessAreaName {
		case "Finance":
			s.finance = q.BusinessAreaID
		case "Operations":
			s.ops = q.BusinessAreaID
		}
	}
	return s
}

func signOffRequirements(t *testing.T, srv *support.Server, by support.Account, p project) []string {
	t.Helper()
	return slices.Concat(requirements(t, srv, by, p, "Finance", "essential", 1),
		requirements(t, srv, by, p, "Operations", "important", 1))
}

func (s signOff) path(suffix string) string { return reviewPath(s.p, s.review) + suffix }

func (s signOff) assign(by support.Account, participant, responsibility, areaID string) support.Response {
	s.t.Helper()
	return s.srv.Do(s.t, "POST", s.path("/responsibilities"), by.AccessToken,
		map[string]any{"participant": participant, "responsibility": responsibility, "businessAreaId": areaID})
}

func (s signOff) assigned(participant, responsibility, areaID string) assignment {
	s.t.Helper()
	var a assignment
	s.assign(s.by, participant, responsibility, areaID).Want(s.t, 201, &a)
	return a
}

func (s signOff) decision(a assignment, outcome string) map[string]any {
	input := map[string]any{"assignmentId": a.ID, "agreementRevision": s.review.AgreementRevision, "outcome": outcome,
		"decidedOn": "2026-03-05", "evidence": "Email from " + a.Participant}
	if outcome == "accepted_with_conditions" {
		input["conditions"] = []map[string]any{{"commitment": "Send receipts by email", "owner": "Sam", "dueOn": "2026-04-01"}}
	}
	return input
}

func (s signOff) record(input map[string]any) support.Response {
	s.t.Helper()
	return s.srv.Do(s.t, "POST", s.path("/decisions"), s.by.AccessToken, input)
}

func (s signOff) decide(a assignment, outcome string) acceptanceDecision {
	s.t.Helper()
	var d acceptanceDecision
	s.record(s.decision(a, outcome)).Want(s.t, 201, &d)
	return d
}

func (s signOff) read() decisionRecord {
	s.t.Helper()
	var got decisionRecord
	s.srv.Do(s.t, "GET", s.path("/decisions"), s.by.AccessToken, nil).Want(s.t, 200, &got)
	return got
}

func TestOverallDecisionPrecedence(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "precedence")
	ids := signOffRequirements(t, srv, owner, p)

	const (
		yes, but, no, later = "accepted", "accepted_with_conditions", "changes_required", "decision_deferred"
		awaiting            = "awaiting_outstanding_decisions"
	)
	// An empty answer is none; "-" leaves the responsibility unassigned.
	for _, tc := range []struct {
		name, finance, operations, advisory, want string
	}{
		{"nothing assigned", "-", "-", "-", awaiting},
		{"only advisory approval", "-", "-", yes, awaiting},
		{"no responses", "", "", "", awaiting},
		{"one mandatory missing", yes, "", yes, awaiting},
		{"one area without a Decision Maker", yes, "-", yes, awaiting},
		{"all accept", yes, yes, "", yes},
		{"a condition", yes, but, "", but},
		{"conditions with one missing", but, "", "", awaiting},
		{"deferred beats conditions", but, later, "", later},
		{"deferred beats missing", later, "", "", later},
		{"deferred beats an uncovered area", later, "-", "", later},
		{"changes beat deferred", later, no, "", no},
		{"changes beat missing", no, "", "", no},
		{"advisory dissent", yes, yes, no, yes},
		{"advisory deferral", yes, but, later, but},
		{"advisory conditions", yes, yes, but, yes},
		{"advisory changes with one missing", yes, "", no, awaiting},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSignOff(t, srv, owner, p, ids)
			for _, one := range []struct{ participant, responsibility, areaID, outcome string }{
				{"Dana", "decision_maker", s.finance, tc.finance},
				{"Omar", "decision_maker", s.ops, tc.operations},
				{"Ari", "advisory_reviewer", "", tc.advisory},
			} {
				if one.outcome == "-" {
					continue
				}
				a := s.assigned(one.participant, one.responsibility, one.areaID)
				if one.outcome != "" {
					s.decide(a, one.outcome)
				}
			}
			if got := s.read().Overall.Status; got != tc.want {
				t.Errorf("overall = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExternalDecisionsKeepAttributionAndHistory(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "attribution")
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))

	finance := s.assigned("Dana", "decision_maker", s.finance)
	everything := s.assigned("Omar", "decision_maker", "")
	s.assigned("Dana", "business_reviewer", "") // One person, several responsibilities.
	s.assign(owner, "dana", "decision_maker", s.finance).WantError(t, 409, "RESPONSIBILITY_ASSIGNED")

	got := s.read()
	if want := []string{finance.ID, everything.ID}; !slices.Equal(got.Overall.AwaitingAssignmentIDs, want) {
		t.Errorf("awaiting = %v, want %v", got.Overall.AwaitingAssignmentIDs, want)
	}
	if got.Assignments[0].BusinessAreaName != "Finance" || got.Assignments[0].AssignedBy.ID != owner.ID || !got.Assignments[0].InScope {
		t.Errorf("assignment = %+v", got.Assignments[0])
	}

	conditional := s.decide(finance, "accepted_with_conditions")
	deferred := s.decide(everything, "decision_deferred")
	if conditional.DecisionMaker != "Dana" || conditional.BusinessAreaName != "Finance" || conditional.DecidedOn != "2026-03-05" ||
		conditional.Evidence != "Email from Dana" || conditional.RecordedBy.ID != owner.ID || conditional.AgreementRevision != 1 {
		t.Errorf("decision = %+v", conditional)
	}
	later := s.decide(everything, "accepted")
	if later.SupersedesID != deferred.ID {
		t.Errorf("supersedes = %q, want %q", later.SupersedesID, deferred.ID)
	}

	got = s.read()
	if got.Overall.Status != "accepted_with_conditions" || len(got.Decisions) != 3 {
		t.Fatalf("record = %+v", got)
	}
	// What was said before stays as it was, conditions included.
	if !reflect.DeepEqual(got.Decisions[:2], []acceptanceDecision{conditional, deferred}) {
		t.Errorf("decisions = %+v, want %+v and %+v first", got.Decisions, conditional, deferred)
	}
	if c := got.Decisions[0].Conditions; len(c) != 1 || c[0].ID == "" || c[0].Commitment != "Send receipts by email" ||
		c[0].Owner != "Sam" || c[0].DueOn != "2026-04-01" {
		t.Errorf("conditions = %+v", c)
	}
	if got.Assignments[1].CurrentDecisionID != later.ID {
		t.Errorf("current decision = %q, want %q", got.Assignments[1].CurrentDecisionID, later.ID)
	}

	// The position of a revoked assignment no longer counts, but stays on record.
	var revoked assignment
	s.srv.Do(t, "POST", s.path("/responsibilities/"+finance.ID+"/revoke"), owner.AccessToken, map[string]any{}).Want(t, 200, &revoked)
	if revoked.RevokedBy == nil || revoked.RevokedBy.ID != owner.ID {
		t.Errorf("revoked = %+v", revoked)
	}
	s.srv.Do(t, "POST", s.path("/responsibilities/"+finance.ID+"/revoke"), owner.AccessToken, map[string]any{}).
		WantError(t, 404, "NOT_FOUND")
	s.record(s.decision(finance, "changes_required")).WantError(t, 400, "VALIDATION_FAILED")
	got = s.read()
	if got.Overall.Status != "accepted" || len(got.Decisions) != 3 || len(got.Assignments) != 3 {
		t.Errorf("after revocation = %+v", got)
	}
}

func TestScopeChangeRequiresDecisionsToBeReconsidered(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "reconsider")
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))
	finance := s.assigned("Dana", "decision_maker", s.finance)
	ops := s.assigned("Omar", "decision_maker", s.ops)
	s.decide(finance, "accepted")
	s.decide(ops, "changes_required")

	// Operations leaves the scope.
	i := slices.IndexFunc(s.review.Scope.Requirements, func(q scopeRequirement) bool { return q.BusinessAreaID == s.ops })
	change := propose(t, srv, owner, p, s.review, map[string]any{"removals": []string{s.review.Scope.Requirements[i].RequirementID}})
	decide(t, srv, owner, p, s.review, change, "approved").Want(t, 200, nil)

	got := s.read()
	if got.AgreementRevision != 2 || got.Overall.Status != "awaiting_outstanding_decisions" || got.Assignments[1].InScope ||
		!slices.Equal(got.Overall.AwaitingAssignmentIDs, []string{finance.ID}) || len(got.Decisions) != 2 {
		t.Errorf("after the change = %+v", got)
	}
	s.record(s.decision(finance, "accepted")).WantError(t, 409, "ACCEPTANCE_DECISION_OUTDATED")
	s.review.AgreementRevision = 2
	s.decide(finance, "accepted")
	if got := s.read().Overall.Status; got != "accepted" {
		t.Errorf("overall = %q, want accepted", got)
	}
}

func TestDecisionsNeedAuthorityAndCompleteInput(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, outsider := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	engineer, viewer := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleViewer)
	p := createProject(t, srv, owner, "authority")
	srv.Share(t, p.ID, engineer, viewer)
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))
	a := s.assigned("Dana", "decision_maker", "")

	s.assign(engineer, "Eve", "decision_maker", "").WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", s.path("/responsibilities/"+a.ID+"/revoke"), engineer.AccessToken, map[string]any{}).
		WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", s.path("/decisions"), viewer.AccessToken, s.decision(a, "accepted")).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", s.path("/decisions"), viewer.AccessToken, nil).Want(t, 200, nil)
	s.assign(outsider, "Eve", "decision_maker", "").WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", s.path("/decisions"), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", s.path("/decisions"), engineer.AccessToken, s.decision(a, "accepted")).Want(t, 201, nil)

	s.assign(owner, " ", "decision_maker", "").WantError(t, 400, "VALIDATION_FAILED")
	s.assign(owner, "Eve", "owner", "").WantError(t, 400, "VALIDATION_FAILED")
	s.assign(owner, "Eve", "decision_maker", a.ID).WantError(t, 400, "VALIDATION_FAILED")

	reviewer := s.assigned("Ana", "business_reviewer", "")
	condition := map[string]any{"commitment": "Retry payments", "owner": "Sam", "dueOn": "2026-04-01"}
	for name, fields := range map[string]map[string]any{
		"an unknown outcome":              {"outcome": "approved"},
		"no evidence":                     {"evidence": " "},
		"a future date":                   {"decidedOn": "2999-01-01"},
		"conditions missing":              {"outcome": "accepted_with_conditions"},
		"conditions on a plain approval":  {"conditions": []any{condition}},
		"a condition without an owner":    {"outcome": "accepted_with_conditions", "conditions": []any{map[string]any{"commitment": "x", "dueOn": "2026-04-01"}}},
		"a condition without a due date":  {"outcome": "accepted_with_conditions", "conditions": []any{map[string]any{"commitment": "x", "owner": "Sam"}}},
		"a due date before the decision":  {"outcome": "accepted_with_conditions", "conditions": []any{map[string]any{"commitment": "x", "owner": "Sam", "dueOn": "2026-01-01"}}},
		"a responsibility without a vote": {"assignmentId": reviewer.ID},
	} {
		input := s.decision(a, "accepted")
		for field, value := range fields {
			input[field] = value
		}
		if res := s.record(input); res.Status != 400 {
			t.Errorf("record with %s = %d, want 400", name, res.Status)
		}
	}

	draft := createReview(t, srv, owner, p, map[string]any{"requirementIds": []string{s.review.Scope.Requirements[0].RequirementID}})
	d := signOff{t: t, srv: srv, by: owner, p: p, review: draft}
	early := d.assigned("Dana", "decision_maker", "")
	d.record(d.decision(early, "accepted")).WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_CONFIRMED")
	if got := d.read(); got.Overall.Status != "awaiting_outstanding_decisions" || len(got.Overall.UncoveredAreas) != 0 {
		t.Errorf("draft = %+v", got.Overall)
	}
}
