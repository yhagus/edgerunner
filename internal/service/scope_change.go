package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

func (s *AcceptanceReviewService) ListAcceptanceAgreements(ctx context.Context, in *v1.ListAcceptanceAgreementsRequest) (*v1.ListAcceptanceAgreementsResponse, error) {
	agreements, err := s.Reviews.Agreements(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.ListAcceptanceAgreementsResponse{}
	for _, a := range agreements {
		out.Items = append(out.Items, acceptanceAgreementView(a))
	}
	return out, nil
}

func (s *AcceptanceReviewService) ListScopeChanges(ctx context.Context, in *v1.ListScopeChangesRequest) (*v1.ListScopeChangesResponse, error) {
	changes, err := s.Reviews.ScopeChanges(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.ListScopeChangesResponse{}
	for _, c := range changes {
		out.Items = append(out.Items, scopeChangeView(c))
	}
	return out, nil
}

func (s *AcceptanceReviewService) ProposeScopeChange(ctx context.Context, in *v1.ProposeScopeChangeRequest) (*v1.ScopeChange, error) {
	c, err := s.Reviews.Propose(ctx, in.ProjectId, in.Id, biz.ScopeProposal{BaseRevision: int(in.AgreementRevision),
		Reason: in.Reason, Representative: in.Representative, ResponsiblePeople: in.ResponsiblePeople, RaisedOn: in.RaisedOn,
		Additions: in.Additions, Removals: in.Removals, Revisions: scopeRequirements(in.Revisions), SupersedesID: in.SupersedesId},
		Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	return scopeChangeView(c), nil
}

func (s *AcceptanceReviewService) DecideScopeChange(ctx context.Context, in *v1.DecideScopeChangeRequest) (*v1.ScopeChange, error) {
	c, err := s.Reviews.Decide(ctx, in.ProjectId, in.Id, in.ChangeId, biz.ScopeChangeStatus(in.Outcome), in.Evidence, in.DecidedOn,
		Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	return scopeChangeView(c), nil
}

func scopeChangeView(c biz.ScopeChange) *v1.ScopeChange {
	out := &v1.ScopeChange{Id: c.ID, ReviewId: c.ReviewID, AgreementRevision: int32(c.BaseRevision), Status: string(c.Status),
		Outdated: c.Outdated, Reason: c.Reason, Representative: c.Representative, ResponsiblePeople: c.ResponsiblePeople,
		RaisedOn: c.RaisedOn.Format(time.DateOnly), SupersedesId: c.SupersedesID, ProposedBy: userRef(c.ProposedBy),
		CreatedAt: timestamppb.New(c.CreatedAt)}
	for _, d := range c.Differences {
		item := &v1.ScopeDifference{Kind: "revision"}
		if d.Before != nil {
			item.Before = scopeRequirementView(*d.Before)
		} else {
			item.Kind = "addition"
		}
		if d.After != nil {
			item.After = scopeRequirementView(*d.After)
		} else {
			item.Kind = "removal"
		}
		out.Changes = append(out.Changes, item)
	}
	if d := c.Decision; d != nil {
		out.Decision = &v1.ScopeDecision{Outcome: string(c.Status), Evidence: d.Evidence, DecidedOn: d.DecidedOn.Format(time.DateOnly),
			RecordedBy: userRef(d.RecordedBy), RecordedAt: timestamppb.New(d.RecordedAt), Revision: int32(d.Revision)}
	}
	return out
}
