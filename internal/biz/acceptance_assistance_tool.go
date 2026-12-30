package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"edgerunner/internal/redact"
)

// Limits of what the assistance tools take and answer.
const (
	maxAssessedCriteria = 100
	maxCoverageAssets   = 20
	maxSuggestedRisks   = 20
	maxCoverageText     = 2000 // characters of a note, description or reason
	maxEvidenceSummary  = 500  // characters of an observation
	// maxContextBytes is about where the next requirements wait for another call.
	maxContextBytes = 60_000
)

// ForTurn is a TurnTools: it makes get_acceptance_context,
// record_verification_results and record_coverage_assessment, which work on what the user who sent the prompt
// selected for the Chat Thread. The selection is read at each call.
func (uc AcceptanceAssistanceUsecase) ForTurn(scope TurnScope) []AgentTool {
	entry := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"requirementId", "criterionId", "coverage"},
		"properties": map[string]toolProperty{
			"requirementId": textProperty("As get_acceptance_context gives it."),
			"criterionId":   textProperty("As get_acceptance_context gives it."),
			"coverage": {"type": "string", "enum": assessedCoverages,
				"description": "covered when the checks show that the criterion holds, partial when they show only some of it, missing when there is no check yet, " +
					"manual when a person has to check it. A tag such as @uat or a passed Test Run alone covers nothing: read the checks."},
			"assets": {"type": "array", "maxItems": maxCoverageAssets, "items": textProperty("The path of a Scenario or Test Spec in the QA Assets."),
				"description": "Required for covered and partial."},
			"note": textProperty("What the checks show and what they leave out."),
		},
	}
	risk := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"description"},
		"properties": map[string]toolProperty{
			"description": textProperty("What could be checked that the agreement does not ask for."),
			"reason":      textProperty("Why it is a risk."),
		},
	}
	return []AgentTool{{
		Name: "get_acceptance_context",
		Description: "Get the Acceptance Review that the user selected for this chat: the agreed requirements with priorities, criteria, exclusions, " +
			"evidence, outstanding issues, Regressions, coverage and open conditions. Call it before any work on User Acceptance, again in every turn, " +
			"because the agreement and the selection change. Only what it lists is agreed.",
		InputSchema: objectSchema(map[string]toolProperty{
			"offset": {"type": "integer", "minimum": 0, "description": "nextOffset of the previous answer, when there was one."},
		}),
		Run: readingTool(func(ctx context.Context, in struct {
			Offset int `json:"offset"`
		}) (string, error) {
			return assistanceAnswer(uc.contextForAgent(ctx, scope, in.Offset))
		}),
	}, uc.proposalTool(scope), {
		Name: "record_coverage_assessment",
		Description: "Propose which Scenarios and Test Specs cover each agreed criterion of the selected review, and which have gaps or need manual work. " +
			"The user who sent the prompt confirms the proposals; they record no results and change no scope. " +
			"Put anything the agreement does not ask for under outOfScope. Only committed QA Assets can be named: files written in this turn are not yet.",
		InputSchema: objectSchema(map[string]toolProperty{
			"criteria":   {"type": "array", "maxItems": maxAssessedCriteria, "items": entry},
			"outOfScope": {"type": "array", "maxItems": maxSuggestedRisks, "items": risk},
		}),
		Run: readingTool(func(ctx context.Context, in coverageInput) (string, error) {
			return assistanceAnswer(uc.assessForAgent(ctx, scope, in))
		}),
	}}
}

// assistanceAnswer turns the failures of the tools into what the agent reads.
func assistanceAnswer(answer string, err error) (string, error) {
	invalid, isInvalid := errors.AsType[*InvalidField](err)
	switch {
	case errors.Is(err, errNoFocus):
		return "", &ToolError{Message: "No Acceptance Review is selected for this chat. Ask the user to select one."}
	case errors.Is(err, AcceptanceReviewCompleted):
		return "", &ToolError{Message: "The selected review is completed and takes no more records. Ask the user to select its Follow-up Review."}
	case errors.Is(err, Forbidden):
		return "", &ToolError{Message: "The user who sent the prompt may not do this in User Acceptance."}
	case errors.Is(err, AcceptanceReviewCompleted):
		return "", &ToolError{Message: "The Acceptance Review is completed, so nothing can be recorded in it."}
	case isInvalid:
		return "", &ToolError{Message: invalid.Field + ": " + invalid.Reason}
	}
	return answer, err
}

