package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// GitCredentialService serves Git Credentials without their secrets.
type GitCredentialService struct {
	v1.UnimplementedGitCredentialServiceServer
	Credentials biz.GitCredentialUsecase
}

func (s *GitCredentialService) ListGitCredentials(ctx context.Context, _ *v1.ListGitCredentialsRequest) (*v1.ListGitCredentialsResponse, error) {
	credentials, err := s.Credentials.Repo.GitCredentials(ctx, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListGitCredentialsResponse{}
	for _, c := range credentials {
		out.Items = append(out.Items, gitCredentialView(c))
	}
	return out, nil
}

func (s *GitCredentialService) GetGitCredential(ctx context.Context, in *v1.GetGitCredentialRequest) (*v1.GitCredentialView, error) {
	credentials, err := s.Credentials.Repo.GitCredentials(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return gitCredentialView(credentials[0]), nil
}

func (s *GitCredentialService) CreateGitCredential(ctx context.Context, in *v1.CreateGitCredentialRequest) (*v1.GitCredentialView, error) {
	c, err := s.Credentials.Create(ctx, biz.GitCredential{Name: in.Name, Kind: biz.GitCredentialKind(in.Kind),
		Host: in.Host, Username: in.Username, CreatedByID: Current(ctx).Profile.ID}, in.Secret)
	if err != nil {
		return nil, err
	}
	return gitCredentialView(c), nil
}

func (s *GitCredentialService) UpdateGitCredential(ctx context.Context, in *v1.UpdateGitCredentialRequest) (*v1.GitCredentialView, error) {
	c, err := s.Credentials.Update(ctx, in.Id, in.Name, in.Username, in.Secret)
	if err != nil {
		return nil, err
	}
	return gitCredentialView(c), nil
}

func (s *GitCredentialService) DeleteGitCredential(ctx context.Context, in *v1.DeleteGitCredentialRequest) (*v1.DeleteGitCredentialResponse, error) {
	if err := s.Credentials.Delete(ctx, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteGitCredentialResponse{}, nil
}

func gitCredentialView(c biz.GitCredential) *v1.GitCredentialView {
	return &v1.GitCredentialView{Id: c.ID, Name: c.Name, Kind: string(c.Kind), Host: c.Host, Username: c.Username, CreatedById: c.CreatedByID,
		CreatedAt: timestamppb.New(c.CreatedAt), UpdatedAt: timestamppb.New(c.UpdatedAt)}
}
