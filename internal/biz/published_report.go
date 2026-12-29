package biz

import "time"

// PublishedTestRunReport contains only recipient-visible summary fields.
type PublishedTestRunReport struct {
	Gallery
	Branding                                    ReportBranding
	Title, Summary, Limitations, Recommendation string
	QANotes                                     string
	HideSummary, HideDuration, HideQANotes      bool
	Status                                      string
	Counts                                      TestCounts
	DurationMS                                  int64
	StartedAt, FinishedAt                       *time.Time
	ResultsTruncated                            bool
	FailureCode, FailureMessage                 string
	PublishedAt                                 time.Time
	ShowResults, ResultsFiltered                bool
	Results                                     []PublishedTestResult
}

// NewPublishedTestRunReport freezes a reviewed revision of a completed run.
// Authorization, current text checks, and atomic revision validation are required
// separately before this value is stored or served.
func NewPublishedTestRunReport(run TestRun, draft PublicationDraft, revision string, publishedAt time.Time) (PublishedTestRunReport, bool) {
	if run.ID == "" || run.ProjectID == "" || draft.PublisherID == "" || draft.TestRunID != run.ID || draft.ProjectID != run.ProjectID || !run.Status.Finished() || !draft.Reviewed || revision == "" || draft.Revision != revision {
		return PublishedTestRunReport{}, false
	}
	copyTime := func(value *time.Time) *time.Time {
		if value == nil {
			return nil
		}
		copy := *value
		return &copy
	}
	return PublishedTestRunReport{
		Title: draft.Title, Summary: draft.Summary, Limitations: draft.Limitations, Recommendation: draft.Recommendation,
		Status: string(run.Status), Counts: run.Counts, DurationMS: run.Duration().Milliseconds(),
		StartedAt: copyTime(run.StartedAt), FinishedAt: copyTime(run.FinishedAt), ResultsTruncated: run.ResultsTruncated,
		FailureCode: string(run.Failure.Code), FailureMessage: run.Failure.Code.Message(), PublishedAt: publishedAt,
	}, true
}
