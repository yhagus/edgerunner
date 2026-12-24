package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// InteractiveTakeoverService serves the control of live browsers.
type InteractiveTakeoverService struct {
	v1.UnimplementedInteractiveTakeoverServiceServer
	Runs biz.TestRunUsecase
}

// GetTakeover implements v1.InteractiveTakeoverServiceServer.
func (s *InteractiveTakeoverService) GetTakeover(ctx context.Context, in *v1.GetTakeoverRequest) (*v1.TakeoverView, error) {
	run, takeover, err := s.Runs.Takeover(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return takeoverView(run, takeover), nil
}

// ClaimTakeover implements v1.InteractiveTakeoverServiceServer.
func (s *InteractiveTakeoverService) ClaimTakeover(ctx context.Context, in *v1.ClaimTakeoverRequest) (*v1.HeldTakeoverView, error) {
	run, takeover, err := s.Runs.ClaimTakeover(ctx, Current(ctx), in.ProjectId, in.Id, in.ViewerId)
	return heldTakeoverView(run, takeover, err)
}

// RenewTakeover implements v1.InteractiveTakeoverServiceServer.
func (s *InteractiveTakeoverService) RenewTakeover(ctx context.Context, in *v1.RenewTakeoverRequest) (*v1.HeldTakeoverView, error) {
	run, takeover, err := s.Runs.RenewTakeover(ctx, Current(ctx), in.ProjectId, in.Id, in.TakeoverId, in.ViewerId)
	return heldTakeoverView(run, takeover, err)
}

// ReleaseTakeover implements v1.InteractiveTakeoverServiceServer.
func (s *InteractiveTakeoverService) ReleaseTakeover(ctx context.Context, in *v1.ReleaseTakeoverRequest) (*v1.ReleaseTakeoverResponse, error) {
	if err := s.Runs.ReleaseTakeover(ctx, Current(ctx), in.ProjectId, in.Id, in.TakeoverId); err != nil {
		return nil, err
	}
	return &v1.ReleaseTakeoverResponse{}, nil
}

func heldTakeoverView(run biz.TestRun, takeover biz.Takeover, err error) (*v1.HeldTakeoverView, error) {
	if err != nil {
		return nil, err
	}
	return &v1.HeldTakeoverView{TakeoverId: takeover.Holder.ID, Takeover: takeoverView(run, takeover), ExpiresAt: timestamppb.New(takeover.ExpiresAt)}, nil
}

func takeoverView(run biz.TestRun, takeover biz.Takeover) *v1.TakeoverView {
	view := &v1.TakeoverView{Automation: string(takeover.Automation(run)), TimeLimitAt: optionalTime(run.TimeLimitAt), PausedMs: float64(run.Paused.Milliseconds())}
	// The holder of a browser that is gone controls nothing.
	if h := takeover.Holder; h != nil && takeover.Automation(run) != biz.AutomationNone {
		view.Holder = &v1.TakeoverHolder{UserId: h.User.ID, Name: h.User.Name, ClaimedAt: timestamppb.New(h.ClaimedAt)}
	}
	if end := takeover.Ended; end != nil {
		view.Ended = &v1.TakeoverEnd{Reason: string(end.Reason), UserId: end.User.ID, Name: end.User.Name}
	}
	return view
}
