package biz

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// ForTurn is a TurnTools: it lets the agent read the report drafts of the
// review selected for the Chat Thread and suggest explanations for them. It can
// change no figure and publish nothing.
func (uc ReportUsecase) ForTurn(scope TurnScope) []AgentTool {
	reportID := textProperty("The id of the draft.")
	return append(uc.translationTools(scope), []AgentTool{{
		Name: "get_acceptance_report",
		Description: "Get a private Progress Report or Acceptance Report draft of the Acceptance Review selected for this chat, " +
			"with its official figures. Explain only what these figures and records show.",
		InputSchema: objectSchema(map[string]toolProperty{
			"reportId": textProperty("Empty for the draft with the latest effective date."),
		}),
		Run: readingTool(func(ctx context.Context, in struct {
			ReportID string `json:"reportId"`
		}) (string, error) {
			return reportAnswer(uc.reportForAgent(ctx, scope, in.ReportID))
		}),
	}, {
		Name: "suggest_report_explanations",
		Description: "Suggest explanations for a report draft, grounded in its recorded figures. The user decides what to copy into the report: " +
			"this changes no figure or text of it and publishes nothing.",
		InputSchema: objectSchema(map[string]toolProperty{
			"reportId": reportID, "summary": textProperty("What the figures mean."),
			"businessImpact": textProperty("How outstanding issues affect people."), "risks": textProperty("What could go wrong."),
			"nextActions": textProperty("What to do next."),
		}, "reportId"),
		Run: readingTool(func(ctx context.Context, in struct {
			ReportID       string `json:"reportId"`
			Summary        string `json:"summary"`
			BusinessImpact string `json:"businessImpact"`
			Risks          string `json:"risks"`
			NextActions    string `json:"nextActions"`
		}) (string, error) {
			return reportAnswer(uc.suggestForAgent(ctx, scope, in.ReportID,
				ReportCommentary{in.Summary, in.BusinessImpact, in.Risks, in.NextActions}))
		}),
	}}...)
}

var errNoReport = errors.New("no such report draft")

func reportAnswer(answer string, err error) (string, error) {
	if errors.Is(err, errNoReport) {
		return "", &ToolError{Message: "The selected review has no such report draft. Ask the user to prepare one in User Acceptance."}
	}
	return assistanceAnswer(answer, err)
}

// focusedReport returns a draft of the review selected for the turn.
func (uc ReportUsecase) focusedReport(ctx context.Context, scope TurnScope, id, permission string) (AcceptanceReport, error) {
	_, review, err := uc.Assistance.focusForTurn(ctx, scope, permission)
	if err != nil {
		return AcceptanceReport{}, err
	}
	if id == "" {
		latest, _, err := uc.Repo.AcceptanceReports(ctx, scope.ProjectID, review.ID, 0, 1)
		if err != nil {
			return AcceptanceReport{}, err
		}
		if len(latest) == 0 {
			return AcceptanceReport{}, errNoReport
		}
		id = latest[0].ID
	}
	r, err := uc.Repo.AcceptanceReport(ctx, scope.ProjectID, id)
	if errors.Is(err, NotFound) || err == nil && r.ReviewID != review.ID {
		return AcceptanceReport{}, errNoReport
	}
	return r, err
}

func (uc ReportUsecase) reportForAgent(ctx context.Context, scope TurnScope, id string) (string, error) {
	r, err := uc.focusedReport(ctx, scope, id, "user_acceptance:read")
	if err != nil {
		return "", err
	}
	figures, err := uc.Digest(r.Snapshot)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(struct {
		ID          string           `json:"id"`
		Language    ReportLanguage   `json:"language"`
		Type        ReportType       `json:"type"`
		Title       string           `json:"title"`
		EffectiveAt string           `json:"effectiveAt"`
		Commentary  ReportCommentary `json:"commentary"`
		Figures     json.RawMessage  `json:"figures"`
	}{r.ID, r.Language, r.Type, r.Title, r.EffectiveAt.Format(time.RFC3339), r.Commentary, figures})
	return scope.Hide.Strict().String(string(encoded)), err
}

func (uc ReportUsecase) suggestForAgent(ctx context.Context, scope TurnScope, id string, s ReportCommentary) (_ string, err error) {
	if id == "" {
		return "", invalidReport("reportId", "Is required")
	}
	r, err := uc.focusedReport(ctx, scope, id, "user_acceptance:create")
	if err != nil {
		return "", err
	}
	defer func() {
		event := projectEvent(AuditAcceptanceReportSuggest, TargetAcceptanceReport, scope.ProjectID, r.ID)
		event.Details["turn_id"] = scope.TurnID
		uc.Audit.Result(ctx, event, err)
	}()
	hide := scope.Hide.Strict()
	for _, text := range []*string{&s.Summary, &s.BusinessImpact, &s.Risks, &s.NextActions} {
		*text = hide.String(*text)
	}
	if s, err = cleanCommentary("suggestions", s); err != nil {
		return "", err
	}
	if err := uc.Repo.SuggestReportCommentary(ctx, scope.ProjectID, r.ID, s); err != nil {
		return "", err
	}
	return "Recorded the suggestions. The user decides what goes into the report.", nil
}
