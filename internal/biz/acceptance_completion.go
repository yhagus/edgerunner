package biz

import (
	"context"
	"errors"
	"time"
)

// Completion says who completed an Acceptance Review, and when. From then on
// its agreement, verification history, figures and decisions do not change.
type Completion struct {
	By UserRef
	At time.Time
}

// AcceptanceCommitment is an Acceptance Condition of a decision that counts.
type AcceptanceCommitment struct {
	AcceptanceCondition
	ReviewID, ReviewName, DecisionID, DecisionMaker string
	Responsibility                                  Responsibility
	// AreaID and AreaName are empty for the whole review.
	AreaID, AreaName string
	// SupersededByID is a decision of a Follow-up Review that supersedes the
	// one of the condition, or empty.
	SupersededByID string
	// Overdue reports whether DueOn has passed.
	Overdue bool
}

// CompletionRepo stores the completion of reviews. What belongs to another
// Project is NotFound.
type CompletionRepo interface {
	// CompleteReview freezes a review. It returns AcceptanceReviewCompleted
	// when it is completed already, and VerificationOutdated when its agreement
	// is not at revision any more.
	CompleteReview(ctx context.Context, projectID, reviewID string, revision int, c Completion) error
	// FrozenSummary returns the summary of a completed review, or nil when none
	// is stored.
	FrozenSummary(ctx context.Context, projectID, reviewID string) ([]byte, error)
	// FreezeSummary stores the summary of a completed review unless it has one,
	// and returns the stored one.
	FreezeSummary(ctx context.Context, projectID, reviewID string, summary []byte) ([]byte, error)
	// Commitments returns the conditions of the decisions that count on the
	// review, or with an empty reviewID on all completed reviews of the
	// Project, earliest due first, and the number of all. A limit of 0 returns
	// all.
	Commitments(ctx context.Context, projectID, reviewID string, offset, limit int) ([]AcceptanceCommitment, int, error)
}

// CompletionUsecase completes reviews and follows up on their commitments.
type CompletionUsecase struct {
	Repo  CompletionRepo
	Audit *Auditor
}

// Complete freezes the review whose agreement is at revision.
func (uc CompletionUsecase) Complete(ctx context.Context, review AcceptanceReview, revision int, by UserRef) (err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReviewComplete, TargetAcceptanceReview, review.ProjectID, review.ID), err)
	}()
	if !review.Confirmed() {
		return AcceptanceReviewNotConfirmed
	}
	err = uc.Repo.CompleteReview(ctx, review.ProjectID, review.ID, revision, Completion{By: by, At: databaseNow()})
	if errors.Is(err, VerificationOutdated) {
		return AcceptanceReviewChanged
	}
	return err
}

// Commitments returns a page of CompletionRepo.Commitments, with those due
// before the day of asOf marked overdue.
func (uc CompletionUsecase) Commitments(ctx context.Context, projectID, reviewID string, offset, limit int, asOf time.Time) ([]AcceptanceCommitment, int, error) {
	commitments, total, err := uc.Repo.Commitments(ctx, projectID, reviewID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	day := asOf.UTC().Truncate(24 * time.Hour)
	for i := range commitments {
		commitments[i].Overdue = commitments[i].DueOn.Before(day)
	}
	return commitments, total, nil
}
