package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type findingPublicationDraft struct {
	ReviewedSourceVersion             int
	WorkingEvidence, EvidenceReview   string
	ProjectID, FindingID, PublisherID string
	Content                           []byte
	Revision, ReviewedWarnings        string
	Reviewed                          bool
}

type findingDraftContent struct {
	InternalName, Title, Description, Environment, Expected, Actual, RelatedRunID string
	Steps                                                                         []string
}

func (s *Store) FindingPublicationDraft(ctx context.Context, projectID, findingID, publisherID string) (biz.FindingPublicationDraft, error) {
	var row findingPublicationDraft
	err := s.db.WithContext(ctx).Where("project_id = ? AND finding_id = ? AND publisher_id = ? AND audience = ?", projectID, findingID, publisherID, biz.Audience(ctx)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.FindingPublicationDraft{}, nil
	}
	if err != nil {
		return biz.FindingPublicationDraft{}, err
	}
	var content findingDraftContent
	if err := json.Unmarshal(row.Content, &content); err != nil {
		return biz.FindingPublicationDraft{}, err
	}
	return biz.FindingPublicationDraft{WorkingEvidence: row.WorkingEvidence, EvidenceReview: row.EvidenceReview, ProjectID: row.ProjectID, FindingID: row.FindingID, PublisherID: row.PublisherID, Revision: row.Revision, Reviewed: row.Reviewed, ReviewedWarnings: row.ReviewedWarnings, InternalName: content.InternalName, Title: content.Title, Description: content.Description, Environment: content.Environment, Expected: content.Expected, Actual: content.Actual, RelatedRunID: content.RelatedRunID, Steps: content.Steps}, nil
}

func (s *Store) SaveFindingPublicationDraft(ctx context.Context, d biz.FindingPublicationDraft) error {
	content, err := json.Marshal(findingDraftContent{InternalName: d.InternalName, Title: d.Title, Description: d.Description, Environment: d.Environment, Expected: d.Expected, Actual: d.Actual, RelatedRunID: d.RelatedRunID, Steps: d.Steps})
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Exec(`INSERT INTO finding_publication_drafts (working_evidence,audience, project_id, finding_id, publisher_id, content, revision)
 VALUES (?, ?, ?, ?, ?, ?::jsonb, ?) ON CONFLICT (project_id, finding_id, publisher_id, audience) DO UPDATE SET working_evidence=EXCLUDED.working_evidence,
 revision = CASE WHEN finding_publication_drafts.working_evidence IS DISTINCT FROM EXCLUDED.working_evidence OR finding_publication_drafts.content IS DISTINCT FROM EXCLUDED.content THEN EXCLUDED.revision ELSE finding_publication_drafts.revision END,
 reviewed = CASE WHEN finding_publication_drafts.working_evidence IS DISTINCT FROM EXCLUDED.working_evidence OR finding_publication_drafts.content IS DISTINCT FROM EXCLUDED.content THEN false ELSE finding_publication_drafts.reviewed END,
 content = EXCLUDED.content`, d.WorkingEvidence, biz.Audience(ctx), d.ProjectID, d.FindingID, d.PublisherID, string(content), uuid.NewString()).Error
}

func (s *Store) ReviewFindingPublicationDraft(ctx context.Context, projectID, findingID, publisherID, revision, warnings, evidence string) (bool, error) {
	if revision == "" {
		return false, nil
	}
	result := s.db.WithContext(ctx).Model(&findingPublicationDraft{}).Where("project_id = ? AND finding_id = ? AND publisher_id = ? AND revision = ? AND audience = ?", projectID, findingID, publisherID, revision, biz.Audience(ctx)).Updates(map[string]any{"reviewed_source_version": gorm.Expr("(SELECT version FROM qa_findings WHERE id=? AND project_id=?)", findingID, projectID), "working_evidence": evidence, "evidence_review": evidence, "reviewed": true, "reviewed_warnings": warnings})
	return result.RowsAffected == 1, result.Error
}
