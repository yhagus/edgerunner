package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TestRunService serves the Test Runs of a Project.
type TestRunService struct {
	v1.UnimplementedTestRunServiceServer
	Runs     biz.TestRunUsecase
	Auth     *biz.AuthUsecase
	Chats    biz.ChatThreadOwners
	Projects biz.ProjectRepo
	Drafts   biz.PublicationDraftRepo
	Shares   interface {
		CreateShareLink(context.Context, biz.StoredShareLink, *biz.SecretCipher) error
		shareActivityStore
		RecipientShareLink(context.Context, string, time.Time, bool) (biz.StoredShareLink, error)
		ChangeShareLinkExpiry(context.Context, string, string, string, *int32, *string, time.Time) (*time.Time, error)
	}
	WebAppURL            string
	PublicReportsEnabled bool
	Environments         biz.TargetEnvironmentRepo
	Secrets              biz.EnvironmentSecretUsecase
}

func (s *TestRunService) CreateTestRun(ctx context.Context, in *v1.CreateTestRunRequest) (*v1.TestRunView, error) {
	overrides, err := branchOverrides(in.BranchOverrides)
	if err != nil {
		return nil, err
	}
	var capture biz.CaptureSettings
	if in.Capture != nil {
		capture = *captureSettings(in.Capture)
	}
	run, err := s.Runs.Create(ctx, biz.NewTestRun{ProjectID: in.ProjectId, EnvironmentID: in.TargetEnvironmentId, BranchOverrides: overrides,
		LaunchedBy: Current(ctx).Profile.ID,
		Selection: biz.TestSelection{Mode: biz.PlaywrightMode(in.Mode), Files: in.Files, Tags: in.Tags, Retries: int(in.Retries),
			SlowMotion: time.Duration(in.SlowMotionMs) * time.Millisecond, AuthStateID: in.AuthStateId, Capture: capture}})
	if err != nil {
		return nil, err
	}
	return testRunView(run, Current(ctx).Profile, nil), nil
}

func (s *TestRunService) ListTestRuns(ctx context.Context, in *v1.ListTestRunsRequest) (*v1.ListTestRunsResponse, error) {
	user := Current(ctx).Profile
	out := &v1.ListTestRunsResponse{Page: in.GetPage(), Limit: in.GetLimit()}
	if in.ChatThreadId != "" {
		refs, err := biz.FindChatThreadRefs(ctx, s.Chats, user, in.ChatThreadId)
		if err != nil {
			return nil, err
		}
		if refs.Visible(in.ChatThreadId) == "" {
			return out, nil // The same as for a thread that does not exist.
		}
	}
	runs, total, err := s.Runs.Repo.TestRuns(ctx, in.ProjectId, biz.TestRunFilter{Status: biz.TestRunStatus(in.Status), Mode: biz.PlaywrightMode(in.Mode),
		EnvironmentID: in.TargetEnvironmentId, ChatThreadID: in.ChatThreadId,
		PresetID: in.RunPresetId, ScheduleID: in.ScheduledRunId}, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	threads := make([]string, len(runs))
	for i, run := range runs {
		threads[i] = run.ChatThreadID
	}
	refs, err := biz.FindChatThreadRefs(ctx, s.Chats, user, threads...)
	if err != nil {
		return nil, err
	}
	out.Total = int32(total)
	for _, run := range runs {
		out.Items = append(out.Items, testRunView(run, user, refs))
	}
	return out, nil
}

// offset returns how many items come before the page that in asks for.
func offset(in interface {
	GetPage() int32
	GetLimit() int32
}) int {
	return (int(in.GetPage()) - 1) * int(in.GetLimit())
}

func (s *TestRunService) GetTestRun(ctx context.Context, in *v1.GetTestRunRequest) (*v1.TestRunView, error) {
	run, err := s.Runs.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, run)
}

