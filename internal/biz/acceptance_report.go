package biz

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a report's texts, in characters. acceptance_report.proto repeats
// them.
const (
	maxReportTitle      = 250
	maxReportCommentary = 4000
)

// ReportType is what a report gives an account of.
type ReportType string

const (
	ProgressReport    ReportType = "progress"
	AcceptanceAccount ReportType = "acceptance"
)

// ReportTemplate is the audience of a report. It only chooses how much detail
// is shown.
type ReportTemplate string

const (
	ExecutiveSummary     ReportTemplate = "executive_summary"
	BusinessAcceptance   ReportTemplate = "business_acceptance"
	DetailedVerification ReportTemplate = "detailed_verification"
)

// AcceptanceReport is a private draft of a report on an Acceptance Review.
type AcceptanceReport struct {
	ID, ProjectID, ReviewID string
	Type                    ReportType
	Template                ReportTemplate
	Title                   string
	// Commentary is QA's; Suggestions are the agent's and part of no report
	// until QA copies them into Commentary.
	Commentary, Suggestions ReportCommentary
	// EvidenceIDs are the attempts shown, out of CandidateIDs.
	EvidenceIDs, CandidateIDs []string
	// Snapshot is the official figures as ReportUsecase.Encode gave them. It
	// never changes.
	Snapshot []byte
	// Language is the one the report is read in. Translations hold the
	// business texts in other words, for any language.
	Language     ReportLanguage
	Translations []ReportTranslation
	// Media is what is selected of the screenshots and recordings of
	// EvidenceIDs.
	Media []ReportMedia
	// PreviousID is the report that changes are counted from, or empty.
	PreviousID  string
	EffectiveAt time.Time
	// ScheduleID and ScheduledFor name the report schedule and due time of a
	// scheduled draft. Both are zero otherwise, and ScheduleID also after the
	// schedule was deleted.
	ScheduleID   string
	ScheduledFor time.Time
	// Version counts the edits.
	Version              int
	CreatedBy            UserRef
	CreatedAt, UpdatedAt time.Time
}

// ReportCommentary is the editable text of a report.
type ReportCommentary struct {
	Summary        string `json:"summary,omitempty"`
	BusinessImpact string `json:"businessImpact,omitempty"`
	Risks          string `json:"risks,omitempty"`
	NextActions    string `json:"nextActions,omitempty"`
}

// ReportContent is what the records say for a report at EffectiveAt. It holds
// nothing private to the team: no files, Test Runs, findings or internal users.
type ReportContent struct {
	Delivery          Delivery
	AgreementRevision int
	EffectiveAt       time.Time
	// CompletedAt is zero when the review was not completed by EffectiveAt.
	CompletedAt time.Time
	// Original is the scope first agreed, Requirements and Exclusions the
	// current one.
	Original     AcceptanceScope
	Requirements []RequirementAssessment
	Exclusions   []ScopeExclusion
	ScopeChanges []ScopeMovement
	Overall      Measures
	Areas        []AreaProgress
	Priorities   []PriorityProgress
	Readiness    Readiness
	// Recommendation is nil for none.
	Recommendation *ReadinessRecommendation
	Problems       []OpenProblem
	Regressions    RegressionSummary
	// Stability names the requirements of Regressions.
	Stability ReportStability
	// Decision is empty while nothing is assigned or decided.
	Decision    DecisionOutcome
	Decisions   []AcceptanceDecision
	Commitments []AcceptanceCommitment
	// Superseded has, by the ID of a decision in Decisions, the one that a
	// Follow-up Review superseded it with.
	Superseded map[string]Supersession
	Position   ReportPosition
	// Changes is nil without a previous report.
	Changes *ReportChanges
}

// ReportStability is a RegressionSummary by requirement instead of by ID.
type ReportStability struct {
	Outstanding, Restored, Recurring, AffectedEssential []ScopeRequirement
}

