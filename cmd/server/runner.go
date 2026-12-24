package main

import (
	"context"
	"log/slog"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/docker"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/internal/workspace"
)

const (
	// keepSnapshots is how long the files of a commit stay on disk after
	// their last use.
	keepSnapshots = 24 * time.Hour
	// abandonedAfter tells a Workspace in use from one that a crash left. A
	// turn or run may take all of its timeout and its runner be idle for as
	// long again, whatever an administrator sets; the day is for the rest.
	abandonedAfter = 24*time.Hour + 2*biz.MaxRunnerTimeout
	// runnerStopTimeout bounds removing the runners at shutdown.
	runnerStopTimeout = 10 * time.Second
)

// runnerFeature is what agent turns and Test Runs are built from.
type runnerFeature struct {
	executor   *biz.LimitedRunners
	settings   biz.RunnerSettingsUsecase
	workspaces *workspace.Workspaces
	// sweep are the periodic jobs that remove containers left behind.
	sweep []biz.PeriodicJob
	// tools makes the Platform MCP tools that only read.
	tools biz.PlatformTools
	// close destroys the runners after the servers stop.
	close func()
}

func newRunnerFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, cache *data.Redis, audit *biz.Auditor, git gitFeature, secrets *biz.SecretCipher) (runnerFeature, error) {
	launcher, sweep, err := newLauncher(cfg, abandonedAfter, logger)
	if err != nil {
		return runnerFeature{}, err
	}
	executor := runner.NewExecutor(launcher, logger)
	settings := biz.RunnerSettingsUsecase{Repo: store, Audit: audit, Defaults: biz.RunnerSettings{
		MaxConcurrent: int(cfg.Runner.MaxConcurrent), TurnTimeout: time.Duration(cfg.Runner.TurnTimeoutSeconds) * time.Second,
		RunTimeout: time.Duration(cfg.Runner.RunTimeoutSeconds) * time.Second, IdleTimeout: time.Duration(cfg.Runner.IdleTimeoutSeconds) * time.Second,
		MaxPromptTurns: int(cfg.Runner.MaxPromptTurns), MaxPromptBudgetUSD: cfg.Runner.MaxPromptBudgetUsd}}
	limited := &biz.LimitedRunners{Runners: executor, Slots: &data.RunnerSlots{Redis: cache}, Settings: settings, Logger: logger}
	return runnerFeature{
		executor: limited,
		settings: settings,
		workspaces: &workspace.Workspaces{Root: cfg.WorkspaceRoot, Snapshots: git.mirrors, Assets: git.assetStore,
			KeepSnapshots: keepSnapshots, MaxAge: abandonedAfter},
		sweep: sweep,
		tools: biz.PlatformTools{Repositories: biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: git.mirrors},
			Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets}},
		close: func() {
			ctx, cancel := context.WithTimeout(context.Background(), runnerStopTimeout)
			defer cancel()
			if err := executor.Close(ctx); err != nil {
				logger.Error("runners left behind", "error", err)
			}
			if err := limited.Drain(ctx); err != nil { // The slots become free by themselves.
				logger.Warn("runner slots not released", "error", err)
			}
		},
	}, nil
}

// newLauncher returns what starts the containers of cfg.Runner.Executor, with
// the periodic jobs that clean up after it.
func newLauncher(cfg *conf.Config, maxAge time.Duration, logger *slog.Logger) (runner.Launcher, []biz.PeriodicJob, error) {
	if cfg.Runner.Executor == conf.RunnerExecutorFake { // conf allows it under APP_ENV=test only.
		logger.Warn("runners are fake: they follow scripts and isolate nothing")
		return &fake.Launcher{Dir: cfg.Runner.FakeDir, Logger: logger}, nil, nil
	}
	var allowed []protocol.Destination
	for _, network := range cfg.Runner.AllowedNetworks {
		destination, err := protocol.ParseDestination(network)
		if err != nil {
			return nil, nil, err
		}
		allowed = append(allowed, destination)
	}
	launcher, err := docker.New(docker.Options{Image: cfg.Runner.Image, Network: cfg.Runner.Network,
		WorkspaceRoot: cfg.WorkspaceRoot, HostWorkspaceRoot: cfg.Runner.HostWorkspaceRoot, Allow: allowed,
		Deny:   docker.Services(cfg.HttpAddr, cfg.GrpcAddr, cfg.DbAddr, cfg.RedisAddr),
		MaxAge: maxAge, Logger: logger.With("component", "runner")})
	if err != nil {
		return nil, nil, err
	}
	return launcher, []biz.PeriodicJob{launcher.SweepJob()}, nil
}