var errNoFocus = errors.New("no acceptance focus")

// focusForTurn returns the selection of the turn and its review, with the
// current permissions of the user who sent the prompt.
func (uc AcceptanceAssistanceUsecase) focusForTurn(ctx context.Context, scope TurnScope, permissions ...string) (AcceptanceFocus, AcceptanceReview, error) {
	user, err := ProjectProfile(ctx, uc.Repo, scope.ProjectID, scope.User.ID)
	if errors.Is(err, NotFound) || err == nil && slices.ContainsFunc(permissions, func(p string) bool { return !user.May(p) }) {
		return AcceptanceFocus{}, AcceptanceReview{}, Forbidden
	}
	if err != nil {
		return AcceptanceFocus{}, AcceptanceReview{}, err
	}
	f, err := uc.focus(ctx, scope.ProjectID, scope.User.ID, scope.ThreadID)
	// A thread from before they were private can have turns of others.
	if errors.Is(err, NotFound) || err == nil && f == nil {
		return AcceptanceFocus{}, AcceptanceReview{}, errNoFocus
	}
	if err != nil {
		return AcceptanceFocus{}, AcceptanceReview{}, err
	}
	r, err := uc.Reviews.AcceptanceReview(ctx, scope.ProjectID, f.ReviewID)
	return *f, r, err
}

type contextAnswer struct {
	Review struct {
		ID                string `json:"id"`
		Name              string `json:"name"`
		ReleaseVersion    string `json:"releaseVersion,omitempty"`
		Phase             string `json:"phase,omitempty"`
		AgreementRevision int    `json:"agreementRevision"`
	} `json:"review"`
	BusinessArea   string               `json:"businessArea,omitempty"`
	TestingFocus   string               `json:"testingFocus,omitempty"`
	Requirements   []contextRequirement `json:"requirements"`
	NextOffset     int                  `json:"nextOffset,omitempty"`
	Exclusions     []string             `json:"exclusions"`
	OpenConditions []contextCondition   `json:"openConditions"`
	Regressions    []contextRegression  `json:"regressions"`
}

// contextRegression is a confirmed Regression, or its recovery, in the delivery.
type contextRegression struct {
	Reference   string           `json:"reference"`
	CriterionID string           `json:"criterionId"`
	Status      RegressionStatus `json:"status"`
}

type contextRequirement struct {
	RequirementID  string                    `json:"requirementId"`
	Reference      string                    `json:"reference"`
	Title          string                    `json:"title"`
	Description    string                    `json:"description,omitempty"`
	BusinessArea   string                    `json:"businessArea"`
	Priority       BusinessPriority          `json:"priority"`
	DeliveryStatus RequirementDeliveryStatus `json:"deliveryStatus"`
	Outcome        RequirementOutcome        `json:"outcome"`
	Criteria       []contextCriterion        `json:"criteria"`
}

type contextCriterion struct {
	CriterionID    string           `json:"criterionId"`
	Text           string           `json:"text"`
	Mandatory      bool             `json:"mandatory"`
	State          CriterionState   `json:"state"`
	LatestEvidence *contextEvidence `json:"latestEvidence,omitempty"`
	// PriorEvidence is the latest of another review or an earlier wording, which
	// does not count here.
	PriorEvidence *contextEvidence `json:"priorEvidence,omitempty"`
	// ReverificationReason is why QA wants fresh evidence.
	ReverificationReason string   `json:"reverificationReason,omitempty"`
	Coverage             Coverage `json:"coverage"`
	Assets               []string `json:"assets,omitempty"`
	CoverageNote         string   `json:"coverageNote,omitempty"`
	// Check marks a criterion that the user selected for checking.
	Check bool `json:"check,omitempty"`
}

type contextEvidence struct {
	Review      string             `json:"review,omitempty"`
	Result      VerificationResult `json:"result"`
	ObservedOn  string             `json:"observedOn"`
	Observation string             `json:"observation"`
}

type contextCondition struct {
	Commitment string `json:"commitment"`
	Owner      string `json:"owner"`
	DueOn      string `json:"dueOn"`
}

