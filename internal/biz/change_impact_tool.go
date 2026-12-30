package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"
)

const commitsNote = "The commits are what a Branch Mapping or override named at the last sync before the Test Run. " +
	"They are not proof of what was deployed."

type baselinesAnswer struct {
	Note         string              `json:"note"`
	Repositories []string            `json:"repositories"`
	Criteria     []baselineCriterion `json:"criteria"`
	NextOffset   int                 `json:"nextOffset,omitempty"`
}

type baselineCriterion struct {
	RequirementID string           `json:"requirementId"`
	Reference     string           `json:"reference"`
	Priority      BusinessPriority `json:"priority"`
	CriterionID   string           `json:"criterionId"`
	Text          string           `json:"text"`
	State         CriterionState   `json:"state"`
	LastConfirmed *baselineResult  `json:"lastConfirmed,omitempty"`
	TestSpecs     []string         `json:"testSpecs,omitempty"`
	// Automatic marks a criterion that a rule of the user authorizes.
	Automatic bool `json:"automatic,omitempty"`
}

type baselineResult struct {
	Review     string             `json:"review,omitempty"`
	Result     VerificationResult `json:"result"`
	ObservedOn string             `json:"observedOn"`
	Commits    []baselineCommit   `json:"commits,omitempty"`
}

type baselineCommit struct {
	Repository string `json:"repository"`
	Ref        string `json:"ref"`
	Commit     string `json:"commit"`
}

type impactInput struct {
	Comparisons []struct {
		Repository string `json:"repository"`
		Base       string `json:"base"`
		Head       string `json:"head"`
	} `json:"comparisons"`
	Impacts []struct {
		RequirementID string `json:"requirementId"`
		CriterionID   string `json:"criterionId"`
		Reason        string `json:"reason"`
		Files         []struct {
			Repository string `json:"repository"`
			Path       string `json:"path"`
		} `json:"files"`
	} `json:"impacts"`
	OutOfScope []riskInput `json:"outOfScope"`
}

// ForTurn is a TurnTools: it makes get_change_baselines and
// record_change_impact, which work on the review that the user who sent the
// prompt selected for the Chat Thread.
func (uc ChangeImpactUsecase) ForTurn(scope TurnScope) []AgentTool {
	object := func(required []string, properties map[string]toolProperty) toolProperty {
		return toolProperty{"type": "object", "additionalProperties": false, "required": required, "properties": properties}
	}
	list := func(limit int, items any) toolProperty {
		return toolProperty{"type": "array", "maxItems": limit, "items": items}
	}
	comparison := object([]string{"repository", "base", "head"}, map[string]toolProperty{
		"repository": textProperty("The name of a Tracked Repository."),
		"base":       textProperty("The commit or ref to compare from, usually one that get_change_baselines gives."),
		"head":       textProperty("The commit or ref with the changes."),
	})
	impact := object([]string{"requirementId", "criterionId", "reason", "files"}, map[string]toolProperty{
		"requirementId": textProperty("As get_change_baselines gives it."),
		"criterionId":   textProperty("As get_change_baselines gives it."),
		"reason":        textProperty("How the change may affect this expectation, in business terms."),
		"files": list(maxImpactFiles, object([]string{"repository", "path"}, map[string]toolProperty{
			"repository": textProperty("The name of a compared repository."),
			"path":       textProperty("A file that differs between its base and head."),
		})),
	})
	risk := object([]string{"description"}, map[string]toolProperty{
		"description": textProperty("What could be checked that the agreement does not ask for."),
		"reason":      textProperty("Why it is a risk."),
	})
	return []AgentTool{{
		Name: "get_change_baselines",
		Description: "To assess recent changes: get each agreed criterion of the selected Acceptance Review, Essential first, with its last confirmed " +
			"result, the commits recorded with that evidence and the Test Specs that cover it. Then compare those commits with git_diff.",
		InputSchema: objectSchema(map[string]toolProperty{
			"offset": {"type": "integer", "minimum": 0, "description": "nextOffset of the previous answer, when there was one."},
		}),
		Run: readingTool(func(ctx context.Context, in struct {
			Offset int `json:"offset"`
		}) (string, error) {
			return assistanceAnswer(uc.baselinesForAgent(ctx, scope, in.Offset))
		}),
	}, {
		Name: "record_change_impact",
		Description: "Record which agreed criteria the compared changes may affect, and put other risks under outOfScope. It changes no result: " +
			"the user decides what needs fresh evidence. Criteria that a rule of the user authorizes get a Test Run of their Test Specs right away.",
		InputSchema: objectSchema(map[string]toolProperty{
			"comparisons": list(maxImpactRepositories, comparison),
			"impacts":     list(maxImpacts, impact),
			"outOfScope":  list(maxSuggestedRisks, risk),
		}),
		Run: readingTool(func(ctx context.Context, in impactInput) (string, error) {
			return assistanceAnswer(uc.recordForAgent(ctx, scope, in))
		}),
	}}
}