// Supersession is a later decision on a Follow-up Review.
type Supersession struct {
	ReviewName string
	Decision   AcceptanceDecision
}

// ReportPosition is where the requirements of a report stand by the latest
// delivery of each, which can differ from what was accepted.
type ReportPosition struct {
	ReviewNames []string
	// Measures and Readiness are nil while there are Conflicts.
	Measures  *Measures
	Readiness *Readiness
	Conflicts []ReportConflict
}

// ReportConflict is a requirement that parallel reviews of the latest Delivery
// Order both have, so that neither position applies.
type ReportConflict struct {
	RequirementID, Reference, Title string
	ReviewNames                     []string
}

// ReportChanges is what moved since the previous report.
type ReportChanges struct {
	Since    time.Time
	Movement Movement
}

// ReportEvidence is a confirmed result that a report can show.
type ReportEvidence struct {
	ID, RequirementID, Reference, Title, CriterionText string
	Result                                             VerificationResult
	ObservedOn                                         time.Time
	Observation                                        string
}

// AcceptanceReportRepo stores report drafts. What belongs to another Project is
// NotFound.
type AcceptanceReportRepo interface {
	// InsertAcceptanceReport returns ReportOccurrencePrepared when the schedule
	// has a draft for that due time, and NotFound for a scheduled draft whose
	// schedule no longer has it pending.
	InsertAcceptanceReport(ctx context.Context, r AcceptanceReport) error
	AcceptanceReport(ctx context.Context, projectID, id string) (AcceptanceReport, error)
	// AcceptanceReports returns a page of the reports of a Project, or of one
	// review, without their Snapshot, the latest EffectiveAt first, with the
	// number of all.
	AcceptanceReports(ctx context.Context, projectID, reviewID string, offset, limit int) ([]AcceptanceReport, int, error)
	// PrecedingReport returns the report behind the latest issued edition of a
	// review, or else its draft of kind with the latest EffectiveAt, both with
	// an EffectiveAt before before; or NotFound.
	PrecedingReport(ctx context.Context, projectID, reviewID string, kind ReportType, before time.Time) (AcceptanceReport, error)
	// UpdateAcceptanceReport stores the title, template, commentary, evidence
	// selection, media, language and translations of r as the version after r.Version. ok is false, and nothing
	// stored, when that is not the current one.
	UpdateAcceptanceReport(ctx context.Context, r AcceptanceReport) (ok bool, err error)
	SuggestReportCommentary(ctx context.Context, projectID, id string, s ReportCommentary) error
	ReportEditionRepo
}

// ReportUsecase prepares and edits report drafts and issues their editions. It
// publishes nothing.
type ReportUsecase struct {
	Repo      AcceptanceReportRepo
	Progress  ProgressUsecase
	Decisions DecisionUsecase
	// Encode turns the records of a report into its Snapshot.
	Encode func(ReportContent, []ReportEvidence) ([]byte, error)
	// Digest is the Snapshot without its per-requirement detail, as JSON.
	Digest func(snapshot []byte) ([]byte, error)
	// Texts lists the business texts of a report that can be translated: its
	// title, commentary and the Snapshot with all its evidence.
	Texts func(AcceptanceReport) ([]string, error)
	// Recipient renders a draft as a recipient would read it.
	Recipient func(AcceptanceReport) (RecipientView, error)
	// Records and Artifacts hold the media of the evidence.
	Records   ReportRecords
	Artifacts *ArtifactStore
	// Text finds secrets and personal data before an edition is issued.
	Text PublicationTextChecker
	// Assistance gives the agent tools the review selected for a chat.
	Assistance AcceptanceAssistanceUsecase
	Audit      *Auditor
}

