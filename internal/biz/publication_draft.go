package biz

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
)

// PublicationDraft contains only the Publisher's editable report text.
type PublicationDraft struct {
	EvidenceReview                                            string
	ProjectID, TestRunID, PublisherID                         string
	InternalName, Title, Summary, Limitations, Recommendation string
	Revision, ReviewedWarnings                                string
	QANotes, HiddenSectionsJSON, Template, ResultsJSON        string
	ShowResults, ShowFailures                                 bool
	Reviewed                                                  bool
}

type PublicationDraftRepo interface {
	PublicationDraft(context.Context, string, string, string) (PublicationDraft, error)
	SavePublicationDraft(context.Context, PublicationDraft) error
	ReviewPublicationDraft(context.Context, string, string, string, string, string, string) (bool, error)
}

// PublicationWarnings identifies warning sections without retaining sensitive text.
func PublicationWarnings(issues []PublicationTextIssue) string {
	sections := make([]string, 0, len(issues))
	for _, issue := range issues {
		if !issue.Blocked {
			sections = append(sections, issue.Section)
		}
	}
	sort.Strings(sections)
	encoded, _ := json.Marshal(sections)
	return string(encoded)
}

// ReviewMatches requires a fresh review if warning sections change.
func (d PublicationDraft) ReviewMatches(issues []PublicationTextIssue) bool {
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

// PublicationFields is the complete recipient text allowlist for review.
func (d PublicationDraft) PublicationFields() map[string]string {
	fields := map[string]string{"title": d.Title, "limitations": d.Limitations, "recommendation": d.Recommendation}
	var hidden []string
	_ = json.Unmarshal([]byte(d.HiddenSectionsJSON), &hidden)
	hide := map[string]bool{}
	for _, name := range hidden {
		hide[name] = true
	}
	if !hide["summary"] {
		fields["summary"] = d.Summary
	}
	if !hide["qa_notes"] {
		fields["qa_notes"] = d.QANotes
	}
	var results []ReviewedTestResult
	if d.ShowResults && json.Unmarshal([]byte(d.ResultsJSON), &results) == nil {
		for i, result := range results {
			prefix := "result." + strconv.Itoa(i) + "."
			fields[prefix+"title"] = result.Title
			if d.ShowFailures {
				fields[prefix+"failure"] = result.Failure
			}
		}
	}
	return fields
}

type audienceKey struct{}

func WithAudience(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, audienceKey{}, id)
}
func Audience(ctx context.Context) string { id, _ := ctx.Value(audienceKey{}).(string); return id }
