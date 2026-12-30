package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// BusinessRequirementService serves the requirement library of a Project.
type BusinessRequirementService struct {
	v1.UnimplementedBusinessRequirementServiceServer
	Requirements biz.BusinessRequirementUsecase
}

func (s *BusinessRequirementService) ListBusinessAreas(ctx context.Context, in *v1.ListBusinessAreasRequest) (*v1.ListBusinessAreasResponse, error) {
	areas, err := s.Requirements.Repo.BusinessAreas(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListBusinessAreasResponse{}
	for _, a := range areas {
		out.Items = append(out.Items, businessAreaView(a))
	}
	return out, nil
}

func (s *BusinessRequirementService) CreateBusinessArea(ctx context.Context, in *v1.CreateBusinessAreaRequest) (*v1.BusinessArea, error) {
	area, err := s.Requirements.CreateArea(ctx, in.ProjectId, in.Name)
	if err != nil {
		return nil, err
	}
	return businessAreaView(area), nil
}

func (s *BusinessRequirementService) UpdateBusinessArea(ctx context.Context, in *v1.UpdateBusinessAreaRequest) (*v1.BusinessArea, error) {
	area, err := s.Requirements.RenameArea(ctx, in.ProjectId, in.Id, in.Name)
	if err != nil {
		return nil, err
	}
	return businessAreaView(area), nil
}

func (s *BusinessRequirementService) ListBusinessRequirements(ctx context.Context, in *v1.ListBusinessRequirementsRequest) (*v1.ListBusinessRequirementsResponse, error) {
	filter := biz.BusinessRequirementFilter{AreaID: in.BusinessAreaId, Priority: biz.BusinessPriority(in.Priority), Search: in.Search}
	requirements, total, err := s.Requirements.Repo.BusinessRequirements(ctx, in.ProjectId, filter, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListBusinessRequirementsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, r := range requirements {
		out.Items = append(out.Items, businessRequirementView(r))
	}
	return out, nil
}

func (s *BusinessRequirementService) GetBusinessRequirement(ctx context.Context, in *v1.GetBusinessRequirementRequest) (*v1.BusinessRequirement, error) {
	r, err := s.Requirements.Repo.BusinessRequirement(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return businessRequirementView(r), nil
}

func (s *BusinessRequirementService) CreateBusinessRequirement(ctx context.Context, in *v1.CreateBusinessRequirementRequest) (*v1.BusinessRequirement, error) {
	criteria := acceptanceCriteria(in.Criteria)
	r, err := s.Requirements.Create(ctx, in.ProjectId, in.Reference, biz.BusinessRequirementPatch{AreaID: &in.BusinessAreaId,
		Title: &in.Title, Description: &in.Description, Priority: new(biz.BusinessPriority(in.Priority)), Criteria: &criteria})
	if err != nil {
		return nil, err
	}
	return businessRequirementView(r), nil
}

func (s *BusinessRequirementService) UpdateBusinessRequirement(ctx context.Context, in *v1.UpdateBusinessRequirementRequest) (*v1.BusinessRequirement, error) {
	patch := biz.BusinessRequirementPatch{AreaID: in.BusinessAreaId, Title: in.Title, Description: in.Description}
	if in.Priority != nil {
		patch.Priority = new(biz.BusinessPriority(*in.Priority))
	}
	if in.Criteria != nil {
		patch.Criteria = new(acceptanceCriteria(in.Criteria.Values))
	}
	r, err := s.Requirements.Update(ctx, in.ProjectId, in.Id, patch)
	if err != nil {
		return nil, err
	}
	return businessRequirementView(r), nil
}

func acceptanceCriteria(in []*v1.AcceptanceCriterion) []biz.AcceptanceCriterion {
	criteria := make([]biz.AcceptanceCriterion, len(in))
	for i, c := range in {
		criteria[i] = biz.AcceptanceCriterion{ID: c.Id, Text: c.Text, Mandatory: c.Mandatory}
	}
	return criteria
}

func businessAreaView(a biz.BusinessArea) *v1.BusinessArea {
	return &v1.BusinessArea{Id: a.ID, ProjectId: a.ProjectID, Name: a.Name,
		CreatedAt: timestamppb.New(a.CreatedAt), UpdatedAt: timestamppb.New(a.UpdatedAt)}
}

func businessRequirementView(r biz.BusinessRequirement) *v1.BusinessRequirement {
	out := &v1.BusinessRequirement{Id: r.ID, ProjectId: r.ProjectID, BusinessAreaId: r.Area.ID, BusinessAreaName: r.Area.Name,
		Reference: r.Reference, Title: r.Title, Description: r.Description, Priority: string(r.Priority),
		CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt),
		Source: r.Source, Basis: string(r.Basis)}
	for _, c := range r.Criteria {
		out.Criteria = append(out.Criteria, &v1.AcceptanceCriterion{Id: c.ID, Text: c.Text, Mandatory: c.Mandatory})
	}
	return out
}