// PrepareReport asks for a new draft.
type PrepareReport struct {
	ProjectID, ReviewID string
	Type                ReportType
	// Template is empty for the usual one of the Type.
	Template ReportTemplate
	// At is an RFC 3339 time; empty for now.
	At string
	// SinceID names the report to count changes from; empty for the preceding
	// one.
	SinceID string
	// Title is empty for one made from the review's name.
	Title string
	// Language is empty for English.
	Language ReportLanguage
	By       UserRef
	// Occurrence is nil for a report that a user asked for.
	Occurrence *ReportOccurrence
}

// ReportOccurrence is the due time of a report schedule that a draft is for.
type ReportOccurrence struct {
	// ReportID is the ID of the draft.
	ReportID, ScheduleID string
	DueAt                time.Time
}

// Prepare drafts a report from what was recorded until its effective date.
func (uc ReportUsecase) Prepare(ctx context.Context, in PrepareReport) (_ AcceptanceReport, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return AcceptanceReport{}, err
	}
	if in.Occurrence != nil {
		if id, err = uuid.Parse(in.Occurrence.ReportID); err != nil {
			return AcceptanceReport{}, err
		}
	}
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReportPrepare, TargetAcceptanceReport, in.ProjectID, id.String()), err)
	}()
	now := databaseNow()
	at, err := timeOr("at", in.At, now)
	if err != nil {
		return AcceptanceReport{}, invalidReport("at", "Must be a time as RFC 3339")
	}
	// The database keeps microseconds.
	at = at.UTC().Truncate(time.Microsecond)
	if at.After(now) {
		return AcceptanceReport{}, invalidReport("at", "Must not be in the future")
	}
	review, err := uc.Progress.Reviews.AcceptanceReview(ctx, in.ProjectID, in.ReviewID)
	if err != nil {
		return AcceptanceReport{}, err
	}
	if !review.Confirmed() {
		return AcceptanceReport{}, AcceptanceReviewNotConfirmed
	}
	previous, err := uc.previous(ctx, in, at)
	if err != nil {
		return AcceptanceReport{}, err
	}
	content, evidence, err := uc.content(ctx, review, at, previous)
	if err != nil {
		return AcceptanceReport{}, err
	}

	r := AcceptanceReport{ID: id.String(), ProjectID: in.ProjectID, ReviewID: review.ID, Type: in.Type, Template: in.Template,
		Title: singleLine(in.Title), EvidenceIDs: []string{}, CandidateIDs: []string{}, Media: []ReportMedia{}, EffectiveAt: at, Version: 1,
		Language: in.Language, Translations: []ReportTranslation{},
		CreatedBy: in.By, CreatedAt: now, UpdatedAt: now}
	if previous != nil {
		r.PreviousID = previous.ID
	}
	if o := in.Occurrence; o != nil {
		r.ScheduleID, r.ScheduledFor = o.ScheduleID, o.DueAt
	}
	if r.Language == "" {
		r.Language = ReportEnglish
	}
	if r.Template == "" {
		r.Template = ExecutiveSummary
		if r.Type == AcceptanceAccount {
			r.Template = BusinessAcceptance
		}
	}
	if r.Title == "" {
		r.Title = DefaultReportTitle(review.Name, r.Type, r.Language)
	}
	for _, e := range evidence {
		r.CandidateIDs = append(r.CandidateIDs, e.ID)
	}
	if r.Snapshot, err = uc.Encode(content, evidence); err != nil {
		return AcceptanceReport{}, err
	}
	if err := uc.Repo.InsertAcceptanceReport(ctx, r); err != nil {
		return AcceptanceReport{}, err
	}
	return r, nil
}

// DefaultReportTitle is the title of a draft that was given none.
func DefaultReportTitle(reviewName string, kind ReportType, language ReportLanguage) string {
	return reviewName + " — " + reportKinds[language][kind]
}

// IsDefaultReportTitle reports whether title is the DefaultReportTitle in any
// language, so that it can be shown in the language viewed.
func IsDefaultReportTitle(title, reviewName string, kind ReportType) bool {
	for language := range reportKinds {
		if title == DefaultReportTitle(reviewName, kind, language) {
			return true
		}
	}
	return false
}

