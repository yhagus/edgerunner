package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ProjectService serves Projects.
type ProjectService struct {
	v1.UnimplementedProjectServiceServer
	Projects biz.ProjectUsecase
}

func (s *ProjectService) ListProjects(ctx context.Context, _ *v1.ListProjectsRequest) (*v1.ListProjectsResponse, error) {
	projects, err := s.Projects.Repo.Projects(ctx, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListProjectsResponse{}
	for _, p := range projects {
		out.Items = append(out.Items, projectView(p))
	}
	return out, nil
}

func (s *ProjectService) GetProject(ctx context.Context, in *v1.GetProjectRequest) (*v1.ProjectView, error) {
	projects, err := s.Projects.Repo.Projects(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return projectView(projects[0]), nil
}

func (s *ProjectService) CreateProject(ctx context.Context, in *v1.CreateProjectRequest) (*v1.ProjectView, error) {
	p, err := s.Projects.Create(ctx, biz.Project{Slug: in.Slug, Name: in.Name, Description: in.Description}, currentAuthor(ctx))
	if err != nil {
		return nil, err
	}
	return projectView(p), nil
}

func (s *ProjectService) UpdateProject(ctx context.Context, in *v1.UpdateProjectRequest) (*v1.ProjectView, error) {
	p, err := s.Projects.Update(ctx, in.Id, biz.ProjectPatch{Slug: in.Slug, Name: in.Name, Description: in.Description})
	if err != nil {
		return nil, err
	}
	return projectView(p), nil
}

func (s *ProjectService) DeleteProject(ctx context.Context, in *v1.DeleteProjectRequest) (*v1.DeleteProjectResponse, error) {
	if err := s.Projects.Delete(ctx, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteProjectResponse{}, nil
}

func projectView(p biz.Project) *v1.ProjectView {
	return &v1.ProjectView{Id: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description,
		CreatedAt: timestamppb.New(p.CreatedAt), UpdatedAt: timestamppb.New(p.UpdatedAt)}
}
