package service

import (
	"context"
	"slices"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// DecisionService serves the responsibilities and Acceptance Decisions of
// Acceptance Reviews.
type DecisionService struct {
	v1.UnimplementedDecisionServiceServer
	Decisions biz.DecisionUsecase
}

func (s *DecisionService) GetDecisions(ctx context.Context, in *v1.GetDecisionsRequest) (*v1.Decisions, error) {
	record, err := s.Decisions.Decisions(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.Decisions{ReviewId: in.Id, AgreementRevision: int32(record.Revision), Overall: overallView(record.Overall)}
	for _, p := range record.Prior {
		item := &v1.PriorAcceptance{ReviewId: p.ReviewID, ReviewName: p.ReviewName, CompletedAt: timestamppb.New(p.CompletedAt),
			Overall: overallView(p.Overall)}
		for _, d := range p.Decisions {
			item.Decisions = append(item.Decisions, decisionView(d))
		}
		out.Prior = append(out.Prior, item)
	}
	for _, a := range record.Assignments {
		out.Assignments = append(out.Assignments, assignmentView(record, a))
	}
	for _, d := range record.Decisions {
		out.Decisions = append(out.Decisions, decisionView(d))
	}
	return out, nil
}

func (s *DecisionService) AssignResponsibility(ctx context.Context, in *v1.AssignResponsibilityRequest) (*v1.ResponsibilityAssignment, error) {
	a, err := s.Decisions.Assign(ctx, biz.ResponsibilityAssignment{ProjectID: in.ProjectId, ReviewID: in.Id,
		Participant: in.Participant, Responsibility: biz.Responsibility(in.Responsibility), AreaID: in.BusinessAreaId,
		AssignedBy: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	out := assignmentView(biz.DecisionRecord{}, a)
	out.InScope = true // Only what is in scope can be assigned.
	return out, nil
}

func (s *DecisionService) RevokeResponsibility(ctx context.Context, in *v1.RevokeResponsibilityRequest) (*v1.ResponsibilityAssignment, error) {
	record, err := s.Decisions.Revoke(ctx, in.ProjectId, in.Id, in.AssignmentId, Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(record.Assignments, func(a biz.ResponsibilityAssignment) bool { return a.ID == in.AssignmentId })
	if i < 0 {
		return nil, biz.NotFound // The review is gone.
	}
	return assignmentView(record, record.Assignments[i]), nil
}

func (s *DecisionService) RecordDecision(ctx context.Context, in *v1.RecordDecisionRequest) (*v1.AcceptanceDecision, error) {
	conditions := make([]biz.ConditionInput, len(in.Conditions))
	for i, c := range in.Conditions {
		conditions[i] = biz.ConditionInput{Commitment: c.GetCommitment(), Owner: c.GetOwner(), DueOn: c.GetDueOn()}
	}
	d, err := s.Decisions.Record(ctx, biz.AcceptanceDecision{ProjectID: in.ProjectId, ReviewID: in.Id,
		AssignmentID: in.AssignmentId, AgreementRevision: int(in.AgreementRevision), Outcome: biz.DecisionOutcome(in.Outcome),
		Evidence: in.Evidence, SupersedesPriorID: in.SupersedesDecisionId, Reason: in.Reason, RecordedBy: Current(ctx).Profile.Ref()}, in.DecidedOn, conditions)
	if err != nil {
		return nil, err
	}
	return decisionView(d), nil
}

func overallView(o biz.OverallDecision) *v1.OverallDecision {
	out := &v1.OverallDecision{Status: string(o.Status), AwaitingAssignmentIds: o.Awaiting}
	for _, area := range o.Uncovered {
		out.UncoveredAreas = append(out.UncoveredAreas, &v1.UncoveredArea{Id: area.ID, Name: area.Name})
	}
	return out
}

func assignmentView(record biz.DecisionRecord, a biz.ResponsibilityAssignment) *v1.ResponsibilityAssignment {
	out := &v1.ResponsibilityAssignment{Id: a.ID, Participant: a.Participant, Responsibility: string(a.Responsibility),
		BusinessAreaId: a.AreaID, BusinessAreaName: a.AreaName, InScope: record.InScope(a),
		AssignedBy: userRef(a.AssignedBy), AssignedAt: timestamppb.New(a.AssignedAt)}
	if d, ok := record.Current(a.ID); ok && a.Revocation == nil {
		out.CurrentDecisionId = d.ID
	}
	if a.Revocation != nil {
		out.RevokedBy, out.RevokedAt = userRef(a.Revocation.By), timestamppb.New(a.Revocation.At)
	}
	return out
}

func decisionView(d biz.AcceptanceDecision) *v1.AcceptanceDecision {
	out := &v1.AcceptanceDecision{Id: d.ID, AssignmentId: d.AssignmentID, DecisionMaker: d.DecisionMaker,
		Responsibility: string(d.Responsibility), BusinessAreaId: d.AreaID, BusinessAreaName: d.AreaName,
		AgreementRevision: int32(d.AgreementRevision), Outcome: string(d.Outcome), DecidedOn: d.DecidedOn.Format(time.DateOnly),
		Evidence: d.Evidence, SupersedesId: d.SupersedesID, SupersedesPriorId: d.SupersedesPriorID, Reason: d.Reason, RecordedBy: userRef(d.RecordedBy),
		RecordedAt: timestamppb.New(d.RecordedAt)}
	for _, c := range d.Conditions {
		out.Conditions = append(out.Conditions, &v1.AcceptanceCondition{Id: c.ID, Commitment: c.Commitment, Owner: c.Owner,
			DueOn: c.DueOn.Format(time.DateOnly)})
	}
	return out
}
