package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ReportScheduleService serves the report schedules of a Project.
type ReportScheduleService struct {
	v1.UnimplementedReportScheduleServiceServer
	Schedules biz.ReportScheduleUsecase
}

func (s *ReportScheduleService) ListReportSchedules(ctx context.Context, in *v1.ListReportSchedulesRequest) (*v1.ListReportSchedulesResponse, error) {
	schedules, err := s.Schedules.List(ctx, in.ProjectId, in.ReviewId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListReportSchedulesResponse{}
	for _, schedule := range schedules {
		out.Items = append(out.Items, reportScheduleView(schedule))
	}
	return out, nil
}

func (s *ReportScheduleService) GetReportSchedule(ctx context.Context, in *v1.GetReportScheduleRequest) (*v1.ReportSchedule, error) {
	return viewReportSchedule(s.Schedules.Find(ctx, in.ProjectId, in.Id))
}

func (s *ReportScheduleService) CreateReportSchedule(ctx context.Context, in *v1.CreateReportScheduleRequest) (*v1.ReportSchedule, error) {
	patch := biz.ReportSchedulePatch{Cron: &in.Cron, TimeZone: &in.TimeZone, Enabled: new(in.Enabled == nil || *in.Enabled)}
	if in.Template != "" {
		patch.Template = new(biz.ReportTemplate(in.Template))
	}
	return viewReportSchedule(s.Schedules.Create(ctx, Current(ctx).Profile, in.ProjectId, in.ReviewId, patch))
}

func (s *ReportScheduleService) UpdateReportSchedule(ctx context.Context, in *v1.UpdateReportScheduleRequest) (*v1.ReportSchedule, error) {
	patch := biz.ReportSchedulePatch{Cron: in.Cron, TimeZone: in.TimeZone, Enabled: in.Enabled}
	if in.Template != nil {
		patch.Template = new(biz.ReportTemplate(*in.Template))
	}
	return viewReportSchedule(s.Schedules.Update(ctx, Current(ctx).Profile, in.ProjectId, in.Id, patch))
}

func (s *ReportScheduleService) DeleteReportSchedule(ctx context.Context, in *v1.DeleteReportScheduleRequest) (*v1.DeleteReportScheduleResponse, error) {
	if err := s.Schedules.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteReportScheduleResponse{}, nil
}

func viewReportSchedule(s biz.ReportSchedule, err error) (*v1.ReportSchedule, error) {
	if err != nil {
		return nil, err
	}
	return reportScheduleView(s), nil
}

func reportScheduleView(s biz.ReportSchedule) *v1.ReportSchedule {
	view := &v1.ReportSchedule{Id: s.ID, ProjectId: s.ProjectID, ReviewId: s.ReviewID, ReviewName: s.ReviewName,
		Template: string(s.Template), Cron: s.Cron, TimeZone: s.TimeZone, Enabled: s.Enabled, NextRunAt: optionalTime(s.NextRunAt),
		LatestReportId: s.LatestReportID, CreatedAt: timestamppb.New(s.CreatedAt), UpdatedAt: timestamppb.New(s.UpdatedAt)}
	if s.Owner.ID != "" {
		view.Owner = userRef(s.Owner)
	}
	if s.Suspended != "" {
		view.Suspension = &v1.ScheduleSuspension{Code: string(s.Suspended), Message: s.Suspended.Message()}
	}
	if s.Latest.Outcome != "" {
		view.LastDue = &v1.DueTimeResult{DueAt: timestamppb.New(s.Latest.DueAt), Outcome: string(s.Latest.Outcome),
			Code: string(s.Latest.Reason), Message: biz.ReportDueMessage(s.Latest.Reason)}
	}
	return view
}
