package biz

import (
	"strconv"
	"strings"
	"time"
)

// FindingPublicationDraft is the Publisher's independent, reviewed copy.
type FindingPublicationDraft struct {
	EvidenceReview                                    string
	RelatedRunID, InternalName, ReviewedWarnings      string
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
	Gallery
	Branding    ReportBranding              `json:"branding"`
	Title       string                      `json:"title"`
	Severity    string                      `json:"severity"`
	Status      string                      `json:"status"`
	Description string                      `json:"description"`
	Steps       []string                    `json:"steps"`
	Environment string                      `json:"environment,omitempty"`
	Expected    string                      `json:"expected,omitempty"`
	Actual      string                      `json:"actual,omitempty"`
	PublishedAt time.Time                   `json:"publishedAt"`
	RelatedRun  *PublishedFindingRunSummary `json:"relatedRun,omitempty"`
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

// PublishedFindingRunSummary contains only the related execution's recorded facts.
type PublishedFindingRunSummary struct {
	Status     string     `json:"status"`
	Counts     TestCounts `json:"counts"`
	DurationMS int64      `json:"durationMs"`
}

// AddFindingRelatedRun checks the live association and permission before copying
// the related run. The caller must repeat the check in the publication transaction.
func AddFindingRelatedRun(report *PublishedFindingReport, finding QAFinding, draft FindingPublicationDraft, run TestRun, permitted bool) bool {
	if draft.RelatedRunID == "" {
		report.RelatedRun = nil
		return true
	}
	if !permitted || finding.TestRun.ID != draft.RelatedRunID || run.ID != draft.RelatedRunID || run.ProjectID != finding.ProjectID || !run.Status.Finished() {
		return false
	}
	report.RelatedRun = &PublishedFindingRunSummary{Status: string(run.Status), Counts: run.Counts, DurationMS: run.Duration().Milliseconds()}
	return true
}

// StoredFindingShareLink is private publication state.
type StoredFindingShareLink struct {
	Prepared                                          PreparedGallery
	Replacement                                       *ShareReplacement
	ID, SnapshotID, ProjectID, FindingID, PublisherID string
	InternalName, Revision, ReviewedWarnings          string
	PasswordDigest                                    string
	Report                                            PublishedFindingReport
	ExpiresAt                                         *time.Time
}

func (d FindingPublicationDraft) ReviewMatches(issues []PublicationTextIssue) bool {
	if !d.Reviewed {
		return false
	}
	for _, issue := range issues {
		if issue.Blocked {
			return false
		}
	}
	return d.ReviewedWarnings == PublicationWarnings(issues)
}
