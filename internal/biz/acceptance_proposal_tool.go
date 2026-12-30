package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

const (
	maxProposedResults = 50
	agentObserver      = "Agent"
)

type resultsInput struct {
	Results []struct {
		RequirementID  string             `json:"requirementId"`
		CriterionID    string             `json:"criterionId"`
		Result         VerificationResult `json:"result"`
		Observation    string             `json:"observation"`
		BusinessImpact string             `json:"businessImpact"`
		TestRunIDs     []string           `json:"testRunIds"`
		ArtifactIDs    []string           `json:"artifactIds"`
		FindingIDs     []string           `json:"findingIds"`
	} `json:"results"`
}

// proposalTool makes record_verification_results.
func (uc AcceptanceAssistanceUsecase) proposalTool(scope TurnScope) AgentTool {
	ids := func(description string) toolProperty {
		return toolProperty{"type": "array", "maxItems": maxReferences, "items": textProperty("An ID."), "description": description}
	}
	result := map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"requirementId", "criterionId", "result", "observation"},
		"properties": map[string]toolProperty{
			"requirementId": textProperty("As get_acceptance_context gives it."),
			"criterionId":   textProperty("A criterion that get_acceptance_context marks with check."),
			"result": {"type": "string", "enum": verificationResults,
				"description": "met, failed, blocked when it could not be checked, or incomplete when the check is still underway."},
			"observation":    textProperty("What was checked and what was seen, in plain language."),
			"businessImpact": textProperty("What a failure costs the business. Only for failed."),
			"testRunIds":     ids("The ended Test Runs that show it."),
			"artifactIds":    ids("Test Artifacts that show it."),
			"findingIds":     ids("QA Findings about it."),
		},
	}
	return AgentTool{
		Name: "record_verification_results",
		Description: "Propose what your checks found for the criteria that the user selected for checking in the Acceptance Review. " +
			"A proposal changes no official result: the user confirms or rejects it in User Acceptance. " +
			"Cite the Test Runs that show the result; a passed Test Run alone does not show that a criterion is met.",
		InputSchema: objectSchema(map[string]toolProperty{
			"results": {"type": "array", "minItems": 1, "maxItems": maxProposedResults, "items": result},
		}, "results"),
		Run: readingTool(func(ctx context.Context, in resultsInput) (string, error) {
			return assistanceAnswer(uc.proposeForAgent(ctx, scope, in))
		}),
	}
}

// proposeForAgent records the proposals, all or none. One that is pending
// already with the same result and evidence is not recorded again, so that a
// retry counts once.
func (uc AcceptanceAssistanceUsecase) proposeForAgent(ctx context.Context, scope TurnScope, in resultsInput) (_ string, err error) {
	f, r, err := uc.focusForTurn(ctx, scope, "user_acceptance:create")
	if err != nil {
		return "", err
	}
	user, err := ProjectProfile(ctx, uc.Repo, scope.ProjectID, scope.User.ID)
	if err != nil {
		return "", err
	}
	defer func() {
		event := projectEvent(AuditVerificationPropose, TargetAcceptanceReview, scope.ProjectID, f.ReviewID)
		event.Details["turn_id"], event.Details["results"] = scope.TurnID, len(in.Results)
		uc.Audit.Result(ctx, event, err)
	}()
	if len(in.Results) == 0 || len(in.Results) > maxProposedResults {
		return "", invalidVerification("results", fmt.Sprintf("Must have between 1 and %d results", maxProposedResults))
	}
	checks, _ := authorized(f.Checks, r.Scope.Requirements)
	existing, err := uc.Verification.Repo.VerificationAttempts(ctx, scope.ProjectID, r.ID)
	if err != nil {
		return "", err
	}
	reverifications, err := uc.Verification.Repo.Reverifications(ctx, scope.ProjectID, r.ID)
	if err != nil {
		return "", err
	}
	markStale(existing, r.Scope.Requirements, reverifications)
	hide := scope.Hide.Strict()
	var proposals []VerificationAttempt
	for n, raw := range in.Results {
		field := "results." + strconv.Itoa(n) + "."
		if !slices.Contains(checks, raw.CriterionID) {
			return "", invalidVerification(field+"criterionId",
				"Was not selected for checking, or its wording changed since. Ask the user to select it")
		}
		a := VerificationAttempt{ProjectID: scope.ProjectID, ReviewID: r.ID, AgreementRevision: r.Revision,
			RequirementID: raw.RequirementID, CriterionID: raw.CriterionID, Result: raw.Result, Observer: agentObserver,
			Observation: hide.String(raw.Observation), BusinessImpact: hide.String(raw.BusinessImpact), RecordedBy: scope.User,
			Origin: AttemptAgent}
		a.References = References(unique(raw.TestRunIDs), unique(raw.ArtifactIDs), unique(raw.FindingIDs))
		a, err = uc.Verification.prepare(ctx, user, a, time.Now().UTC().Format(time.DateOnly))
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return "", invalidVerification(field+invalid.Field, invalid.Reason)
		}
		if err != nil {
			return "", err
		}
		repeats := func(o VerificationAttempt) bool { return o.repeats(a) }
		if !slices.ContainsFunc(existing, repeats) && !slices.ContainsFunc(proposals, repeats) {
			proposals = append(proposals, a)
		}
	}
	if len(proposals) > 0 {
		if err := uc.Verification.Repo.InsertAttempts(ctx, proposals); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("Recorded %d proposals; %d were pending already. The user confirms or rejects them in User Acceptance.",
		len(proposals), len(in.Results)-len(proposals)), nil
}

// repeats reports whether a is a pending proposal that says what b says.
func (a VerificationAttempt) repeats(b VerificationAttempt) bool {
	cited := func(x VerificationAttempt) []string {
		var ids []string
		for _, r := range x.References {
			ids = append(ids, string(r.Kind)+" "+r.ID)
		}
		slices.Sort(ids)
		return ids
	}
	return a.Origin == AttemptAgent && a.State() == AttemptProposed && a.CriterionID == b.CriterionID &&
		a.WordingRevision == b.WordingRevision && a.Result == b.Result && slices.Equal(cited(a), cited(b))
}

func unique(ids []string) []string { return slices.Compact(slices.Sorted(slices.Values(ids))) }
