package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"edgerunner/internal/redact"
)

// ForTurn is a TurnTools: it makes propose_acceptance_requirements, which
// records suggestions that wait for the review of the user who sent the prompt.
// That user needs user_acceptance:create.
func (uc AcceptanceImportUsecase) ForTurn(scope TurnScope) []AgentTool {
	criterion := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"text", "mandatory"},
		"properties": map[string]toolProperty{
			"text":      textProperty("An observable condition. Plain text."),
			"mandatory": {"type": "boolean", "description": "Whether the requirement cannot be met without it."},
		},
	}
	item := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"kind", "basis"},
		"properties": map[string]toolProperty{
			"kind":  {"type": "string", "enum": []SuggestionKind{SuggestRequirement, SuggestExclusion}},
			"basis": {"type": "string", "enum": []SuggestionBasis{BasisDocumented, BasisInferred}, "description": "documented when the supplied material states it, inferred when you derived it from how the product behaves."},
			"source": textProperty("Where it comes from: the file and its section, page or row, or for an inferred one the code or screen you saw. " +
				"Leave it out rather than guess."),
			"businessArea": textProperty("The part of the business it belongs to."),
			"reference":    textProperty("The identifier that the material gives it. Never make one up."),
			"title":        textProperty("The outcome the business needs, in one line. Required for a requirement."),
			"description":  textProperty("More about it. Required for an exclusion: what is left out."),
			"priority":     {"type": "string", "enum": businessPriorities},
			"criteria":     {"type": "array", "maxItems": maxCriteria, "items": criterion},
		},
	}
	return []AgentTool{{
		Name: "propose_acceptance_requirements",
		Description: "Propose Business Requirements and exclusions for User Acceptance from documents and spreadsheets, for example when asked to prepare an acceptance review. " +
			"The user who sent the prompt reviews, edits and selects them; proposing adds nothing to the library or a review, approves no scope and records no results. " +
			"Keep what the material documents apart from what you infer, and leave out what it does not say.",
		InputSchema: objectSchema(map[string]toolProperty{
			"suggestions": {"type": "array", "minItems": 1, "maxItems": maxImportSuggestions, "items": item},
		}, "suggestions"),
		Run: readingTool(func(ctx context.Context, in proposalInput) (string, error) {
			return uc.proposeForAgent(ctx, scope, in)
		}),
	}}
}

type proposalInput struct {
	Suggestions []suggestionInput `json:"suggestions"`
}

type suggestionInput struct {
	Kind         SuggestionKind   `json:"kind"`
	Basis        SuggestionBasis  `json:"basis"`
	Source       string           `json:"source"`
	BusinessArea string           `json:"businessArea"`
	Reference    string           `json:"reference"`
	Title        string           `json:"title"`
	Description  string           `json:"description"`
	Priority     BusinessPriority `json:"priority"`
	Criteria     []struct {
		Text      string `json:"text"`
		Mandatory bool   `json:"mandatory"`
	} `json:"criteria"`
}

// proposeForAgent records the suggestions and answers the agent.
func (uc AcceptanceImportUsecase) proposeForAgent(ctx context.Context, scope TurnScope, in proposalInput) (string, error) {
	i, err := uc.propose(ctx, scope, in)
	switch {
	case errors.Is(err, Forbidden):
		return "", &ToolError{Message: "The user who sent the prompt may not prepare Acceptance Reviews."}
	case errors.Is(err, NotFound):
		return "", &ToolError{Message: "The Chat Thread no longer exists."}
	case errors.Is(err, AcceptanceImportFull):
		return "", &ToolError{Message: fmt.Sprintf("suggestions: this turn can propose %d in all. Describe the others in your answer.", maxImportSuggestions)}
	case err != nil:
		return "", err
	}
	return fmt.Sprintf("Recorded %d suggestions. The user reviews them in User Acceptance.", len(i.Suggestions)), nil
}

