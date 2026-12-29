package main

import (
	"log/slog"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/gitstore"
	"edgerunner/internal/service"
)

// newArtifactStore opens the storage of the configured driver.
func newArtifactStore(cfg *conf.Artifacts, store *data.Store) (*biz.ArtifactStore, error) {
	blobs, err := data.OpenBlobs(cfg)
	if err != nil {
		return nil, err
	}
	return &biz.ArtifactStore{Repo: store, Blobs: blobs, Driver: cfg.Driver,
		Retention: time.Duration(cfg.RetentionDays) * 24 * time.Hour}, nil
}

// newUserServices builds the user and role services on the Standard use
// cases. Ending sessions goes through auth.
func newUserServices(store *data.Store, auth *biz.AuthUsecase, audit *biz.Auditor) (*service.UserService, *service.RoleService) {
	users := &service.UserService{Usecase: biz.UserUsecase{Repo: store, Auth: auth, Audit: audit}}
	roles := &service.RoleService{Roles: biz.RoleUsecase{Repo: store, Audit: audit}}
	return users, roles
}

// newProjectMemberService builds the service that shares Projects, and what stops
// the work of who is removed from one.
func newProjectMemberService(store *data.Store, auth *biz.AuthUsecase, chats biz.ChatUsecase, runs biz.TestRunUsecase, logger *slog.Logger) (*service.ProjectMemberService, biz.LostAccess) {
	lost := biz.LostAccess{Repo: store, Changes: auth.Changes, Chats: chats, Runs: runs, Logger: logger}
	return &service.ProjectMemberService{Members: biz.ProjectMemberUsecase{Repo: store, Lost: lost, Audit: auth.Audit, Logger: logger}}, lost
}

// newAuthProfileServices builds the two Auth Profile services on one use case.
func newAuthProfileServices(store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor) (*service.SharedAuthProfileService, *service.PersonalAuthProfileService) {
	profiles := biz.AuthProfileUsecase{Repo: store, Secrets: secrets, Audit: audit}
	return &service.SharedAuthProfileService{Profiles: profiles}, &service.PersonalAuthProfileService{Profiles: profiles}
}

// newMCPCatalogService builds the service administrators manage the MCP
// Catalog with.
func newMCPCatalogService(store *data.Store, audit *biz.Auditor) *service.MCPCatalogService {
	return &service.MCPCatalogService{Catalog: biz.MCPCatalogUsecase{Repo: store, Audit: audit}}
}

// newAgentProfileService builds the service users manage their own Agent
// Profile with.
func newAgentProfileService(store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor) *service.AgentProfileService {
	return &service.AgentProfileService{Profiles: biz.AgentProfileUsecase{Repo: store, Secrets: secrets, Audit: audit}}
}

// newEnvironmentSecretService builds the service users set Environment
// Secrets with.
func newEnvironmentSecretService(store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor) *service.EnvironmentSecretService {
	return &service.EnvironmentSecretService{Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: secrets, Audit: audit}}
}

// gitFeature holds the Project services and the worker that keeps their
// mirrors in sync.
type gitFeature struct {
	projects     *service.ProjectService
	credentials  *service.GitCredentialService
	repositories *service.TrackedRepositoryService
	assets       *service.QAAssetService
	explorer     *service.RepositoryExplorerService
	environments *service.TargetEnvironmentService
	// mirrors and assetStore are what Workspaces are made of.
	mirrors    *gitstore.Mirrors
	assetStore gitstore.Assets
	worker     *data.TaskWorker
	// syncDue queues the syncs that worker runs.
	syncDue biz.PeriodicJob
	// close releases the queue connection after the servers stop.
	close func()
}

// newGitFeature wires everything that touches Git repositories. The caller
// closes the result after the servers stop.
func newGitFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor, jobs biz.JobRecorder) (gitFeature, error) {
	mirrors, err := gitstore.NewMirrors(cfg.GitMirrorRoot, gitstore.Options{
		CAFile: cfg.GitCaFile, KnownHostsFile: cfg.GitSshKnownHosts, AllowLocalRemotes: cfg.GitAllowLocalRemotes})
	if err != nil {
		return gitFeature{}, err
	}
	interval, timeout := time.Duration(cfg.GitSyncIntervalSeconds)*time.Second, time.Duration(cfg.GitSyncTimeoutSeconds)*time.Second
	queue := data.NewGitSyncQueue(cfg.RedisAddr, int(cfg.RedisDb), timeout)
	syncs := biz.GitSyncUsecase{Repo: store, Mirrors: mirrors, Cipher: secrets, Queue: queue, Logger: logger,
		Timeout: timeout, Interval: interval, Jobs: jobs}
	assets := gitstore.Assets{Root: cfg.QaAssetRoot, Lock: store.LockProject}
	return gitFeature{
		projects: &service.ProjectService{WebAppURL: cfg.WebAppUrl, Projects: biz.ProjectUsecase{
			Repo: store, Assets: assets, Mirrors: mirrors, Audit: audit, Logger: logger}},
		credentials: &service.GitCredentialService{Credentials: biz.GitCredentialUsecase{Repo: store, Cipher: secrets, Audit: audit}},
		repositories: &service.TrackedRepositoryService{Repositories: biz.TrackedRepositoryUsecase{
			Repo: store, Credentials: store, Mirrors: mirrors, Syncs: biz.SyncRequester{Repo: store, Queue: queue},
			Audit: audit, Logger: logger, AllowLocalRemotes: cfg.GitAllowLocalRemotes}},
		assets:   &service.QAAssetService{Assets: biz.AssetUsecase{Reader: assets, Writer: assets, Audit: audit}, Chats: store},
		explorer: &service.RepositoryExplorerService{Explorer: biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: mirrors}},
		environments: &service.TargetEnvironmentService{
			Environments: biz.TargetEnvironmentUsecase{Repo: store, Audit: audit},
			Branches:     biz.BranchMappingUsecase{Repo: store, Commits: mirrors, Audit: audit}},
		mirrors: mirrors, assetStore: assets,
		worker:  data.NewGitSyncWorker(cfg.RedisAddr, int(cfg.RedisDb), logger, syncs.Sync),
		syncDue: syncs.DueJob(),
		close:   func() { queue.Close() },
	}, nil
}