// reportKinds name the report types in the default title.
var reportKinds = map[ReportLanguage]map[ReportType]string{
	ReportEnglish:    {ProgressReport: "Progress Report", AcceptanceAccount: "Acceptance Report"},
	ReportIndonesian: {ProgressReport: "Laporan Kemajuan", AcceptanceAccount: "Laporan Penerimaan Pengguna"},
}

// previous returns the report that a draft for at counts its changes from, or
// nil.
func (uc ReportUsecase) previous(ctx context.Context, in PrepareReport, at time.Time) (*AcceptanceReport, error) {
	if in.SinceID == "" {
		r, err := uc.Repo.PrecedingReport(ctx, in.ProjectID, in.ReviewID, in.Type, at)
		if errors.Is(err, NotFound) {
			return nil, nil
		}
		return &r, err
	}
	invalid := invalidReport("sinceReportId", "Must be a report of this review with an earlier effective date")
	if uuid.Validate(in.SinceID) != nil {
		return nil, invalid
	}
	r, err := uc.Repo.AcceptanceReport(ctx, in.ProjectID, in.SinceID)
	if errors.Is(err, NotFound) || err == nil && (r.ReviewID != in.ReviewID || !r.EffectiveAt.Before(at)) {
		return nil, invalid
	}
	return &r, err
}

func (uc ReportUsecase) content(ctx context.Context, review AcceptanceReview, at time.Time, previous *AcceptanceReport) (ReportContent, []ReportEvidence, error) {
	c := ReportContent{Delivery: review.Delivery, EffectiveAt: at}
	progress, err := uc.Progress.progressAt(ctx, review, at)
	if err != nil {
		return c, nil, err
	}
	if progress.AgreementRevision == 0 {
		return c, nil, invalidReport("at", "Must not be before the Agreed Scope was confirmed")
	}
	agreements, records, err := uc.Progress.records(ctx, review.ProjectID, review.ID)
	if err != nil {
		return c, nil, err
	}
	_, position := replay(agreements, records, at)
	agreed := slices.DeleteFunc(slices.Clone(agreements), func(a AcceptanceAgreement) bool { return a.ConfirmedAt.After(at) })

	c.AgreementRevision = progress.AgreementRevision
	if done := review.Completion; done != nil && !done.At.After(at) {
		c.CompletedAt = done.At
	}
	c.Original, c.Requirements = agreed[0].Scope, position.requirements
	c.Exclusions = position.agreement.Scope.Exclusions
	c.ScopeChanges = scopeMovements(agreed, period{to: at})
	c.Overall, c.Areas, c.Priorities = progress.Overall, progress.Areas, progress.Priorities
	c.Readiness, c.Regressions, c.Problems = progress.Readiness, progress.Regressions, openProblems(progress.Failures)
	if n := len(progress.Recommendations); n > 0 {
		c.Recommendation = &progress.Recommendations[n-1]
	}
	related, err := uc.related(ctx, review)
	if err != nil {
		return c, nil, err
	}
	if err := uc.decisions(ctx, &c, review, position.agreement); err != nil {
		return c, nil, err
	}
	if err := uc.supersessions(ctx, &c, review.ProjectID, related.followUps); err != nil {
		return c, nil, err
	}
	if c.Position, err = uc.position(ctx, review, position.requirements, related.later, at); err != nil {
		return c, nil, err
	}
	if previous != nil {
		trend, err := uc.Progress.Trend(ctx, review.ProjectID, review.ID,
			previous.EffectiveAt.Format(time.RFC3339Nano), at.Format(time.RFC3339Nano))
		if err != nil {
			return c, nil, err
		}
		c.Changes = &ReportChanges{Since: previous.EffectiveAt, Movement: trend.Movement}
		// Restored counts from the preceding report.
		c.Regressions.Restored = trend.Movement.Summary.Restored
	}
	c.Stability = stabilityOf(c.Regressions, position.requirements)
	return c, reportEvidence(position.requirements, records.attempts), nil
}

