package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func (s *ProgressService) ListDeliveryPlans(ctx context.Context, in *v1.ListDeliveryPlansRequest) (*v1.DeliveryPlans, error) {
	plans, err := s.Progress.DeliveryPlans(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.DeliveryPlans{}
	for _, p := range plans {
		out.Current = planView(p)
		out.History = append(out.History, out.Current)
	}
	return out, nil
}

func (s *ProgressService) RecordDeliveryPlan(ctx context.Context, in *v1.RecordDeliveryPlanRequest) (*v1.DeliveryPlan, error) {
	input := biz.PlanInput{Version: int(in.Version), TargetDate: in.TargetDate}
	for _, c := range in.Checkpoints {
		input.Checkpoints = append(input.Checkpoints, biz.CheckpointInput{Date: c.Date, Delivered: int(c.Delivered),
			Verified: int(c.Verified), Met: int(c.Met)})
	}
	p, err := s.Progress.RecordDeliveryPlan(ctx, in.ProjectId, in.Id, input, Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	return planView(p), nil
}

func planView(p biz.DeliveryPlan) *v1.DeliveryPlan {
	out := &v1.DeliveryPlan{Version: int32(p.Version), RecordedBy: userRef(p.RecordedBy), RecordedAt: timestamppb.New(p.RecordedAt)}
	if !p.TargetDate.IsZero() {
		out.TargetDate = p.TargetDate.Format(time.DateOnly)
	}
	for _, c := range p.Checkpoints {
		out.Checkpoints = append(out.Checkpoints, plannedCheckpointView(c))
	}
	return out
}

func plannedCheckpointView(c biz.PlannedCheckpoint) *v1.PlannedCheckpoint {
	return &v1.PlannedCheckpoint{Date: c.Date.Format(time.DateOnly), Delivered: int32(c.Delivered),
		Verified: int32(c.Verified), Met: int32(c.Met)}
}
