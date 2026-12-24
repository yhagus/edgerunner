package service

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "edgerunner/api/common/v1"
	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TargetEnvironmentService serves the Target Environments of a Project with
// their Branch Mappings.
type TargetEnvironmentService struct {
	v1.UnimplementedTargetEnvironmentServiceServer
	Environments biz.TargetEnvironmentUsecase
	Branches     biz.BranchMappingUsecase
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

func (s *TargetEnvironmentService) ListBranchMappings(ctx context.Context, in *v1.ListBranchMappingsRequest) (*v1.ListBranchMappingsResponse, error) {
	refs, err := s.Branches.List(ctx, in.ProjectId, in.TargetEnvironmentId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListBranchMappingsResponse{}
	for _, ref := range refs {
		out.Items = append(out.Items, branchMappingView(ref))
	}
	return out, nil
}

func (s *TargetEnvironmentService) SetBranchMapping(ctx context.Context, in *v1.SetBranchMappingRequest) (*v1.BranchMappingView, error) {
	ref, err := s.Branches.Set(ctx, in.ProjectId, in.TargetEnvironmentId, in.RepositoryId, in.Branch)
	if err != nil {
		return nil, err
	}
	return branchMappingView(ref), nil
}

func (s *TargetEnvironmentService) DeleteBranchMapping(ctx context.Context, in *v1.DeleteBranchMappingRequest) (*v1.DeleteBranchMappingResponse, error) {
	if err := s.Branches.Delete(ctx, in.ProjectId, in.TargetEnvironmentId, in.RepositoryId); err != nil {
		return nil, err
	}
	return &v1.DeleteBranchMappingResponse{}, nil
}

func branchMappingView(ref biz.RepositoryRef) *v1.BranchMappingView {
	return &v1.BranchMappingView{RepositoryId: ref.RepositoryID, RepositoryName: ref.RepositoryName, Branch: ref.Ref,
		Source: string(ref.Source), Status: string(ref.Status), Commit: ref.Commit}
}

func targetEnvironmentView(e biz.TargetEnvironment) *v1.TargetEnvironmentView {
	return &v1.TargetEnvironmentView{Id: e.ID, ProjectId: e.ProjectID, Name: e.Name, WebBaseUrl: e.WebBaseURL, ApiBaseUrl: e.APIBaseURL,
		IsDefault: e.IsDefault, CreatedAt: timestamppb.New(e.CreatedAt), UpdatedAt: timestamppb.New(e.UpdatedAt)}
}

// branchOverrides returns the refs by Tracked Repository ID.
func branchOverrides(in []*commonv1.BranchOverride) (map[string]string, error) {
	overrides := make(map[string]string, len(in))
	for i, override := range in {
		if _, repeated := overrides[override.RepositoryId]; repeated {
			return nil, &biz.InvalidField{Code: biz.InvalidGitRef, Field: fmt.Sprintf("branchOverrides.%d.repositoryId", i), Reason: "Must not be repeated"}
		}
		overrides[override.RepositoryId] = override.Ref
	}
	return overrides, nil
}
