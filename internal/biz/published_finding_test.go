package biz

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPublishedFindingUsesReviewedCopyAndExcludesPrivateSource(t *testing.T) {
	source := QAFinding{ID: "finding", ProjectID: "project", Title: "source", Description: "private source", Severity: SeverityHigh, Status: FindingOpen, Steps: []string{"source step"}, CreatedBy: UserRef{ID: "private author"}}
	draft := FindingPublicationDraft{ProjectID: "project", FindingID: "finding", PublisherID: "publisher", Revision: "v1", Reviewed: true, Title: "Reviewed", Description: "Reviewed description", Steps: []string{"first", "second"}, Expected: "works"}
	report, ok := NewPublishedFindingReport(source, draft, "v1", time.Now())
	if !ok || report.Description != "Reviewed description" || len(report.Steps) != 2 || report.Steps[0] != "first" {
		t.Fatalf("unexpected report: %+v", report)
	}
	draft.Steps[0] = "changed"
	if report.Steps[0] != "first" {
		t.Fatal("snapshot shares mutable steps")
	}
	b, _ := json.Marshal(report)
	for _, private := range []string{"private source", "private author", "private/code", "Actual"} {
		if strings.Contains(string(b), private) {
			t.Fatalf("unexpected %q in %s", private, b)
		}
	}
	source.Status = FindingDraft
	if _, ok := NewPublishedFindingReport(source, draft, "v1", time.Now()); ok {
		t.Fatal("draft finding was published")
	}
}

func TestFindingPublicationChecksAllReviewedText(t *testing.T) {
	d := FindingPublicationDraft{Title: "safe", Description: "contact person@example.com", Steps: []string{"open https://internal.example"}, Expected: "Bearer secret", Actual: "known-value"}
	issues := CheckPublicationText(d.PublicationFields(), []string{"known-value"})
	if len(issues) != 4 {
		t.Fatalf("missing finding text checks: %+v", issues)
	}
	for _, issue := range issues {
		if issue.Section == "description" && issue.Blocked {
			t.Fatal("email should require review")
		}
		if issue.Section != "description" && !issue.Blocked {
			t.Fatalf("expected blocking issue: %+v", issue)
		}
	}
}

func TestFindingPublicationRequiresCurrentReviewedRevisionAndAllowedStatus(t *testing.T) {
	f := QAFinding{ID: "f", ProjectID: "p", Status: FindingOpen}
	d := FindingPublicationDraft{ProjectID: "p", FindingID: "f", PublisherID: "u", Revision: "v1", Reviewed: true}
	for _, status := range []FindingStatus{FindingOpen, FindingInProgress, FindingResolved, FindingDismissed} {
		f.Status = status
		if _, ok := NewPublishedFindingReport(f, d, "v1", time.Now()); !ok {
			t.Fatalf("status %s rejected", status)
		}
	}
	for _, status := range []FindingStatus{FindingDraft, "unknown"} {
		f.Status = status
		if _, ok := NewPublishedFindingReport(f, d, "v1", time.Now()); ok {
			t.Fatalf("status %s accepted", status)
		}
	}
	f.Status = FindingOpen
	if _, ok := NewPublishedFindingReport(f, d, "old", time.Now()); ok {
		t.Fatal("stale revision accepted")
	}
}

func TestFindingPublicationRejectsStaleEnvironment(t *testing.T) {
	f := QAFinding{ID: "f", ProjectID: "p", Status: FindingOpen, Environment: TargetEnvironment{ID: "e", Name: "Staging"}}
	d := FindingPublicationDraft{ProjectID: "p", FindingID: "f", PublisherID: "u", Revision: "v1", Reviewed: true, Environment: "Staging"}
	if _, ok := NewPublishedFindingReport(f, d, "v1", time.Now()); !ok {
		t.Fatal("current environment rejected")
	}
	f.Environment.ID = ""
	if _, ok := NewPublishedFindingReport(f, d, "v1", time.Now()); ok {
		t.Fatal("deleted environment accepted")
	}
}

func TestFindingRelatedRunMustBeCurrentAndPermitted(t *testing.T) {
	f := QAFinding{ID: "f", ProjectID: "p", Status: FindingOpen, TestRun: FindingTestRun{ID: "run"}}
	d := FindingPublicationDraft{ProjectID: "p", FindingID: "f", PublisherID: "u", Revision: "v1", Reviewed: true, RelatedRunID: "run"}
	run := TestRun{ID: "run", ProjectID: "p", Status: TestRunStatus("passed"), Counts: TestCounts{Passed: 3}}
	report, ok := NewPublishedFindingReport(f, d, "v1", time.Now())
	if !ok {
		t.Fatal("finding rejected")
	}
	if AddFindingRelatedRun(&report, f, d, run, false) {
		t.Fatal("inaccessible run accepted")
	}
	if !AddFindingRelatedRun(&report, f, d, run, true) || report.RelatedRun.Counts.Passed != 3 {
		t.Fatal("permitted run rejected")
	}
	run.ID = "stale"
	if AddFindingRelatedRun(&report, f, d, run, true) {
		t.Fatal("stale selection accepted")
	}
}
