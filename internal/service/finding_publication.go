package service

import (
	"context"
	"strconv"
	"strings"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

type findingDraftRepo interface {
	FindingPublicationDraft(context.Context, string, string, string) (biz.FindingPublicationDraft, error)
	SaveFindingPublicationDraft(context.Context, biz.FindingPublicationDraft) error
	ReviewFindingPublicationDraft(context.Context, string, string, string, string, string) (bool, error)
}

func (s *QAFindingService) findingDraftAllowed(ctx context.Context, projectID, id string) error {
	e, err := s.GetQaFindingSharingEligibility(ctx, &v1.GetQaFindingRequest{ProjectId: projectID, Id: id})
	if err != nil {
		return err
	}
	if !e.Eligible {
		return biz.Forbidden
	}
	return nil
}
func (s *QAFindingService) findingDraftIssues(ctx context.Context, projectID string, d biz.FindingPublicationDraft) ([]biz.PublicationTextIssue, error) {
	return (biz.PublicationTextChecker{Environments: s.Environments, Secrets: s.Secrets}).CheckFields(ctx, projectID, d.PublicationFields())
}
func findingDraftView(d biz.FindingPublicationDraft, issues []biz.PublicationTextIssue) *v1.FindingPublicationDraft {
	v := &v1.FindingPublicationDraft{InternalName: d.InternalName, Title: d.Title, Description: d.Description, Steps: append([]string(nil), d.Steps...), Environment: d.Environment, Expected: d.Expected, Actual: d.Actual, RelatedRunId: d.RelatedRunID, Revision: d.Revision, Reviewed: d.Reviewed}
	for _, issue := range issues {
		v.TextIssues = append(v.TextIssues, &v1.PublicationTextIssue{Section: issue.Section, Blocked: issue.Blocked})
		if !issue.Blocked {
			continue
		}
		v.Reviewed = false
		switch issue.Section {
		case "title":
			v.Title = ""
		case "description":
			v.Description = ""
		case "environment":
			v.Environment = ""
		case "expected":
			v.Expected = ""
		case "actual":
			v.Actual = ""
		default:
			if strings.HasPrefix(issue.Section, "step.") {
				i, err := strconv.Atoi(strings.TrimPrefix(issue.Section, "step."))
				if err == nil && i >= 0 && i < len(v.Steps) {
					v.Steps[i] = ""
				}
			}
		}
	}
	return v
}
func (s *QAFindingService) GetFindingPublicationDraft(ctx context.Context, in *v1.GetQaFindingRequest) (*v1.FindingPublicationDraft, error) {
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d, err := s.Drafts.FindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	if d.Revision == "" {
		finding, err := s.Findings.Find(ctx, in.ProjectId, in.Id)
		if err != nil {
			return nil, err
		}
		d.Title, d.Description, d.Steps = finding.Title, finding.Description, append([]string(nil), finding.Steps...)
		if finding.Environment.ID != "" {
			d.Environment = finding.Environment.Name
		}
	}
	issues, err := s.findingDraftIssues(ctx, in.ProjectId, d)
	if err != nil {
		return nil, err
	}
	return findingDraftView(d, issues), nil
}
func (s *QAFindingService) SaveFindingPublicationDraft(ctx context.Context, in *v1.SaveFindingPublicationDraftRequest) (*v1.FindingPublicationDraft, error) {
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d := biz.FindingPublicationDraft{ProjectID: in.ProjectId, FindingID: in.Id, PublisherID: Current(ctx).Profile.ID, InternalName: in.InternalName, Title: in.Title, Description: in.Description, Steps: in.Steps, Environment: in.Environment, Expected: in.Expected, Actual: in.Actual, RelatedRunID: in.RelatedRunId}
	if err := s.Drafts.SaveFindingPublicationDraft(ctx, d); err != nil {
		return nil, err
	}
	return s.GetFindingPublicationDraft(ctx, &v1.GetQaFindingRequest{ProjectId: in.ProjectId, Id: in.Id})
}
func (s *QAFindingService) ReviewFindingPublicationDraft(ctx context.Context, in *v1.ReviewFindingPublicationDraftRequest) (*v1.FindingPublicationDraft, error) {
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d, err := s.Drafts.FindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	if d.Revision == "" || d.Revision != in.Revision {
		return nil, biz.DraftChanged
	}
	issues, err := s.findingDraftIssues(ctx, in.ProjectId, d)
	if err != nil {
		return nil, err
	}
	for _, issue := range issues {
		if issue.Blocked || !in.AcknowledgePersonalInformation {
			d.Reviewed = false
			return findingDraftView(d, issues), nil
		}
	}
	ok, err := s.Drafts.ReviewFindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID, in.Revision, biz.PublicationWarnings(issues))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, biz.DraftChanged
	}
	return s.GetFindingPublicationDraft(ctx, &v1.GetQaFindingRequest{ProjectId: in.ProjectId, Id: in.Id})
}