func (s *TestRunService) GetTestRunSharingEligibility(ctx context.Context, in *v1.GetTestRunRequest) (*v1.SharingEligibility, error) {
	run, err := s.Runs.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	required := []string{"test_runs:read"}
	if run.Environment.ID != "" {
		required = append(required, "target_environments:read")
	}
	result, err := sharingEligibility(ctx, s.Projects, in.ProjectId, required...)
	if err != nil || !result.Eligible {
		return result, err
	}
	if !run.Status.Finished() {
		return &v1.SharingEligibility{Reason: "run_unfinished"}, nil
	}
	return result, nil
}

func (s *TestRunService) publicationDraftAllowed(ctx context.Context, projectID, id string) error {
	eligibility, err := s.GetTestRunSharingEligibility(ctx, &v1.GetTestRunRequest{ProjectId: projectID, Id: id})
	if err != nil {
		return err
	}
	if !eligibility.Eligible {
		return biz.Forbidden
	}
	return nil
}

func (s *TestRunService) GetTestRunPublicationDraft(ctx context.Context, in *v1.GetTestRunRequest) (*v1.TestRunPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.publicationDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	draft, err := s.Drafts.PublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	issues, err := s.publicationTextIssues(ctx, in.ProjectId, draft)
	if err != nil {
		return nil, err
	}
	view := publicationDraftView(draft)
	applyPublicationIssues(view, issues)
	return view, nil
}

func (s *TestRunService) SaveTestRunPublicationDraft(ctx context.Context, in *v1.SaveTestRunPublicationDraftRequest) (*v1.TestRunPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.publicationDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	if in.Template != "" {
		if _, ok := biz.PublicationTemplate(in.Template); !ok {
			return nil, biz.Forbidden
		}
	}
	if len(in.Results) > 5000 {
		return nil, biz.Forbidden
	}
	results := make([]biz.ReviewedTestResult, 0, len(in.Results))
	for _, result := range in.Results {
		results = append(results, biz.ReviewedTestResult{ID: result.Id, Title: result.Title, Failure: result.Failure})
	}
	hidden, err := json.Marshal(in.HiddenSections)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(results)
	if err != nil {
		return nil, err
	}
	draft := biz.PublicationDraft{WorkingEvidence: workingEvidence(in.Evidence), ProjectID: in.ProjectId, TestRunID: in.Id, PublisherID: Current(ctx).Profile.ID, InternalName: in.InternalName, Title: in.Title, Summary: in.Summary, Limitations: in.Limitations, Recommendation: in.Recommendation, Template: in.Template, ShowResults: in.ShowResults, ShowFailures: in.ShowFailures, ResultsJSON: string(encoded), QANotes: in.QaNotes, HiddenSectionsJSON: string(hidden)}
	if err := s.Drafts.SavePublicationDraft(ctx, draft); err != nil {
		return nil, err
	}
	return s.GetTestRunPublicationDraft(ctx, &v1.GetTestRunRequest{ProjectId: in.ProjectId, Id: in.Id, ReplaceId: in.ReplaceId})
}

func (s *TestRunService) ReviewTestRunPublicationDraft(ctx context.Context, in *v1.ReviewTestRunPublicationDraftRequest) (*v1.TestRunPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.publicationDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	draft, err := s.Drafts.PublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	if draft.Revision == "" || draft.Revision != in.Revision {
		return nil, biz.DraftChanged
	}
	matches, err := reviewedBrandingMatches(ctx, s.Projects, in.ProjectId, in.Branding)
	if err != nil {
		return nil, err
	}
	if !matches {
		return nil, biz.DraftChanged
	}
	issues, err := s.publicationTextIssues(ctx, in.ProjectId, draft)
	if err != nil {
		return nil, err
	}
	for _, issue := range issues {
		if issue.Blocked || !in.AcknowledgePersonalInformation {
			view := publicationDraftView(draft)
			view.Reviewed = false
			applyPublicationIssues(view, issues)
			return view, nil
		}
	}
	warnings := make([]biz.PublicationTextIssue, 0, len(issues))
	for _, issue := range issues {
		warnings = append(warnings, biz.PublicationTextIssue{Section: issue.Section, Blocked: issue.Blocked})
	}
	evidence, err := evidenceReview(in.Evidence, in.Branding)
	if err != nil {
		return nil, err
	}
	ok, err := s.Drafts.ReviewPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID, in.Revision, biz.PublicationWarnings(warnings), evidence)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, biz.DraftChanged
	}
	return s.GetTestRunPublicationDraft(ctx, &v1.GetTestRunRequest{ProjectId: in.ProjectId, Id: in.Id, ReplaceId: in.ReplaceId})
}

