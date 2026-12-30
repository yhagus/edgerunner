package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func (s *ProgressService) GetTrend(ctx context.Context, in *v1.GetTrendRequest) (*v1.Trend, error) {
	t, err := s.Progress.Trend(ctx, in.ProjectId, in.Id, in.From, in.To)
	if err != nil {
		return nil, err
	}
	out := &v1.Trend{ReviewId: t.ReviewID, To: timestamppb.New(t.To), Movement: movementView(t.Movement)}
	if !t.From.IsZero() {
		out.From = timestamppb.New(t.From)
	}
	if t.Plan != nil {
		out.Plan = planView(*t.Plan)
	}
	for _, p := range t.Points {
		out.Points = append(out.Points, &v1.TrendPoint{At: timestamppb.New(p.At),
			AgreementRevision: int32(p.AgreementRevision), Measures: measuresView(p.Measures)})
	}
	for _, c := range t.Checkpoints {
		item := &v1.CheckpointResult{Planned: plannedCheckpointView(c.Planned)}
		if c.Actual != nil {
			item.Actual = measuresView(*c.Actual)
		}
		out.Checkpoints = append(out.Checkpoints, item)
	}
	return out, nil
}

func movementView(m biz.Movement) *v1.Movement {
	out := &v1.Movement{Start: measuresView(m.Start), End: measuresView(m.End), Changes: measureChangeViews(m.Changes),
		WithdrawnEvidence: criterionEventViews(m.WithdrawnEvidence), Regressions: criterionEventViews(m.Regressions),
		Recoveries: criterionEventViews(m.Recoveries), NewFailures: criterionEventViews(m.NewFailures),
		Summary: regressionSummaryView(m.Summary)}
	for _, c := range m.ScopeChanges {
		out.ScopeChanges = append(out.ScopeChanges, &v1.ScopeMovement{At: timestamppb.New(c.At),
			AgreementRevision: int32(c.Revision), Added: requirementRefViews(c.Added), Removed: requirementRefViews(c.Removed),
			Revised: requirementRefViews(c.Revised)})
	}
	for _, p := range m.Problems {
		out.Problems = append(out.Problems, &v1.OpenProblem{RequirementId: p.RequirementID, Reference: p.Reference,
			Title: p.Title, Priority: string(p.Priority), CriterionId: p.CriterionID, CriterionText: p.CriterionText,
			Mandatory: p.Mandatory, Status: string(p.Status), BusinessImpact: p.BusinessImpact,
			Since: timestamppb.New(p.Since), Regressions: int32(p.Regressions)})
	}
	return out
}

func criterionEventViews(events []biz.CriterionEvent) []*v1.CriterionEvent {
	var out []*v1.CriterionEvent
	for _, e := range events {
		out = append(out, &v1.CriterionEvent{At: timestamppb.New(e.At), RequirementId: e.RequirementID,
			Reference: e.Reference, Title: e.Title, Priority: string(e.Priority), CriterionId: e.CriterionID,
			CriterionText: e.CriterionText, Mandatory: e.Mandatory, Kind: string(e.Kind), Reason: e.Reason,
			BusinessImpact: e.BusinessImpact})
	}
	return out
}

func requirementRefViews(requirements []biz.ScopeRequirement) []*v1.RequirementRef {
	var out []*v1.RequirementRef
	for _, q := range requirements {
		out = append(out, &v1.RequirementRef{RequirementId: q.RequirementID, Reference: q.Reference, Title: q.Title,
			Priority: string(q.Priority)})
	}
	return out
}
