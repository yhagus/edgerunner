package biz

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// maxTestingFocus is in characters. acceptance_assistance.proto repeats it.
const maxTestingFocus = 1000

// AcceptanceFocus is what a user selected for a Chat Thread of their own. It is
// as private as the thread.
type AcceptanceFocus struct {
	ThreadID, ProjectID, ReviewID string
	// AreaID is empty for all Business Areas. AreaName is the name at the time of
	// the selection.
	AreaID, AreaName, TestingFocus string
	// Checks are the criteria that the agent may propose results for.
	Checks    []AuthorizedCheck
	UpdatedAt time.Time
}

// CurrentFocus is a selection with the agreement it names at the moment.
type CurrentFocus struct {
	AcceptanceFocus
	ReviewName        string
	AgreementRevision int
	// CheckIDs are the authorized criteria, and OutdatedCheckIDs those whose
	// wording was revised or removed since.
	CheckIDs, OutdatedCheckIDs []string
	// AreaInScope is false when the current agreement has nothing left in the
	// selected area.
	AreaInScope bool
}

// AssistanceRepo stores selections, coverage and risks. What belongs to another
// Project or user is NotFound.
type AssistanceRepo interface {
	ProjectAccessReader

	// ChatThread returns a thread of the creator.
	ChatThread(ctx context.Context, projectID, creatorID, id string) (ChatThread, error)
	// AcceptanceFocus returns the selection of a thread, or NotFound.
	AcceptanceFocus(ctx context.Context, threadID string) (AcceptanceFocus, error)
	SaveAcceptanceFocus(ctx context.Context, f AcceptanceFocus) error
	DeleteAcceptanceFocus(ctx context.Context, threadID string) error

	// CoverageEntries returns the confirmed entries of a review and the user's
	// proposals.
	CoverageEntries(ctx context.Context, projectID, reviewID, userID string) ([]CoverageEntry, error)
	// AcceptanceRisks returns those of the user, oldest first.
	AcceptanceRisks(ctx context.Context, projectID, reviewID, userID string) ([]AcceptanceRisk, error)
	// ProposeCoverage stores proposals. Each replaces the proposer's earlier one
	// for the same wording of a criterion, or for the same risk.
	ProposeCoverage(ctx context.Context, entries []CoverageEntry, risks []AcceptanceRisk) error
	// ConfirmCoverage confirms all of the proposals or none, replacing what was
	// confirmed for their criteria. It returns CoverageOutdated when one is not
	// a proposal any more.
	ConfirmCoverage(ctx context.Context, proposals []CoverageEntry, by Confirmation) error
	// DismissProposal removes a proposal or a risk of the user.
	DismissProposal(ctx context.Context, projectID, reviewID, userID, id string) error
}

// AcceptanceAssistanceUsecase keeps the agent on an Acceptance Review and maps
// checks to its criteria.
type AcceptanceAssistanceUsecase struct {
	Repo         AssistanceRepo
	Reviews      AcceptanceReviewRepo
	Verification VerificationUsecase
	Commitments  CompletionRepo
	Index        *AssetIndex
	Audit        *Auditor
}

// Focus returns the selection of a thread of the user, or nil. It returns
// NotFound for a thread that they did not create.
func (uc AcceptanceAssistanceUsecase) Focus(ctx context.Context, projectID, userID, threadID string) (*CurrentFocus, error) {
	f, err := uc.focus(ctx, projectID, userID, threadID)
	if err != nil || f == nil {
		return nil, err
	}
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, f.ReviewID)
	if err != nil {
		return nil, err
	}
	current := currentFocus(*f, r)
	return &current, nil
}

func (uc AcceptanceAssistanceUsecase) focus(ctx context.Context, projectID, userID, threadID string) (*AcceptanceFocus, error) {
	if _, err := uc.Repo.ChatThread(ctx, projectID, userID, threadID); err != nil {
		return nil, err
	}
	f, err := uc.Repo.AcceptanceFocus(ctx, threadID)
	if errors.Is(err, NotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func currentFocus(f AcceptanceFocus, r AcceptanceReview) CurrentFocus {
	current, outdated := authorized(f.Checks, r.Scope.Requirements)
	return CurrentFocus{AcceptanceFocus: f, ReviewName: r.Name, AgreementRevision: r.Revision, CheckIDs: current, OutdatedCheckIDs: outdated,
		AreaInScope: f.AreaID == "" || slices.ContainsFunc(r.Scope.Requirements, func(q ScopeRequirement) bool { return q.AreaID == f.AreaID })}
}

// SetFocus selects a confirmed review for a thread of by. f has the IDs and the
// testing focus; checkIDs are the criteria that the agent may check.
func (uc AcceptanceAssistanceUsecase) SetFocus(ctx context.Context, by Profile, f AcceptanceFocus, checkIDs []string) (_ CurrentFocus, err error) {
	defer func() {
		event := projectEvent(AuditAcceptanceFocusSet, TargetChatThread, f.ProjectID, f.ThreadID)
		event.Details["review_id"], event.Details["checks"] = f.ReviewID, len(checkIDs)
		uc.Audit.Result(ctx, event, err)
	}()
	if !by.May("user_acceptance:read") {
		return CurrentFocus{}, Forbidden
	}
	if _, err := uc.Repo.ChatThread(ctx, f.ProjectID, by.ID, f.ThreadID); err != nil {
		return CurrentFocus{}, err
	}
	r, err := uc.Reviews.AcceptanceReview(ctx, f.ProjectID, f.ReviewID)
	if err != nil {
		return CurrentFocus{}, err
	}
	if !r.Confirmed() {
		return CurrentFocus{}, AcceptanceReviewNotConfirmed
	}
	f.AreaName = ""
	if f.AreaID != "" {
		areas := reviewAreas(r.Scope)
		i := slices.IndexFunc(areas, func(a ReviewArea) bool { return a.ID == f.AreaID })
		if i < 0 {
			return CurrentFocus{}, &InvalidField{Code: InvalidCoverage, Field: "businessAreaId", Reason: "Must be a Business Area of the agreed scope"}
		}
		f.AreaName = areas[i].Name
	}
	f.TestingFocus, f.UpdatedAt = strings.TrimSpace(cleanText(f.TestingFocus)), databaseNow()
	if len([]rune(f.TestingFocus)) > maxTestingFocus {
		return CurrentFocus{}, &InvalidField{Code: InvalidCoverage, Field: "testingFocus", Reason: "Must have at most 1000 characters"}
	}
	if f.Checks, err = authorizeChecks(checkIDs, r, f.AreaID); err != nil {
		return CurrentFocus{}, err
	}
	if err := uc.Repo.SaveAcceptanceFocus(ctx, f); err != nil {
		return CurrentFocus{}, err
	}
	return currentFocus(f, r), nil
}

// ClearFocus removes the selection of a thread of the user.
func (uc AcceptanceAssistanceUsecase) ClearFocus(ctx context.Context, projectID, userID, threadID string) (err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceFocusClear, TargetChatThread, projectID, threadID), err)
	}()
	if _, err := uc.Repo.ChatThread(ctx, projectID, userID, threadID); err != nil {
		return err
	}
	return uc.Repo.DeleteAcceptanceFocus(ctx, threadID)
}
