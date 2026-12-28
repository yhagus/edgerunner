package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/artifact/v1"
	"edgerunner/internal/biz"
)

// ArtifactFilesPath starts the path of every stored artifact file.
const ArtifactFilesPath = APIPrefix + "artifacts/"

// ArtifactService hands out links to stored Test Artifacts.
type ArtifactService struct {
	v1.UnimplementedArtifactServiceServer
	Store *biz.ArtifactStore
	Auth  *biz.AuthUsecase
}

// CreateArtifactLink implements v1.ArtifactServiceServer. The link of a
// report also opens the files its page refers to.
func (s *ArtifactService) CreateArtifactLink(ctx context.Context, in *v1.CreateArtifactLinkRequest) (*v1.CreateArtifactLinkResponse, error) {
	projectID, err := s.Store.Project(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	access, err := biz.FindProjectAccess(ctx, s.Auth.Repo, Current(ctx).Profile, projectID)
	if err != nil {
		return nil, err
	}
	if !access.May("test_runs:read") {
		return nil, biz.Forbidden
	}
	a, err := s.Store.Find(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if !a.Kind.TestArtifact() {
		return nil, biz.NotFound
	}
	files := ArtifactFilesPath + a.ID + "/files"
	url, expiresAt, err := SignedURL(ctx, s.Auth, files, files+"/"+a.Name)
	if err != nil {
		return nil, err
	}
	return &v1.CreateArtifactLinkResponse{Url: url, ExpiresAt: timestamppb.New(expiresAt)}, nil
}
