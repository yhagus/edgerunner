package biz

import (
	"context"
	"slices"
	"time"
)

// Coverage says how well checks cover an Acceptance Criterion.
type Coverage string

const (
	CoverageCovered Coverage = "covered"
	CoveragePartial Coverage = "partial"
	CoverageMissing Coverage = "missing"
	// CoverageManual is a criterion that needs manual work.
	CoverageManual Coverage = "manual"
	// CoverageUnassessed is a criterion without confirmed coverage.
	CoverageUnassessed Coverage = "unassessed"
)

var assessedCoverages = []Coverage{CoverageCovered, CoveragePartial, CoverageMissing, CoverageManual}

// CoverageEntry maps the Scenarios and Test Specs that cover one wording of a
// criterion of a review. It is a proposal of its proposer until confirmed.
type CoverageEntry struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	WordingRevision                                     int
	Coverage                                            Coverage
	// Assets are paths in the QA Assets.
	Assets     []string
	Note       string
	ProposedBy UserRef
	ProposedAt time.Time
	// Confirmation is nil while the entry is only proposed.
	Confirmation *Confirmation
}

// AcceptanceRisk is a check that the agent suggested beyond the agreement.
type AcceptanceRisk struct {
	ID, ProjectID, ReviewID string
	Description, Reason     string
	ProposedBy              UserRef
	ProposedAt              time.Time
}

// CoveredAsset is a mapped file and whether it is still there.
type CoveredAsset struct {
	Path   string
	Exists bool
}

// MappedEntry is an entry with the files it names.
type MappedEntry struct {
	CoverageEntry
	Files []CoveredAsset
}

// CriterionCoverage is the coverage of a criterion in scope.
type CriterionCoverage struct {
	AcceptanceCriterion
	// State is what Confirmed amounts to with the files that exist now.
	State               Coverage
	Confirmed, Proposal *MappedEntry
}

// RequirementCoverage is a requirement in scope with its criteria.
type RequirementCoverage struct {
	ScopeRequirement
	Criteria []CriterionCoverage
}

// ReviewCoverage is the coverage of the current agreement as one user sees it.
type ReviewCoverage struct {
	Revision     int
	Requirements []RequirementCoverage
	Risks        []AcceptanceRisk
}

// Coverage returns the coverage of a review with the user's proposals and risks.
// A draft has nothing agreed to cover.
func (uc AcceptanceAssistanceUsecase) Coverage(ctx context.Context, projectID, userID, reviewID string) (ReviewCoverage, error) {
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil || !r.Confirmed() {
		return ReviewCoverage{}, err
	}
	entries, err := uc.Repo.CoverageEntries(ctx, projectID, reviewID, userID)
	if err != nil {
		return ReviewCoverage{}, err
	}
	risks, err := uc.Repo.AcceptanceRisks(ctx, projectID, reviewID, userID)
	if err != nil {
		return ReviewCoverage{}, err
	}
	index, err := uc.Index.Project(ctx, projectID)
	if err != nil {
		return ReviewCoverage{}, err
	}
	return ReviewCoverage{Revision: r.Revision, Requirements: coverScope(r.Scope.Requirements, entries, index), Risks: risks}, nil
}

// coverScope puts the entries on the current wording of each criterion.
func coverScope(scope []ScopeRequirement, entries []CoverageEntry, index *ProjectIndex) []RequirementCoverage {
	type key struct {
		checkKey
		confirmed bool
	}
	found := map[key]*MappedEntry{}
	for _, e := range entries {
		mapped := MappedEntry{CoverageEntry: e}
		for _, path := range e.Assets {
			mapped.Files = append(mapped.Files, CoveredAsset{Path: path, Exists: index.has(path)})
		}
		found[key{checkKey{e.RequirementID, e.CriterionID, e.WordingRevision}, e.Confirmation != nil}] = &mapped
	}
	covered := make([]RequirementCoverage, len(scope))
	for i, q := range scope {
		covered[i] = RequirementCoverage{ScopeRequirement: q}
		for _, c := range q.Criteria {
			check := checkKey{q.RequirementID, c.ID, c.WordingRevision}
			confirmed := found[key{check, true}]
			covered[i].Criteria = append(covered[i].Criteria, CriterionCoverage{AcceptanceCriterion: c,
				State: coverageState(confirmed), Confirmed: confirmed, Proposal: found[key{check, false}]})
		}
	}
	return covered
}

// coverageState lowers what was confirmed when mapped files are gone.
func coverageState(e *MappedEntry) Coverage {
	if e == nil {
		return CoverageUnassessed
	}
	if e.Coverage != CoverageCovered && e.Coverage != CoveragePartial {
		return e.Coverage
	}
	existing := 0
	for _, file := range e.Files {
		if file.Exists {
			existing++
		}
	}
	switch {
	case existing == 0:
		return CoverageMissing
	case existing < len(e.Files):
		return CoveragePartial
	}
	return e.Coverage
}

// has reports whether path is a Scenario or a Test Spec.
func (x *ProjectIndex) has(path string) bool {
	_, scenario := findPath(x.Scenarios, path, scenarioPath)
	_, spec := findPath(x.TestSpecs, path, testSpecPath)
	return scenario || spec
}

// ConfirmCoverage makes proposals of the user the coverage of their criteria,
// all or none. It returns NotFound for an entry that is not a proposal of
// theirs, and CoverageOutdated for one about wording that is not agreed now.
func (uc AcceptanceAssistanceUsecase) ConfirmCoverage(ctx context.Context, projectID string, by UserRef, reviewID string, ids []string) (err error) {
	defer func() {
		event := projectEvent(AuditCoverageConfirm, TargetAcceptanceReview, projectID, reviewID)
		event.Details["entries"] = len(ids)
		uc.Audit.Result(ctx, event, err)
	}()
	r, err := uc.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return err
	}
	entries, err := uc.Repo.CoverageEntries(ctx, projectID, reviewID, by.ID)
	if err != nil {
		return err
	}
	agreed := scopeByID(r.Scope.Requirements)
	proposals := make([]CoverageEntry, len(ids))
	for n, id := range ids {
		i := slices.IndexFunc(entries, func(e CoverageEntry) bool { return e.ID == id && e.Confirmation == nil })
		if i < 0 {
			return NotFound
		}
		e := entries[i]
		if !r.Confirmed() || !slices.ContainsFunc(agreed[e.RequirementID].Criteria, func(c AcceptanceCriterion) bool {
			return c.ID == e.CriterionID && c.WordingRevision == e.WordingRevision
		}) {
			return CoverageOutdated
		}
		proposals[n] = e
	}
	return uc.Repo.ConfirmCoverage(ctx, proposals, Confirmation{By: by, At: databaseNow()})
}

// DismissProposal removes a proposal or a risk of the user.
func (uc AcceptanceAssistanceUsecase) DismissProposal(ctx context.Context, projectID, userID, reviewID, id string) (err error) {
	defer func() {
		event := projectEvent(AuditCoverageDismiss, TargetAcceptanceReview, projectID, reviewID)
		event.Details["proposal_id"] = id
		uc.Audit.Result(ctx, event, err)
	}()
	return uc.Repo.DismissProposal(ctx, projectID, reviewID, userID, id)
}
