package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// BrowserAuthStateService serves the Browser Auth States of a Target
// Environment. Their content never comes out.
type BrowserAuthStateService struct {
	v1.UnimplementedBrowserAuthStateServiceServer
	Runs biz.TestRunUsecase
}

// ListBrowserAuthStates implements v1.BrowserAuthStateServiceServer.
func (s *BrowserAuthStateService) ListBrowserAuthStates(ctx context.Context, in *v1.ListBrowserAuthStatesRequest) (*v1.ListBrowserAuthStatesResponse, error) {
	states, err := s.Runs.AuthStates.Repo.BrowserAuthStates(ctx, in.ProjectId, in.TargetEnvironmentId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListBrowserAuthStatesResponse{}
	for _, state := range states {
		out.Items = append(out.Items, browserAuthStateView(state))
	}
	return out, nil
}

// DeleteBrowserAuthState implements v1.BrowserAuthStateServiceServer.
func (s *BrowserAuthStateService) DeleteBrowserAuthState(ctx context.Context, in *v1.DeleteBrowserAuthStateRequest) (*v1.DeleteBrowserAuthStateResponse, error) {
	if err := s.Runs.AuthStates.Delete(ctx, in.ProjectId, in.TargetEnvironmentId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteBrowserAuthStateResponse{}, nil
}

// CreateBrowserAuthState implements v1.BrowserAuthStateServiceServer.
func (s *BrowserAuthStateService) CreateBrowserAuthState(ctx context.Context, in *v1.CreateBrowserAuthStateRequest) (*v1.BrowserAuthStateView, error) {
	state, err := s.Runs.SaveAuthState(ctx, Current(ctx), in.ProjectId, in.TestRunId,
		biz.NewBrowserAuthState{Label: in.Label, Replace: in.Replace, TakeoverID: in.TakeoverId})
	if err != nil {
		return nil, err
	}
	return browserAuthStateView(state), nil
}

func browserAuthStateView(s biz.BrowserAuthState) *v1.BrowserAuthStateView {
	view := &v1.BrowserAuthStateView{Id: s.ID, TargetEnvironmentId: s.EnvironmentID, Label: s.Label, Cookies: int32(s.Cookies), Origins: int32(s.Origins),
		CapturedAt: timestamppb.New(s.CapturedAt)}
	if s.CapturedBy.ID != "" {
		view.CapturedBy = &v1.BrowserAuthStateUser{UserId: s.CapturedBy.ID, Name: s.CapturedBy.Name}
	}
	return view
}
