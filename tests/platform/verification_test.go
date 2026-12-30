package platform_test

import (
	"encoding/base64"
	"reflect"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// verification is the verification of an Acceptance Review as the API returns it.
type verification struct {
	AgreementRevision int
	Requirements      []requirementVerification
	DeliveryUpdates   []deliveryUpdate
	Attempts          []attempt
	PriorEvidence     []struct {
		Attempt    attempt
		ReviewName string
		Reusable   bool
	}
}

type requirementVerification struct {
	RequirementID, Reference, DeliveryStatus, Outcome string
	Criteria                                          []struct {
		CriterionID, State, CurrentAttemptID string
		Mandatory                            bool
	}
}

type deliveryUpdate struct {
	ID, RequirementID, Status, Representative, ReportedOn, Note string
	RecordedBy                                                  struct{ ID, Name string }
}

type attempt struct {
	ID, ReviewID, CriterionID, DeliveryStatus, Result, Observer, ObservedOn, Observation, CorrectsAttemptID, SourceAttemptID string
	RecordedBy                                                                                                               struct{ ID, Name string }
	Files                                                                                                                    []struct {
		ID, Name, MediaType string
		Size                int
	}
	Confirmation *struct{ ConfirmedBy struct{ ID, Name string } }
}

// checkout is a confirmed review of one requirement with the criteria "refund"
// and "receipt", both mandatory unless optional, and "survey", never mandatory.
type checkout struct {
	t      *testing.T
	srv    *support.Server
	by     support.Account
	p      project
	review acceptanceReview
}

func newCheckout(t *testing.T, srv *support.Server, by support.Account, slug string, mandatory bool) checkout {
	t.Helper()
	p := createProject(t, srv, by, slug)
	area := createArea(t, srv, by, p, "Payments")
	q := createRequirement(t, srv, by, p, requirementInput(area.ID, map[string]any{"criteria": []acceptanceCriterion{
		{Text: "The customer is refunded in full", Mandatory: mandatory}, {Text: "A receipt is emailed", Mandatory: mandatory},
		{Text: "A survey is offered"},
	}}))
	draft := createReview(t, srv, by, p, map[string]any{"requirementIds": []string{q.ID}})
	return checkout{t, srv, by, p, confirmReview(t, srv, by, p, draft)}
}

func (c checkout) path(suffix string) string { return reviewPath(c.p, c.review) + suffix }

func (c checkout) requirement() scopeRequirement { return c.review.Scope.Requirements[0] }

// input is a check of the criterion at index i.
func (c checkout) input(i int, result string, fields map[string]any) map[string]any {
	input := map[string]any{"agreementRevision": c.review.AgreementRevision, "requirementId": c.requirement().RequirementID,
		"criterionId": c.requirement().Criteria[i].ID, "result": result, "observer": "Dana, Finance", "observedOn": "2026-03-02",
		"observation": "Confirmed on the phone"}
	for name, value := range fields {
		input[name] = value
	}
	return input
}

func (c checkout) record(i int, result string, fields map[string]any) attempt {
	c.t.Helper()
	var a attempt
	c.srv.Do(c.t, "POST", c.path("/verification-attempts"), c.by.AccessToken, c.input(i, result, fields)).Want(c.t, 201, &a)
	return a
}

func (c checkout) confirm(attempts ...attempt) support.Response {
	c.t.Helper()
	var ids []string
	for _, a := range attempts {
		ids = append(ids, a.ID)
	}
	return c.srv.Do(c.t, "POST", c.path("/verification-attempts/confirm"), c.by.AccessToken,
		map[string]any{"agreementRevision": c.review.AgreementRevision, "attemptIds": ids})
}

func (c checkout) check(i int, result string, fields map[string]any) attempt {
	c.t.Helper()
	a := c.record(i, result, fields)
	c.confirm(a).Want(c.t, 200, nil)
	return a
}

func (c checkout) read() verification {
	c.t.Helper()
	var v verification
	c.srv.Do(c.t, "GET", c.path("/verification"), c.by.AccessToken, nil).Want(c.t, 200, &v)
	return v
}

func (c checkout) outcome() string {
	c.t.Helper()
	return c.read().Requirements[0].Outcome
}

func TestRequirementOutcomeTakesTheFirstMatchingRule(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)

	// Results by criterion index; 2 is the optional one. A "?" result is left
	// unconfirmed.
	type check struct {
		criterion int
		result    string
	}
	for name, test := range map[string]struct {
		checks    []check
		mandatory bool
		want      string
	}{
		"nothing checked":                   {nil, true, "awaiting_verification"},
		"proposed only":                     {[]check{{0, "met?"}, {1, "met?"}}, true, "in_review"},
		"one of two met":                    {[]check{{0, "met"}}, true, "in_review"},
		"all mandatory met":                 {[]check{{0, "met"}, {1, "met"}}, true, "meets_expectations"},
		"optional failure":                  {[]check{{0, "met"}, {1, "met"}, {2, "failed"}}, true, "meets_expectations"},
		"optional success hides no failure": {[]check{{0, "failed"}, {2, "met"}}, true, "changes_required"},
		"failure before incomplete checks":  {[]check{{0, "failed"}, {1, "incomplete"}}, true, "changes_required"},
		"failure before blocked":            {[]check{{0, "blocked"}, {1, "failed"}}, true, "changes_required"},
		"blocked and the rest met":          {[]check{{0, "blocked"}, {1, "met"}}, true, "unable_to_verify"},
		"all blocked":                       {[]check{{0, "blocked"}, {1, "blocked"}}, true, "unable_to_verify"},
		"blocked with unstarted work":       {[]check{{0, "blocked"}}, true, "in_review"},
		"a blocked retry keeps the failure": {[]check{{0, "failed"}, {0, "blocked"}}, true, "changes_required"},
		"no mandatory criterion":            {[]check{{0, "met"}, {1, "met"}, {2, "met"}}, false, "in_review"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCheckout(t, srv, qa, slugOf(name), test.mandatory)
			for _, k := range test.checks {
				if result, proposed := strings.CutSuffix(k.result, "?"); proposed {
					c.record(k.criterion, result, nil)
				} else if result == "incomplete" {
					c.record(k.criterion, result, nil)
				} else {
					c.check(k.criterion, result, nil)
				}
			}
			if got := c.outcome(); got != test.want {
				t.Errorf("outcome = %q, want %q", got, test.want)
			}
		})
	}
}

