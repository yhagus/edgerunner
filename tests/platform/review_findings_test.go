package platform_test

import (
	"net/url"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

func TestCorrectedSuccessCannotBeReused(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	first := newCheckout(t, srv, qa, "corrected-reuse", true)
	met := first.check(0, "met", nil)
	first.check(0, "failed", map[string]any{"correctsAttemptId": met.ID})

	draft := createReview(t, srv, qa, first.p, map[string]any{"deliveryOrder": 2, "sourceReviewId": first.review.ID})
	next := checkout{t, srv, qa, first.p, confirmReview(t, srv, qa, first.p, draft)}
	for _, e := range next.read().PriorEvidence {
		if e.Attempt.ID == met.ID && e.Reusable {
			t.Errorf("a corrected success is reusable")
		}
	}
	srv.Do(t, "POST", next.path("/verification-attempts/reconfirm"), qa.AccessToken, map[string]any{
		"agreementRevision": next.review.AgreementRevision, "requirementId": next.requirement().RequirementID,
		"criterionId": next.requirement().Criteria[0].ID, "sourceAttemptId": met.ID, "observation": "Unchanged"}).
		WantError(t, 400, "VALIDATION_FAILED")
}

func TestCompletedReviewKeepsItsFailureLabels(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	const refund = "The customer is refunded in full"
	first := newCheckout(t, srv, qa, "frozen-labels", true)
	second := first.nextDelivery("1.1", 2, "")
	second.check(0, "failed", nil)
	srv.Do(t, "POST", second.path("/complete"), qa.AccessToken,
		map[string]any{"agreementRevision": second.review.AgreementRevision}).Want(t, 200, nil)

	first.check(0, "met", map[string]any{"observedOn": "2026-03-01"})

	want := map[string][]string{refund: {"", "previously_undetected"}}
	if got := readFailures(t, second, nil); !reflect.DeepEqual(got.labels(), want) {
		t.Errorf("progress = %v, want %v", got.labels(), want)
	}
	if got := (failureReport{Failures: verificationFailures(t, second)}).labels(); !reflect.DeepEqual(got, want) {
		t.Errorf("verification = %v, want %v", got, want)
	}
}

func verificationFailures(t *testing.T, c checkout) []failureHistory {
	t.Helper()
	var v struct{ Failures []failureHistory }
	c.srv.Do(t, "GET", c.path("/verification"), c.by.AccessToken, nil).Want(t, 200, &v)
	return v.Failures
}

func TestProgressAgreesThatVerificationHasStarted(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "started", true)
	code := func(query url.Values) string {
		t.Helper()
		var got progress
		srv.Do(t, "GET", c.path("/progress")+"?"+query.Encode(), qa.AccessToken, nil).Want(t, 200, &got)
		return got.Readiness.Reasons[0].Code
	}

	a := c.record(0, "met", nil)
	if got, want := code(nil), c.outcome(); got != "in_review" || want != "in_review" {
		t.Errorf("recorded: progress %q, verification %q, want in_review", got, want)
	}
	c.reject("Wrong account", a.ID).Want(t, 200, nil)
	if got, want := code(nil), c.outcome(); got != "awaiting_verification" || want != "awaiting_verification" {
		t.Errorf("rejected: progress %q, verification %q, want awaiting_verification", got, want)
	}
}