func (uc ChangeImpactUsecase) baselinesForAgent(ctx context.Context, scope TurnScope, offset int) (string, error) {
	f, r, err := uc.Assistance.focusForTurn(ctx, scope, "user_acceptance:read")
	if err != nil {
		return "", err
	}
	if !r.Confirmed() {
		return "", invalidCoverage("reviewId", "The selected review is not confirmed")
	}
	s, err := uc.state(ctx, scope.ProjectID, scope.User.ID, r.ID)
	if err != nil {
		return "", err
	}
	repositories, err := uc.Code.Repositories.TrackedRepositories(ctx, scope.ProjectID, "")
	if err != nil {
		return "", err
	}
	answer := baselinesAnswer{Note: commitsNote, Repositories: []string{}, Criteria: []baselineCriterion{}}
	for _, repository := range repositories {
		answer.Repositories = append(answer.Repositories, repository.Name)
	}
	assessments := slices.Clone(s.verification.Requirements)
	slices.SortStableFunc(assessments, func(a, b RequirementAssessment) int {
		return cmp.Compare(slices.Index(businessPriorities, a.Priority), slices.Index(businessPriorities, b.Priority))
	})
	var agreed []baselineCriterion
	for _, q := range assessments {
		if f.AreaID != "" && q.AreaID != f.AreaID {
			continue
		}
		for _, c := range q.Criteria {
			agreed = append(agreed, baselineCriterion{RequirementID: q.RequirementID, Reference: q.Reference, Priority: q.Priority,
				CriterionID: c.ID, Text: c.Text, State: c.State})
		}
	}
	size := 0
	for i := max(offset, 0); i < len(agreed); i++ {
		c := agreed[i]
		c.TestSpecs = s.testSpecs(c.CriterionID)
		rule, _ := s.rule(scope.User.ID, c.CriterionID)
		c.Automatic = rule.ID != ""
		prior, err := uc.prior(ctx, scope.ProjectID, s.verification, c.CriterionID)
		if err != nil {
			return "", err
		}
		if prior != nil {
			c.LastConfirmed = &baselineResult{Review: prior.ReviewName, Result: prior.Attempt.Result,
				ObservedOn: prior.Attempt.ObservedOn.Format("2006-01-02")}
			for _, run := range prior.Runs {
				for _, ref := range run.Commits {
					c.LastConfirmed.Commits = append(c.LastConfirmed.Commits,
						baselineCommit{Repository: ref.RepositoryName, Ref: ref.Ref, Commit: ref.Commit})
				}
			}
		}
		encoded, err := json.Marshal(c)
		if err != nil {
			return "", err
		}
		if size += len(encoded); size > maxContextBytes && len(answer.Criteria) > 0 {
			answer.NextOffset = i
			break
		}
		answer.Criteria = append(answer.Criteria, c)
	}
	encoded, err := json.Marshal(answer)
	return string(encoded), err
}

// comparedRepository is one comparison of an assessment.
type comparedRepository struct {
	change RepositoryChange
	reader GitReader
	diff   GitDiff
}

