package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// CompletionService completes Acceptance Reviews and serves their summaries,
// which it puts together from what the other services show of a review.
type CompletionService struct {
	v1.UnimplementedAcceptanceCompletionServiceServer
	Completion   biz.CompletionUsecase
	Reviews      *AcceptanceReviewService
	Verification *VerificationService
	Progress     *ProgressService
	Decisions    *DecisionService
}

func (s *CompletionService) CompleteReview(ctx context.Context, in *v1.CompleteReviewRequest) (*v1.AcceptanceSummary, error) {
	review, err := s.Reviews.Reviews.Repo.AcceptanceReview(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	if err := s.Completion.Complete(ctx, review, int(in.AgreementRevision), Current(ctx).Profile.Ref()); err != nil {
		return nil, err
	}
	return s.summary(ctx, in.ProjectId, in.Id)
}

func (s *CompletionService) GetSummary(ctx context.Context, in *v1.GetSummaryRequest) (*v1.AcceptanceSummary, error) {
	return s.summary(ctx, in.ProjectId, in.Id)
}

func (s *CompletionService) CreateFollowUpReview(ctx context.Context, in *v1.CreateFollowUpReviewRequest) (*v1.AcceptanceReview, error) {
	r, err := s.Reviews.Reviews.FollowUp(ctx, in.ProjectId, in.Id,
		biz.Delivery{Name: in.Name, ReleaseVersion: in.ReleaseVersion, Phase: in.Phase, Sequence: in.DeliverySequence, Order: int(in.DeliveryOrder)},
		in.RequirementIds)
	if err != nil {
		return nil, err
	}
	return acceptanceReviewView(r), nil
}

func (s *CompletionService) ListCommitments(ctx context.Context, in *v1.ListCommitmentsRequest) (*v1.ListCommitmentsResponse, error) {
	commitments, total, err := s.Completion.Commitments(ctx, in.ProjectId, "", offset(in), int(in.GetLimit()), time.Now())
	if err != nil {
		return nil, err
	}
	out := &v1.ListCommitmentsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, c := range commitments {
		out.Items = append(out.Items, commitmentView(c))
	}
	return out, nil
}

// summary returns the frozen summary of a completed review. A completed review
// without one gets it now: its records have not changed since completion.
func (s *CompletionService) summary(ctx context.Context, projectID, id string) (*v1.AcceptanceSummary, error) {
	review, err := s.Reviews.Reviews.Repo.AcceptanceReview(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if review.Completion == nil {
		return s.assemble(ctx, review)
	}
	frozen, err := s.Completion.Repo.FrozenSummary(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if frozen == nil {
		current, err := s.assemble(ctx, review)
		if err != nil {
			return nil, err
		}
		encoded, err := protojson.Marshal(current)
		if err != nil {
			return nil, err
		}
		if frozen, err = s.Completion.Repo.FreezeSummary(ctx, projectID, id, encoded); err != nil {
			return nil, err
		}
	}
	out := &v1.AcceptanceSummary{}
	// A later version of the API may have dropped a field that was stored.
	return out, protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(frozen, out)
}

// assemble puts the summary together from the records of review, dated at its
// completion if it has one.
func (s *CompletionService) assemble(ctx context.Context, review biz.AcceptanceReview) (*v1.AcceptanceSummary, error) {
	projectID, id := review.ProjectID, review.ID
	out := &v1.AcceptanceSummary{Review: acceptanceReviewView(review)}
	agreements, err := s.Reviews.ListAcceptanceAgreements(ctx, &v1.ListAcceptanceAgreementsRequest{ProjectId: projectID, Id: id})
	if err != nil {
		return nil, err
	}
	changes, err := s.Reviews.ListScopeChanges(ctx, &v1.ListScopeChangesRequest{ProjectId: projectID, Id: id})
	if err != nil {
		return nil, err
	}
	out.Agreements, out.ScopeChanges = agreements.Items, changes.Items
	if out.Verification, err = s.Verification.GetVerification(ctx, &v1.GetVerificationRequest{ProjectId: projectID, Id: id}); err != nil {
		return nil, err
	}
	// Evidence of other reviews is not part of this one's history.
	out.Verification.PriorEvidence = nil
	if out.Progress, err = s.Progress.GetProgress(ctx, &v1.GetProgressRequest{ProjectId: projectID, Id: id}); err != nil {
		return nil, err
	}
	if out.Decisions, err = s.Decisions.GetDecisions(ctx, &v1.GetDecisionsRequest{ProjectId: projectID, Id: id}); err != nil {
		return nil, err
	}
	asOf := time.Now()
	if review.Completion != nil {
		asOf = review.Completion.At
		out.Progress.EffectiveAt = timestamppb.New(asOf)
	}
	commitments, _, err := s.Completion.Commitments(ctx, projectID, id, 0, 0, asOf)
	if err != nil {
		return nil, err
	}
	for _, c := range commitments {
		// Whatever superseded it since came after completion.
		if review.Completion != nil {
			c.SupersededByID = ""
		}
		out.OutstandingCommitments = append(out.OutstandingCommitments, commitmentView(c))
	}
	return out, nil
}

func commitmentView(c biz.AcceptanceCommitment) *v1.AcceptanceCommitment {
	return &v1.AcceptanceCommitment{ConditionId: c.ID, ReviewId: c.ReviewID, ReviewName: c.ReviewName, DecisionId: c.DecisionID,
		DecisionMaker: c.DecisionMaker, Responsibility: string(c.Responsibility), BusinessAreaId: c.AreaID,
		BusinessAreaName: c.AreaName, Commitment: c.Commitment, Owner: c.Owner, DueOn: c.DueOn.Format(time.DateOnly),
		Overdue: c.Overdue, SupersededByDecisionId: c.SupersededByID}
}