// decisions adds the decisions that counted at the effective date of c, with
// their conditions.
func (uc ReportUsecase) decisions(ctx context.Context, c *ReportContent, review AcceptanceReview, agreement AcceptanceAgreement) error {
	record, err := uc.Decisions.record(ctx, review)
	if err != nil {
		return err
	}
	then := record.asOf(c.EffectiveAt, agreement)
	if len(then.Assignments) == 0 {
		return nil
	}
	c.Decision = then.overall().Status
	day := c.EffectiveAt.Truncate(24 * time.Hour)
	for _, a := range then.Assignments {
		d, ok := then.Current(a.ID)
		if !ok || a.Revocation != nil || !then.InScope(a) {
			continue
		}
		c.Decisions = append(c.Decisions, d)
		for _, condition := range d.Conditions {
			c.Commitments = append(c.Commitments, AcceptanceCommitment{AcceptanceCondition: condition, ReviewID: review.ID,
				ReviewName: review.Name, DecisionID: d.ID, DecisionMaker: d.DecisionMaker, Responsibility: d.Responsibility,
				AreaID: d.AreaID, AreaName: d.AreaName, Overdue: condition.DueOn.Before(day)})
		}
	}
	slices.SortStableFunc(c.Commitments, func(a, b AcceptanceCommitment) int { return a.DueOn.Compare(b.DueOn) })
	return nil
}

// stabilityOf names the requirements of s, all of which are in scope.
func stabilityOf(s RegressionSummary, scope []RequirementAssessment) ReportStability {
	named := func(ids []string) []ScopeRequirement {
		var out []ScopeRequirement
		for _, q := range scope {
			if slices.Contains(ids, q.RequirementID) {
				out = append(out, q.ScopeRequirement)
			}
		}
		return out
	}
	return ReportStability{Outstanding: named(s.Outstanding), Restored: named(s.Restored),
		Recurring: named(s.Recurring), AffectedEssential: named(s.AffectedEssential)}
}

// relatedReviews are those that come after a review.
type relatedReviews struct {
	// followUps follow up on it, directly or through another one.
	followUps []AcceptanceReviewSummary
	// later are followUps and the higher orders of its sequence, by order.
	later []AcceptanceReviewSummary
}

func (uc ReportUsecase) related(ctx context.Context, review AcceptanceReview) (relatedReviews, error) {
	summaries, _, err := uc.Progress.Reviews.AcceptanceReviews(ctx, review.ProjectID, 0, math.MaxInt32)
	if err != nil {
		return relatedReviews{}, err
	}
	return relatedTo(summaries, review), nil
}

// relatedTo picks out of the summaries of a Project those that come after
// review.
func relatedTo(summaries []AcceptanceReviewSummary, review AcceptanceReview) relatedReviews {
	followUps := map[string]bool{review.ID: true}
	for found := true; found; {
		found = false
		for _, s := range summaries {
			if followUps[s.FollowUpOf] && !followUps[s.ID] {
				followUps[s.ID], found = true, true
			}
		}
	}
	slices.SortStableFunc(summaries, func(a, b AcceptanceReviewSummary) int { return cmp.Compare(a.Order, b.Order) })
	var related relatedReviews
	for _, s := range summaries {
		sameLine := strings.EqualFold(s.Sequence, review.Sequence) && s.Order > review.Order
		switch {
		case s.ID == review.ID:
		case followUps[s.ID]:
			related.followUps = append(related.followUps, s)
			related.later = append(related.later, s)
		case sameLine:
			related.later = append(related.later, s)
		}
	}
	return related
}

