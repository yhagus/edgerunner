package service

import (
	"context"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// QAAssetService serves the QA Assets of Projects.
type QAAssetService struct {
	v1.UnimplementedQaAssetServiceServer
	Assets biz.AssetUsecase
}

func (s *QAAssetService) CreateQaAsset(ctx context.Context, in *v1.CreateQaAssetRequest) (*v1.QaAssetChange, error) {
	return s.edit(ctx, in.ProjectId, biz.AssetEdit{Path: in.Path, Content: []byte(in.Content), Message: in.Message})
}

func (s *QAAssetService) UpdateQaAsset(ctx context.Context, in *v1.UpdateQaAssetRequest) (*v1.QaAssetChange, error) {
	return s.edit(ctx, in.ProjectId, biz.AssetEdit{Path: in.Path, Version: in.Version, Content: []byte(in.Content), Message: in.Message})
}

func (s *QAAssetService) DeleteQaAsset(ctx context.Context, in *v1.DeleteQaAssetRequest) (*v1.QaAssetChange, error) {
	return s.edit(ctx, in.ProjectId, biz.AssetEdit{Path: in.Path, Version: in.Version, Message: in.Message})
}

func (s *QAAssetService) edit(ctx context.Context, projectID string, edit biz.AssetEdit) (*v1.QaAssetChange, error) {
	change, err := s.Assets.Edit(ctx, projectID, edit, currentAuthor(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.QaAssetChange{Path: change.Path, Version: change.Version, CommitId: change.CommitID}, nil
}

// currentAuthor attributes a change to the caller.
func currentAuthor(ctx context.Context) biz.AssetAuthor {
	user := Current(ctx).Profile
	return biz.AssetAuthor{UserID: user.ID, Name: user.Name}
}
