package data

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"edgerunner/internal/biz"
)

type publicationDraft biz.PublicationDraft

func (s *Store) PublicationDraft(ctx context.Context, projectID, runID, publisherID string) (biz.PublicationDraft, error) {
	var draft publicationDraft
	err := s.db.WithContext(ctx).Where("project_id = ? AND test_run_id = ? AND publisher_id = ? AND audience = ?", projectID, runID, publisherID, biz.Audience(ctx)).First(&draft).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.PublicationDraft{}, nil
	}
	return biz.PublicationDraft(draft), err
}

func (s *Store) SavePublicationDraft(ctx context.Context, draft biz.PublicationDraft) error {
	return s.db.WithContext(ctx).Exec(`INSERT INTO publication_drafts
		(working_evidence,audience, project_id, test_run_id, publisher_id, internal_name, title, summary, limitations, recommendation, revision, reviewed, template, show_results, show_failures, results_json, qa_notes, hidden_sections_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, false, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (project_id, test_run_id, publisher_id, audience) DO UPDATE SET working_evidence=EXCLUDED.working_evidence,
		internal_name = EXCLUDED.internal_name, title = EXCLUDED.title, summary = EXCLUDED.summary,
		limitations = EXCLUDED.limitations, recommendation = EXCLUDED.recommendation,
        template = EXCLUDED.template, show_results = EXCLUDED.show_results, show_failures = EXCLUDED.show_failures, results_json = EXCLUDED.results_json, qa_notes = EXCLUDED.qa_notes, hidden_sections_json = EXCLUDED.hidden_sections_json,
		revision = CASE WHEN (publication_drafts.working_evidence,publication_drafts.internal_name, publication_drafts.title, publication_drafts.summary, publication_drafts.limitations, publication_drafts.recommendation, publication_drafts.template, publication_drafts.show_results, publication_drafts.show_failures, publication_drafts.results_json, publication_drafts.qa_notes, publication_drafts.hidden_sections_json)
		 IS DISTINCT FROM (EXCLUDED.working_evidence,EXCLUDED.internal_name, EXCLUDED.title, EXCLUDED.summary, EXCLUDED.limitations, EXCLUDED.recommendation, EXCLUDED.template, EXCLUDED.show_results, EXCLUDED.show_failures, EXCLUDED.results_json, EXCLUDED.qa_notes, EXCLUDED.hidden_sections_json)
		 OR publication_drafts.revision = '' THEN EXCLUDED.revision ELSE publication_drafts.revision END,
		reviewed = CASE WHEN (publication_drafts.working_evidence,publication_drafts.internal_name, publication_drafts.title, publication_drafts.summary, publication_drafts.limitations, publication_drafts.recommendation, publication_drafts.template, publication_drafts.show_results, publication_drafts.show_failures, publication_drafts.results_json, publication_drafts.qa_notes, publication_drafts.hidden_sections_json)
		 IS DISTINCT FROM (EXCLUDED.working_evidence,EXCLUDED.internal_name, EXCLUDED.title, EXCLUDED.summary, EXCLUDED.limitations, EXCLUDED.recommendation, EXCLUDED.template, EXCLUDED.show_results, EXCLUDED.show_failures, EXCLUDED.results_json, EXCLUDED.qa_notes, EXCLUDED.hidden_sections_json)
		 OR publication_drafts.revision = '' THEN false ELSE publication_drafts.reviewed END`, draft.WorkingEvidence, biz.Audience(ctx), draft.ProjectID, draft.TestRunID, draft.PublisherID, draft.InternalName, draft.Title, draft.Summary, draft.Limitations, draft.Recommendation, uuid.NewString(), draft.Template, draft.ShowResults, draft.ShowFailures, draft.ResultsJSON, draft.QANotes, draft.HiddenSectionsJSON).Error
}

func (s *Store) ReviewPublicationDraft(ctx context.Context, projectID, runID, publisherID, revision, warnings, evidence string) (bool, error) {
	if revision == "" {
		return false, nil
	}
	result := s.db.WithContext(ctx).Model(&publicationDraft{}).Where("project_id = ? AND test_run_id = ? AND publisher_id = ? AND revision = ? AND audience = ?", projectID, runID, publisherID, revision, biz.Audience(ctx)).Updates(map[string]any{"working_evidence": evidence, "evidence_review": evidence, "reviewed": true, "reviewed_warnings": warnings})
	return result.RowsAffected == 1, result.Error
}