// supersessions marks the decisions and commitments of c that a decision on one
// of followUps had superseded by its effective date.
func (uc ReportUsecase) supersessions(ctx context.Context, c *ReportContent, projectID string, followUps []AcceptanceReviewSummary) error {
	latest := map[string]Supersession{}
	for _, s := range followUps {
		decisions, err := uc.Decisions.Repo.AcceptanceDecisions(ctx, projectID, s.ID)
		if err != nil {
			return err
		}
		for _, d := range decisions {
			// IDs are in the order of the decisions.
			if d.SupersedesPriorID != "" && !d.RecordedAt.After(c.EffectiveAt) && d.ID > latest[d.SupersedesPriorID].Decision.ID {
				latest[d.SupersedesPriorID] = Supersession{ReviewName: s.Name, Decision: d}
			}
		}
	}
	c.Superseded = latest
	for i, commitment := range c.Commitments {
		c.Commitments[i].SupersededByID = latest[commitment.DecisionID].Decision.ID
	}
	return nil
}

// position takes each requirement of scope from the latest delivery that has
// it: review itself, or the highest order of later. As in the Overview,
// parallel reviews of that order are a conflict.
func (uc ReportUsecase) position(ctx context.Context, review AcceptanceReview, scope []RequirementAssessment,
	later []AcceptanceReviewSummary, at time.Time) (ReportPosition, error) {
	line := make([]OverviewReview, len(later))
	names := map[string]string{}
	for i, s := range later {
		agreements, records, err := uc.Progress.records(ctx, review.ProjectID, s.ID)
		if err != nil {
			return ReportPosition{}, err
		}
		_, position := replay(agreements, records, at)
		line[i] = OverviewReview{ID: s.ID, Delivery: s.Delivery, Requirements: position.requirements}
		names[s.ID] = s.Name
	}
	applicable := applicableDeliveries(line, nil)

	var p ReportPosition
	latest := slices.Clone(scope)
	for i, q := range latest {
		candidates := applicable[q.RequirementID]
		from := []string{review.Name}
		if len(candidates) > 0 {
			from = make([]string, len(candidates))
			for j, candidate := range candidates {
				from[j] = names[candidate.ReviewID]
			}
			latest[i] = candidates[0].RequirementAssessment
		}
		if len(candidates) > 1 {
			p.Conflicts = append(p.Conflicts, ReportConflict{RequirementID: q.RequirementID, Reference: q.Reference,
				Title: q.Title, ReviewNames: from})
		}
		for _, name := range from {
			if !slices.Contains(p.ReviewNames, name) {
				p.ReviewNames = append(p.ReviewNames, name)
			}
		}
	}
	if len(p.Conflicts) == 0 {
		measures, readiness := MeasureProgress(latest), assessReadiness(latest)
		p.Measures, p.Readiness = &measures, &readiness
	}
	return p, nil
}

// reportEvidence lists the confirmed results that give the criteria their
// state.
func reportEvidence(requirements []RequirementAssessment, attempts []VerificationAttempt) []ReportEvidence {
	byID := make(map[string]VerificationAttempt, len(attempts))
	for _, a := range attempts {
		byID[a.ID] = a
	}
	var evidence []ReportEvidence
	for _, q := range requirements {
		for _, c := range q.Criteria {
			a, ok := byID[c.CurrentAttemptID]
			if !ok {
				continue
			}
			evidence = append(evidence, ReportEvidence{ID: a.ID, RequirementID: q.RequirementID, Reference: q.Reference,
				Title: q.Title, CriterionText: c.Text, Result: a.Result, ObservedOn: a.ObservedOn, Observation: a.Observation})
		}
	}
	return evidence
}

// Report returns a draft.
func (uc ReportUsecase) Report(ctx context.Context, projectID, id string) (AcceptanceReport, error) {
	return uc.Repo.AcceptanceReport(ctx, projectID, id)
}

