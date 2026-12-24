package service

import (
	"context"
	"time"

	v1 "edgerunner/api/runner/v1"
	"edgerunner/internal/biz"
)

// RunnerSettingsService serves the guardrails of the runners.
type RunnerSettingsService struct {
	v1.UnimplementedRunnerSettingsServiceServer
	Settings biz.RunnerSettingsUsecase
}

func (s *RunnerSettingsService) GetRunnerSettings(ctx context.Context, _ *v1.GetRunnerSettingsRequest) (*v1.RunnerSettingsView, error) {
	settings, err := s.Settings.Current(ctx)
	if err != nil {
		return nil, err
	}
	return runnerSettingsView(settings), nil
}

func (s *RunnerSettingsService) UpdateRunnerSettings(ctx context.Context, in *v1.UpdateRunnerSettingsRequest) (*v1.RunnerSettingsView, error) {
	settings, err := s.Settings.Update(ctx, biz.RunnerSettingsPatch{MaxConcurrent: optionalInt(in.MaxConcurrent), MaxPromptTurns: optionalInt(in.MaxPromptTurns),
		TurnTimeout: optionalSeconds(in.TurnTimeoutSeconds), RunTimeout: optionalSeconds(in.RunTimeoutSeconds), IdleTimeout: optionalSeconds(in.IdleTimeoutSeconds),
		MaxPromptBudgetUSD: in.MaxPromptBudgetUsd})
	if err != nil {
		return nil, err
	}
	return runnerSettingsView(settings), nil
}

func optionalInt(n *int32) *int {
	if n == nil {
		return nil
	}
	return new(int(*n))
}

func optionalSeconds(n *int32) *time.Duration {
	if n == nil {
		return nil
	}
	return new(time.Duration(*n) * time.Second)
}

func runnerSettingsView(s biz.RunnerSettings) *v1.RunnerSettingsView {
	return &v1.RunnerSettingsView{MaxConcurrent: int32(s.MaxConcurrent), TurnTimeoutSeconds: int32(s.TurnTimeout / time.Second),
		RunTimeoutSeconds: int32(s.RunTimeout / time.Second), IdleTimeoutSeconds: int32(s.IdleTimeout / time.Second),
		MaxPromptTurns: int32(s.MaxPromptTurns), MaxPromptBudgetUsd: s.MaxPromptBudgetUSD, UpdatedAt: optionalTime(s.UpdatedAt)}
}
