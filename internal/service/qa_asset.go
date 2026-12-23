package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// QAAssetService serves the QA Assets of Projects.
type QAAssetService struct {
	v1.UnimplementedQaAssetServiceServer
	Assets biz.AssetUsecase
}

func (s *QAAssetService) GetQaAssetTree(ctx context.Context, in *v1.GetQaAssetTreeRequest) (*v1.GetTreeResponse, error) {
	tree, err := s.Assets.Reader.Tree(ctx, in.ProjectId, in.Ref, in.Path)
	if err != nil {
		return nil, err
	}
	return gitTreeView(tree), nil
}

func (s *QAAssetService) GetQaAsset(ctx context.Context, in *v1.GetQaAssetRequest) (*v1.GetFileResponse, error) {
	file, err := s.Assets.Reader.File(ctx, in.ProjectId, in.Ref, in.Path)
	if err != nil {
		return nil, err
	}
	return gitFileView(file), nil
}

func (s *QAAssetService) ListQaAssetCommits(ctx context.Context, in *v1.ListQaAssetCommitsRequest) (*v1.ListQaAssetCommitsResponse, error) {
	history, err := s.Assets.Reader.History(ctx, in.ProjectId, in.Path, int(in.GetLimit()), in.PageToken)
	if err != nil {
		return nil, err
	}
	out := &v1.ListQaAssetCommitsResponse{NextPageToken: history.Next}
	for _, commit := range history.Commits {
		out.Items = append(out.Items, assetCommitView(commit))
	}
	return out, nil
}

func (s *QAAssetService) GetQaAssetCommitDiff(ctx context.Context, in *v1.GetQaAssetCommitDiffRequest) (*v1.GetQaAssetCommitDiffResponse, error) {
	commit, diff, err := s.Assets.Reader.CommitDiff(ctx, in.ProjectId, in.CommitSha, in.Path)
	if err != nil {
		return nil, err
	}
	return &v1.GetQaAssetCommitDiffResponse{Commit: assetCommitView(commit), Diff: gitDiffView(diff)}, nil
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
	return &v1.QaAssetChange{Path: change.Path, Version: change.Version, CommitSha: change.CommitID}, nil
}

func (s *QAAssetService) RevertQaAssetCommit(ctx context.Context, in *v1.RevertQaAssetCommitRequest) (*v1.QaAssetCommit, error) {
	commit, err := s.Assets.Revert(ctx, in.ProjectId, in.CommitSha, currentAuthor(ctx))
	if err != nil {
		return nil, err
	}
	return assetCommitView(commit), nil
}

func assetCommitView(c biz.AssetCommit) *v1.QaAssetCommit {
	return &v1.QaAssetCommit{Sha: c.ID, ParentSha: c.ParentID, Message: c.Message,
		Author:       &v1.QaAssetCommit_Author{UserId: c.Author.UserID, Name: c.Author.Name},
		ChatThreadId: c.Author.ThreadID, RevertedSha: c.RevertedID, CommittedAt: timestamppb.New(c.Time)}
}

// currentAuthor attributes a change to the caller.
func currentAuthor(ctx context.Context) biz.AssetAuthor {
	user := Current(ctx).Profile
	return biz.AssetAuthor{UserID: user.ID, Name: user.Name}
}
