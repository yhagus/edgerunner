package biz

import "context"

// PublicationDraft contains only the Publisher's editable report text.
type PublicationDraft struct {
	ProjectID, TestRunID, PublisherID                         string
	InternalName, Title, Summary, Limitations, Recommendation string
}

type PublicationDraftRepo interface {
	PublicationDraft(context.Context, string, string, string) (PublicationDraft, error)
	SavePublicationDraft(context.Context, PublicationDraft) error
}
