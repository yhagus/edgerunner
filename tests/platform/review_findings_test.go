package platform_test

import (
	"testing"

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
