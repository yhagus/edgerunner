package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/fake"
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
	// tools makes the Platform MCP tools that only read.
	tools biz.PlatformTools
	// close destroys the runners after the servers stop.
	close func()
}

func newRunnerFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, git gitFeature, secrets *biz.SecretCipher) runnerFeature {
	executor := runner.NewExecutor(newLauncher(cfg.Runner, logger), logger)
	longest := abandonedAfter
	for _, seconds := range []int32{cfg.Runner.TurnTimeoutSeconds, cfg.Runner.RunTimeoutSeconds, cfg.Runner.IdleTimeoutSeconds} {
		longest += time.Duration(seconds) * time.Second
	}
	return runnerFeature{
		executor: executor,
		workspaces: &workspace.Workspaces{Root: cfg.WorkspaceRoot, Snapshots: git.mirrors, Assets: git.assetStore,
			KeepSnapshots: keepSnapshots, MaxAge: longest},
		tools: biz.PlatformTools{Repositories: biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: git.mirrors},
			Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets}},
		close: func() {
			ctx, cancel := context.WithTimeout(context.Background(), runnerStopTimeout)
			defer cancel()
			if err := executor.Close(ctx); err != nil {
				logger.Error("runners left behind", "error", err)
			}
		},
	}
}

// newLauncher returns what starts the containers of cfg.Executor.
func newLauncher(cfg *conf.Runner, logger *slog.Logger) runner.Launcher {
	if cfg.Executor == conf.RunnerExecutorFake { // conf allows it under APP_ENV=test only.
		logger.Warn("runners are fake: they follow scripts and isolate nothing")
		return &fake.Launcher{Dir: cfg.FakeDir, Logger: logger}
	}
	return missingLauncher{}
}

// missingLauncher stands in for the Docker launcher until it exists.
type missingLauncher struct{}

func (missingLauncher) Launch(context.Context, runner.ContainerSpec) (runner.Container, error) {
	return runner.Container{}, errors.New("the Docker runner is not implemented yet")
}
