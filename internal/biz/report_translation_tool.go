package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// maxAgentTexts bounds what one call of get_report_texts returns.
const maxAgentTexts = 100

// translationTools let the agent translate the business texts of a draft. What
// it writes is a machine translation, which only a user can approve.
func (uc ReportUsecase) translationTools(scope TurnScope) []AgentTool {
	reportID := textProperty("The id of the draft.")
	language := toolProperty{"type": "string", "enum": []string{string(ReportEnglish), string(ReportIndonesian)},
		"description": "The language to translate into."}
	return []AgentTool{{
		Name: "get_report_texts",
		Description: "Get the business texts of a report draft that have no translation the user has settled, " +
			"those without any translation first.",
		InputSchema: objectSchema(map[string]toolProperty{"reportId": reportID, "language": language}, "reportId", "language"),
		Run: readingTool(func(ctx context.Context, in struct {
			ReportID string         `json:"reportId"`
			Language ReportLanguage `json:"language"`
		}) (string, error) {
			return reportAnswer(uc.textsForAgent(ctx, scope, in.ReportID, in.Language))
		}),
	}, {
		Name: "suggest_report_translations",
		Description: "Translate business texts of a report draft. Keep references, numbers and the meaning of decisions. " +
			"The user must review each translation before the report can be published; reviewed and hand-written ones are not replaced.",
		InputSchema: objectSchema(map[string]toolProperty{
			"reportId": reportID, "language": language,
			"translations": {"type": "array", "items": objectSchema(map[string]toolProperty{
				"id": textProperty("From get_report_texts."), "text": textProperty("The translation."),
			}, "id", "text")},
		}, "reportId", "language", "translations"),
		Run: readingTool(func(ctx context.Context, in struct {
			ReportID     string         `json:"reportId"`
			Language     ReportLanguage `json:"language"`
			Translations []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"translations"`
		}) (string, error) {
			edits := make([]TranslationEdit, len(in.Translations))
			for i, t := range in.Translations {
				edits[i] = TranslationEdit{t.ID, t.Text}
			}
			return reportAnswer(uc.translateForAgent(ctx, scope, in.ReportID, TranslationPatch{Language: in.Language, Edits: edits}))
		}),
	}}
}

// agentReport returns a draft that the agent is to translate into language.
func (uc ReportUsecase) agentReport(ctx context.Context, scope TurnScope, id, permission string, language ReportLanguage) (AcceptanceReport, error) {
	if id == "" {
		return AcceptanceReport{}, invalidReport("reportId", "Is required")
	}
	if language != ReportEnglish && language != ReportIndonesian {
		return AcceptanceReport{}, invalidReport("language", "Must be en or id")
	}
	return uc.focusedReport(ctx, scope, id, permission)
}

// settled reports whether the agent has to leave a translation alone.
func settled(t ReportTranslation) bool { return !t.ReviewRequired() }

func (uc ReportUsecase) textsForAgent(ctx context.Context, scope TurnScope, id string, language ReportLanguage) (string, error) {
	r, err := uc.agentReport(ctx, scope, id, "user_acceptance:read", language)
	if err != nil {
		return "", err
	}
	sources, ids, err := uc.sources(r)
	if err != nil {
		return "", err
	}
	type text struct {
		ID          string `json:"id"`
		Source      string `json:"source"`
		Translation string `json:"translation,omitempty"`
	}
	var untranslated, unreviewed []text
	for _, id := range ids {
		switch t, ok := r.Translation(language, sources[id]); {
		case !ok:
			untranslated = append(untranslated, text{ID: id, Source: sources[id]})
		case !settled(t):
			unreviewed = append(unreviewed, text{id, t.Source, t.Text})
		}
	}
	texts := slices.Concat(untranslated, unreviewed)
	shown := texts[:min(len(texts), maxAgentTexts)]
	encoded, err := json.Marshal(struct {
		Texts     []text `json:"texts"`
		Remaining int    `json:"remaining"`
	}{shown, len(texts) - len(shown)})
	return scope.Hide.Strict().String(string(encoded)), err
}

func (uc ReportUsecase) translateForAgent(ctx context.Context, scope TurnScope, id string, patch TranslationPatch) (_ string, err error) {
	r, err := uc.agentReport(ctx, scope, id, "user_acceptance:create", patch.Language)
	if err != nil {
		return "", err
	}
	defer func() {
		event := projectEvent(AuditAcceptanceReportSuggest, TargetAcceptanceReport, scope.ProjectID, r.ID)
		event.Details["turn_id"] = scope.TurnID
		uc.Audit.Result(ctx, event, err)
	}()
	sources, _, err := uc.sources(r)
	if err != nil {
		return "", err
	}
	hide := scope.Hide.Strict()
	kept, changed := 0, false
	for _, e := range patch.Edits {
		source, ok := sources[e.ID]
		if !ok {
			return "", invalidReport("translations.id", "Must be a text of the report")
		}
		text, err := cleanTranslation(hide.String(e.Text))
		if err != nil {
			return "", err
		}
		if t, ok := r.Translation(patch.Language, source); ok && settled(t) || text == "" {
			kept++
			continue
		}
		changed = r.translate(patch.Language, source, text, MachineTranslation) || changed
	}
	if changed {
		r.UpdatedAt = databaseNow()
		ok, err := uc.Repo.UpdateAcceptanceReport(ctx, r)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", &ToolError{Message: "The draft changed meanwhile. Get its texts and translate them again."}
		}
	}
	return fmt.Sprintf("Recorded the translations for review; left %d as they were.", kept), nil
}