// compare reads the comparisons of in by repository name.
func (uc ChangeImpactUsecase) compare(ctx context.Context, projectID string, in impactInput) (map[string]*comparedRepository, error) {
	if len(in.Comparisons) > maxImpactRepositories {
		return nil, invalidCoverage("comparisons", fmt.Sprintf("Must compare at most %d repositories", maxImpactRepositories))
	}
	repositories, err := uc.Code.Repositories.TrackedRepositories(ctx, projectID, "")
	if err != nil {
		return nil, err
	}
	compared := map[string]*comparedRepository{}
	for n, raw := range in.Comparisons {
		field := "comparisons." + strconv.Itoa(n) + "."
		i := slices.IndexFunc(repositories, func(r TrackedRepository) bool { return r.Name == raw.Repository })
		if i < 0 {
			return nil, invalidCoverage(field+"repository", "Is no Tracked Repository of the Project")
		}
		reader, err := uc.Code.Open(ctx, projectID, repositories[i].ID)
		if errors.Is(err, TrackedRepositoryNotSynced) {
			return nil, invalidCoverage(field+"repository", "Has not been synced yet")
		}
		if err != nil {
			return nil, err
		}
		comparison, err := reader.Compare(ctx, raw.Base, raw.Head, "")
		if err != nil {
			return nil, err
		}
		compared[raw.Repository] = &comparedRepository{reader: reader, diff: comparison.Diff,
			change: RepositoryChange{RepositoryID: repositories[i].ID, RepositoryName: raw.Repository,
				BaseCommit: comparison.Base, HeadCommit: comparison.Head}}
	}
	return compared, nil
}

// changed reports whether path differs, also beyond the files that a large
// comparison lists.
func (c *comparedRepository) changed(ctx context.Context, path string) (bool, error) {
	listed := func(f GitFileDiff) bool { return f.Path == path || f.OldPath == path }
	if slices.ContainsFunc(c.diff.Files, listed) {
		return true, nil
	}
	if !c.diff.Truncated {
		return false, nil
	}
	only, err := c.reader.Compare(ctx, c.change.BaseCommit, c.change.HeadCommit, path)
	return slices.ContainsFunc(only.Diff.Files, listed), err
}

// proposedImpacts checks the suggestions against the agreement in the area and
// against what the comparisons show to have changed.
func (uc ChangeImpactUsecase) proposedImpacts(ctx context.Context, scope TurnScope, areaID string, r AcceptanceReview, in impactInput) (_ []ChangeImpact, err error) {
	if len(in.Impacts) > maxImpacts {
		return nil, invalidCoverage("impacts", fmt.Sprintf("Must have at most %d entries", maxImpacts))
	}
	compared, err := uc.compare(ctx, scope.ProjectID, in)
	if err != nil {
		return nil, err
	}
	agreed, hide := scopeByID(r.Scope.Requirements), scope.Hide.Strict()
	var impacts []ChangeImpact
	for n, raw := range in.Impacts {
		field := "impacts." + strconv.Itoa(n) + "."
		q := agreed[raw.RequirementID]
		i := slices.IndexFunc(q.Criteria, func(c AcceptanceCriterion) bool { return c.ID == raw.CriterionID })
		if i < 0 || areaID != "" && q.AreaID != areaID {
			return nil, invalidCoverage(field+"criterionId", "Is no criterion of the agreed scope in the selected area")
		}
		reason, err := coverageText(field+"reason", raw.Reason, hide)
		if err != nil {
			return nil, err
		}
		if reason == "" {
			return nil, invalidCoverage(field+"reason", "Say how the change may affect it")
		}
		if len(raw.Files) == 0 || len(raw.Files) > maxImpactFiles {
			return nil, invalidCoverage(field+"files", fmt.Sprintf("Must name 1 to %d changed files", maxImpactFiles))
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		impact := ChangeImpact{ID: id.String(), ProjectID: scope.ProjectID, ReviewID: r.ID, RequirementID: q.RequirementID,
			CriterionID: raw.CriterionID, WordingRevision: q.Criteria[i].WordingRevision, Reason: reason,
			ProposedBy: scope.User, ProposedAt: databaseNow()}
		for m, file := range raw.Files {
			at := field + "files." + strconv.Itoa(m)
			c := compared[file.Repository]
			if c == nil {
				return nil, invalidCoverage(at, "Its repository is not among the comparisons")
			}
			found, err := c.changed(ctx, file.Path)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, invalidCoverage(at, "Does not differ between base and head")
			}
			j := slices.IndexFunc(impact.Changes, func(o RepositoryChange) bool { return o.RepositoryID == c.change.RepositoryID })
			if j < 0 {
				j, impact.Changes = len(impact.Changes), append(impact.Changes, c.change)
			}
			impact.Changes[j].Files = append(impact.Changes[j].Files, file.Path)
		}
		if slices.ContainsFunc(impacts, func(o ChangeImpact) bool { return o.CriterionID == impact.CriterionID }) {
			return nil, invalidCoverage(field+"criterionId", "Is listed twice")
		}
		impacts = append(impacts, impact)
	}
	return impacts, nil
}

