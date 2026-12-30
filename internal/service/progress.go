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
	Overview biz.OverviewUsecase
}

func (s *ProgressService) GetProgress(ctx context.Context, in *v1.GetProgressRequest) (*v1.Progress, error) {
	p, err := s.Progress.Progress(ctx, in.ProjectId, in.Id, in.At)
	if err != nil {
		return nil, err
	}
	out := &v1.Progress{ReviewId: p.ReviewID, EffectiveAt: timestamppb.New(p.EffectiveAt),
		AgreementRevision: int32(p.AgreementRevision), Overall: measuresView(p.Overall),
		Readiness: readinessView(p.Readiness), Areas: areaViews(p.Areas), Priorities: priorityViews(p.Priorities)}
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
		item.Changes = measureChangeViews(m.Changes)
		out.History = append(out.History, item)
	}
	out.Failures = failureViews(p.Failures)
	out.Regressions = regressionSummaryView(p.Regressions)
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

func (s *ProgressService) GetOverview(ctx context.Context, in *v1.GetOverviewRequest) (*v1.ProgressOverview, error) {
	o, err := s.Overview.Overview(ctx, in.ProjectId, in.ReviewIds, in.At)
	if err != nil {
		return nil, err
	}
	out := &v1.ProgressOverview{EffectiveAt: timestamppb.New(o.EffectiveAt), Combined: figuresView(o.Combined)}
	for _, r := range o.Reviews {
		status := "draft"
		if r.Revision > 0 {
			status = "confirmed"
		}
		item := &v1.OverviewReview{Id: r.ID, Name: r.Name, ReleaseVersion: r.ReleaseVersion, Phase: r.Phase,
			DeliverySequence: r.Sequence, DeliveryOrder: int32(r.Order), Status: status, AgreementRevision: int32(r.Revision),
			Measures: measuresView(r.Measures), Readiness: readinessView(r.Readiness), DecisionStatus: string(r.DecisionStatus)}
		if !r.CompletedAt.IsZero() {
			item.CompletedAt = timestamppb.New(r.CompletedAt)
		}
		if r.Recommendation != nil {
			item.Recommendation = recommendationView(*r.Recommendation)
		}
		out.Reviews = append(out.Reviews, item)
	}
	for _, l := range o.Lines {
		out.Lines = append(out.Lines, &v1.DeliveryLine{DeliverySequence: l.Sequence, ThroughOrder: int32(l.Through),
			Figures: figuresView(l.Figures)})
	}
	return out, nil
}

func measureChangeViews(changes []biz.MeasureChange) []*v1.MeasureChange {
	var out []*v1.MeasureChange
	for _, c := range changes {
		out = append(out, &v1.MeasureChange{RequirementId: c.RequirementID, Reference: c.Reference,
			Measure: string(c.Measure), Added: c.Added})
	}
	return out
}

func regressionSummaryView(s biz.RegressionSummary) *v1.RegressionSummary {
	return &v1.RegressionSummary{OutstandingRequirementIds: s.Outstanding, RestoredRequirementIds: s.Restored,
		RecurringRequirementIds: s.Recurring, AffectedEssentialRequirementIds: s.AffectedEssential}
}

func figuresView(f biz.ScopeFigures) *v1.ScopeFigures {
	out := &v1.ScopeFigures{ReviewIds: f.ReviewIDs, Areas: areaViews(f.Areas), Priorities: priorityViews(f.Priorities)}
	if f.Measures != nil {
		out.Measures = measuresView(*f.Measures)
	}
	for _, q := range f.Requirements {
		out.Requirements = append(out.Requirements, &v1.OverviewRequirement{RequirementId: q.RequirementID,
			Reference: q.Reference, Title: q.Title, Priority: string(q.Priority), BusinessAreaId: q.AreaID,
			BusinessAreaName: q.AreaName, ReviewId: q.ReviewID, DeliveryStatus: string(q.DeliveryStatus),
			Outcome: string(q.Outcome)})
	}
	for _, c := range f.Conflicts {
		out.Conflicts = append(out.Conflicts, &v1.DeliveryConflict{RequirementId: c.RequirementID, Reference: c.Reference,
			Title: c.Title, ReviewIds: c.ReviewIDs})
	}
	return out
}

func areaViews(areas []biz.AreaProgress) []*v1.AreaProgress {
	var out []*v1.AreaProgress
	for _, a := range areas {
		out = append(out, &v1.AreaProgress{BusinessAreaId: a.AreaID, BusinessAreaName: a.AreaName,
			Measures: measuresView(a.Measures)})
	}
	return out
}

func priorityViews(priorities []biz.PriorityProgress) []*v1.PriorityProgress {
	var out []*v1.PriorityProgress
	for _, q := range priorities {
		out = append(out, &v1.PriorityProgress{Priority: string(q.Priority), Measures: measuresView(q.Measures)})
	}
	return out
}

func readinessView(r biz.Readiness) *v1.Readiness {
	out := &v1.Readiness{Status: string(r.Status)}
	for _, reason := range r.Reasons {
		out.Reasons = append(out.Reasons, &v1.ReadinessReason{Code: reason.Code, RequirementId: reason.RequirementID,
			Reference: reason.Reference, Title: reason.Title, Priority: string(reason.Priority), NextAction: reason.NextAction})
	}
	return out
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
