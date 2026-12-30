package service

import (
	"context"
	"slices"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ReportService serves the report drafts of Acceptance Reviews.
type ReportService struct {
	v1.UnimplementedAcceptanceReportServiceServer
	Reports biz.ReportUsecase
}

func (s *ReportService) PrepareReport(ctx context.Context, in *v1.PrepareReportRequest) (*v1.AcceptanceReport, error) {
	r, err := s.Reports.Prepare(ctx, biz.PrepareReport{ProjectID: in.ProjectId, ReviewID: in.Id, Type: biz.ReportType(in.Type),
		Template: biz.ReportTemplate(in.Template), At: in.At, SinceID: in.SinceReportId, Title: in.Title,
		Language: biz.ReportLanguage(in.Language), By: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	return reportView(r, r.Template, r.Language)
}

func (s *ReportService) ListReports(ctx context.Context, in *v1.ListReportsRequest) (*v1.ListReportsResponse, error) {
	limit := int(in.GetLimit())
	if limit == 0 {
		limit = 20
	}
	reports, total, err := s.Reports.Reports(ctx, in.ProjectId, in.ReviewId, offset(in), limit)
	if err != nil {
		return nil, err
	}
	out := &v1.ListReportsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, r := range reports {
		out.Items = append(out.Items, reportHeader(r))
	}
	return out, nil
}

func (s *ReportService) GetReport(ctx context.Context, in *v1.GetReportRequest) (*v1.AcceptanceReport, error) {
	r, err := s.Reports.Report(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	template := r.Template
	if in.Template != "" {
		template = biz.ReportTemplate(in.Template)
	}
	language := r.Language
	if in.Language != "" {
		language = biz.ReportLanguage(in.Language)
	}
	return reportView(r, template, language)
}

func (s *ReportService) UpdateReport(ctx context.Context, in *v1.UpdateReportRequest) (*v1.AcceptanceReport, error) {
	patch := biz.ReportPatch{Version: int(in.Version), Title: in.Title, By: Current(ctx).Profile.Ref()}
	if in.Language != nil {
		patch.Language = new(biz.ReportLanguage(*in.Language))
	}
	if t := in.Translations; t != nil {
		patch.Translations = &biz.TranslationPatch{Language: biz.ReportLanguage(t.Language), ReviewedIDs: t.ReviewedIds}
		for _, e := range t.Edits {
			patch.Translations.Edits = append(patch.Translations.Edits, biz.TranslationEdit{ID: e.Id, Text: e.Text})
		}
	}
	if in.Template != nil {
		patch.Template = new(biz.ReportTemplate(*in.Template))
	}
	if c := in.Commentary; c != nil {
		patch.Commentary = &biz.ReportCommentary{Summary: c.Summary, BusinessImpact: c.BusinessImpact, Risks: c.Risks,
			NextActions: c.NextActions}
	}
	if in.Evidence != nil {
		patch.EvidenceIDs = &in.Evidence.Ids
	}
	if in.Media != nil {
		patch.Media = new(mediaSelection(in.Media))
	}
	patch.ReviewedMediaIDs = in.ReviewedMediaIds
	r, err := s.Reports.Update(ctx, in.ProjectId, in.Id, patch)
	if err != nil {
		return nil, err
	}
	return reportView(r, r.Template, r.Language)
}

func commentaryView(c biz.ReportCommentary) *v1.ReportCommentary {
	return &v1.ReportCommentary{Summary: c.Summary, BusinessImpact: c.BusinessImpact, Risks: c.Risks, NextActions: c.NextActions}
}

// reportHeader is r without its figures.
func reportHeader(r biz.AcceptanceReport) *v1.AcceptanceReport {
	var scheduledFor *timestamppb.Timestamp
	if !r.ScheduledFor.IsZero() {
		scheduledFor = timestamppb.New(r.ScheduledFor)
	}
	return &v1.AcceptanceReport{ScheduleId: r.ScheduleID, ScheduledFor: scheduledFor, Id: r.ID, ReviewId: r.ReviewID, Type: string(r.Type), Template: string(r.Template),
		Title: r.Title, Commentary: commentaryView(r.Commentary), Suggestions: commentaryView(r.Suggestions),
		EvidenceIds: r.EvidenceIDs, Media: reportMediaViews(r.Media), Version: int32(r.Version), PreviousReportId: r.PreviousID,
		Language: string(r.Language), EffectiveAt: timestamppb.New(r.EffectiveAt), CreatedBy: userRef(r.CreatedBy),
		CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt)}
}

// reportView is r as the audience of template reads it in language, with the
// evidence that an editor can choose from.
func reportView(r biz.AcceptanceReport, template biz.ReportTemplate, language biz.ReportLanguage) (*v1.AcceptanceReport, error) {
	snapshot, err := decodeSnapshot(r.Snapshot)
	if err != nil {
		return nil, err
	}
	out := reportHeader(r)
	out.Template, out.EvidenceCandidates, out.Content = string(template), snapshot.EvidenceCandidates, snapshot.Content
	for _, e := range snapshot.EvidenceCandidates {
		if slices.Contains(r.EvidenceIDs, e.Id) {
			out.Content.Evidence = append(out.Content.Evidence, proto.CloneOf(e))
		}
	}
	out.OmittedSections = applyTemplate(out.Content, template)
	localizeReport(out, r, language)
	return out, nil
}

// applyTemplate removes the detail that the audience of template is not shown
// and names it. It touches no count or percentage.
func applyTemplate(c *v1.ReportContent, template biz.ReportTemplate) []string {
	switch template {
	case biz.DetailedVerification:
		return nil
	case biz.BusinessAcceptance:
		for _, q := range c.Requirements {
			q.Criteria = nil
		}
		return []string{"criteria"}
	default:
		c.OriginalScope, c.Requirements, c.Areas, c.Evidence = nil, nil, nil, nil
		return []string{"original_scope", "requirements", "criteria", "areas", "evidence"}
	}
}

func decodeSnapshot(stored []byte) (*v1.ReportSnapshot, error) {
	out := &v1.ReportSnapshot{}
	// A later version of the API may have dropped a field that was stored.
	return out, protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(stored, out)
}

// DigestReportSnapshot is biz.ReportUsecase.Digest.
func DigestReportSnapshot(stored []byte) ([]byte, error) {
	snapshot, err := decodeSnapshot(stored)
	if err != nil {
		return nil, err
	}
	applyTemplate(snapshot.Content, biz.ExecutiveSummary)
	return protojson.Marshal(snapshot.Content)
}

// EncodeReportSnapshot is biz.ReportUsecase.Encode.
func EncodeReportSnapshot(c biz.ReportContent, evidence []biz.ReportEvidence) ([]byte, error) {
	content := &v1.ReportContent{ReviewName: c.Delivery.Name, ReleaseVersion: c.Delivery.ReleaseVersion, Phase: c.Delivery.Phase,
		DeliverySequence: c.Delivery.Sequence, DeliveryOrder: int32(c.Delivery.Order),
		AgreementRevision: int32(c.AgreementRevision), EffectiveAt: timestamppb.New(c.EffectiveAt),
		OriginalTotal: int32(len(c.Original.Requirements)), OriginalScope: requirementRefViews(c.Original.Requirements),
		OriginalExclusions: exclusionTexts(c.Original.Exclusions), Exclusions: exclusionTexts(c.Exclusions),
		Overall: measuresView(c.Overall), Areas: areaViews(c.Areas), Priorities: priorityViews(c.Priorities),
		Readiness: readinessView(c.Readiness), Regressions: regressionSummaryView(c.Regressions),
		Decision: &v1.ReportDecision{Status: string(c.Decision)},
		Stability: &v1.ReportStability{Outstanding: requirementRefViews(c.Stability.Outstanding),
			Restored: requirementRefViews(c.Stability.Restored), Recurring: requirementRefViews(c.Stability.Recurring),
			AffectedEssential: requirementRefViews(c.Stability.AffectedEssential)},
		CurrentPosition: positionView(c.Position)}
	if !c.CompletedAt.IsZero() {
		content.CompletedAt = timestamppb.New(c.CompletedAt)
	}
	for _, q := range c.Requirements {
		item := &v1.ReportRequirement{RequirementId: q.RequirementID, Reference: q.Reference, Title: q.Title,
			Description: q.Description, Priority: string(q.Priority), BusinessAreaId: q.AreaID, BusinessAreaName: q.AreaName,
			DeliveryStatus: string(q.DeliveryStatus), Outcome: string(q.Outcome)}
		for _, criterion := range q.Criteria {
			item.Criteria = append(item.Criteria, &v1.ReportCriterion{CriterionId: criterion.ID, Text: criterion.Text,
				Mandatory: criterion.Mandatory, State: string(criterion.State)})
		}
		content.Requirements = append(content.Requirements, item)
	}
	if r := c.Recommendation; r != nil {
		content.Recommendation = recommendationView(*r)
		content.Recommendation.RecordedBy = nil
	}
	for _, d := range c.Decisions {
		entry := &v1.ReportDecisionEntry{DecisionMaker: d.DecisionMaker,
			Responsibility: string(d.Responsibility), BusinessAreaName: d.AreaName, Outcome: string(d.Outcome),
			DecidedOn: d.DecidedOn.Format(time.DateOnly)}
		if later, ok := c.Superseded[d.ID]; ok {
			entry.SupersededBy = &v1.ReportSupersession{ReviewName: later.ReviewName, DecisionMaker: later.Decision.DecisionMaker,
				Outcome: string(later.Decision.Outcome), DecidedOn: later.Decision.DecidedOn.Format(time.DateOnly),
				Reason: later.Decision.Reason}
		}
		content.Decision.Decisions = append(content.Decision.Decisions, entry)
	}
	for _, commitment := range c.Commitments {
		content.Commitments = append(content.Commitments, commitmentView(commitment))
	}
	// Scope movements and problems are shown as in the trend of a review.
	current := movementView(biz.Movement{ScopeChanges: c.ScopeChanges, Problems: c.Problems})
	content.ScopeChanges, content.Problems = current.ScopeChanges, current.Problems
	if c.Changes != nil {
		content.Changes = &v1.ReportChanges{Since: timestamppb.New(c.Changes.Since), Movement: movementView(c.Changes.Movement)}
	}
	snapshot := &v1.ReportSnapshot{Content: content}
	for _, e := range evidence {
		snapshot.EvidenceCandidates = append(snapshot.EvidenceCandidates, &v1.ReportEvidence{Id: e.ID,
			RequirementId: e.RequirementID, Reference: e.Reference, Title: e.Title, CriterionText: e.CriterionText,
			Result: string(e.Result), ObservedOn: e.ObservedOn.Format(time.DateOnly), Observation: e.Observation})
	}
	return protojson.Marshal(snapshot)
}

func positionView(p biz.ReportPosition) *v1.ReportPosition {
	out := &v1.ReportPosition{ReviewNames: p.ReviewNames}
	if p.Measures != nil {
		out.Measures = measuresView(*p.Measures)
	}
	if p.Readiness != nil {
		out.Readiness = readinessView(*p.Readiness)
	}
	for _, c := range p.Conflicts {
		out.Conflicts = append(out.Conflicts, &v1.ReportConflict{RequirementId: c.RequirementID, Reference: c.Reference,
			Title: c.Title, ReviewNames: c.ReviewNames})
	}
	return out
}

func exclusionTexts(exclusions []biz.ScopeExclusion) []string {
	var texts []string
	for _, e := range exclusions {
		text := e.Description
		if e.Reference != "" {
			text = e.Reference + " " + text
		}
		if !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	}
	return texts
}
