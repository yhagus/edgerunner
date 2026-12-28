package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// RunPresetService serves the Run Presets of a Project.
type RunPresetService struct {
	v1.UnimplementedRunPresetServiceServer
	Presets biz.RunPresetUsecase
}

func (s *RunPresetService) ListRunPresets(ctx context.Context, in *v1.ListRunPresetsRequest) (*v1.ListRunPresetsResponse, error) {
	presets, err := s.Presets.Repo.RunPresets(ctx, in.ProjectId, "")
	if err != nil {
		return nil, err
	}
	out := &v1.ListRunPresetsResponse{}
	for _, p := range presets {
		out.Items = append(out.Items, runPresetView(p))
	}
	return out, nil
}

func (s *RunPresetService) GetRunPreset(ctx context.Context, in *v1.GetRunPresetRequest) (*v1.RunPresetView, error) {
	return viewPreset(s.Presets.Find(ctx, in.ProjectId, in.Id))
}

func (s *RunPresetService) CreateRunPreset(ctx context.Context, in *v1.CreateRunPresetRequest) (*v1.RunPresetView, error) {
	return viewPreset(s.Presets.Create(ctx, Current(ctx).Profile, in.ProjectId, biz.RunPresetPatch{Name: &in.Name, Description: &in.Description, EnvironmentID: &in.TargetEnvironmentId,
		Mode: new(biz.PlaywrightMode(in.Mode)), Files: &in.Files, Tags: &in.Tags, Retries: new(int(in.Retries)),
		SlowMotion: new(time.Duration(in.SlowMotionMs) * time.Millisecond), Capture: captureSettings(in.Capture), AuthStateID: &in.AuthStateId}))
}

func (s *RunPresetService) UpdateRunPreset(ctx context.Context, in *v1.UpdateRunPresetRequest) (*v1.RunPresetView, error) {
	patch := biz.RunPresetPatch{Name: in.Name, Description: in.Description, EnvironmentID: in.TargetEnvironmentId,
		Retries: optionalInt(in.Retries), Capture: captureSettings(in.Capture), AuthStateID: in.AuthStateId}
	if in.Mode != nil {
		patch.Mode = new(biz.PlaywrightMode(*in.Mode))
	}
	if in.Files != nil {
		patch.Files = &in.Files.Values
	}
	if in.Tags != nil {
		patch.Tags = &in.Tags.Values
	}
	if in.SlowMotionMs != nil {
		patch.SlowMotion = new(time.Duration(*in.SlowMotionMs) * time.Millisecond)
	}
	return viewPreset(s.Presets.Update(ctx, Current(ctx).Profile, in.ProjectId, in.Id, patch))
}

func (s *RunPresetService) DeleteRunPreset(ctx context.Context, in *v1.DeleteRunPresetRequest) (*v1.DeleteRunPresetResponse, error) {
	if err := s.Presets.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteRunPresetResponse{}, nil
}

func (s *RunPresetService) LaunchRunPreset(ctx context.Context, in *v1.LaunchRunPresetRequest) (*v1.TestRunView, error) {
	overrides, err := branchOverrides(in.BranchOverrides)
	if err != nil {
		return nil, err
	}
	run, err := s.Presets.Launch(ctx, in.ProjectId, in.Id, biz.RunPresetLaunch{Mode: biz.PlaywrightMode(in.Mode), BranchOverrides: overrides, LaunchedBy: Current(ctx).Profile.ID})
	if err != nil {
		return nil, err
	}
	return testRunView(run, Current(ctx).Profile, nil), nil
}

// captureSettings returns nil for a request that leaves them out.
func captureSettings(in *v1.CaptureSettings) *biz.CaptureSettings {
	if in == nil {
		return nil
	}
	return &biz.CaptureSettings{Trace: biz.CaptureMode(in.Trace), Video: biz.CaptureMode(in.Video), Screenshots: biz.CaptureMode(in.Screenshots)}
}

func viewPreset(p biz.RunPreset, err error) (*v1.RunPresetView, error) {
	if err != nil {
		return nil, err
	}
	return runPresetView(p), nil
}

func runPresetView(p biz.RunPreset) *v1.RunPresetView {
	view := &v1.RunPresetView{Id: p.ID, ProjectId: p.ProjectID, Name: p.Name, Description: p.Description,
		TargetEnvironmentId: p.EnvironmentID, TargetEnvironmentName: p.EnvironmentName, Mode: string(p.Selection.Mode), Files: p.Selection.Files, Tags: p.Selection.Tags,
		Retries: int32(p.Selection.Retries), SlowMotionMs: int32(p.Selection.SlowMotion.Milliseconds()), Capture: captureView(p.Selection.Capture),
		CreatedAt: timestamppb.New(p.CreatedAt), UpdatedAt: timestamppb.New(p.UpdatedAt)}
	if p.AuthStateLabel != "" {
		view.AuthState = &v1.TestRunAuthState{Id: p.Selection.AuthStateID, Label: p.AuthStateLabel}
	}
	return view
}