func slugOf(name string) string { return strings.ReplaceAll(name, " ", "-") }

func TestPartialDeliveryAndManualEvidenceAreKept(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "partial", true)
	id := c.requirement().RequirementID

	if got := c.read().Requirements[0]; got.DeliveryStatus != "awaiting_delivery" || got.Outcome != "awaiting_verification" {
		t.Fatalf("before any record = %+v", got)
	}
	var update deliveryUpdate
	srv.Do(t, "POST", c.path("/delivery-updates"), qa.AccessToken, map[string]any{"requirementId": id, "status": "partially_delivered",
		"representative": "Lee, Delivery", "reportedOn": "2026-03-01", "note": "Cards only"}).Want(t, 201, &update)
	if update.Status != "partially_delivered" || update.Representative != "Lee, Delivery" || update.RecordedBy.ID == "" || update.ReportedOn != "2026-03-01" {
		t.Errorf("delivery update = %+v", update)
	}

	screenshot := base64.StdEncoding.EncodeToString([]byte("The refund arrived"))
	failed := c.check(0, "failed", map[string]any{"files": []any{map[string]any{"name": "note.txt", "data": screenshot}}})
	if failed.DeliveryStatus != "partially_delivered" || failed.Observer != "Dana, Finance" || failed.ObservedOn != "2026-03-02" ||
		failed.RecordedBy.ID == "" || len(failed.Files) != 1 || failed.Files[0].ID == "" || failed.Files[0].MediaType != "text/plain" {
		t.Errorf("attempt = %+v", failed)
	}
	var file struct{ Name, MediaType, Data string }
	srv.Do(t, "GET", c.path("/verification-attempts/"+failed.ID+"/files/"+failed.Files[0].ID), qa.AccessToken, nil).Want(t, 200, &file)
	if file.Name != "note.txt" || file.Data != screenshot {
		t.Errorf("file = %+v", file)
	}

	// A correction takes over once confirmed, and both stay visible.
	correction := c.record(0, "met", map[string]any{"observedOn": "2026-03-01", "correctsAttemptId": failed.ID})
	if got := c.outcome(); got != "changes_required" {
		t.Errorf("outcome with an unconfirmed correction = %q", got)
	}
	c.confirm(correction).Want(t, 200, nil)
	c.check(1, "met", nil)
	v := c.read()
	if got := v.Requirements[0]; got.Outcome != "meets_expectations" || got.DeliveryStatus != "partially_delivered" ||
		got.Criteria[0].CurrentAttemptID != correction.ID {
		t.Errorf("after the correction = %+v", got)
	}
	if len(v.Attempts) != 3 || v.Attempts[0].ID != failed.ID || v.Attempts[0].Result != "failed" ||
		v.Attempts[1].CorrectsAttemptID != failed.ID || len(v.DeliveryUpdates) != 1 {
		t.Errorf("history = %+v", v)
	}
}