func evidenceSummary(review string, a VerificationAttempt) *contextEvidence {
	observation := a.Observation
	if utf8.RuneCountInString(observation) > maxEvidenceSummary {
		observation = string([]rune(observation)[:maxEvidenceSummary]) + "…"
	}
	return &contextEvidence{Review: review, Result: a.Result, ObservedOn: a.ObservedOn.Format(time.DateOnly), Observation: observation}
}

// contextForAgent answers with the current agreement of the selection, the
// Essential requirements first, from the requirement at offset on.
func (uc AcceptanceAssistanceUsecase) contextForAgent(ctx context.Context, scope TurnScope, offset int) (string, error) {
	f, r, err := uc.focusForTurn(ctx, scope, "user_acceptance:read")
	if err != nil {
		return "", err
	}
	verification, err := uc.Verification.Verification(ctx, scope.ProjectID, r.ID)
	if err != nil {
		return "", err
	}
	coverage, err := uc.Coverage(ctx, scope.ProjectID, scope.User.ID, r.ID)
	if err != nil {
		return "", err
	}
	out := contextAnswer{BusinessArea: f.AreaName, TestingFocus: f.TestingFocus, Requirements: []contextRequirement{}, Exclusions: []string{}}
	out.Review.ID, out.Review.Name, out.Review.ReleaseVersion, out.Review.Phase = r.ID, r.Name, r.ReleaseVersion, r.Phase
	out.Review.AgreementRevision = r.Revision
	for _, e := range r.Scope.Exclusions {
		out.Exclusions = append(out.Exclusions, strings.TrimSpace(e.Reference+" "+e.Description))
	}
	if out.OpenConditions, err = uc.openConditions(ctx, scope.ProjectID, r.ID, f.AreaID); err != nil {
		return "", err
	}
	all := agentRequirements(f.AreaID, verification, coverage)
	checks, _ := authorized(f.Checks, r.Scope.Requirements)
	for _, q := range all {
		for i, c := range q.Criteria {
			q.Criteria[i].Check = slices.Contains(checks, c.CriterionID)
		}
	}
	out.Regressions = []contextRegression{}
	for _, h := range verification.Failures {
		if h.Status != "" && slices.ContainsFunc(all, func(q contextRequirement) bool { return q.RequirementID == h.RequirementID }) {
			out.Regressions = append(out.Regressions, contextRegression{Reference: h.Reference, CriterionID: h.CriterionID, Status: h.Status})
		}
	}
	size := 0
	for i := min(max(offset, 0), len(all)); i < len(all); i++ {
		encoded, err := json.Marshal(all[i])
		if err != nil {
			return "", err
		}
		if size += len(encoded); size > maxContextBytes && len(out.Requirements) > 0 {
			out.NextOffset = i
			break
		}
		out.Requirements = append(out.Requirements, all[i])
	}
	encoded, err := json.Marshal(out)
	return scope.Hide.Strict().String(string(encoded)), err
}

// agentRequirements joins the position of each requirement in the area with its
// coverage, by priority.
func agentRequirements(areaID string, v Verification, coverage ReviewCoverage) []contextRequirement {
	attempts := map[string]VerificationAttempt{}
	for _, a := range v.Attempts {
		attempts[a.ID] = a
	}
	reasons := map[string]string{}
	for _, r := range v.Reverifications {
		reasons[r.ID] = r.Reason
	}
	// Oldest first, so that the latest of a criterion stays.
	prior := map[string]PriorEvidence{}
	for _, p := range v.PriorEvidence {
		prior[p.Attempt.CriterionID] = p
	}
	covered := map[string]CriterionCoverage{}
	for _, q := range coverage.Requirements {
		for _, c := range q.Criteria {
			covered[c.ID] = c
		}
	}
	assessments := slices.Clone(v.Requirements)
	slices.SortStableFunc(assessments, func(a, b RequirementAssessment) int {
		return cmp.Compare(slices.Index(businessPriorities, a.Priority), slices.Index(businessPriorities, b.Priority))
	})
	var out []contextRequirement
	for _, q := range assessments {
		if areaID != "" && q.AreaID != areaID {
			continue
		}
		requirement := contextRequirement{RequirementID: q.RequirementID, Reference: q.Reference, Title: q.Title, Description: q.Description,
			BusinessArea: q.AreaName, Priority: q.Priority, DeliveryStatus: q.DeliveryStatus, Outcome: q.Outcome}
		for _, c := range q.Criteria {
			criterion := contextCriterion{CriterionID: c.ID, Text: c.Text, Mandatory: c.Mandatory, State: c.State,
				ReverificationReason: reasons[c.ReverificationID], Coverage: covered[c.ID].State}
			if a, ok := attempts[c.CurrentAttemptID]; ok {
				criterion.LatestEvidence = evidenceSummary("", a)
			}
			if p, ok := prior[c.ID]; ok {
				criterion.PriorEvidence = evidenceSummary(p.ReviewName, p.Attempt)
			}
			if confirmed := covered[c.ID].Confirmed; confirmed != nil {
				criterion.Assets, criterion.CoverageNote = confirmed.Assets, confirmed.Note
			}
			requirement.Criteria = append(requirement.Criteria, criterion)
		}
		out = append(out, requirement)
	}
	return out
}

