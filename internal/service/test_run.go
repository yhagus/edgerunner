package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TestRunService serves the Test Runs of a Project.
type TestRunService struct {
	v1.UnimplementedTestRunServiceServer
	Runs         biz.TestRunUsecase
	Auth         *biz.AuthUsecase
	Chats        biz.ChatThreadOwners
	Projects     biz.ProjectRepo
	Drafts       biz.PublicationDraftRepo
	Environments biz.TargetEnvironmentRepo
	Secrets      biz.EnvironmentSecretUsecase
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
	if err := s.publicationDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	draft := biz.PublicationDraft{ProjectID: in.ProjectId, TestRunID: in.Id, PublisherID: Current(ctx).Profile.ID, InternalName: in.InternalName, Title: in.Title, Summary: in.Summary, Limitations: in.Limitations, Recommendation: in.Recommendation}
	if err := s.Drafts.SavePublicationDraft(ctx, draft); err != nil {
		return nil, err
	}
	return s.GetTestRunPublicationDraft(ctx, &v1.GetTestRunRequest{ProjectId: in.ProjectId, Id: in.Id})
}

func (s *TestRunService) ReviewTestRunPublicationDraft(ctx context.Context, in *v1.ReviewTestRunPublicationDraftRequest) (*v1.TestRunPublicationDraft, error) {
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
	ok, err := s.Drafts.ReviewPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID, in.Revision, biz.PublicationWarnings(warnings))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, biz.DraftChanged
	}
	return s.GetTestRunPublicationDraft(ctx, &v1.GetTestRunRequest{ProjectId: in.ProjectId, Id: in.Id})
}

// Do not echo blocked text in API responses, even to the publisher.
func applyPublicationIssues(view *v1.TestRunPublicationDraft, issues []*v1.PublicationTextIssue) {
	view.TextIssues = issues
	for _, issue := range issues {
		if !issue.Blocked {
			continue
		}
		view.Reviewed = false
		switch issue.Section {
		case "title":
			view.Title = ""
		case "summary":
			view.Summary = ""
		case "limitations":
			view.Limitations = ""
		case "recommendation":
			view.Recommendation = ""
		}
	}
}

// publicationTextIssues checks the explicit recipient text allowlist against current project secrets.
func (s *TestRunService) publicationTextIssues(ctx context.Context, projectID string, draft biz.PublicationDraft) ([]*v1.PublicationTextIssue, error) {
	checker := biz.PublicationTextChecker{Environments: s.Environments, Secrets: s.Secrets}
	checks, err := checker.Check(ctx, projectID, draft)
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
	return &v1.TestRunPublicationDraft{InternalName: draft.InternalName, Title: draft.Title, Summary: draft.Summary, Limitations: draft.Limitations, Recommendation: draft.Recommendation, Revision: draft.Revision, Reviewed: draft.Reviewed}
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
