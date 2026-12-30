package biz

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"
)

// OverviewReview is one delivery with its own position now.
type OverviewReview struct {
	ID string
	Delivery
	// Revision is that of the current agreement; 0 for a draft, which has no
	// requirements.
	Revision     int
	Requirements []RequirementAssessment
	// CompletedAt is zero when the review was not completed by then.
	CompletedAt time.Time
	Measures    Measures
	Readiness   Readiness
	// Recommendation is QA's latest advice; nil for none.
	Recommendation *ReadinessRecommendation
	// DecisionStatus is the Overall Decision; empty while no decision is
	// recorded.
	DecisionStatus DecisionOutcome
}

// DeliveryLine is the selected part of one delivery sequence.
type DeliveryLine struct {
	Sequence string
	// Through is the highest Delivery Order that counts.
	Through int
	Figures ScopeFigures
}

// ScopeFigures counts each requirement of the selected deliveries once.
type ScopeFigures struct {
	// ReviewIDs are the applicable delivery of at least one requirement.
	ReviewIDs []string
	// Measures is nil, and Areas and Priorities are empty, while there are
	// Conflicts.
	Measures   *Measures
	Areas      []AreaProgress
	Priorities []PriorityProgress
	// Requirements have one applicable delivery and Conflicts several, both by
	// reference. In combined figures with Conflicts, Requirements are those of
	// the lines, so one can be there once for each.
	Requirements []OverviewRequirement
	Conflicts    []DeliveryConflict
}

// OverviewRequirement is a requirement as its applicable delivery has it.
type OverviewRequirement struct {
	ReviewID string
	RequirementAssessment
}

// DeliveryConflict is a requirement that no Delivery Order gives one delivery:
// reviews of one line share their order, or parallel lines both have it.
type DeliveryConflict struct {
	RequirementID, Reference, Title string
	ReviewIDs                       []string
}

// Overview compares the deliveries of a Project.
type Overview struct {
	EffectiveAt time.Time
	// Reviews are all of the Project's that existed, by sequence and order.
	Reviews []OverviewReview
	// Lines are the selected ones that have a confirmed review.
	Lines []DeliveryLine
	// Combined is the Lines together. It is not the completion of the Project.
	Combined ScopeFigures
}

// OverviewUsecase derives the Progress Overview of a Project.
type OverviewUsecase struct {
	Progress  ProgressUsecase
	Decisions DecisionUsecase
}

// Overview returns the position of a Project's deliveries at a time as RFC
// 3339, or now when at is empty. selected names reviews of the Project: each
// selects its delivery sequence through its order, and none selects every
// sequence through its latest.
func (uc OverviewUsecase) Overview(ctx context.Context, projectID string, selected []string, at string) (Overview, error) {
	effective, err := timeOr("at", at, databaseNow())
	if err != nil {
		return Overview{}, err
	}
	summaries, _, err := uc.Progress.Reviews.AcceptanceReviews(ctx, projectID, 0, math.MaxInt32)
	if err != nil {
		return Overview{}, err
	}
	for _, id := range selected {
		if !slices.ContainsFunc(summaries, func(s AcceptanceReviewSummary) bool { return s.ID == id }) {
			return Overview{}, invalidReview("reviewIds", "Must be Acceptance Reviews of the Project")
		}
	}
	o := Overview{EffectiveAt: effective, Reviews: []OverviewReview{}}
	for _, s := range summaries {
		if s.CreatedAt.After(effective) {
			continue
		}
		r, err := uc.review(ctx, s, effective)
		if err != nil {
			return Overview{}, err
		}
		o.Reviews = append(o.Reviews, r)
	}
	o.Lines, o.Combined = compareDeliveries(o.Reviews, selected)
	return o, nil
}

// review measures one delivery the way GetProgress does.
func (uc OverviewUsecase) review(ctx context.Context, s AcceptanceReviewSummary, at time.Time) (OverviewReview, error) {
	agreements, records, err := uc.Progress.records(ctx, s.ProjectID, s.ID)
	if err != nil {
		return OverviewReview{}, err
	}
	_, last := replay(agreements, records, at)
	r := OverviewReview{ID: s.ID, Delivery: s.Delivery, Revision: last.agreement.Revision, Requirements: last.requirements,
		Measures: MeasureProgress(last.requirements), Readiness: assessReadiness(last.requirements)}
	if !s.CompletedAt.After(at) {
		r.CompletedAt = s.CompletedAt
	}
	recommendations, err := uc.Progress.recommendations(ctx, s.ProjectID, s.ID, at, last.verdictsChangedAt)
	if err != nil {
		return OverviewReview{}, err
	}
	if n := len(recommendations); n > 0 {
		r.Recommendation = &recommendations[n-1]
	}
	decisions, err := uc.Decisions.Decisions(ctx, s.ProjectID, s.ID)
	if err != nil {
		return OverviewReview{}, err
	}
	if then := decisions.asOf(at, last.agreement); len(then.Decisions) > 0 {
		r.DecisionStatus = then.overall().Status
	}
	return r, nil
}

