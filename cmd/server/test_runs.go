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
	service *service.TestRunService
	worker  *data.TestRunServer
	// recover ends the runs that a crash left.
	recover biz.PeriodicJob
	// close releases the queue connection after the servers stop.
	close func()
}

// newTestRunFeature wires Test Runs. The caller closes the result after the
// servers stop.
func newTestRunFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, git gitFeature, runners runnerFeature, secrets *biz.SecretCipher,
	artifacts *biz.ArtifactStore, live biz.LiveEvents, leases biz.Leases, auth *biz.AuthUsecase, audit *biz.Auditor, jobs biz.JobRecorder) testRunFeature {
	timeout := time.Duration(cfg.Runner.RunTimeoutSeconds) * time.Second
	queue := data.NewTestRunQueue(cfg.RedisAddr, int(cfg.RedisDb), timeout+biz.TestRunOverhead)
	worker := biz.TestRunWorker{Repo: store, Environments: store, Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets},
		Runners: runners.executor, Workspaces: runners.workspaces, Artifacts: artifacts, Events: live, Leases: leases, Queue: queue, Timeout: timeout,
		Limits: biz.ArtifactLimits{Files: int(cfg.Artifacts.RunMaxFiles), Bytes: int64(cfg.Artifacts.RunMaxMb) << 20}, Logger: logger, Jobs: jobs}
	runs := biz.TestRunUsecase{Repo: store, Branches: biz.BranchMappingUsecase{Repo: store, Commits: git.mirrors}, Queue: queue, Leases: leases,
		Events: live, Artifacts: artifacts, Worker: worker, Audit: audit, Logger: logger}
	return testRunFeature{
		service: &service.TestRunService{Runs: runs, Auth: auth},
		worker:  data.NewTestRunServer(cfg.RedisAddr, int(cfg.RedisDb), int(cfg.Runner.MaxConcurrent), logger, worker.Execute),
		recover: worker.RecoverJob(),
		close:   func() { queue.Close() },
	}
}