// Reports is AcceptanceReportRepo.AcceptanceReports; an empty reviewID lists
// all of the Project's.
func (uc ReportUsecase) Reports(ctx context.Context, projectID, reviewID string, offset, limit int) ([]AcceptanceReport, int, error) {
	if reviewID != "" && uuid.Validate(reviewID) != nil {
		return nil, 0, invalidReport("reviewId", "Must be a UUID")
	}
	return uc.Repo.AcceptanceReports(ctx, projectID, reviewID, offset, limit)
}

// ReportPatch lists the edits of a draft; nil fields stay as they are.
type ReportPatch struct {
	// Version is that of the draft edited.
	Version     int
	Title       *string
	Template    *ReportTemplate
	Commentary  *ReportCommentary
	EvidenceIDs *[]string
	Language    *ReportLanguage
	// Media replaces the selected media, and ReviewedMediaIDs confirms what is
	// then selected.
	Media            *[]ReportMedia
	ReviewedMediaIDs []string
	// Translations applies to the texts as the other edits leave them.
	Translations *TranslationPatch
	// By approves the translations and media.
	By UserRef
}

// Update edits a draft. Its figures stay as prepared.
func (uc ReportUsecase) Update(ctx context.Context, projectID, id string, patch ReportPatch) (_ AcceptanceReport, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditAcceptanceReportUpdate, TargetAcceptanceReport, projectID, id), err)
	}()
	r, err := uc.Repo.AcceptanceReport(ctx, projectID, id)
	if err != nil {
		return AcceptanceReport{}, err
	}
	if r.Version != patch.Version {
		return AcceptanceReport{}, AcceptanceReportChanged
	}
	if patch.Title != nil {
		if r.Title = singleLine(*patch.Title); r.Title == "" {
			return AcceptanceReport{}, invalidReport("title", "Is required")
		}
	}
	if patch.Template != nil {
		r.Template = *patch.Template
	}
	if patch.Commentary != nil {
		if r.Commentary, err = cleanCommentary("commentary", *patch.Commentary); err != nil {
			return AcceptanceReport{}, err
		}
	}
	if patch.EvidenceIDs != nil {
		if slices.ContainsFunc(*patch.EvidenceIDs, func(id string) bool { return !slices.Contains(r.CandidateIDs, id) }) {
			return AcceptanceReport{}, invalidReport("evidence.ids", "Must be confirmed results of the report")
		}
		r.EvidenceIDs = append([]string{}, *patch.EvidenceIDs...)
	}
	if patch.Language != nil {
		r.Language = *patch.Language
	}
	r.UpdatedAt = databaseNow()
	if err := uc.patchMedia(ctx, &r, patch, r.UpdatedAt); err != nil {
		return AcceptanceReport{}, err
	}
	if patch.Translations != nil {
		sources, _, err := uc.sources(r)
		if err != nil {
			return AcceptanceReport{}, err
		}
		if err := r.patchTranslations(*patch.Translations, sources, patch.By, r.UpdatedAt); err != nil {
			return AcceptanceReport{}, err
		}
	}
	ok, err := uc.Repo.UpdateAcceptanceReport(ctx, r)
	if err != nil {
		return AcceptanceReport{}, err
	}
	if !ok {
		return AcceptanceReport{}, AcceptanceReportChanged
	}
	r.Version++
	return r, nil
}

// cleanCommentary removes control characters and checks the lengths.
func cleanCommentary(field string, c ReportCommentary) (ReportCommentary, error) {
	for name, text := range map[string]*string{"summary": &c.Summary, "businessImpact": &c.BusinessImpact,
		"risks": &c.Risks, "nextActions": &c.NextActions} {
		*text = strings.TrimSpace(cleanText(*text))
		if utf8.RuneCountInString(*text) > maxReportCommentary {
			return c, invalidReport(field+"."+name, "Must have at most 4000 characters")
		}
	}
	return c, nil
}

func invalidReport(field, reason string) error {
	return &InvalidField{Code: InvalidAcceptanceReport, Field: field, Reason: reason}
}
