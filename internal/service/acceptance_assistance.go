package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// AcceptanceAssistanceService serves the selection of a Chat Thread and the
// coverage of a review.
type AcceptanceAssistanceService struct {
	v1.UnimplementedAcceptanceAssistanceServiceServer
	Assistance biz.AcceptanceAssistanceUsecase
}

func (s *AcceptanceAssistanceService) GetAcceptanceFocus(ctx context.Context, in *v1.GetAcceptanceFocusRequest) (*v1.AcceptanceFocusView, error) {
	f, err := s.Assistance.Focus(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ThreadId)
	if err != nil || f == nil {
		return &v1.AcceptanceFocusView{}, err
	}
	return acceptanceFocusView(*f), nil
}

func (s *AcceptanceAssistanceService) SetAcceptanceFocus(ctx context.Context, in *v1.SetAcceptanceFocusRequest) (*v1.AcceptanceFocusView, error) {
	f, err := s.Assistance.SetFocus(ctx, Current(ctx).Profile, biz.AcceptanceFocus{ProjectID: in.ProjectId, ThreadID: in.ThreadId,
		ReviewID: in.ReviewId, AreaID: in.BusinessAreaId, TestingFocus: in.TestingFocus}, in.CheckCriterionIds)
	if err != nil {
		return nil, err
	}
	return acceptanceFocusView(f), nil
}

func (s *AcceptanceAssistanceService) ClearAcceptanceFocus(ctx context.Context, in *v1.ClearAcceptanceFocusRequest) (*v1.ClearAcceptanceFocusResponse, error) {
	return &v1.ClearAcceptanceFocusResponse{}, s.Assistance.ClearFocus(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ThreadId)
}

func acceptanceFocusView(f biz.CurrentFocus) *v1.AcceptanceFocusView {
	return &v1.AcceptanceFocusView{Focus: &v1.AcceptanceFocus{ReviewId: f.ReviewID, ReviewName: f.ReviewName,
		AgreementRevision: int32(f.AgreementRevision), BusinessAreaId: f.AreaID, BusinessAreaName: f.AreaName, BusinessAreaInScope: f.AreaInScope,
		TestingFocus: f.TestingFocus, UpdatedAt: timestamppb.New(f.UpdatedAt),
		CheckCriterionIds: f.CheckIDs, OutdatedCheckCriterionIds: f.OutdatedCheckIDs}}
}

func (s *AcceptanceAssistanceService) GetCheckPlan(ctx context.Context, in *v1.GetCheckPlanRequest) (*v1.CheckPlan, error) {
	plan, err := s.Assistance.CheckPlan(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ReviewId, biz.CheckMode(in.Mode), in.BusinessAreaId)
	if err != nil {
		return nil, err
	}
	r := plan.Review
	out := &v1.CheckPlan{AgreementRevision: int32(r.Revision), ReviewId: r.ID, ReviewName: r.Name, ReleaseVersion: r.ReleaseVersion,
		Phase: r.Phase}
	for _, c := range plan.Checks {
		q := c.Requirement
		out.Checks = append(out.Checks, &v1.PlannedCheck{RequirementId: q.RequirementID, Reference: q.Reference, Title: q.Title,
			Priority: string(q.Priority), BusinessAreaId: q.AreaID, BusinessAreaName: q.AreaName, DeliveryStatus: string(q.DeliveryStatus),
			CriterionId: c.Criterion.ID, Text: c.Criterion.Text, Mandatory: c.Criterion.Mandatory, State: string(c.Criterion.State),
			Coverage: string(c.Coverage), Assets: c.Assets, PendingProposals: int32(c.PendingProposals)})
	}
	return out, nil
}

func (s *AcceptanceAssistanceService) GetAcceptanceCoverage(ctx context.Context, in *v1.GetAcceptanceCoverageRequest) (*v1.AcceptanceCoverage, error) {
	return s.coverage(ctx, in.ProjectId, in.ReviewId)
}

func (s *AcceptanceAssistanceService) ConfirmAcceptanceCoverage(ctx context.Context, in *v1.ConfirmAcceptanceCoverageRequest) (*v1.AcceptanceCoverage, error) {
	by := Current(ctx).Profile
	if err := s.Assistance.ConfirmCoverage(ctx, in.ProjectId, biz.UserRef{ID: by.ID, Name: by.Name}, in.ReviewId, in.EntryIds); err != nil {
		return nil, err
	}
	return s.coverage(ctx, in.ProjectId, in.ReviewId)
}

func (s *AcceptanceAssistanceService) DismissAcceptanceProposal(ctx context.Context, in *v1.DismissAcceptanceProposalRequest) (*v1.DismissAcceptanceProposalResponse, error) {
	return &v1.DismissAcceptanceProposalResponse{}, s.Assistance.DismissProposal(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ReviewId, in.Id)
}

func (s *AcceptanceAssistanceService) coverage(ctx context.Context, projectID, reviewID string) (*v1.AcceptanceCoverage, error) {
	c, err := s.Assistance.Coverage(ctx, projectID, Current(ctx).Profile.ID, reviewID)
	if err != nil {
		return nil, err
	}
	out := &v1.AcceptanceCoverage{AgreementRevision: int32(c.Revision)}
	for _, q := range c.Requirements {
		requirement := &v1.CoveredRequirement{RequirementId: q.RequirementID, Reference: q.Reference, Title: q.Title,
			Priority: string(q.Priority), BusinessAreaId: q.AreaID, BusinessAreaName: q.AreaName}
		for _, criterion := range q.Criteria {
			requirement.Criteria = append(requirement.Criteria, &v1.CoveredCriterion{CriterionId: criterion.ID, Text: criterion.Text,
				Mandatory: criterion.Mandatory, State: string(criterion.State),
				Confirmed: coverageEntryView(criterion.Confirmed), Proposal: coverageEntryView(criterion.Proposal)})
		}
		out.Requirements = append(out.Requirements, requirement)
	}
	for _, r := range c.Risks {
		out.Risks = append(out.Risks, &v1.AcceptanceRisk{Id: r.ID, Description: r.Description, Reason: r.Reason, ProposedAt: timestamppb.New(r.ProposedAt)})
	}
	return out, nil
}

func coverageEntryView(e *biz.MappedEntry) *v1.CoverageEntry {
	if e == nil {
		return nil
	}
	out := &v1.CoverageEntry{Id: e.ID, Coverage: string(e.Coverage), Note: e.Note, ProposedByName: e.ProposedBy.Name, ProposedAt: timestamppb.New(e.ProposedAt)}
	for _, file := range e.Files {
		out.Assets = append(out.Assets, &v1.CoverageAsset{Path: file.Path, Exists: file.Exists})
	}
	if c := e.Confirmation; c != nil {
		out.ConfirmedByName, out.ConfirmedAt = c.By.Name, timestamppb.New(c.At)
	}
	return out
}
