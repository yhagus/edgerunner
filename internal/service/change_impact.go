package service

import (
	"context"
	"slices"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ChangeImpactService serves change impact suggestions and the rules for
// automatic checks.
type ChangeImpactService struct {
	v1.UnimplementedChangeImpactServiceServer
	Impacts biz.ChangeImpactUsecase
}

func (s *ChangeImpactService) GetChangeImpact(ctx context.Context, in *v1.GetChangeImpactRequest) (*v1.ChangeImpactReport, error) {
	report, err := s.Impacts.Report(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ReviewId)
	if err != nil {
		return nil, err
	}
	out := &v1.ChangeImpactReport{}
	for _, a := range report.Impacts {
		out.Impacts = append(out.Impacts, changeImpactView(a))
	}
	for _, r := range report.Risks {
		out.OutOfScope = append(out.OutOfScope, &v1.OutOfScopeRisk{Id: r.ID, Description: r.Description, Reason: r.Reason})
	}
	return out, nil
}

func changeImpactView(a biz.ImpactAssessment) *v1.ChangeImpact {
	q := a.Requirement
	out := &v1.ChangeImpact{Id: a.ID, RequirementId: a.RequirementID, Reference: q.Reference, Title: q.Title, Priority: string(q.Priority),
		CriterionId: a.CriterionID, CriterionText: a.Criterion.Text, State: string(a.Criterion.State), Outdated: a.Outdated, Reason: a.Reason,
		TestSpecs: a.TestSpecs, Authorized: a.Authorized, ProposedAt: timestamppb.New(a.ProposedAt)}
	for _, c := range a.Changes {
		out.Changes = append(out.Changes, &v1.RepositoryChange{RepositoryId: c.RepositoryID, RepositoryName: c.RepositoryName,
			BaseCommit: c.BaseCommit, HeadCommit: c.HeadCommit, Files: c.Files})
	}
	if p := a.Prior; p != nil {
		out.Prior = &v1.PriorConfirmation{AttemptId: p.Attempt.ID, ReviewName: p.ReviewName, Result: string(p.Attempt.Result),
			ObservedOn: p.Attempt.ObservedOn.Format(time.DateOnly)}
		for _, run := range p.Runs {
			view := &v1.EvidenceRun{TestRunId: run.TestRunID}
			for _, ref := range run.Commits {
				view.Commits = append(view.Commits, &v1.RecordedCommit{RepositoryName: ref.RepositoryName, Ref: ref.Ref, Commit: ref.Commit})
			}
			out.Prior.TestRuns = append(out.Prior.TestRuns, view)
		}
	}
	return out
}

func (s *ChangeImpactService) DismissChangeImpact(ctx context.Context, in *v1.DismissChangeImpactRequest) (*v1.DismissChangeImpactResponse, error) {
	return &v1.DismissChangeImpactResponse{}, s.Impacts.Dismiss(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ReviewId, in.Id)
}

func (s *ChangeImpactService) ListCheckRules(ctx context.Context, in *v1.ListCheckRulesRequest) (*v1.CheckRuleList, error) {
	r, rules, err := s.Impacts.Rules(ctx, in.ProjectId, in.ReviewId)
	if err != nil {
		return nil, err
	}
	out := &v1.CheckRuleList{}
	for _, rule := range rules {
		out.Rules = append(out.Rules, checkRuleView(rule, r))
	}
	return out, nil
}

func (s *ChangeImpactService) CreateCheckRule(ctx context.Context, in *v1.CreateCheckRuleRequest) (*v1.CheckRule, error) {
	rule, err := s.Impacts.CreateRule(ctx, Current(ctx).Profile, in.ProjectId, in.ReviewId, in.EnvironmentId, in.CriterionIds)
	if err != nil {
		return nil, err
	}
	return s.ruleView(ctx, rule)
}

func (s *ChangeImpactService) RevokeCheckRule(ctx context.Context, in *v1.RevokeCheckRuleRequest) (*v1.CheckRule, error) {
	by := Current(ctx).Profile
	rule, err := s.Impacts.RevokeRule(ctx, biz.UserRef{ID: by.ID, Name: by.Name}, in.ProjectId, in.ReviewId, in.Id)
	if err != nil {
		return nil, err
	}
	return s.ruleView(ctx, rule)
}

// ruleView is checkRuleView with the agreement read for it.
func (s *ChangeImpactService) ruleView(ctx context.Context, rule biz.CheckRule) (*v1.CheckRule, error) {
	r, _, err := s.Impacts.Rules(ctx, rule.ProjectID, rule.ReviewID)
	if err != nil {
		return nil, err
	}
	return checkRuleView(rule, r), nil
}

func checkRuleView(rule biz.CheckRule, r biz.AcceptanceReview) *v1.CheckRule {
	out := &v1.CheckRule{Id: rule.ID, EnvironmentId: rule.EnvironmentID, EnvironmentName: rule.EnvironmentName,
		CreatedById: rule.CreatedBy.ID, CreatedByName: rule.CreatedBy.Name, CreatedAt: timestamppb.New(rule.CreatedAt)}
	if rule.Revocation != nil {
		out.RevokedAt = timestamppb.New(rule.Revocation.At)
	}
	for _, c := range rule.Criteria {
		agreed := slices.ContainsFunc(r.Scope.Requirements, func(q biz.ScopeRequirement) bool {
			return slices.ContainsFunc(q.Criteria, func(a biz.AcceptanceCriterion) bool {
				return a.ID == c.CriterionID && a.WordingRevision == c.WordingRevision
			})
		})
		out.Criteria = append(out.Criteria, &v1.RuleCriterion{CriterionId: c.CriterionID, Outdated: !agreed})
	}
	for _, c := range rule.Checks {
		out.Checks = append(out.Checks, automaticCheckView(c))
	}
	return out
}

func automaticCheckView(c biz.AutomaticCheck) *v1.AutomaticCheck {
	return &v1.AutomaticCheck{TestRunId: c.ID, RuleId: c.RuleID, CriterionIds: c.CriterionIDs, CreatedAt: timestamppb.New(c.CreatedAt)}
}

func (s *ChangeImpactService) RunAutomaticChecks(ctx context.Context, in *v1.RunAutomaticChecksRequest) (*v1.AutomaticCheckResult, error) {
	result, err := s.Impacts.RunChecks(ctx, Current(ctx).Profile.ID, in.ProjectId, in.ReviewId, in.CriterionIds, in.RequestId)
	if err != nil {
		return nil, err
	}
	out := &v1.AutomaticCheckResult{}
	for _, c := range result.Started {
		out.Started = append(out.Started, automaticCheckView(c))
	}
	for _, e := range result.Excluded {
		out.Excluded = append(out.Excluded, &v1.ExcludedCheck{CriterionId: e.CriterionID, Reason: string(e.Reason)})
	}
	return out, nil
}
