package biz

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// maxCheckpoints is repeated by progress.proto.
const maxCheckpoints = 50

// DeliveryPlan is what was agreed to be reached by when on a delivery. A
// version never changes: a later one replaces it.
type DeliveryPlan struct {
	ProjectID, ReviewID string
	// Version is 1 for the first.
	Version int
	// TargetDate is a date, at midnight UTC; zero for none.
	TargetDate time.Time
	// Checkpoints are by date, one per date.
	Checkpoints []PlannedCheckpoint
	RecordedBy  UserRef
	RecordedAt  time.Time
}

// PlannedCheckpoint is what was agreed for the end of a date, as percentages of
// the requirements agreed then, so that it stays meaningful when the scope
// changes.
type PlannedCheckpoint struct {
	// Date is at midnight UTC.
	Date                     time.Time
	Delivered, Verified, Met int
}

// PlanInput is what a plan is recorded with. The dates are YYYY-MM-DD.
type PlanInput struct {
	// Version is that of the plan replaced; 0 for the first.
	Version     int
	TargetDate  string
	Checkpoints []CheckpointInput
}

// CheckpointInput is a PlannedCheckpoint as entered.
type CheckpointInput struct {
	Date                     string
	Delivered, Verified, Met int
}

// DeliveryPlans returns every version of the plan of a review, oldest first.
func (uc ProgressUsecase) DeliveryPlans(ctx context.Context, projectID, reviewID string) ([]DeliveryPlan, error) {
	if _, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID); err != nil {
		return nil, err
	}
	return uc.Repo.DeliveryPlans(ctx, projectID, reviewID)
}

// RecordDeliveryPlan stores the next version of the plan of a review, draft or
// confirmed.
func (uc ProgressUsecase) RecordDeliveryPlan(ctx context.Context, projectID, reviewID string, input PlanInput, by UserRef) (_ DeliveryPlan, err error) {
	defer func() {
		event := projectEvent(AuditDeliveryPlanRecord, TargetDeliveryPlan, projectID, reviewID)
		event.Details["review_id"] = reviewID
		uc.Audit.Result(ctx, event, err)
	}()
	plans, err := uc.DeliveryPlans(ctx, projectID, reviewID)
	if err != nil {
		return DeliveryPlan{}, err
	}
	if input.Version != len(plans) {
		return DeliveryPlan{}, DeliveryPlanChanged
	}
	p := DeliveryPlan{ProjectID: projectID, ReviewID: reviewID, Version: input.Version + 1, RecordedBy: by,
		RecordedAt: databaseNow()}
	if input.TargetDate != "" {
		if p.TargetDate, err = planDate("targetDate", input.TargetDate); err != nil {
			return DeliveryPlan{}, err
		}
	}
	if p.Checkpoints, err = plannedCheckpoints(input.Checkpoints); err != nil {
		return DeliveryPlan{}, err
	}
	if err := uc.Repo.InsertDeliveryPlan(ctx, p); err != nil {
		return DeliveryPlan{}, err
	}
	return p, nil
}

func plannedCheckpoints(input []CheckpointInput) ([]PlannedCheckpoint, error) {
	if len(input) > maxCheckpoints {
		return nil, invalidPlan("checkpoints", "Must have at most "+strconv.Itoa(maxCheckpoints))
	}
	checkpoints := make([]PlannedCheckpoint, len(input))
	for i, in := range input {
		field := "checkpoints." + strconv.Itoa(i)
		date, err := planDate(field+".date", in.Date)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(checkpoints[:i], func(c PlannedCheckpoint) bool { return c.Date.Equal(date) }) {
			return nil, invalidPlan(field+".date", "Is planned already")
		}
		for _, percent := range []int{in.Delivered, in.Verified, in.Met} {
			if percent < 0 || percent > 100 {
				return nil, invalidPlan(field, "Targets must be percentages from 0 to 100")
			}
		}
		checkpoints[i] = PlannedCheckpoint{Date: date, Delivered: in.Delivered, Verified: in.Verified, Met: in.Met}
	}
	slices.SortFunc(checkpoints, func(a, b PlannedCheckpoint) int { return a.Date.Compare(b.Date) })
	return checkpoints, nil
}

func planDate(field, text string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, invalidPlan(field, "Must be a date as YYYY-MM-DD")
	}
	return date, nil
}

func invalidPlan(field, reason string) error {
	return &InvalidField{Code: InvalidDeliveryPlan, Field: field, Reason: reason}
}