// propose returns Forbidden when the user of the turn lacks the permission,
// NotFound when the turn is gone, AcceptanceImportFull, or an *InvalidField.
func (uc AcceptanceImportUsecase) propose(ctx context.Context, scope TurnScope, in proposalInput) (i AcceptanceImport, err error) {
	i = AcceptanceImport{ProjectID: scope.ProjectID, CreatedBy: scope.User.ID, ChatThreadID: scope.ThreadID, ChatTurnID: scope.TurnID, Version: 1}
	defer func() {
		event := projectEvent(AuditAcceptanceImportPropose, TargetAcceptanceImport, i.ProjectID, i.ID)
		event.Details["turn_id"], event.Details["suggestions"] = i.ChatTurnID, len(i.Suggestions)
		uc.Audit.Result(ctx, event, err)
	}()
	user, err := ProjectProfile(ctx, uc.Repo, scope.ProjectID, scope.User.ID)
	if errors.Is(err, NotFound) || err == nil && !user.May("user_acceptance:create") {
		return i, Forbidden
	}
	if err != nil {
		return i, err
	}
	if len(in.Suggestions) == 0 || len(in.Suggestions) > maxImportSuggestions {
		return i, invalidImport("suggestions", fmt.Sprintf("Must have between 1 and %d suggestions", maxImportSuggestions))
	}
	hide := scope.Hide.Strict()
	for n, raw := range in.Suggestions {
		s, err := cleanSuggestion(raw, hide)
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return i, invalidImport("suggestions."+strconv.Itoa(n)+"."+invalid.Field, invalid.Reason)
		}
		if err != nil {
			return i, err
		}
		i.Suggestions = append(i.Suggestions, s)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return i, err
	}
	i.ID, i.CreatedAt = id.String(), databaseNow()
	i.UpdatedAt = i.CreatedAt
	stored, err := uc.Repo.ProposeSuggestions(ctx, i, maxImportSuggestions)
	if err == nil && !stored {
		err = AcceptanceImportFull
	}
	return i, err
}

// cleanSuggestion turns what the agent sent into a pending suggestion. Fields
// may be missing: the user sees which.
func cleanSuggestion(in suggestionInput, hide redact.Strict) (AcceptanceSuggestion, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceSuggestion{}, err
	}
	line := func(text string) string { return hide.String(singleLine(text)) }
	block := func(text string) string { return hide.String(strings.TrimSpace(cleanText(text))) }
	s := AcceptanceSuggestion{ID: id.String(), Kind: in.Kind, Basis: in.Basis, Status: SuggestionPending, Priority: in.Priority,
		Source: line(in.Source), AreaName: line(in.BusinessArea), Reference: line(in.Reference), Title: line(in.Title), Description: block(in.Description)}
	switch {
	case s.Kind != SuggestRequirement && s.Kind != SuggestExclusion:
		return s, invalidImport("kind", "Must be requirement or exclusion")
	case s.Basis != BasisDocumented && s.Basis != BasisInferred:
		return s, invalidImport("basis", "Must be documented or inferred")
	case s.Priority != "" && !slices.Contains(businessPriorities, s.Priority):
		return s, invalidImport("priority", "Must be essential, important or desirable")
	case s.Kind == SuggestRequirement && s.Title == "":
		return s, invalidImport("title", "A requirement needs a title")
	case s.Kind == SuggestExclusion && s.Description == "":
		return s, invalidImport("description", "An exclusion needs a description")
	case len(in.Criteria) > maxCriteria:
		return s, invalidImport("criteria", fmt.Sprintf("Must have at most %d criteria", maxCriteria))
	}
	maxDescription := maxRequirementDescription
	if s.Kind == SuggestExclusion {
		maxDescription = maxExclusionDescription
	}
	for _, text := range []struct {
		field, value string
		limit        int
	}{
		{"source", s.Source, maxSuggestionSource}, {"businessArea", s.AreaName, maxAreaName}, {"reference", s.Reference, maxRequirementReference},
		{"title", s.Title, maxRequirementTitle}, {"description", s.Description, maxDescription},
	} {
		if utf8.RuneCountInString(text.value) > text.limit {
			return s, invalidImport(text.field, fmt.Sprintf("Must have at most %d characters", text.limit))
		}
	}
	for n, c := range in.Criteria {
		text := block(c.Text)
		if text == "" || utf8.RuneCountInString(text) > maxCriterionText {
			return s, invalidImport("criteria."+strconv.Itoa(n)+".text", fmt.Sprintf("Must have between 1 and %d visible characters", maxCriterionText))
		}
		s.Criteria = append(s.Criteria, AcceptanceCriterion{Text: text, Mandatory: c.Mandatory})
	}
	return s, nil
}
