package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ScheduledRunService serves the Scheduled Runs of a Project.
type ScheduledRunService struct {
	v1.UnimplementedScheduledRunServiceServer
	Schedules biz.ScheduledRunUsecase
}

func (s *ScheduledRunService) ListScheduledRuns(ctx context.Context, in *v1.ListScheduledRunsRequest) (*v1.ListScheduledRunsResponse, error) {
	schedules, err := s.Schedules.Repo.ScheduledRuns(ctx, in.ProjectId, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListScheduledRunsResponse{}
	for _, schedule := range schedules {
		out.Items = append(out.Items, scheduledRunView(ctx, schedule))
	}
	return out, nil
}

func (s *ScheduledRunService) GetScheduledRun(ctx context.Context, in *v1.GetScheduledRunRequest) (*v1.ScheduledRunView, error) {
	schedule, err := s.Schedules.Find(ctx, in.ProjectId, in.Id)
	return viewSchedule(ctx, schedule, err)
}

func (s *ScheduledRunService) CreateScheduledRun(ctx context.Context, in *v1.CreateScheduledRunRequest) (*v1.ScheduledRunView, error) {
	patch := biz.ScheduledRunPatch{Name: &in.Name, PresetID: &in.RunPresetId, Cron: &in.Cron, TimeZone: &in.TimeZone, Enabled: new(in.Enabled == nil || *in.Enabled)}
	var webhook *biz.NewWebhook
	if in.Webhook != nil {
		webhook = new(newWebhook(in.Webhook.Kind, in.Webhook.Url, in.Webhook.Headers))
	}
	schedule, err := s.Schedules.Create(ctx, Current(ctx).Profile, in.ProjectId, patch, webhook)
	return viewSchedule(ctx, schedule, err)
}

func (s *ScheduledRunService) UpdateScheduledRun(ctx context.Context, in *v1.UpdateScheduledRunRequest) (*v1.ScheduledRunView, error) {
	schedule, err := s.Schedules.Update(ctx, Current(ctx).Profile, in.ProjectId, in.Id, biz.ScheduledRunPatch{Name: in.Name, PresetID: in.RunPresetId,
		Cron: in.Cron, TimeZone: in.TimeZone, Enabled: in.Enabled})
	return viewSchedule(ctx, schedule, err)
}

func (s *ScheduledRunService) DeleteScheduledRun(ctx context.Context, in *v1.DeleteScheduledRunRequest) (*v1.DeleteScheduledRunResponse, error) {
	if err := s.Schedules.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteScheduledRunResponse{}, nil
}

func (s *ScheduledRunService) SetScheduledRunWebhook(ctx context.Context, in *v1.SetScheduledRunWebhookRequest) (*v1.ScheduledRunView, error) {
	schedule, err := s.Schedules.SetWebhook(ctx, in.ProjectId, in.Id, newWebhook(in.Kind, in.Url, in.Headers))
	return viewSchedule(ctx, schedule, err)
}

func (s *ScheduledRunService) DeleteScheduledRunWebhook(ctx context.Context, in *v1.DeleteScheduledRunWebhookRequest) (*v1.ScheduledRunView, error) {
	schedule, err := s.Schedules.DeleteWebhook(ctx, in.ProjectId, in.Id)
	return viewSchedule(ctx, schedule, err)
}

func newWebhook(kind, url string, headers []*v1.WebhookHeaderInput) biz.NewWebhook {
	webhook := biz.NewWebhook{Kind: biz.WebhookKind(kind), URL: url}
	for _, h := range headers {
		webhook.Headers = append(webhook.Headers, biz.WebhookHeader{Name: h.Name, Value: h.Value})
	}
	return webhook
}

func viewSchedule(ctx context.Context, s biz.ScheduledRun, err error) (*v1.ScheduledRunView, error) {
	if err != nil {
		return nil, err
	}
	return scheduledRunView(ctx, s), nil
}

// scheduledRunView shows a schedule to the caller. Who cannot change it only
// learns whether there is a webhook.
func scheduledRunView(ctx context.Context, s biz.ScheduledRun) *v1.ScheduledRunView {
	view := &v1.ScheduledRunView{Id: s.ID, ProjectId: s.ProjectID, Name: s.Name, RunPresetId: s.Preset.ID, RunPresetName: s.Preset.Name,
		Cron: s.Cron, TimeZone: s.TimeZone, Enabled: s.Enabled, NextRunAt: optionalTime(s.NextRunAt), HasWebhook: s.Webhook.Kind != "",
		CreatedAt: timestamppb.New(s.CreatedAt), UpdatedAt: timestamppb.New(s.UpdatedAt)}
	if s.Owner.ID != "" {
		view.Owner = userRef(s.Owner)
	}
	if s.Suspended != "" {
		view.Suspension = &v1.ScheduleSuspension{Code: string(s.Suspended), Message: s.Suspended.Message()}
	}
	if s.LastRun != nil {
		view.LastRun = &v1.ScheduledTestRun{Id: s.LastRun.ID, Status: string(s.LastRun.Status), CreatedAt: timestamppb.New(s.LastRun.CreatedAt),
			FinishedAt: optionalTime(s.LastRun.FinishedAt)}
	}
	if s.Latest.Outcome != "" {
		view.LastDue = &v1.DueTimeResult{DueAt: timestamppb.New(s.Latest.DueAt), Outcome: string(s.Latest.Outcome), Code: string(s.Latest.Reason),
			Message: s.Latest.Reason.Message()}
	}
	if s.Webhook.Kind != "" && Current(ctx).Profile.May("scheduled_runs:update") {
		view.Webhook = &v1.WebhookView{Kind: string(s.Webhook.Kind), HeaderNames: s.Webhook.HeaderNames, LastDelivery: webhookDeliveryView(s.LastDelivery)}
	}
	return view
}

func webhookDeliveryView(d *biz.WebhookDelivery) *v1.WebhookDeliveryView {
	if d == nil {
		return nil
	}
	view := &v1.WebhookDeliveryView{TestRunId: d.RunID, Status: string(d.Status), Attempts: int32(d.Attempts), AttemptedAt: optionalTime(d.AttemptedAt),
		ResponseStatus: int32(d.ResponseStatus), FailureCode: string(d.Failure), FailureMessage: d.Failure.Message(),
		DueCode: string(d.Due.Reason), DueMessage: d.Due.Reason.Message()}
	if d.Status == biz.DeliveryPending {
		view.NextAttemptAt = timestamppb.New(d.NextAttemptAt)
	}
	return view
}