// PublishTestRunReport freezes the reviewed draft after rechecking current policy.
func (s *TestRunService) PublishTestRunReport(ctx context.Context, in *v1.PublishTestRunReportRequest) (*v1.PublishTestRunReportResponse, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if !s.PublicReportsEnabled {
		return nil, biz.Forbidden
	}
	if err := s.publicationDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	run, err := s.Runs.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	draft, err := s.Drafts.PublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	checker := biz.PublicationTextChecker{Environments: s.Environments, Secrets: s.Secrets}
	fields := draft.PublicationFields()
	projectsForCheck, err := s.Projects.Projects(ctx, in.ProjectId)
	if err != nil || len(projectsForCheck) != 1 {
		return nil, biz.NotFound
	}
	projectsForCheck[0].ReportBranding.AddPublicationFields(fields)
	issues, err := checker.CheckFields(ctx, in.ProjectId, fields)
	if err != nil {
		return nil, err
	}
	if draft.Revision != in.Revision || !draft.ReviewMatches(issues) {
		return nil, biz.DraftChanged
	}
	projects, err := s.Projects.Projects(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	if len(projects) != 1 {
		return nil, biz.NotFound
	}
	_, access := CurrentProject(ctx)
	now := time.Now().UTC()
	expires, ok := biz.ShareExpiry(projects[0].SharingSettings, in.ExpiryDays, access.Relationship == biz.ProjectOwner, now)
	if !ok && (in.ReplaceId == "" || in.Renew) {
		return nil, biz.Forbidden
	}
	report, ok := biz.NewPublishedTestRunReport(run, draft, in.Revision, now)
	report.Branding = projects[0].ReportBranding
	if !ok {
		return nil, biz.DraftChanged
	}
	if !biz.ApplyPublicationSections(&report, draft) {
		return nil, biz.DraftChanged
	}
	if draft.ShowResults {
		source, total, err := s.Runs.Results(ctx, in.ProjectId, in.Id, "", 0, 5000)
		if err != nil {
			return nil, err
		}
		if !biz.AddPublicationResults(&report, draft, source, total) {
			return nil, biz.DraftChanged
		}
	}
	digest, err := sharePasswordDigest(in.Password)
	if err != nil {
		return nil, err
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	id := base64.RawURLEncoding.EncodeToString(token[:])
	link := biz.StoredShareLink{Replacement: &biz.ShareReplacement{Renew: in.Renew}, ID: id, SnapshotID: uuid.NewString(), ProjectID: in.ProjectId, TestRunID: in.Id, PublisherID: draft.PublisherID, InternalName: draft.InternalName, Revision: draft.Revision, PasswordDigest: digest, ReviewedWarnings: draft.ReviewedWarnings, Report: report, ExpiresAt: expires}
	link.Prepared, err = prepareGallery(ctx, s.Runs.Artifacts, run.ID, link.SnapshotID, in.Evidence, projects[0])
	if err != nil {
		discardGallery(ctx, s.Runs.Artifacts, link.Prepared)
		return nil, err
	}
	if err := s.Shares.CreateShareLink(ctx, link, s.Secrets.Cipher); err != nil {
		discardGallery(ctx, s.Runs.Artifacts, link.Prepared)
		return nil, err
	}
	auditDownloadPermission(ctx, s.Auth, link.Replacement.PreviousDownloads, link.Prepared.Permissions(), link.ProjectID, link.SnapshotID, in.ReplaceId)
	if in.ReplaceId != "" {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: "share_link.republish", TargetType: "share_link", TargetID: in.ReplaceId, Details: map[string]any{"project_id": in.ProjectId}}, nil)
		return &v1.PublishTestRunReportResponse{Url: strings.TrimRight(s.WebAppURL, "/") + "/shared/" + link.Replacement.Token, Id: in.ReplaceId, ExpiresAt: optionalTime(link.Replacement.ExpiresAt)}, nil
	}
	s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkCreate, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId}}, nil)
	s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPublish, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId}}, nil)
	if digest != "" {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPasswordChange, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId, "protected": true}}, nil)
	}
	return &v1.PublishTestRunReportResponse{Url: strings.TrimRight(s.WebAppURL, "/") + "/shared/" + id, Id: link.SnapshotID, ExpiresAt: optionalTime(expires)}, nil
}

