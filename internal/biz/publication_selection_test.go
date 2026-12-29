package biz

import (
	"testing"
	"time"
)

func TestPublicationSelectionTemplates(t *testing.T) {
	for _, tc := range []struct {
		name              string
		results, failures bool
	}{
		{"executive", false, false}, {"developer", true, true}, {"client", true, false}, {"custom", false, false},
	} {
		selection, ok := PublicationTemplate(tc.name)
		if !ok || selection.Results != tc.results || selection.Failures != tc.failures {
			t.Fatalf("%s: unexpected template: %+v", tc.name, selection)
		}
	}
	if _, ok := PublicationTemplate("unknown"); ok {
		t.Fatal("unknown template accepted")
	}
}

func TestPublicationResultsOnlyIncludesReviewedSelection(t *testing.T) {
	source := []TestResult{{ID: "one", Title: "private title", File: "/private/code", Error: "private stack", Status: "failed"}, {ID: "two", Title: "other", Status: "passed"}}
	selected := []ReviewedTestResult{{ID: "one", Title: "Reviewed title", Failure: "Reviewed failure"}}
	got, ok := SelectPublicationResults(source, selected, true)
	if !ok || len(got) != 1 || got[0].Title != "Reviewed title" || got[0].Failure != "Reviewed failure" || got[0].Status != "failed" {
		t.Fatalf("unexpected selection: %+v, %v", got, ok)
	}
	got, ok = SelectPublicationResults(source, selected, false)
	if !ok || got[0].Failure != "" {
		t.Fatalf("failure disclosed: %+v", got)
	}
	if _, ok = SelectPublicationResults(source, []ReviewedTestResult{{ID: "missing"}}, true); ok {
		t.Fatal("missing result accepted")
	}
	if _, ok = SelectPublicationResults(source, append(selected, selected...), true); ok {
		t.Fatal("duplicate result accepted")
	}
}

func TestPublicationResultTextIsChecked(t *testing.T) {
	draft := PublicationDraft{ShowResults: true, ShowFailures: true, ResultsJSON: `[{"ID":"one","Title":"contact person@example.com","Failure":"Bearer abc"}]`}
	fields := draft.PublicationFields()
	issues := CheckPublicationText(fields, nil)
	if len(issues) != 2 || issues[0].Section != "result.0.failure" || !issues[0].Blocked || issues[1].Section != "result.0.title" || issues[1].Blocked {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestPublishedSelectionPreservesRecordedCounts(t *testing.T) {
	run := TestRun{ID: "run", ProjectID: "project", Status: TestRunStatus("passed"), Counts: TestCounts{Total: 100, Passed: 80, Failed: 20}, ResultsTruncated: true}
	draft := PublicationDraft{ProjectID: "project", TestRunID: "run", PublisherID: "publisher", Reviewed: true, Revision: "v1", ShowResults: true, ResultsJSON: `[{"ID":"one","Title":"Reviewed"}]`}
	report, ok := NewPublishedTestRunReport(run, draft, "v1", time.Now())
	if !ok || !AddPublicationResults(&report, draft, []TestResult{{ID: "one", Status: "passed"}}, 100) {
		t.Fatal("could not publish reviewed selection")
	}
	if report.Counts.Passed != 80 || report.Counts.Failed != 20 || !report.ResultsFiltered || !report.ResultsTruncated {
		t.Fatalf("selection changed run facts: %+v", report)
	}
}

func TestPublicationNotesAreCheckedAndVisibilityIsFrozen(t *testing.T) {
	draft := PublicationDraft{QANotes: "contact person@example.com", HiddenSectionsJSON: `["summary","duration"]`}
	issues := CheckPublicationText(draft.PublicationFields(), nil)
	if len(issues) != 1 || issues[0].Section != "qa_notes" {
		t.Fatalf("notes were not checked: %+v", issues)
	}
	report := PublishedTestRunReport{}
	if !ApplyPublicationSections(&report, draft) || report.QANotes != draft.QANotes || !report.HideSummary || !report.HideDuration || report.HideQANotes {
		t.Fatalf("sections not frozen: %+v", report)
	}
	draft.HiddenSectionsJSON = `["summary","duration","qa_notes"]`
	report = PublishedTestRunReport{Summary: "private summary", DurationMS: 123}
	if !ApplyPublicationSections(&report, draft) || report.Summary != "" || report.DurationMS != 0 || report.QANotes != "" {
		t.Fatalf("hidden content was retained: %+v", report)
	}
	if got := CheckPublicationText(draft.PublicationFields(), nil); len(got) != 0 {
		t.Fatalf("hidden notes were checked: %+v", got)
	}
	draft.HiddenSectionsJSON = `["counts"]`
	if ApplyPublicationSections(&report, draft) {
		t.Fatal("counts must not be hidden")
	}
}
