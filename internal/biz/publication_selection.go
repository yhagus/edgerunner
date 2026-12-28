package biz

import "encoding/json"

// PublicationSections is an editable starting selection. Evidence is always
// selected separately and is deliberately absent from template defaults.
type PublicationSections struct {
	Results, Failures bool
}

// PublicationTemplate supplies starting points without selecting evidence.
func PublicationTemplate(name string) (PublicationSections, bool) {
	switch name {
	case "executive", "custom":
		return PublicationSections{}, true
	case "developer":
		return PublicationSections{Results: true, Failures: true}, true
	case "client":
		return PublicationSections{Results: true}, true
	default:
		return PublicationSections{}, false
	}
}

// ReviewedTestResult contains only the Publisher's reviewed copy. Status is
// always taken from the recorded result when the snapshot is constructed.
type ReviewedTestResult struct {
	ID, Title, Failure string
}

type PublishedTestResult struct {
	Title, Status, Failure string
}

// SelectPublicationResults rejects stale or duplicate selections and never
// copies source errors, paths, line numbers or other private result metadata.
func SelectPublicationResults(source []TestResult, selected []ReviewedTestResult, includeFailures bool) ([]PublishedTestResult, bool) {
	byID := make(map[string]TestResult, len(source))
	for _, result := range source {
		byID[result.ID] = result
	}
	seen := make(map[string]bool, len(selected))
	published := make([]PublishedTestResult, 0, len(selected))
	for _, item := range selected {
		result, exists := byID[item.ID]
		if !exists || item.ID == "" || seen[item.ID] {
			return nil, false
		}
		seen[item.ID] = true
		copy := PublishedTestResult{Title: item.Title, Status: string(result.Status)}
		if includeFailures && (result.Status == "failed" || result.Status == "flaky") {
			copy.Failure = item.Failure
		}
		published = append(published, copy)
	}
	return published, true
}

// AddPublicationResults freezes a selection using recorded outcomes, rejecting
// missing source entries so that stale reviewed selections cannot publish.
func AddPublicationResults(report *PublishedTestRunReport, draft PublicationDraft, source []TestResult, total int) bool {
	if !draft.ShowResults {
		return true
	}
	var selected []ReviewedTestResult
	if json.Unmarshal([]byte(draft.ResultsJSON), &selected) != nil {
		return false
	}
	results, ok := SelectPublicationResults(source, selected, draft.ShowFailures)
	if !ok {
		return false
	}
	report.ShowResults = true
	report.Results = results
	report.ResultsFiltered = len(results) < total
	return true
}

// ApplyPublicationSections freezes editable visibility without allowing the
// recorded outcome or counts to be hidden.
func ApplyPublicationSections(report *PublishedTestRunReport, draft PublicationDraft) bool {
	var hidden []string
	if draft.HiddenSectionsJSON != "" && json.Unmarshal([]byte(draft.HiddenSectionsJSON), &hidden) != nil {
		return false
	}
	seen := map[string]bool{}
	for _, name := range hidden {
		if seen[name] {
			return false
		}
		seen[name] = true
		switch name {
		case "summary":
			report.HideSummary = true
			report.Summary = ""
		case "duration":
			report.HideDuration = true
			report.DurationMS = 0
			report.StartedAt, report.FinishedAt = nil, nil
		case "qa_notes":
			report.HideQANotes = true
		default:
			return false
		}
	}
	if !report.HideQANotes {
		report.QANotes = draft.QANotes
	}
	return true
}
