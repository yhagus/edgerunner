package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// AcceptanceReviewService serves the Acceptance Reviews of a Project.
type AcceptanceReviewService struct {
	v1.UnimplementedAcceptanceReviewServiceServer
	Reviews biz.AcceptanceReviewUsecase
}

func (s *AcceptanceReviewService) ListAcceptanceReviews(ctx context.Context, in *v1.ListAcceptanceReviewsRequest) (*v1.ListAcceptanceReviewsResponse, error) {
	reviews, total, err := s.Reviews.Repo.AcceptanceReviews(ctx, in.ProjectId, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListAcceptanceReviewsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, r := range reviews {
		item := &v1.AcceptanceReviewSummary{Id: r.ID, ProjectId: r.ProjectID, Name: r.Name, ReleaseVersion: r.ReleaseVersion,
			Phase: r.Phase, DeliverySequence: r.Sequence, DeliveryOrder: int32(r.Order), Status: reviewStatus(!r.ConfirmedAt.IsZero()),
			RequirementCount: int32(r.Requirements), CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt)}
		if !r.ConfirmedAt.IsZero() {
			item.ConfirmedAt = timestamppb.New(r.ConfirmedAt)
		}
		if !r.CompletedAt.IsZero() {
			item.CompletedAt = timestamppb.New(r.CompletedAt)
		}
		item.FollowUpOfReviewId = r.FollowUpOf
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *AcceptanceReviewService) GetAcceptanceReview(ctx context.Context, in *v1.GetAcceptanceReviewRequest) (*v1.AcceptanceReview, error) {
	r, err := s.Reviews.Repo.AcceptanceReview(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func (s *AcceptanceReviewService) CreateAcceptanceReview(ctx context.Context, in *v1.CreateAcceptanceReviewRequest) (*v1.AcceptanceReview, error) {
	r, err := s.Reviews.Create(ctx, in.ProjectId,
		biz.Delivery{Name: in.Name, ReleaseVersion: in.ReleaseVersion, Phase: in.Phase, Sequence: in.DeliverySequence, Order: int(in.DeliveryOrder)},
		biz.ScopeSelection{RequirementIDs: in.RequirementIds, SourceReviewID: in.SourceReviewId})
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func (s *AcceptanceReviewService) UpdateAcceptanceReview(ctx context.Context, in *v1.UpdateAcceptanceReviewRequest) (*v1.AcceptanceReview, error) {
	patch := biz.AcceptanceReviewPatch{Name: in.Name, ReleaseVersion: in.ReleaseVersion, Phase: in.Phase, Sequence: in.DeliverySequence}
	if in.DeliveryOrder != nil {
		patch.Order = new(int(*in.DeliveryOrder))
	}
	if in.Requirements != nil {
		patch.Requirements = new(scopeRequirements(in.Requirements.Values))
	}
	if in.Exclusions != nil {
		exclusions := make([]biz.ScopeExclusion, len(in.Exclusions.Values))
		for i, e := range in.Exclusions.Values {
			exclusions[i] = biz.ScopeExclusion{RequirementID: e.RequirementId, Description: e.Description}
		}
		patch.Exclusions = &exclusions
	}
	r, err := s.Reviews.Update(ctx, in.ProjectId, in.Id, int(in.DraftVersion), patch)
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func (s *AcceptanceReviewService) AddAcceptanceReviewRequirements(ctx context.Context, in *v1.AddAcceptanceReviewRequirementsRequest) (*v1.AcceptanceReview, error) {
	r, err := s.Reviews.AddRequirements(ctx, in.ProjectId, in.Id, int(in.DraftVersion),
		biz.ScopeSelection{RequirementIDs: in.RequirementIds, SourceReviewID: in.SourceReviewId})
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func (s *AcceptanceReviewService) ConfirmAcceptanceReview(ctx context.Context, in *v1.ConfirmAcceptanceReviewRequest) (*v1.AcceptanceReview, error) {
	r, err := s.Reviews.Confirm(ctx, in.ProjectId, in.Id, int(in.DraftVersion), Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func reviewStatus(confirmed bool) string {
	if confirmed {
		return "confirmed"
	}
	return "draft"
}

func acceptanceReviewView(r biz.AcceptanceReview) *v1.AcceptanceReview {
	out := &v1.AcceptanceReview{Id: r.ID, ProjectId: r.ProjectID, Name: r.Name, ReleaseVersion: r.ReleaseVersion, Phase: r.Phase,
		DeliverySequence: r.Sequence, DeliveryOrder: int32(r.Order), Status: reviewStatus(r.Confirmed()), DraftVersion: int32(r.Version),
		AgreementRevision: int32(r.Revision), Scope: acceptanceScopeView(r.Scope), CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt)}
	if a := r.Original; a != nil {
		out.OriginalAgreement = acceptanceAgreementView(*a)
	}
	out.FollowUpOfReviewId = r.FollowUpOf
	if c := r.Completion; c != nil {
		out.CompletedAt, out.CompletedBy = timestamppb.New(c.At), userRef(c.By)
	}
	return out
}

func acceptanceAgreementView(a biz.AcceptanceAgreement) *v1.AcceptanceAgreement {
	return &v1.AcceptanceAgreement{Revision: int32(a.Revision), Scope: acceptanceScopeView(a.Scope),
		ConfirmedBy: userRef(a.ConfirmedBy), ConfirmedAt: timestamppb.New(a.ConfirmedAt)}
}

func scopeRequirementView(q biz.ScopeRequirement) *v1.ScopeRequirement {
	out := &v1.ScopeRequirement{RequirementId: q.RequirementID, BusinessAreaId: q.AreaID, BusinessAreaName: q.AreaName,
		Reference: q.Reference, Title: q.Title, Description: q.Description, Priority: string(q.Priority),
		Source: q.Source, Basis: string(q.Basis)}
	for _, c := range q.Criteria {
		out.Criteria = append(out.Criteria, &v1.AcceptanceCriterion{Id: c.ID, Text: c.Text, Mandatory: c.Mandatory,
			WordingRevision: int32(c.WordingRevision)})
	}
	return out
}

func scopeRequirements(edits []*v1.ScopeRequirementEdit) []biz.ScopeRequirement {
	requirements := make([]biz.ScopeRequirement, len(edits))
	for i, q := range edits {
		requirements[i] = biz.ScopeRequirement{RequirementID: q.RequirementId, Title: q.Title, Description: q.Description,
			Priority: biz.BusinessPriority(q.Priority), Criteria: acceptanceCriteria(q.Criteria)}
	}
	return requirements
}

func acceptanceScopeView(s biz.AcceptanceScope) *v1.AcceptanceScope {
	out := &v1.AcceptanceScope{}
	for _, q := range s.Requirements {
		out.Requirements = append(out.Requirements, scopeRequirementView(q))
	}
	for _, e := range s.Exclusions {
		out.Exclusions = append(out.Exclusions, &v1.ScopeExclusion{RequirementId: e.RequirementID, Reference: e.Reference, Description: e.Description})
	}
	return out
}