func TestReworkedRequirementFailsWithoutARegression(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	const refund = "The customer is refunded in full"
	kinds := func(c checkout) []string {
		t.Helper()
		label := readFailures(t, c, nil).labels()[refund]
		if len(label) == 0 {
			return nil
		}
		return label[1:]
	}

	// Across reviews: the library requirement was retitled between them.
	first := newCheckout(t, srv, qa, "reworked", true)
	first.check(0, "met", nil)
	srv.Do(t, "PATCH", "/api/v1/projects/"+url.PathEscape(first.p.ID)+"/business-requirements/"+first.requirement().RequirementID,
		qa.AccessToken, map[string]any{"title": "Customers are refunded within a day"}).Want(t, 200, nil)
	second := first.nextDelivery("1.1", 2, "")
	second.check(0, "failed", nil)
	if got := kinds(second); !reflect.DeepEqual(got, []string{"new_expectation"}) {
		t.Errorf("retitled in the library = %v", got)
	}

	// Within a review: a Scope Change rewrites the description.
	c := newCheckout(t, srv, qa, "rewritten", true)
	c.check(0, "met", nil)
	rewritten := c.requirement()
	rewritten.Description = "Refunds reach the original card"
	change := propose(t, srv, qa, c.p, c.review, map[string]any{"revisions": []any{edit(rewritten)}})
	decide(t, srv, qa, c.p, c.review, change, "approved").Want(t, 200, nil)
	c.review = readReview(t, srv, qa, c.p, c.review)
	c.check(0, "failed", nil)
	if got := kinds(c); !reflect.DeepEqual(got, []string{"new_expectation"}) {
		t.Errorf("rewritten by a Scope Change = %v", got)
	}
}

func TestDuplicatesAreAlreadyExistsOverGRPC(t *testing.T) {
	t.Parallel()
	r := newReporting(t, support.NewStack(t, nil), "grpc-duplicates")
	r.create(r.by, nil)
	ctx := support.Bearer(t.Context(), r.by.AccessToken)
	_, err := projectv1.NewReportScheduleServiceClient(r.srv.GRPC).CreateReportSchedule(ctx, &projectv1.CreateReportScheduleRequest{
		ProjectId: r.p.ID, ReviewId: r.review.ID, Cron: "0 8 * * 1", TimeZone: "Asia/Jakarta"})
	if status.Code(err) != codes.AlreadyExists {
		t.Errorf("second schedule: %v", err)
	}

	decisions := projectv1.NewDecisionServiceClient(r.srv.GRPC)
	assign := &projectv1.AssignResponsibilityRequest{ProjectId: r.p.ID, Id: r.review.ID, Participant: "Dana", Responsibility: "decision_maker"}
	if _, err := decisions.AssignResponsibility(ctx, assign); err != nil {
		t.Fatal(err)
	}
	if _, err := decisions.AssignResponsibility(ctx, assign); status.Code(err) != codes.AlreadyExists {
		t.Errorf("second assignment: %v", err)
	}
}

func TestPriorEvidenceComesFromEarlierDeliveriesOnly(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	first := newCheckout(t, srv, qa, "prior-later", true)
	second := first.nextDelivery("1.1", 2, "")
	later := second.check(0, "met", nil)

	if got := first.read().PriorEvidence; len(got) != 0 {
		t.Errorf("evidence of a later delivery = %+v", got)
	}
	srv.Do(t, "POST", first.path("/verification-attempts/reconfirm"), qa.AccessToken, map[string]any{
		"agreementRevision": first.review.AgreementRevision, "requirementId": first.requirement().RequirementID,
		"criterionId": first.requirement().Criteria[0].ID, "sourceAttemptId": later.ID, "observation": "Unchanged"}).
		WantError(t, 400, "VALIDATION_FAILED")

	// A follow-up is later whatever its order.
	srv.Do(t, "POST", first.path("/complete"), qa.AccessToken,
		map[string]any{"agreementRevision": first.review.AgreementRevision}).Want(t, 200, nil)
	var draft acceptanceReview
	srv.Do(t, "POST", first.path("/follow-ups"), qa.AccessToken, map[string]any{"name": "Later", "deliveryOrder": 1}).
		Want(t, 201, &draft)
	followUp := checkout{t, srv, qa, first.p, confirmReview(t, srv, qa, first.p, draft)}
	followUp.check(0, "met", nil)
	if got := first.read().PriorEvidence; len(got) != 0 {
		t.Errorf("evidence of a follow-up = %+v", got)
	}
}