// compareDeliveries measures the selected delivery sequences, each alone and
// together. reviews are by sequence and order.
func compareDeliveries(reviews []OverviewReview, selected []string) ([]DeliveryLine, ScopeFigures) {
	lineOf := func(r OverviewReview) string { return strings.ToLower(r.Sequence) }
	through := map[string]int{}
	for _, r := range reviews {
		if slices.Contains(selected, r.ID) || len(selected) == 0 && r.Revision > 0 {
			through[lineOf(r)] = max(through[lineOf(r)], r.Order)
		}
	}
	var keys []string
	byLine := map[string][]OverviewReview{}
	for _, r := range reviews {
		key := lineOf(r)
		if r.Revision == 0 || r.Order > through[key] {
			continue
		}
		if _, ok := byLine[key]; !ok {
			keys = append(keys, key)
		}
		byLine[key] = append(byLine[key], r)
	}

	var lines []DeliveryLine
	together := map[string][]OverviewRequirement{}
	for _, key := range keys {
		applicable := applicableDeliveries(byLine[key], selected)
		for id, candidates := range applicable {
			together[id] = append(together[id], candidates...)
		}
		latest := byLine[key][len(byLine[key])-1]
		lines = append(lines, DeliveryLine{Sequence: latest.Sequence, Through: through[key],
			Figures: scopeFigures(reviews, applicable)})
	}
	combined := scopeFigures(reviews, together)
	if len(combined.Conflicts) > 0 {
		listLineRequirements(&combined, lines, reviews)
	}
	return lines, combined
}

// listLineRequirements makes combined, which has conflicts and so no figures,
// list what the lines count: a requirement that several lines have, once for
// each.
func listLineRequirements(combined *ScopeFigures, lines []DeliveryLine, reviews []OverviewReview) {
	combined.Requirements, combined.ReviewIDs = nil, nil
	contributing := map[string]bool{}
	for _, l := range lines {
		combined.Requirements = append(combined.Requirements, l.Figures.Requirements...)
		for _, id := range l.Figures.ReviewIDs {
			contributing[id] = true
		}
	}
	slices.SortStableFunc(combined.Requirements, func(a, b OverviewRequirement) int {
		return cmp.Or(strings.Compare(a.Reference, b.Reference), strings.Compare(a.RequirementID, b.RequirementID))
	})
	for _, r := range reviews {
		if contributing[r.ID] {
			combined.ReviewIDs = append(combined.ReviewIDs, r.ID)
		}
	}
}

// applicableDeliveries gives each requirement of a line, by ID, as its highest
// order has it. Of several reviews with that order a single selected one
// applies; otherwise all of them are returned. line is by order.
func applicableDeliveries(line []OverviewReview, selected []string) map[string][]OverviewRequirement {
	applicable := map[string][]OverviewRequirement{}
	orders := map[string]int{}
	for _, r := range line {
		for _, q := range r.Requirements {
			if r.Order > orders[q.RequirementID] {
				orders[q.RequirementID], applicable[q.RequirementID] = r.Order, nil
			}
			applicable[q.RequirementID] = append(applicable[q.RequirementID], OverviewRequirement{r.ID, q})
		}
	}
	for id, candidates := range applicable {
		chosen := slices.DeleteFunc(slices.Clone(candidates), func(c OverviewRequirement) bool {
			return !slices.Contains(selected, c.ReviewID)
		})
		if len(chosen) == 1 {
			applicable[id] = chosen
		}
	}
	return applicable
}

// scopeFigures measures the requirements that have one candidate and reports
// the others. reviews gives the order of the ReviewIDs.
func scopeFigures(reviews []OverviewReview, candidates map[string][]OverviewRequirement) ScopeFigures {
	var f ScopeFigures
	contributing := map[string]bool{}
	for _, of := range candidates {
		if len(of) == 1 {
			f.Requirements = append(f.Requirements, of[0])
			contributing[of[0].ReviewID] = true
			continue
		}
		latest := of[len(of)-1]
		conflict := DeliveryConflict{RequirementID: latest.RequirementID, Reference: latest.Reference, Title: latest.Title}
		for _, c := range of {
			conflict.ReviewIDs = append(conflict.ReviewIDs, c.ReviewID)
		}
		f.Conflicts = append(f.Conflicts, conflict)
	}
	slices.SortFunc(f.Requirements, func(a, b OverviewRequirement) int {
		return cmp.Or(strings.Compare(a.Reference, b.Reference), strings.Compare(a.RequirementID, b.RequirementID))
	})
	slices.SortFunc(f.Conflicts, func(a, b DeliveryConflict) int {
		return cmp.Or(strings.Compare(a.Reference, b.Reference), strings.Compare(a.RequirementID, b.RequirementID))
	})
	for _, r := range reviews {
		if contributing[r.ID] {
			f.ReviewIDs = append(f.ReviewIDs, r.ID)
		}
	}
	if len(f.Conflicts) > 0 {
		return f
	}
	assessments := make([]RequirementAssessment, len(f.Requirements))
	for i, q := range f.Requirements {
		assessments[i] = q.RequirementAssessment
	}
	measures := MeasureProgress(assessments)
	f.Measures = &measures
	f.Areas, f.Priorities = breakDown(assessments)
	return f
}
