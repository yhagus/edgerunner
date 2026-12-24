package service

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// TestRunService serves the Test Runs of a Project.
type TestRunService struct {
	v1.UnimplementedTestRunServiceServer
	Runs biz.TestRunUsecase
	Auth *biz.AuthUsecase
}

func (s *TestRunService) CreateTestRun(ctx context.Context, in *v1.CreateTestRunRequest) (*v1.TestRunView, error) {
	overrides, err := refOverrides(in.RefOverrides)
	if err != nil {
		return nil, err
	}
	run, err := s.Runs.Create(ctx, biz.NewTestRun{ProjectID: in.ProjectId, EnvironmentID: in.TargetEnvironmentId, RefOverrides: overrides,
		LaunchedBy: Current(ctx).Profile.ID,
		Selection: biz.TestSelection{Mode: biz.PlaywrightMode(in.Mode), Files: in.Files, Tags: in.Tags, Retries: int(in.Retries),
			SlowMotion: time.Duration(in.SlowMotionMs) * time.Millisecond, AuthStateID: in.AuthStateId}})
	if err != nil {
		return nil, err
	}
	return testRunView(run), nil
}

// refOverrides returns the refs by Tracked Repository ID.
func refOverrides(in []*v1.TestRunRefOverride) (map[string]string, error) {
	overrides := make(map[string]string, len(in))
	for i, override := range in {
		if _, ok := overrides[override.RepositoryId]; ok {
			return nil, &biz.InvalidField{Code: biz.InvalidGitRef, Field: "refOverrides." + strconv.Itoa(i) + ".repositoryId", Reason: "Must not be repeated"}
		}
		overrides[override.RepositoryId] = override.Ref
	}
	return overrides, nil
}

func (s *TestRunService) ListTestRuns(ctx context.Context, in *v1.ListTestRunsRequest) (*v1.ListTestRunsResponse, error) {
	runs, total, err := s.Runs.Repo.TestRuns(ctx, in.ProjectId, biz.TestRunFilter{Status: biz.TestRunStatus(in.Status), Mode: biz.PlaywrightMode(in.Mode),
		EnvironmentID: in.TargetEnvironmentId, ChatThreadID: in.ChatThreadId,
		PresetID: in.RunPresetId, ScheduleID: in.ScheduledRunId}, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListTestRunsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, run := range runs {
		out.Items = append(out.Items, testRunView(run))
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
	return testRunView(run), nil
}

func (s *TestRunService) CancelTestRun(ctx context.Context, in *v1.CancelTestRunRequest) (*v1.TestRunView, error) {
	run, err := s.Runs.Cancel(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return testRunView(run), nil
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
	artifacts, err := s.Runs.StoredArtifacts(ctx, in.ProjectId, in.Id)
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

func testRunView(run biz.TestRun) *v1.TestRunView {
	view := &v1.TestRunView{Id: run.ID, ProjectId: run.ProjectID,
		Environment: &v1.TestRunEnvironment{Id: run.Environment.ID, Name: run.Environment.Name,
			WebBaseUrl: run.Environment.WebBaseURL, ApiBaseUrl: run.Environment.APIBaseURL},
		Mode: string(run.Selection.Mode), Files: run.Selection.Files, Tags: run.Selection.Tags, Retries: int32(run.Selection.Retries),
		Status: string(run.Status), AssetsCommit: run.AssetsCommit, ChatThreadId: run.ChatThreadID,
		Counts: &v1.TestRunCounts{Total: int32(run.Counts.Total), Passed: int32(run.Counts.Passed), Failed: int32(run.Counts.Failed),
			Skipped: int32(run.Counts.Skipped), Flaky: int32(run.Counts.Flaky)},
		DurationMs: float64(run.Duration().Milliseconds()), CreatedAt: timestamppb.New(run.CreatedAt), StartedAt: optionalTime(run.StartedAt),
		WaitingForRunnerSince: optionalTime(run.WaitingSince),
		CancelRequestedAt:     optionalTime(run.CancelRequestedAt), FinishedAt: optionalTime(run.FinishedAt),
		OmittedArtifactCount: int32(run.Omitted.Count), ResultsTruncated: run.ResultsTruncated,
		Preview: string(run.Preview), SlowMotionMs: int32(run.Selection.SlowMotion.Milliseconds()),
		Capture: captureView(run.Selection.Capture), RunPresetId: run.Preset.ID, RunPresetName: run.Preset.Name,
		ScheduledRunId: run.Schedule.ID, ScheduledRunName: run.Schedule.Name}
	view.TimeLimitAt, view.PausedMs = optionalTime(run.TimeLimitAt), float64(run.Paused.Milliseconds())
	if run.AuthStateLabel != "" {
		view.AuthState = &v1.TestRunAuthState{Id: run.Selection.AuthStateID, Label: run.AuthStateLabel}
	}
	if run.Failure.Code != "" {
		view.Failure = &v1.TestRunFailure{Code: string(run.Failure.Code), Message: run.Failure.Code.Message(), Detail: run.Failure.Detail}
	}
	if run.LaunchedBy.ID != "" {
		view.LaunchedBy = &v1.TestRunUser{UserId: run.LaunchedBy.ID, Name: run.LaunchedBy.Name}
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