// ChangeShareLinkExpiry applies the current Project policy to an owned link.
func (s *TestRunService) ChangeShareLinkExpiry(ctx context.Context, in *v1.ChangeShareLinkExpiryRequest) (*v1.ChangeShareLinkExpiryResponse, error) {
	var digest *string
	if in.Password != nil {
		value, err := sharePasswordDigest(*in.Password)
		if err != nil {
			return nil, err
		}
		digest = &value
	}

	expiry, err := s.Shares.ChangeShareLinkExpiry(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID, in.ExpiryDays, digest, time.Now().UTC())
	if in.ExpiryDays != nil {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkExpiryChange, TargetType: "share_link", TargetID: in.Id, Details: map[string]any{"project_id": in.ProjectId}}, err)
	}
	if in.Password != nil {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPasswordChange, TargetType: "share_link", TargetID: in.Id, Details: map[string]any{"project_id": in.ProjectId, "protected": *in.Password != ""}}, err)
	}
	if err != nil {
		return nil, err
	}
	return &v1.ChangeShareLinkExpiryResponse{ExpiresAt: optionalTime(expiry)}, nil
}

// GetSharedTestRunReport exposes only the current, allowlisted Snapshot.
func (s *TestRunService) GetSharedTestRunReport(ctx context.Context, in *v1.GetSharedTestRunReportRequest) (*v1.SharedTestRunReport, error) {
	if !s.PublicReportsEnabled || (in.Download && in.Image == "" && in.Video == "" && in.Pdf == "") {
		return nil, biz.NotFound
	}
	if request, ok := khttp.RequestFromServerContext(ctx); ok {
		raw, _ := base64.StdEncoding.DecodeString(request.Header.Get("X-Share-Password"))
		ctx = biz.WithSharePassword(ctx, string(raw))
	}
	link, err := s.Shares.RecipientShareLink(ctx, in.Token, time.Now().UTC(), false)
	if err == biz.Unauthenticated {
		return nil, err
	}
	if err != nil {
		return nil, biz.NotFound
	}
	r := link.Report
	results := make([]*v1.SharedTestResult, 0, len(r.Results))
	for _, result := range r.Results {
		results = append(results, &v1.SharedTestResult{Title: result.Title, Status: result.Status, Failure: result.Failure})
	}
	if in.Video != "" || in.Pdf != "" {
		if err := serveDerivative(ctx, s.Runs.Artifacts, r.Gallery, in, func() ([]byte, error) {
			return reportPDF(ctx, s.Runs.Artifacts, r.Gallery, r.Branding, r.Title, r.PublishedAt, runLines(r))
		}); err != nil {
			return nil, err
		}
		if in.Download || in.Pdf != "" {
			recordShareActivity(ctx, s.Shares, in.Token, true, false)
		}
		return &v1.SharedTestRunReport{}, nil
	}
	if in.Image != "" {
		content, err := readScreenshot(ctx, s.Runs.Artifacts, r.Gallery, in)
		if err != nil {
			return nil, err
		}
		if in.Download {
			recordShareActivity(ctx, s.Shares, in.Token, true, false)
		}
		return &v1.SharedTestRunReport{Content: content}, nil
	}
	recordShareActivity(ctx, s.Shares, in.Token, false, false)
	return &v1.SharedTestRunReport{Videos: r.Videos, VideoDownloads: r.VideoDownloads, Pdf: r.PDF, Screenshots: r.Screenshots, ScreenshotDownloads: r.ScreenshotDownloads, Branding: brandingView(r.Branding), Results: results, ResultsFiltered: r.ResultsFiltered, ShowResults: r.ShowResults, QaNotes: r.QANotes, HideSummary: r.HideSummary, HideDuration: r.HideDuration, HideQaNotes: r.HideQANotes, Title: r.Title, Summary: r.Summary, Limitations: r.Limitations, Recommendation: r.Recommendation, Status: r.Status, Counts: &v1.TestRunCounts{Total: int32(r.Counts.Total), Passed: int32(r.Counts.Passed), Failed: int32(r.Counts.Failed), Flaky: int32(r.Counts.Flaky), Skipped: int32(r.Counts.Skipped)}, DurationMs: float64(r.DurationMS), StartedAt: optionalTime(r.StartedAt), FinishedAt: optionalTime(r.FinishedAt), ResultsTruncated: r.ResultsTruncated, FailureCode: r.FailureCode, FailureMessage: r.FailureMessage, PublishedAt: timestamppb.New(r.PublishedAt)}, nil
}