// openConditions are those of the latest decision of each assignment that
// concerns the area, unless another decision superseded it.
func (uc AcceptanceAssistanceUsecase) openConditions(ctx context.Context, projectID, reviewID, areaID string) ([]contextCondition, error) {
	assignments, err := uc.Decisions.Assignments(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	decisions, err := uc.Decisions.AcceptanceDecisions(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	latest, superseded := map[string]AcceptanceDecision{}, map[string]bool{}
	for _, d := range decisions {
		latest[d.AssignmentID] = d
		superseded[d.SupersedesID] = true
	}
	open := []contextCondition{}
	for _, a := range assignments {
		d, ok := latest[a.ID]
		if !ok || superseded[d.ID] || areaID != "" && a.AreaID != "" && a.AreaID != areaID {
			continue
		}
		for _, c := range d.Conditions {
			open = append(open, contextCondition{Commitment: c.Commitment, Owner: c.Owner, DueOn: c.DueOn.Format(time.DateOnly)})
		}
	}
	return open, nil
}

type coverageInput struct {
	Criteria []struct {
		RequirementID string   `json:"requirementId"`
		CriterionID   string   `json:"criterionId"`
		Coverage      Coverage `json:"coverage"`
		Assets        []string `json:"assets"`
		Note          string   `json:"note"`
	} `json:"criteria"`
	OutOfScope []riskInput `json:"outOfScope"`
}

// riskInput is a check that a tool call suggests beyond the agreement.
type riskInput struct {
	Description string `json:"description"`
	Reason      string `json:"reason"`
}

// assessForAgent records the proposals and risks, all or none.
func (uc AcceptanceAssistanceUsecase) assessForAgent(ctx context.Context, scope TurnScope, in coverageInput) (_ string, err error) {
	f, r, err := uc.focusForTurn(ctx, scope, "user_acceptance:create", "qa_assets:read")
	if err != nil {
		return "", err
	}
	defer func() {
		event := projectEvent(AuditCoveragePropose, TargetAcceptanceReview, scope.ProjectID, f.ReviewID)
		event.Details["turn_id"], event.Details["criteria"], event.Details["risks"] = scope.TurnID, len(in.Criteria), len(in.OutOfScope)
		uc.Audit.Result(ctx, event, err)
	}()
	switch {
	case len(in.Criteria) == 0 && len(in.OutOfScope) == 0 || len(in.Criteria) > maxAssessedCriteria:
		return "", invalidCoverage("criteria", fmt.Sprintf("Must have between 1 and %d criteria, unless there is only outOfScope", maxAssessedCriteria))
	case len(in.OutOfScope) > maxSuggestedRisks:
		return "", invalidCoverage("outOfScope", fmt.Sprintf("Must have at most %d", maxSuggestedRisks))
	}
	index, err := uc.Index.Project(ctx, scope.ProjectID)
	if err != nil {
		return "", err
	}
	entries, err := proposedEntries(in, r, index, scope.Hide.Strict())
	if err != nil {
		return "", err
	}
	risks, err := proposedRisks(in.OutOfScope, scope.Hide.Strict())
	if err != nil {
		return "", err
	}
	now := databaseNow()
	for i := range entries {
		entries[i].ProjectID, entries[i].ReviewID, entries[i].ProposedBy, entries[i].ProposedAt = scope.ProjectID, r.ID, scope.User, now
	}
	for i := range risks {
		risks[i].ProjectID, risks[i].ReviewID, risks[i].ProposedBy, risks[i].ProposedAt = scope.ProjectID, r.ID, scope.User, now
	}
	if err := uc.Repo.ProposeCoverage(ctx, entries, risks); err != nil {
		return "", err
	}
	return fmt.Sprintf("Recorded %d coverage proposals and %d risks. The user confirms coverage in User Acceptance.", len(entries), len(risks)), nil
}

func invalidCoverage(field, reason string) error {
	return &InvalidField{Code: InvalidCoverage, Field: field, Reason: reason}
}

// coverageText cleans text and hides secrets in it.
func coverageText(field, text string, hide redact.Strict) (string, error) {
	text = hide.String(strings.TrimSpace(cleanText(text)))
	if utf8.RuneCountInString(text) > maxCoverageText {
		return "", invalidCoverage(field, fmt.Sprintf("Must have at most %d characters", maxCoverageText))
	}
	return text, nil
}

// proposedEntries checks what the agent mapped against the agreement and the
// QA Assets.
func proposedEntries(in coverageInput, r AcceptanceReview, index *ProjectIndex, hide redact.Strict) ([]CoverageEntry, error) {
	agreed := scopeByID(r.Scope.Requirements)
	var entries []CoverageEntry
	seen := map[string]bool{}
	for n, raw := range in.Criteria {
		field := "criteria." + strconv.Itoa(n) + "."
		criteria := agreed[raw.RequirementID].Criteria
		i := slices.IndexFunc(criteria, func(c AcceptanceCriterion) bool { return c.ID == raw.CriterionID })
		assets := slices.Compact(slices.Sorted(slices.Values(raw.Assets)))
		switch {
		case i < 0 || !r.Confirmed():
			return nil, invalidCoverage(field+"criterionId", "Must be a criterion of the agreed scope")
		case seen[raw.CriterionID]:
			return nil, invalidCoverage(field+"criterionId", "Is assessed twice")
		case !slices.Contains(assessedCoverages, raw.Coverage):
			return nil, invalidCoverage(field+"coverage", "Must be covered, partial, missing or manual")
		case len(assets) > maxCoverageAssets:
			return nil, invalidCoverage(field+"assets", fmt.Sprintf("Must have at most %d files", maxCoverageAssets))
		case len(assets) == 0 && (raw.Coverage == CoverageCovered || raw.Coverage == CoveragePartial):
			return nil, invalidCoverage(field+"assets", "Name the Scenarios or Test Specs that cover it")
		case slices.ContainsFunc(assets, func(path string) bool { return !index.has(path) }):
			return nil, invalidCoverage(field+"assets", "Must be committed Scenarios or Test Specs")
		}
		seen[raw.CriterionID] = true
		note, err := coverageText(field+"note", raw.Note, hide)
		if err != nil {
			return nil, err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		entries = append(entries, CoverageEntry{ID: id.String(), RequirementID: raw.RequirementID, CriterionID: raw.CriterionID,
			WordingRevision: criteria[i].WordingRevision, Coverage: raw.Coverage, Assets: append([]string{}, assets...), Note: note})
	}
	return entries, nil
}

func proposedRisks(outOfScope []riskInput, hide redact.Strict) ([]AcceptanceRisk, error) {
	var risks []AcceptanceRisk
	for n, raw := range outOfScope {
		field := "outOfScope." + strconv.Itoa(n) + "."
		description, err := coverageText(field+"description", raw.Description, hide)
		if err != nil {
			return nil, err
		}
		if description == "" {
			return nil, invalidCoverage(field+"description", "Say what could be checked")
		}
		reason, err := coverageText(field+"reason", raw.Reason, hide)
		if err != nil {
			return nil, err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(risks, func(r AcceptanceRisk) bool { return r.Description == description }) {
			risks = append(risks, AcceptanceRisk{ID: id.String(), Description: description, Reason: reason})
		}
	}
	return risks, nil
}