func TestPriorSuccessCountsOnlyWhenReconfirmed(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	first := newCheckout(t, srv, qa, "reconfirm", true)
	met, failed := first.check(0, "met", nil), first.check(1, "failed", nil)

	draft := createReview(t, srv, qa, first.p, map[string]any{"deliveryOrder": 2, "sourceReviewId": first.review.ID})
	next := checkout{t, srv, qa, first.p, draft}
	preparing := next.read()
	if preparing.AgreementRevision != 0 || len(preparing.PriorEvidence) != 2 || !preparing.PriorEvidence[0].Reusable ||
		preparing.PriorEvidence[0].ReviewName != "Checkout" || preparing.PriorEvidence[1].Reusable {
		t.Fatalf("draft = %+v", preparing)
	}
	next.review = confirmReview(t, srv, qa, first.p, draft)
	if got := next.outcome(); got != "awaiting_verification" {
		t.Errorf("a new delivery = %q", got)
	}

	reconfirm := func(source attempt, i int) support.Response {
		return srv.Do(t, "POST", next.path("/verification-attempts/reconfirm"), qa.AccessToken, map[string]any{
			"agreementRevision": next.review.AgreementRevision, "requirementId": next.requirement().RequirementID,
			"criterionId": next.requirement().Criteria[i].ID, "sourceAttemptId": source.ID, "observation": "Refunds are unchanged"})
	}
	reconfirm(failed, 1).WantError(t, 400, "VALIDATION_FAILED")
	reconfirm(met, 1).WantError(t, 400, "VALIDATION_FAILED")
	var reused attempt
	reconfirm(met, 0).Want(t, 201, &reused)
	if reused.Result != "met" || reused.SourceAttemptID != met.ID || reused.Confirmation == nil {
		t.Errorf("reconfirmed = %+v", reused)
	}
	if got := next.read().Requirements[0]; got.Criteria[0].State != "met" || got.Criteria[1].State != "awaiting_verification" {
		t.Errorf("after reconfirmation = %+v", got)
	}
}

