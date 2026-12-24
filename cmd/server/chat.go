package main

import (
	"log/slog"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
)

// chatFeature serves Chat Threads and runs their turns.
type chatFeature struct {
	threads *service.ChatThreadService
	worker  *data.ChatTurnWorker
	jobs    []biz.PeriodicJob
	// close releases the queue connection after the servers stop.
	close func()
}

// newChatFeature wires the Chat Threads. tools are the Platform MCP tools that
// other features add to every turn.
func newChatFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, cache *data.Redis, secrets *biz.SecretCipher, auth *biz.AuthUsecase,
	artifacts *biz.ArtifactStore, git gitFeature, runners runnerFeature, jobs biz.JobRecorder, tools ...biz.TurnTools) chatFeature {
	timeout := time.Duration(cfg.Runner.TurnTimeoutSeconds) * time.Second
	queue := data.NewChatTurnQueue(cfg.RedisAddr, int(cfg.RedisDb), timeout+biz.ChatTurnMargin)
	authProfiles := biz.AuthProfileUsecase{Repo: store, Secrets: secrets, Audit: auth.Audit}
	leases, events := &data.Leases{Redis: cache}, &data.LiveEvents{Redis: cache}
	turns := &biz.ChatTurnRunner{
		Repo: store, Runners: runners.executor, Workspaces: runners.workspaces, Assets: git.assetStore,
		AuthProfiles: authProfiles, AgentProfiles: biz.AgentProfileUsecase{Repo: store, Secrets: secrets},
		Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets}, Transcripts: artifacts,
		Queue: queue, Leases: leases, Events: events,
		Tools:   append([]biz.TurnTools{runners.tools.ForScope}, tools...),
		Timeout: timeout, MaxModelCalls: int(cfg.Runner.MaxPromptTurns), Logger: logger.With("component", "chat"), Jobs: jobs,
	}
	return chatFeature{
		threads: &service.ChatThreadService{Auth: auth, Chats: biz.ChatUsecase{
			Repo: store, Refs: biz.BranchMappingUsecase{Repo: store, Commits: git.mirrors}, AuthProfiles: authProfiles,
			Queue: queue, Leases: leases, Events: events, Transcripts: artifacts, Audit: auth.Audit, Logger: logger}},
		worker: data.NewChatTurnWorker(cfg.RedisAddr, int(cfg.RedisDb), int(cfg.Runner.MaxConcurrent), logger, turns.Run),
		jobs:   []biz.PeriodicJob{turns.RecoverJob(), turns.CleanUpJob()},
		close:  func() { queue.Close() },
	}
}
