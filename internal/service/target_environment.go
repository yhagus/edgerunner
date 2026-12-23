package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TargetEnvironmentService serves the Target Environments of a Project.
type TargetEnvironmentService struct {
	v1.UnimplementedTargetEnvironmentServiceServer
	Environments biz.TargetEnvironmentUsecase
}

func (s *TargetEnvironmentService) ListTargetEnvironments(ctx context.Context, in *v1.ListTargetEnvironmentsRequest) (*v1.ListTargetEnvironmentsResponse, error) {
	environments, err := s.Environments.Repo.TargetEnvironments(ctx, in.ProjectId, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListTargetEnvironmentsResponse{}
	for _, e := range environments {
		out.Items = append(out.Items, targetEnvironmentView(e))
	}
	return out, nil
}

func (s *TargetEnvironmentService) GetTargetEnvironment(ctx context.Context, in *v1.GetTargetEnvironmentRequest) (*v1.TargetEnvironmentView, error) {
	environments, err := s.Environments.Repo.TargetEnvironments(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return targetEnvironmentView(environments[0]), nil
}

func (s *TargetEnvironmentService) CreateTargetEnvironment(ctx context.Context, in *v1.CreateTargetEnvironmentRequest) (*v1.TargetEnvironmentView, error) {
	e, err := s.Environments.Create(ctx, biz.TargetEnvironment{ProjectID: in.ProjectId, Name: in.Name,
		WebBaseURL: in.WebBaseUrl, APIBaseURL: in.ApiBaseUrl, IsDefault: in.IsDefault})
	if err != nil {
		return nil, err
	}
	return targetEnvironmentView(e), nil
}

func (s *TargetEnvironmentService) UpdateTargetEnvironment(ctx context.Context, in *v1.UpdateTargetEnvironmentRequest) (*v1.TargetEnvironmentView, error) {
	e, err := s.Environments.Update(ctx, in.ProjectId, in.Id, biz.TargetEnvironmentPatch{Name: in.Name,
		WebBaseURL: in.WebBaseUrl, APIBaseURL: in.ApiBaseUrl, IsDefault: in.IsDefault})
	if err != nil {
		return nil, err
	}
	return targetEnvironmentView(e), nil
}

func (s *TargetEnvironmentService) DeleteTargetEnvironment(ctx context.Context, in *v1.DeleteTargetEnvironmentRequest) (*v1.DeleteTargetEnvironmentResponse, error) {
	if err := s.Environments.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteTargetEnvironmentResponse{}, nil
}

func targetEnvironmentView(e biz.TargetEnvironment) *v1.TargetEnvironmentView {
	return &v1.TargetEnvironmentView{Id: e.ID, ProjectId: e.ProjectID, Name: e.Name, WebBaseUrl: e.WebBaseURL, ApiBaseUrl: e.APIBaseURL,
		IsDefault: e.IsDefault, CreatedAt: timestamppb.New(e.CreatedAt), UpdatedAt: timestamppb.New(e.UpdatedAt)}
}
