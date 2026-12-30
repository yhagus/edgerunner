package biz

import (
	"cmp"
	"context"
	"slices"
)

// maxCheckCriteria is how many criteria a selection authorizes.
// acceptance_assistance.proto repeats it.
const maxCheckCriteria = 200

// CheckMode says which criteria a check plan suggests.
type CheckMode string

const (
	// CheckOutstanding suggests what has no confirmed result for the delivery.
	CheckOutstanding CheckMode = "outstanding"
	// CheckIssues suggests what failed and has not been seen to work since.
	CheckIssues CheckMode = "issues"
)

// AuthorizedCheck is one wording of a criterion that a user authorized the
// agent of a thread to check.
type AuthorizedCheck struct {
	CriterionID     string
	WordingRevision int
}

// PlannedCheck is a criterion that a check plan suggests.
type PlannedCheck struct {
	Requirement RequirementAssessment
	Criterion   CriterionAssessment
	Coverage    Coverage
	// Assets are the files of the confirmed coverage that exist.
	Assets           []string
	PendingProposals int
}

// CheckPlan is what is left to check for the delivery of a review.
type CheckPlan struct {
	Review AcceptanceReview
	// Checks has the Essential ones first.
	Checks []PlannedCheck
}

// CheckPlan suggests the criteria of mode, in the area unless areaID is empty.
func (uc AcceptanceAssistanceUsecase) CheckPlan(ctx context.Context, projectID, userID, reviewID string, mode CheckMode, areaID string) (CheckPlan, error) {
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return CheckPlan{}, err
	}
	if !r.Confirmed() {
		return CheckPlan{}, AcceptanceReviewNotConfirmed
	}
	verification, err := uc.Verification.Verification(ctx, projectID, reviewID)
	if err != nil {
		return CheckPlan{}, err
	}
	coverage, err := uc.Coverage(ctx, projectID, userID, reviewID)
	if err != nil {
		return CheckPlan{}, err
	}
	covered := map[string]CriterionCoverage{}
	for _, q := range coverage.Requirements {
		for _, c := range q.Criteria {
			covered[c.ID] = c
		}
	}
	// A failure without recovery stays an issue while it awaits Reverification.
	unrecovered := map[string]bool{}
	for _, h := range verification.Failures {
		if n := len(h.Failures); n > 0 && h.Failures[n-1].Recovery == nil {
			unrecovered[h.CriterionID] = true
		}
	}
	plan := CheckPlan{Review: r}
	for _, q := range verification.Requirements {
		if areaID != "" && q.AreaID != areaID {
			continue
		}
		for _, c := range q.Criteria {
			wanted := c.State != CriterionMet && c.State != CriterionFailed
			if mode == CheckIssues {
				wanted = c.State == CriterionFailed || c.State != CriterionMet && unrecovered[c.ID]
			}
			if !wanted {
				continue
			}
			check := PlannedCheck{Requirement: q, Criterion: c, Coverage: covered[c.ID].State}
			if confirmed := covered[c.ID].Confirmed; confirmed != nil {
				for _, file := range confirmed.Files {
					if file.Exists {
						check.Assets = append(check.Assets, file.Path)
					}
				}
			}
			for _, a := range verification.Attempts {
				if a.CriterionID == c.ID && a.State() == AttemptProposed {
					check.PendingProposals++
				}
			}
			plan.Checks = append(plan.Checks, check)
		}
	}
	slices.SortStableFunc(plan.Checks, func(a, b PlannedCheck) int {
		return cmp.Compare(slices.Index(businessPriorities, a.Requirement.Priority), slices.Index(businessPriorities, b.Requirement.Priority))
	})
	return plan, nil
}

// authorized splits checks into the criteria that scope still agrees in the
// same wording and the outdated ones.
func authorized(checks []AuthorizedCheck, scope []ScopeRequirement) (current, outdated []string) {
	wording := map[string]int{}
	for _, q := range scope {
		for _, c := range q.Criteria {
			wording[c.ID] = c.WordingRevision
		}
	}
	for _, check := range checks {
		if revision, ok := wording[check.CriterionID]; ok && revision == check.WordingRevision {
			current = append(current, check.CriterionID)
		} else {
			outdated = append(outdated, check.CriterionID)
		}
	}
	return current, outdated
}

// authorizeChecks returns the checks of the criteria that are agreed in the
// area of r, or in any area when areaID is empty.
func authorizeChecks(criterionIDs []string, r AcceptanceReview, areaID string) ([]AuthorizedCheck, error) {
	invalid := func(reason string) error {
		return &InvalidField{Code: InvalidCoverage, Field: "checkCriterionIds", Reason: reason}
	}
	if len(criterionIDs) > maxCheckCriteria {
		return nil, invalid("Must name at most 200 criteria")
	}
	wording := map[string]int{}
	for _, q := range r.Scope.Requirements {
		if areaID == "" || q.AreaID == areaID {
			for _, c := range q.Criteria {
				wording[c.ID] = c.WordingRevision
			}
		}
	}
	checks := make([]AuthorizedCheck, len(criterionIDs))
	for i, id := range criterionIDs {
		revision, ok := wording[id]
		if !ok {
			return nil, invalid("Must be criteria of the agreed scope in the selected area")
		}
		checks[i] = AuthorizedCheck{CriterionID: id, WordingRevision: revision}
	}
	return checks, nil
}