// Do not echo blocked text in API responses, even to the publisher.
func applyPublicationIssues(view *v1.TestRunPublicationDraft, issues []*v1.PublicationTextIssue) {
	view.TextIssues = issues
	for _, issue := range issues {
		if !issue.Blocked {
			continue
		}
		view.Reviewed = false
		if strings.HasPrefix(issue.Section, "result.") {
			view.Results = nil
		}
		switch issue.Section {
		case "title":
			view.Title = ""
		case "summary":
			view.Summary = ""
		case "limitations":
			view.Limitations = ""
		case "recommendation":
			view.Recommendation = ""
		case "qa_notes":
			view.QaNotes = ""
		}
	}
}

// publicationTextIssues checks the explicit recipient text allowlist against current project secrets.
func (s *TestRunService) publicationTextIssues(ctx context.Context, projectID string, draft biz.PublicationDraft) ([]*v1.PublicationTextIssue, error) {
	checker := biz.PublicationTextChecker{Environments: s.Environments, Secrets: s.Secrets}
	fields := draft.PublicationFields()
	projects, err := s.Projects.Projects(ctx, projectID)
	if err != nil || len(projects) != 1 {
		return nil, biz.NotFound
	}
	projects[0].ReportBranding.AddPublicationFields(fields)
	checks, err := checker.CheckFields(ctx, projectID, fields)
	if err != nil {
		return nil, err
	}
	issues := make([]*v1.PublicationTextIssue, 0, len(checks))
	for _, check := range checks {
		issues = append(issues, &v1.PublicationTextIssue{Section: check.Section, Blocked: check.Blocked})
	}
	return issues, nil
}

func publicationDraftView(draft biz.PublicationDraft) *v1.TestRunPublicationDraft {
	var hidden []string
	_ = json.Unmarshal([]byte(draft.HiddenSectionsJSON), &hidden)
	var results []biz.ReviewedTestResult
	_ = json.Unmarshal([]byte(draft.ResultsJSON), &results)
	reviewed := make([]*v1.ReviewedTestResult, 0, len(results))
	for _, result := range results {
		reviewed = append(reviewed, &v1.ReviewedTestResult{Id: result.ID, Title: result.Title, Failure: result.Failure})
	}
	return &v1.TestRunPublicationDraft{Evidence: previousEvidence(draft.WorkingEvidence), QaNotes: draft.QANotes, HiddenSections: hidden, Template: draft.Template, ShowResults: draft.ShowResults, ShowFailures: draft.ShowFailures, Results: reviewed, InternalName: draft.InternalName, Title: draft.Title, Summary: draft.Summary, Limitations: draft.Limitations, Recommendation: draft.Recommendation, Revision: draft.Revision, Reviewed: draft.Reviewed}
}

