package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ProgressService serves progress and readiness of Acceptance Reviews.
type ProgressService struct {
	v1.UnimplementedProgressServiceServer
	Progress biz.ProgressUsecase
}

func (s *ProgressService) GetProgress(ctx context.Context, in *v1.GetProgressRequest) (*v1.Progress, error) {
	p, err := s.Progress.Progress(ctx, in.ProjectId, in.Id, in.At)
	if err != nil {
		return nil, err
	}
	out := &v1.Progress{ReviewId: p.ReviewID, EffectiveAt: timestamppb.New(p.EffectiveAt),
		AgreementRevision: int32(p.AgreementRevision), Overall: measuresView(p.Overall),
		Readiness: &v1.Readiness{Status: string(p.Readiness.Status)}}
	for _, a := range p.Areas {
		out.Areas = append(out.Areas, &v1.AreaProgress{BusinessAreaId: a.AreaID, BusinessAreaName: a.AreaName,
			Measures: measuresView(a.Measures)})
	}
	for _, q := range p.Priorities {
		out.Priorities = append(out.Priorities, &v1.PriorityProgress{Priority: string(q.Priority), Measures: measuresView(q.Measures)})
	}
	for _, r := range p.Readiness.Reasons {
		out.Readiness.Reasons = append(out.Readiness.Reasons, &v1.ReadinessReason{Code: r.Code, RequirementId: r.RequirementID,
			Reference: r.Reference, Title: r.Title, Priority: string(r.Priority), NextAction: r.NextAction})
	}
	for _, r := range p.Recommendations {
		out.Recommendation = recommendationView(r)
		out.Recommendations = append(out.Recommendations, out.Recommendation)
	}
	for _, m := range p.History {
		item := &v1.Measurement{At: timestamppb.New(m.At), AgreementRevision: int32(m.AgreementRevision),
			Measures: measuresView(m.Measures)}
		for _, c := range m.Causes {
			item.Causes = append(item.Causes, &v1.MeasurementCause{Kind: string(c.Kind), RequirementId: c.RequirementID,
				Reference: c.Reference, Detail: c.Detail})
		}
		for _, c := range m.Changes {
			item.Changes = append(item.Changes, &v1.MeasureChange{RequirementId: c.RequirementID, Reference: c.Reference,
				Measure: string(c.Measure), Added: c.Added})
		}
		out.History = append(out.History, item)
	}
	out.Failures = failureViews(p.Failures)
	out.Regressions = &v1.RegressionSummary{OutstandingRequirementIds: p.Regressions.Outstanding,
		RestoredRequirementIds: p.Regressions.Restored, RecurringRequirementIds: p.Regressions.Recurring,
		AffectedEssentialRequirementIds: p.Regressions.AffectedEssential}
	return out, nil
}

func (s *ProgressService) RecordReadinessRecommendation(ctx context.Context, in *v1.RecordReadinessRecommendationRequest) (*v1.ReadinessRecommendation, error) {
	r, err := s.Progress.Recommend(ctx, biz.ReadinessRecommendation{ProjectID: in.ProjectId, ReviewID: in.Id,
		AgreementRevision: int(in.AgreementRevision), Status: biz.ReadinessStatus(in.Status), Summary: in.Summary,
		NextActions: in.NextActions, RecordedBy: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	return recommendationView(r), nil
}

func measuresView(m biz.Measures) *v1.ProgressMeasures {
	measure := func(count int) *v1.ProgressMeasure {
		out := &v1.ProgressMeasure{Count: int32(count)}
		if percent, ok := m.Percent(count); ok {
			out.Percent = wrapperspb.Double(percent)
		}
		return out
	}
	return &v1.ProgressMeasures{Total: int32(m.Total), Delivered: measure(m.Delivered), Verified: measure(m.Verified), Met: measure(m.Met)}
}

func recommendationView(r biz.ReadinessRecommendation) *v1.ReadinessRecommendation {
	return &v1.ReadinessRecommendation{Id: r.ID, AgreementRevision: int32(r.AgreementRevision), Status: string(r.Status),
		Summary: r.Summary, NextActions: r.NextActions, RecordedBy: userRef(r.RecordedBy),
		RecordedAt: timestamppb.New(r.RecordedAt), Outdated: r.Outdated}
}
