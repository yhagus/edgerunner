package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// EnvironmentSecretService serves the Environment Secrets of a Target
// Environment. Values go in and never come out.
type EnvironmentSecretService struct {
	v1.UnimplementedEnvironmentSecretServiceServer
	Secrets biz.EnvironmentSecretUsecase
}

func (s *EnvironmentSecretService) ListEnvironmentSecrets(ctx context.Context, in *v1.ListEnvironmentSecretsRequest) (*v1.ListEnvironmentSecretsResponse, error) {
	secrets, err := s.Secrets.Repo.EnvironmentSecrets(ctx, in.ProjectId, in.TargetEnvironmentId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListEnvironmentSecretsResponse{}
	for _, secret := range secrets {
		out.Items = append(out.Items, environmentSecretView(secret))
	}
	return out, nil
}

func (s *EnvironmentSecretService) CreateEnvironmentSecret(ctx context.Context, in *v1.CreateEnvironmentSecretRequest) (*v1.EnvironmentSecretView, error) {
	secret, err := s.Secrets.Create(ctx, in.ProjectId, in.TargetEnvironmentId, in.Key, in.Value)
	if err != nil {
		return nil, err
	}
	return environmentSecretView(secret), nil
}

func (s *EnvironmentSecretService) RotateEnvironmentSecret(ctx context.Context, in *v1.RotateEnvironmentSecretRequest) (*v1.EnvironmentSecretView, error) {
	secret, err := s.Secrets.Rotate(ctx, in.ProjectId, in.TargetEnvironmentId, in.Key, in.Value)
	if err != nil {
		return nil, err
	}
	return environmentSecretView(secret), nil
}

func (s *EnvironmentSecretService) DeleteEnvironmentSecret(ctx context.Context, in *v1.DeleteEnvironmentSecretRequest) (*v1.DeleteEnvironmentSecretResponse, error) {
	if err := s.Secrets.Delete(ctx, in.ProjectId, in.TargetEnvironmentId, in.Key); err != nil {
		return nil, err
	}
	return &v1.DeleteEnvironmentSecretResponse{}, nil
}

func environmentSecretView(s biz.EnvironmentSecret) *v1.EnvironmentSecretView {
	return &v1.EnvironmentSecretView{Key: s.Key, CreatedAt: timestamppb.New(s.CreatedAt), UpdatedAt: timestamppb.New(s.UpdatedAt)}
}
