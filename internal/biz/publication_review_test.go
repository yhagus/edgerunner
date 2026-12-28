package biz

import "testing"

func TestReviewMatchesOnlyTheAcknowledgedWarningSet(t *testing.T) {
	warnings := []PublicationTextIssue{{Section: "summary"}}
	draft := PublicationDraft{Reviewed: true, ReviewedWarnings: PublicationWarnings(warnings)}
	if !draft.ReviewMatches(warnings) {
		t.Fatal("acknowledged warnings should match")
	}
	if draft.ReviewMatches([]PublicationTextIssue{{Section: "recommendation"}}) {
		t.Fatal("new warning must require review")
	}
	if draft.ReviewMatches([]PublicationTextIssue{{Section: "summary", Blocked: true}}) {
		t.Fatal("blocked text must never publish")
	}
	draft.Reviewed = false
	if draft.ReviewMatches(warnings) {
		t.Fatal("unreviewed draft accepted")
	}
}
