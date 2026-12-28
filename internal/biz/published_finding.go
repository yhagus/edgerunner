package biz

import (
	"strconv"
	"strings"
	"time"
)

// FindingPublicationDraft is the Publisher's independent, reviewed copy.
type FindingPublicationDraft struct {
	ProjectID, FindingID, PublisherID, Revision       string
	Title, Description, Environment, Expected, Actual string
	Steps                                             []string
	Reviewed                                          bool
}

// PublicationFields returns the complete text selection for disclosure checks.
func (d FindingPublicationDraft) PublicationFields() map[string]string {
	fields := map[string]string{"title": d.Title, "description": d.Description, "environment": d.Environment, "expected": d.Expected, "actual": d.Actual}
	for i, step := range d.Steps {
		fields["step."+strconv.Itoa(i)] = step
	}
	return fields
}

// PublishedFindingReport is an allowlisted immutable recipient presentation.
type PublishedFindingReport struct {
	Title       string    `json:"title"`
	Severity    string    `json:"severity"`
	Status      string    `json:"status"`
	Description string    `json:"description"`
	Steps       []string  `json:"steps"`
	Environment string    `json:"environment,omitempty"`
	Expected    string    `json:"expected,omitempty"`
	Actual      string    `json:"actual,omitempty"`
	PublishedAt time.Time `json:"publishedAt"`
}

// NewPublishedFindingReport freezes only the reviewed copy and permitted facts.
// Callers must authorize the publisher and recheck text atomically at publication.
func NewPublishedFindingReport(f QAFinding, d FindingPublicationDraft, revision string, at time.Time) (PublishedFindingReport, bool) {
	if f.ID == "" || f.ProjectID == "" || d.FindingID != f.ID || d.ProjectID != f.ProjectID || d.PublisherID == "" || !d.Reviewed || revision == "" || revision != d.Revision {
		return PublishedFindingReport{}, false
	}
	if d.Environment != "" && (f.Environment.ID == "" || d.Environment != f.Environment.Name) {
		return PublishedFindingReport{}, false
	}
	switch f.Status {
	case FindingOpen, FindingInProgress, FindingResolved, FindingDismissed:
	default:
		return PublishedFindingReport{}, false
	}
	return PublishedFindingReport{Title: d.Title, Severity: string(f.Severity), Status: string(f.Status), Description: d.Description, Steps: append([]string(nil), d.Steps...), Environment: d.Environment, Expected: strings.TrimSpace(d.Expected), Actual: strings.TrimSpace(d.Actual), PublishedAt: at}, true
}