// GetTestRunReportPreview returns only facts suitable for the report summary.
func (s *TestRunService) GetTestRunReportPreview(ctx context.Context, in *v1.GetTestRunRequest) (*v1.TestRunReportPreview, error) {
	_, access := CurrentProject(ctx)
	if access.Relationship != biz.ProjectOwner && access.Relationship != biz.ProjectMember {
		return nil, biz.Forbidden
	}
	run, err := s.Runs.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return &v1.TestRunReportPreview{
		Status: string(run.Status), Counts: &v1.TestRunCounts{Total: int32(run.Counts.Total), Passed: int32(run.Counts.Passed), Failed: int32(run.Counts.Failed), Flaky: int32(run.Counts.Flaky), Skipped: int32(run.Counts.Skipped)},
		DurationMs: float64(run.Duration().Milliseconds()), StartedAt: optionalTime(run.StartedAt), FinishedAt: optionalTime(run.FinishedAt),
		ResultsTruncated: run.ResultsTruncated, FailureCode: string(run.Failure.Code), FailureMessage: run.Failure.Code.Message(),
	}, nil
}

func (s *TestRunService) CancelTestRun(ctx context.Context, in *v1.CancelTestRunRequest) (*v1.TestRunView, error) {
	run, err := s.Runs.Cancel(ctx, Current(ctx).Profile, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, run)
}

