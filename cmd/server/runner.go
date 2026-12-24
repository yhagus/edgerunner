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
	// abandonedAfter is added to the configured timeouts to tell a Workspace
	// in use from one that a crash left.
	abandonedAfter = 24 * time.Hour
	// runnerStopTimeout bounds removing the runners at shutdown.
	runnerStopTimeout = 10 * time.Second
)

// runnerFeature is what agent turns and Test Runs are built from.
type runnerFeature struct {
	executor   biz.RunnerExecutor
	workspaces *workspace.Workspaces
	// sweep are the periodic jobs that remove containers left behind.
	sweep []biz.PeriodicJob
	// tools makes the Platform MCP tools that only read.
	tools biz.PlatformTools
	// close destroys the runners after the servers stop.
	close func()
}

func newRunnerFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, git gitFeature, secrets *biz.SecretCipher) (runnerFeature, error) {
	longest := abandonedAfter
	for _, seconds := range []int32{cfg.Runner.TurnTimeoutSeconds, cfg.Runner.RunTimeoutSeconds, cfg.Runner.IdleTimeoutSeconds} {
		longest += time.Duration(seconds) * time.Second
	}
	launcher, sweep, err := newLauncher(cfg, longest, logger)
	if err != nil {
		return runnerFeature{}, err
	}
	executor := runner.NewExecutor(launcher, logger)
	return runnerFeature{
		executor: executor,
		workspaces: &workspace.Workspaces{Root: cfg.WorkspaceRoot, Snapshots: git.mirrors, Assets: git.assetStore,
			KeepSnapshots: keepSnapshots, MaxAge: longest},
		sweep: sweep,
		tools: biz.PlatformTools{Repositories: biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: git.mirrors},
			Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets}},
		close: func() {
			ctx, cancel := context.WithTimeout(context.Background(), runnerStopTimeout)
			defer cancel()
			if err := executor.Close(ctx); err != nil {
				logger.Error("runners left behind", "error", err)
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
