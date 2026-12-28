package main

import (
	"log/slog"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
)

// testRunFeature is the service of Test Runs with the worker that executes
// them.
type testRunFeature struct {
	service    *service.TestRunService
	takeovers  *service.InteractiveTakeoverService
	authStates *service.BrowserAuthStateService
	worker     *data.TaskWorker
	// tools are the Platform MCP tools that run Playwright.
	tools biz.TurnTools
	// recover ends the runs that a crash left.
	recover biz.PeriodicJob
	// close releases the queue connection after the servers stop.
	close func()
}

// newTestRunFeature wires Test Runs. The caller closes the result after the
// servers stop.
func newTestRunFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, cache *data.Redis, secrets *biz.SecretCipher, auth *biz.AuthUsecase,
	artifacts *biz.ArtifactStore, git gitFeature, runners runnerFeature, jobs biz.JobRecorder) testRunFeature {
	live, leases := &data.LiveEvents{Redis: cache}, &data.Leases{Redis: cache}
	queue := data.NewTestRunQueue(cfg.RedisAddr, int(cfg.RedisDb))
	takeovers := &data.Takeovers{Redis: cache, TTL: time.Duration(cfg.TakeoverLockTtlSeconds) * time.Second,
		Grace: time.Duration(cfg.TakeoverReconnectGraceSeconds) * time.Second}
	authStates, requests := biz.BrowserAuthStateUsecase{Repo: store, Cipher: secrets, Audit: auth.Audit}, &data.AuthStateRequests{Redis: cache, Logger: logger}
	worker := biz.TestRunWorker{Repo: store, Environments: store, Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets},
		Runners: runners.executor, Workspaces: runners.workspaces, Artifacts: artifacts, Events: live, Leases: leases, Queue: queue, Screens: &data.Screens{Redis: cache},
		Takeovers: takeovers, AuthStates: authStates, AuthStateRequests: requests, Access: auth, Users: store,
		Limits: biz.ArtifactLimits{Files: int(cfg.Artifacts.RunMaxFiles), Bytes: int64(cfg.Artifacts.RunMaxMb) << 20}, Logger: logger, Jobs: jobs}
	runs := biz.TestRunUsecase{Repo: store, Branches: biz.BranchMappingUsecase{Repo: store, Commits: git.mirrors}, Queue: queue, Leases: leases,
		Events: live, Takeovers: takeovers, AuthStates: authStates, AuthStateRequests: requests, Artifacts: artifacts, Users: store, Worker: worker, Audit: auth.Audit, Logger: logger}
	return testRunFeature{
		service:    &service.TestRunService{Runs: runs, Auth: auth, Chats: store, Projects: store, Drafts: store, Shares: store, WebAppURL: cfg.WebAppUrl, PublicReportsEnabled: cfg.AppEnv == "test", Environments: store, Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets}},
		takeovers:  &service.InteractiveTakeoverService{Runs: runs},
		authStates: &service.BrowserAuthStateService{Runs: runs},
		worker:     data.NewTestRunWorker(cfg.RedisAddr, int(cfg.RedisDb), logger, worker.Execute),
		tools:      runs.ForTurn,
		recover:    worker.RecoverJob(),
		close:      func() { queue.Close() },
	}
}