type impactAnswer struct {
	Recorded int             `json:"recorded"`
	Started  []startedAnswer `json:"startedTestRuns"`
	NotRun   []notRunAnswer  `json:"notRunAutomatically"`
}

type startedAnswer struct {
	TestRunID    string   `json:"testRunId"`
	CriterionIDs []string `json:"criterionIds"`
}

type notRunAnswer struct {
	CriterionID string          `json:"criterionId"`
	Reason      ExclusionReason `json:"reason"`
}

func (uc ChangeImpactUsecase) recordForAgent(ctx context.Context, scope TurnScope, in impactInput) (_ string, err error) {
	f, r, err := uc.Assistance.focusForTurn(ctx, scope, "user_acceptance:create")
	if err != nil {
		return "", err
	}
	defer func() {
		event := projectEvent(AuditChangeImpactRecord, TargetAcceptanceReview, scope.ProjectID, f.ReviewID)
		event.Details["turn_id"], event.Details["impacts"] = scope.TurnID, len(in.Impacts)
		uc.Audit.Result(ctx, event, err)
	}()
	if !r.Confirmed() {
		return "", invalidCoverage("reviewId", "The selected review is not confirmed")
	}
	if len(in.Impacts) == 0 && len(in.OutOfScope) == 0 {
		return "", invalidCoverage("impacts", "Record at least one impact or risk")
	}
	impacts, err := uc.proposedImpacts(ctx, scope, f.AreaID, r, in)
	if err != nil {
		return "", err
	}
	risks, err := proposedRisks(in.OutOfScope, scope.Hide.Strict())
	if err != nil {
		return "", err
	}
	for i := range risks {
		risks[i].ProjectID, risks[i].ReviewID, risks[i].ProposedBy, risks[i].ProposedAt = scope.ProjectID, r.ID, scope.User, databaseNow()
	}
	if err := uc.Repo.SaveChangeImpacts(ctx, scope.ProjectID, r.ID, r.Revision, impacts, risks); err != nil {
		return "", err
	}
	answer := impactAnswer{Recorded: len(impacts), Started: []startedAnswer{}, NotRun: []notRunAnswer{}}
	if len(impacts) > 0 {
		criterionIDs := make([]string, len(impacts))
		for i, impact := range impacts {
			criterionIDs[i] = impact.CriterionID
		}
		result, err := uc.runChecks(ctx, automaticRequest{projectID: scope.ProjectID, reviewID: r.ID, userID: scope.User.ID,
			criterionIDs: criterionIDs, key: scope.TurnID, chatThreadID: scope.ThreadID})
		if err != nil {
			return "", err
		}
		for _, c := range result.Started {
			answer.Started = append(answer.Started, startedAnswer{TestRunID: c.ID, CriterionIDs: c.CriterionIDs})
		}
		for _, e := range result.Excluded {
			answer.NotRun = append(answer.NotRun, notRunAnswer(e))
		}
	}
	encoded, err := json.Marshal(answer)
	return string(encoded), err
}
