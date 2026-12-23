package service

import (
	"context"
	"time"

	"golang.org/x/crypto/ssh"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TrackedRepositoryService serves the Tracked Repositories of a Project.
type TrackedRepositoryService struct {
	v1.UnimplementedTrackedRepositoryServiceServer
	Repositories biz.TrackedRepositoryUsecase
}

func (s *TrackedRepositoryService) ListTrackedRepositories(ctx context.Context, in *v1.ListTrackedRepositoriesRequest) (*v1.ListTrackedRepositoriesResponse, error) {
	repositories, err := s.Repositories.Repo.TrackedRepositories(ctx, in.ProjectId, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListTrackedRepositoriesResponse{}
	for _, r := range repositories {
		out.Items = append(out.Items, trackedRepositoryView(r))
	}
	return out, nil
}

func (s *TrackedRepositoryService) GetTrackedRepository(ctx context.Context, in *v1.GetTrackedRepositoryRequest) (*v1.TrackedRepositoryView, error) {
	repositories, err := s.Repositories.Repo.TrackedRepositories(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return trackedRepositoryView(repositories[0]), nil
}

func (s *TrackedRepositoryService) CreateTrackedRepository(ctx context.Context, in *v1.CreateTrackedRepositoryRequest) (*v1.TrackedRepositoryView, error) {
	r, err := s.Repositories.Create(ctx, biz.TrackedRepository{ProjectID: in.ProjectId, Name: in.Name, RemoteURL: in.RemoteUrl, GitCredentialID: in.GitCredentialId})
	if err != nil {
		return nil, err
	}
	return trackedRepositoryView(r), nil
}

func (s *TrackedRepositoryService) UpdateTrackedRepository(ctx context.Context, in *v1.UpdateTrackedRepositoryRequest) (*v1.TrackedRepositoryView, error) {
	r, err := s.Repositories.Update(ctx, in.ProjectId, in.Id, biz.TrackedRepositoryPatch{Name: in.Name, RemoteURL: in.RemoteUrl, GitCredentialID: in.GitCredentialId})
	if err != nil {
		return nil, err
	}
	return trackedRepositoryView(r), nil
}

func (s *TrackedRepositoryService) DeleteTrackedRepository(ctx context.Context, in *v1.DeleteTrackedRepositoryRequest) (*v1.DeleteTrackedRepositoryResponse, error) {
	if err := s.Repositories.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteTrackedRepositoryResponse{}, nil
}

func (s *TrackedRepositoryService) SyncTrackedRepository(ctx context.Context, in *v1.SyncTrackedRepositoryRequest) (*v1.TrackedRepositoryView, error) {
	r, err := s.Repositories.Sync(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return trackedRepositoryView(r), nil
}

func trackedRepositoryView(r biz.TrackedRepository) *v1.TrackedRepositoryView {
	out := &v1.TrackedRepositoryView{Id: r.ID, ProjectId: r.ProjectID, Name: r.Name, RemoteUrl: r.RemoteURL, GitCredentialId: r.GitCredentialID,
		SyncStatus: string(r.Status(time.Now())), DefaultBranch: r.DefaultBranch, LastSyncedCommit: r.LastSyncedCommit,
		LastSyncedAt: optionalTime(r.LastSyncedAt), LastSyncStartedAt: optionalTime(r.SyncStartedAt),
		CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt)}
	if r.SyncError != "" {
		out.SyncError = &v1.TrackedRepositoryView_SyncError{Code: string(r.SyncError), Message: r.SyncError.Message()}
	}
	if key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(r.SSHHostKey)); err == nil {
		out.SshHostKeyFingerprint = ssh.FingerprintSHA256(key)
	}
	return out
}

// optionalTime leaves an unknown time out of a view.
func optionalTime(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
