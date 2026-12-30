package platform_test

import (
	"reflect"
	"sync"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// scopeChange is a Scope Change as the API returns it.
type scopeChange struct {
	ID, ReviewID, Status, Reason, Representative, RaisedOn, SupersedesID string
	AgreementRevision                                                    int
	Outdated                                                             bool
	ResponsiblePeople                                                    []string
	ProposedBy                                                           struct{ Name string }
	Changes                                                              []struct {
		Kind          string
		Before, After *scopeRequirement
	}
	Decision *struct {
		Outcome, Evidence, DecidedOn string
		RecordedBy                   struct{ Name string }
		RecordedAt                   string
		Revision                     int
	}
}

func scopeChangesPath(p project, r acceptanceReview) string {
	return reviewPath(p, r) + "/scope-changes"
}

// proposal is a Scope Change against the current agreement of r.
func proposal(r acceptanceReview, fields map[string]any) map[string]any {
	input := map[string]any{"agreementRevision": r.AgreementRevision, "reason": "Finance dropped the refunds",
		"representative": "Dana, Finance", "responsiblePeople": []string{"Sam (QA)", "Dana"}, "raisedOn": "2026-03-02"}
	for name, value := range fields {
		input[name] = value
	}
	return input
}

func propose(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview, fields map[string]any) scopeChange {
	t.Helper()
	var c scopeChange
	srv.Do(t, "POST", scopeChangesPath(p, r), by.AccessToken, proposal(r, fields)).Want(t, 201, &c)
	return c
}

func decide(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview, c scopeChange, outcome string) support.Response {
	t.Helper()
	return srv.Do(t, "POST", scopeChangesPath(p, r)+"/"+c.ID+"/decision", by.AccessToken,
		map[string]any{"outcome": outcome, "evidence": "Email from Dana", "decidedOn": "2026-03-04"})
}

func scopeChanges(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview) []scopeChange {
	t.Helper()
	var list []scopeChange
	srv.Do(t, "GET", scopeChangesPath(p, r), by.AccessToken, nil).Want(t, 200, &list)
	return list
}

func agreements(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview) []acceptanceAgreement {
	t.Helper()
	var list []acceptanceAgreement
	srv.Do(t, "GET", reviewPath(p, r)+"/agreements", by.AccessToken, nil).Want(t, 200, &list)
	return list
}

// agreedReview is a confirmed review of PAY-001 and PAY-002 in a new Project.
func agreedReview(t *testing.T, srv *support.Server, by support.Account, slug string) (project, acceptanceReview) {
	t.Helper()
	p := createProject(t, srv, by, slug)
	first, second := libraryRequirement(t, srv, by, p, "PAY-001"), libraryRequirement(t, srv, by, p, "PAY-002")
	draft := createReview(t, srv, by, p, map[string]any{"requirementIds": []string{first.ID, second.ID}})
	return p, confirmReview(t, srv, by, p, draft)
}

func TestScopeChangeCountsOnlyOnceApproved(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p, r := agreedReview(t, srv, qa, "removal")
	removed := r.Scope.Requirements[0]

	c := propose(t, srv, qa, p, r, map[string]any{"removals": []string{removed.RequirementID}})
	if c.Status != "pending" || c.Outdated || c.AgreementRevision != 1 || c.Representative != "Dana, Finance" || c.RaisedOn != "2026-03-02" ||
		!reflect.DeepEqual(c.ResponsiblePeople, []string{"Sam (QA)", "Dana"}) || c.ProposedBy.Name == "" || c.Decision != nil ||
		len(c.Changes) != 1 || c.Changes[0].Kind != "removal" || c.Changes[0].After != nil || !reflect.DeepEqual(*c.Changes[0].Before, removed) {
		t.Fatalf("proposed = %+v", c)
	}
	if pending := readReview(t, srv, qa, p, r); pending.AgreementRevision != 1 || !reflect.DeepEqual(pending.Scope, r.Scope) {
		t.Errorf("review with a pending change = %+v, want the agreed %+v", pending, r)
	}

	var approved scopeChange
	decide(t, srv, qa, p, r, c, "approved").Want(t, 200, &approved)
	if d := approved.Decision; approved.Status != "approved" || d == nil || d.Outcome != "approved" || d.Evidence != "Email from Dana" ||
		d.DecidedOn != "2026-03-04" || d.RecordedBy.Name == "" || d.RecordedAt == "" || d.Revision != 2 {
		t.Fatalf("approved = %+v", approved)
	}
	current := readReview(t, srv, qa, p, r)
	if included, _ := references(current.Scope); current.AgreementRevision != 2 || !reflect.DeepEqual(included, []string{"PAY-002"}) ||
		!reflect.DeepEqual(current.OriginalAgreement, r.OriginalAgreement) {
		t.Errorf("current = %+v", current)
	}
	history := agreements(t, srv, qa, p, r)
	if len(history) != 2 || !reflect.DeepEqual(history[0], *r.OriginalAgreement) || history[1].Revision != 2 ||
		!reflect.DeepEqual(history[1].Scope, current.Scope) {
		t.Errorf("history = %+v", history)
	}
	// A repeated decision changes nothing.
	decide(t, srv, qa, p, r, c, "approved").WantError(t, 409, "SCOPE_CHANGE_DECIDED")
	decide(t, srv, qa, p, r, c, "rejected").WantError(t, 409, "SCOPE_CHANGE_DECIDED")
	if got := agreements(t, srv, qa, p, r); len(got) != 2 {
		t.Errorf("agreements after repeats = %+v", got)
	}
}

func TestRejectedAndOutdatedScopeChangesLeaveTheAgreement(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p, r := agreedReview(t, srv, qa, "stale")
	first, second := r.Scope.Requirements[0], r.Scope.Requirements[1]

	rejected := propose(t, srv, qa, p, r, map[string]any{"removals": []string{first.RequirementID}})
	decide(t, srv, qa, p, r, rejected, "rejected").Want(t, 200, nil)
	decide(t, srv, qa, p, r, rejected, "approved").WantError(t, 409, "SCOPE_CHANGE_DECIDED")
	if got := readReview(t, srv, qa, p, r); got.AgreementRevision != 1 || !reflect.DeepEqual(got.Scope, r.Scope) {
		t.Errorf("after rejection = %+v", got)
	}

	stale := propose(t, srv, qa, p, r, map[string]any{"removals": []string{first.RequirementID}})
	other := propose(t, srv, qa, p, r, map[string]any{"removals": []string{second.RequirementID}})
	decide(t, srv, qa, p, r, other, "approved").Want(t, 200, nil)
	decide(t, srv, qa, p, r, stale, "approved").WantError(t, 409, "SCOPE_CHANGE_OUTDATED")
	// Nor can a proposal be made against the agreement that was.
	srv.Do(t, "POST", scopeChangesPath(p, r), qa.AccessToken, proposal(r, map[string]any{"removals": []string{first.RequirementID}})).
		WantError(t, 409, "SCOPE_CHANGE_OUTDATED")

	current := readReview(t, srv, qa, p, r)
	replacement := propose(t, srv, qa, p, current, map[string]any{"removals": []string{first.RequirementID}, "supersedesId": stale.ID})
	decide(t, srv, qa, p, r, stale, "rejected").WantError(t, 409, "SCOPE_CHANGE_DECIDED")
	for _, superseded := range []string{stale.ID, rejected.ID, other.ID} {
		srv.Do(t, "POST", scopeChangesPath(p, r), qa.AccessToken,
			proposal(current, map[string]any{"removals": []string{first.RequirementID}, "supersedesId": superseded})).
			WantError(t, 409, "SCOPE_CHANGE_DECIDED")
	}
	statuses := map[string]string{}
	for _, c := range scopeChanges(t, srv, qa, p, r) {
		statuses[c.ID] = c.Status
		if c.Outdated {
			t.Errorf("%s is outdated: %+v", c.Status, c)
		}
	}
	want := map[string]string{rejected.ID: "rejected", stale.ID: "superseded", other.ID: "approved", replacement.ID: "pending"}
	if !reflect.DeepEqual(statuses, want) || replacement.SupersedesID != stale.ID {
		t.Errorf("statuses = %v, want %v", statuses, want)
	}
}

func TestSimultaneousApprovalsMakeOneRevision(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p, r := agreedReview(t, srv, qa, "race")
	changes := []scopeChange{
		propose(t, srv, qa, p, r, map[string]any{"removals": []string{r.Scope.Requirements[0].RequirementID}}),
		propose(t, srv, qa, p, r, map[string]any{"removals": []string{r.Scope.Requirements[1].RequirementID}}),
	}
	statuses := make([]int, 4)
	var group sync.WaitGroup
	for i := range statuses {
		group.Go(func() { statuses[i] = decide(t, srv, qa, p, r, changes[i%2], "approved").Status })
	}
	group.Wait()
	approved := 0
	for _, status := range statuses {
		if status == 200 {
			approved++
		}
	}
	if got := agreements(t, srv, qa, p, r); approved != 1 || len(got) != 2 || len(got[1].Scope.Requirements) != 1 {
		t.Errorf("statuses = %v, agreements = %+v", statuses, got)
	}
}

func TestChangedWordingStartsANewWordingRevision(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p, r := agreedReview(t, srv, qa, "wording")
	added := libraryRequirement(t, srv, qa, p, "GIFT-001")
	kept, retitled := r.Scope.Requirements[0], r.Scope.Requirements[1]
	reworded := kept
	reworded.Criteria = []acceptanceCriterion{kept.Criteria[0], kept.Criteria[1]}
	reworded.Criteria[0].Text = "The customer is refunded within a day"
	retitled.Title = "Cancel within an hour"

	c := propose(t, srv, qa, p, r, map[string]any{"additions": []string{added.ID}, "revisions": []any{edit(reworded), edit(retitled)}})
	kinds := []string{}
	for _, change := range c.Changes {
		kinds = append(kinds, change.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{"revision", "revision", "addition"}) || c.Changes[0].Before.Criteria[0].Text != kept.Criteria[0].Text ||
		c.Changes[0].After.Criteria[0].Text != reworded.Criteria[0].Text || c.Changes[2].Before != nil {
		t.Fatalf("changes = %+v", c.Changes)
	}
	decide(t, srv, qa, p, r, c, "approved").Want(t, 200, nil)

	var got [][]int
	var current struct {
		Scope struct {
			Requirements []struct {
				Reference string
				Criteria  []struct{ WordingRevision int }
			}
		}
	}
	srv.Do(t, "GET", reviewPath(p, r), qa.AccessToken, nil).Want(t, 200, &current)
	for _, q := range current.Scope.Requirements {
		var revisions []int
		for _, criterion := range q.Criteria {
			revisions = append(revisions, criterion.WordingRevision)
		}
		got = append(got, revisions)
	}
	// The reworded criterion, both of the retitled requirement, and the added ones.
	if want := [][]int{{2, 1}, {2, 2}, {2, 2}}; !reflect.DeepEqual(got, want) {
		t.Errorf("wording revisions = %v, want %v", got, want)
	}
	if included, _ := references(readReview(t, srv, qa, p, r).Scope); !reflect.DeepEqual(included, []string{"PAY-001", "PAY-002", "GIFT-001"}) {
		t.Errorf("included = %v", included)
	}
}

func TestScopeChangeInputAndAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	p, r := agreedReview(t, srv, qa, "guarded")
	own, theirs := agreedReview(t, srv, outsider, "elsewhere")
	srv.Share(t, p.ID, viewer)
	id := r.Scope.Requirements[0].RequirementID
	c := propose(t, srv, qa, p, r, map[string]any{"removals": []string{id}})

	draft := createReview(t, srv, qa, p, map[string]any{"requirementIds": []string{id}})
	srv.Do(t, "POST", scopeChangesPath(p, draft), qa.AccessToken,
		proposal(acceptanceReview{AgreementRevision: 1}, map[string]any{"removals": []string{id}})).
		WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_CONFIRMED")

	for name, fields := range map[string]map[string]any{
		"nothing":             {},
		"blank reason":        {"reason": "  ", "removals": []string{id}},
		"no people":           {"responsiblePeople": []string{}, "removals": []string{id}},
		"no such date":        {"raisedOn": "2026-02-30", "removals": []string{id}},
		"future date":         {"raisedOn": "2999-01-01", "removals": []string{id}},
		"already in scope":    {"additions": []string{id}},
		"of another Project":  {"additions": []string{theirs.Scope.Requirements[0].RequirementID}},
		"not in scope":        {"removals": []string{theirs.Scope.Requirements[0].RequirementID}},
		"revised and removed": {"removals": []string{id}, "revisions": []any{edit(r.Scope.Requirements[0])}},
		"revision as it is":   {"revisions": []any{edit(r.Scope.Requirements[0])}},
	} {
		srv.Do(t, "POST", scopeChangesPath(p, r), qa.AccessToken, proposal(r, fields)).WantError(t, 400, "VALIDATION_FAILED")
		if t.Failed() {
			t.Fatalf("%s was accepted", name)
		}
	}
	srv.Do(t, "POST", scopeChangesPath(p, r)+"/"+c.ID+"/decision", qa.AccessToken,
		map[string]any{"outcome": "approved", "evidence": " ", "decidedOn": "2026-03-04"}).WantError(t, 400, "VALIDATION_FAILED")

	scopeChanges(t, srv, viewer, p, r)
	srv.Do(t, "POST", scopeChangesPath(p, r), viewer.AccessToken, proposal(r, map[string]any{"removals": []string{id}})).
		WantError(t, 403, "AUTH_FORBIDDEN")
	decide(t, srv, viewer, p, r, c, "approved").WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", scopeChangesPath(p, r), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	// The IDs of another Project's records give no way in through one's own.
	srv.Do(t, "GET", scopeChangesPath(own, r), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", reviewPath(own, r)+"/agreements", outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	decide(t, srv, outsider, own, theirs, c, "approved").WantError(t, 404, "NOT_FOUND")
	decide(t, srv, outsider, own, r, c, "approved").WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", scopeChangesPath(own, theirs), outsider.AccessToken,
		proposal(theirs, map[string]any{"removals": []string{theirs.Scope.Requirements[0].RequirementID}, "supersedesId": c.ID})).
		WantError(t, 404, "NOT_FOUND")

	// Deleting a Project takes its Scope Changes with it.
	srv.Do(t, "DELETE", "/api/v1/projects/"+p.ID, qa.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", scopeChangesPath(p, r), qa.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}
