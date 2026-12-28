package biz

import (
	"context"
	"encoding/json"
	"sort"
)

// PublicationDraft contains only the Publisher's editable report text.
type PublicationDraft struct {
	ProjectID, TestRunID, PublisherID                         string
	InternalName, Title, Summary, Limitations, Recommendation string
	Revision, ReviewedWarnings                                string
	Reviewed                                                  bool
}

type PublicationDraftRepo interface {
	PublicationDraft(context.Context, string, string, string) (PublicationDraft, error)
	SavePublicationDraft(context.Context, PublicationDraft) error
	ReviewPublicationDraft(context.Context, string, string, string, string, string) (bool, error)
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
