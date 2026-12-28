package biz

import "testing"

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