func (s *TestRunService) ListTestRunResults(ctx context.Context, in *v1.ListTestRunResultsRequest) (*v1.ListTestRunResultsResponse, error) {
	results, total, err := s.Runs.Results(ctx, in.ProjectId, in.Id, biz.TestStatus(in.Status), offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListTestRunResultsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, r := range results {
		out.Items = append(out.Items, &v1.TestRunResultView{Id: r.ID, Title: r.Title, File: r.File, Line: int32(r.Line), Status: string(r.Status),
			Attempts: int32(r.Attempts), DurationMs: float64(r.Duration.Milliseconds()), Error: r.Error})
	}
	return out, nil
}

func (s *TestRunService) ListTestRunArtifacts(ctx context.Context, in *v1.ListTestRunArtifactsRequest) (*v1.ListTestRunArtifactsResponse, error) {
	artifacts, err := s.Runs.StoredArtifacts(ctx, Current(ctx).Profile, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.ListTestRunArtifactsResponse{}
	for _, a := range artifacts {
		out.Items = append(out.Items, &v1.TestArtifactView{Id: a.ID, Kind: string(a.Kind), Name: a.Name, ContentType: a.ContentType,
			Size: float64(a.Size), CreatedAt: timestamppb.New(a.CreatedAt), ExpiresAt: optionalTime(a.ExpiresAt)})
	}
	return out, nil
}

// TestRunEventsPath returns the path of the event stream of a run.
func TestRunEventsPath(projectID, id string) string {
	return APIPrefix + "projects/" + projectID + "/test-runs/" + id + "/events"
}

func (s *TestRunService) CreateTestRunEventLink(ctx context.Context, in *v1.CreateTestRunEventLinkRequest) (*v1.CreateTestRunEventLinkResponse, error) {
	run, err := s.Runs.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	path := TestRunEventsPath(run.ProjectID, run.ID)
	url, expiresAt, err := SignedURL(ctx, s.Auth, path, path)
	if err != nil {
		return nil, err
	}
	return &v1.CreateTestRunEventLinkResponse{Url: url, ExpiresAt: timestamppb.New(expiresAt)}, nil
}

// PreviewViewer is the query parameter with the viewer ID of a preview.
const PreviewViewer = "viewer"

// TestRunPreviewPath returns the path of the live preview of a run.
func TestRunPreviewPath(projectID, id string) string {
	return APIPrefix + "projects/" + projectID + "/test-runs/" + id + "/preview"
}

func (s *TestRunService) CreateTestRunPreviewLink(ctx context.Context, in *v1.CreateTestRunPreviewLinkRequest) (*v1.CreateTestRunPreviewLinkResponse, error) {
	run, err := s.Runs.Previewed(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	path := TestRunPreviewPath(run.ProjectID, run.ID)
	url, expiresAt, err := SignedURL(ctx, s.Auth, path, path)
	if err != nil {
		return nil, err
	}
	viewerID := uuid.NewString()
	return &v1.CreateTestRunPreviewLinkResponse{Url: url + "?" + PreviewViewer + "=" + viewerID, ExpiresAt: timestamppb.New(expiresAt), ViewerId: viewerID}, nil
}

func captureView(c biz.CaptureSettings) *v1.CaptureSettings {
	return &v1.CaptureSettings{Trace: string(c.Trace), Video: string(c.Video), Screenshots: string(c.Screenshots)}
}

// view returns the run as the current user sees it.
func (s *TestRunService) view(ctx context.Context, run biz.TestRun) (*v1.TestRunView, error) {
	user := Current(ctx).Profile
	refs, err := biz.FindChatThreadRefs(ctx, s.Chats, user, run.ChatThreadID)
	if err != nil {
		return nil, err
	}
	return testRunView(run, user, refs), nil
}

// testRunView returns the run as user, the caller, sees it, who may learn of the
// threads in refs.
func testRunView(run biz.TestRun, user biz.Profile, refs biz.ChatThreadRefs) *v1.TestRunView {
	view := &v1.TestRunView{Id: run.ID, ProjectId: run.ProjectID,
		Environment: &v1.TestRunEnvironment{Id: run.Environment.ID, Name: run.Environment.Name,
			WebBaseUrl: run.Environment.WebBaseURL, ApiBaseUrl: run.Environment.APIBaseURL},
		Mode: string(run.Selection.Mode), Files: run.Selection.Files, Tags: run.Selection.Tags, Retries: int32(run.Selection.Retries),
		Status: string(run.Status), AssetsCommit: run.AssetsCommit, ChatThreadId: refs.Visible(run.ChatThreadID),
		Counts: &v1.TestRunCounts{Total: int32(run.Counts.Total), Passed: int32(run.Counts.Passed), Failed: int32(run.Counts.Failed),
			Skipped: int32(run.Counts.Skipped), Flaky: int32(run.Counts.Flaky)},
		DurationMs: float64(run.Duration().Milliseconds()), CreatedAt: timestamppb.New(run.CreatedAt), StartedAt: optionalTime(run.StartedAt),
		WaitingForRunnerSince: optionalTime(run.WaitingSince),
		CancelRequestedAt:     optionalTime(run.CancelRequestedAt), FinishedAt: optionalTime(run.FinishedAt),
		OmittedArtifactCount: int32(run.Omitted.Count), ResultsTruncated: run.ResultsTruncated,
		Preview: string(run.Preview), SlowMotionMs: int32(run.Selection.SlowMotion.Milliseconds()),
		Capture: captureView(run.Selection.Capture), RunPresetId: run.Preset.ID, RunPresetName: run.Preset.Name,
		ScheduledRunId: run.Schedule.ID, ScheduledRunName: run.Schedule.Name,
		CanControl: run.ControllableBy(user)}
	view.TimeLimitAt, view.PausedMs = optionalTime(run.TimeLimitAt), float64(run.Paused.Milliseconds())
	if run.AuthStateLabel != "" {
		view.AuthState = &v1.TestRunAuthState{Id: run.Selection.AuthStateID, Label: run.AuthStateLabel}
	}
	if run.Failure.Code != "" {
		view.Failure = &v1.TestRunFailure{Code: string(run.Failure.Code), Message: run.Failure.Code.Message(), Detail: run.Failure.Detail}
	}
	if run.LaunchedBy.ID != "" {
		view.LaunchedBy = userRef(run.LaunchedBy)
	}
	for _, ref := range run.Refs {
		view.Refs = append(view.Refs, &v1.TestRunRef{RepositoryId: ref.RepositoryID, RepositoryName: ref.RepositoryName, Ref: ref.Ref,
			Source: string(ref.Source), Status: string(ref.Status), Commit: ref.Commit})
	}
	for _, a := range run.Omitted.Named {
		view.OmittedArtifacts = append(view.OmittedArtifacts, &v1.OmittedArtifact{Name: a.Name, Size: float64(a.Size), Reason: string(a.Reason)})
	}
	return view
}