func TestScopeChangeStalesChecksOfRevisedWording(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "stale", true)
	revised, kept := c.record(0, "met", nil), c.record(1, "met", nil)
	c.check(0, "failed", nil)

	wording := c.requirement()
	wording.Criteria[0].Text = "The customer is refunded within a day"
	change := propose(t, srv, qa, c.p, c.review, map[string]any{"revisions": []any{edit(wording)}})
	decide(t, srv, qa, c.p, c.review, change, "approved").Want(t, 200, nil)

	// The agreement the client saw is superseded.
	c.confirm(kept).WantError(t, 409, "VERIFICATION_OUTDATED")
	srv.Do(t, "POST", c.path("/verification-attempts"), qa.AccessToken, c.input(1, "met", nil)).WantError(t, 409, "VERIFICATION_OUTDATED")
	c.review = readReview(t, srv, qa, c.p, c.review)
	c.confirm(kept, revised).WantError(t, 409, "VERIFICATION_OUTDATED")
	c.confirm(kept).Want(t, 200, nil)
	c.confirm(kept).WantError(t, 409, "VERIFICATION_CONFIRMED")

	v := c.read()
	if got := v.Requirements[0]; got.Criteria[0].State != "awaiting_verification" || got.Criteria[1].State != "met" {
		t.Errorf("after the revision = %+v", got)
	}
	if len(v.Attempts) != 3 || len(v.PriorEvidence) != 1 || v.PriorEvidence[0].Reusable {
		t.Errorf("history = %+v", v)
	}
}

func TestSimultaneousConfirmationsCountOnce(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "race", true)
	a := c.record(0, "met", nil)

	statuses := make(chan int, 2)
	for range 2 {
		go func() { statuses <- c.confirm(a).Status }()
	}
	got := []int{<-statuses, <-statuses}
	slices.Sort(got)
	if !reflect.DeepEqual(got, []int{200, 409}) {
		t.Errorf("statuses = %v, want one 200 and one 409", got)
	}
}

func TestVerificationInputAndAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "evidence", true)
	theirs := newCheckout(t, srv, outsider, "elsewhere", true)
	srv.Share(t, c.p.ID, viewer)

	file := map[string]any{"name": "a.txt", "data": base64.StdEncoding.EncodeToString([]byte("proof"))}
	a := c.record(0, "met", map[string]any{"files": []any{file}})
	for name, fields := range map[string]map[string]any{
		"blank observation":     {"observation": "  "},
		"blank observer":        {"observer": "  "},
		"future date":           {"observedOn": "2999-01-01"},
		"unsupported file":      {"files": []any{map[string]any{"name": "a.exe", "data": "TVo="}}},
		"unknown criterion":     {"criterionId": theirs.requirement().Criteria[0].ID},
		"other requirement":     {"requirementId": theirs.requirement().RequirementID},
		"corrects another":      {"criterionId": c.requirement().Criteria[1].ID, "correctsAttemptId": a.ID},
		"corrects nothing here": {"correctsAttemptId": c.requirement().RequirementID},
	} {
		srv.Do(t, "POST", c.path("/verification-attempts"), qa.AccessToken, c.input(0, "met", fields)).WantError(t, 400, "VALIDATION_FAILED")
		if t.Failed() {
			t.Fatalf("%s was accepted", name)
		}
	}
	c.confirm(c.record(0, "incomplete", nil)).WantError(t, 400, "VALIDATION_FAILED")
	draft := createReview(t, srv, qa, c.p, map[string]any{"deliveryOrder": 2, "sourceReviewId": c.review.ID})
	srv.Do(t, "POST", reviewPath(c.p, draft)+"/verification-attempts", qa.AccessToken,
		c.input(0, "met", map[string]any{"agreementRevision": 1})).WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_CONFIRMED")

	fileSuffix := "/verification-attempts/" + a.ID + "/files/" + a.Files[0].ID
	filePath := c.path(fileSuffix)
	srv.Do(t, "GET", c.path("/verification"), viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", filePath, viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "POST", c.path("/verification-attempts"), viewer.AccessToken, c.input(0, "met", nil)).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", c.path("/verification-attempts/confirm"), viewer.AccessToken,
		map[string]any{"agreementRevision": 1, "attemptIds": []string{a.ID}}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", c.path("/verification"), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", filePath, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	// The IDs of another Project's records give no way in through one's own.
	srv.Do(t, "GET", theirs.path(fileSuffix), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", reviewPath(theirs.p, c.review)+"/verification", outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	theirs.confirm(a).WantError(t, 404, "NOT_FOUND")

	// Deleting a Project takes its evidence with it.
	srv.Do(t, "DELETE", "/api/v1/projects/"+c.p.ID, qa.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", filePath, qa.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}
