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

// newUserServices builds the user and role services on the Standard use
// cases. Ending sessions goes through auth.
func newUserServices(store *data.Store, auth *biz.AuthUsecase, audit *biz.Auditor) (*service.UserService, *service.RoleService) {
	users := &service.UserService{Usecase: biz.UserUsecase{Repo: store, Auth: auth, Audit: audit}}
	roles := &service.RoleService{Roles: biz.RoleUsecase{Repo: store, Audit: audit}}
	return users, roles
}

// gitFeature holds the Project services and the worker that keeps their
// mirrors in sync.
type gitFeature struct {
	projects     *service.ProjectService
	credentials  *service.GitCredentialService
	repositories *service.TrackedRepositoryService
	worker       *data.GitSyncWorker
	// close releases the queue connection after the servers stop.
	close func()
}

func newGitFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, secrets *biz.SecretCipher, audit *biz.Auditor, jobs biz.JobRecorder) (gitFeature, error) {
	mirrors, err := gitstore.NewMirrors(cfg.GitMirrorRoot, gitstore.Options{
		CAFile: cfg.GitCaFile, KnownHostsFile: cfg.GitSshKnownHosts, AllowFileRemotes: cfg.GitAllowFileRemotes})
	if err != nil {
		return gitFeature{}, err
	}
	interval, timeout := time.Duration(cfg.GitSyncIntervalSeconds)*time.Second, time.Duration(cfg.GitSyncTimeoutSeconds)*time.Second
	queue := data.NewGitSyncQueue(cfg.RedisAddr, int(cfg.RedisDb), timeout)
	return gitFeature{
		projects: &service.ProjectService{Projects: biz.ProjectUsecase{
			Repo: store, Assets: gitstore.Assets{Root: cfg.QaAssetRoot}, Mirrors: mirrors, Audit: audit, Logger: logger}},
		credentials: &service.GitCredentialService{Credentials: biz.GitCredentialUsecase{Repo: store, Cipher: secrets, Audit: audit}},
		repositories: &service.TrackedRepositoryService{Repositories: biz.TrackedRepositoryUsecase{
			Repo: store, Credentials: store, Mirrors: mirrors, Syncs: biz.SyncRequester{Repo: store, Queue: queue},
			Audit: audit, Logger: logger, AllowFileRemotes: cfg.GitAllowFileRemotes}},
		worker: data.NewGitSyncWorker(cfg.RedisAddr, int(cfg.RedisDb), interval, logger, biz.GitSyncUsecase{
			Repo: store, Mirrors: mirrors, Cipher: secrets, Queue: queue, Logger: logger, Timeout: timeout, Interval: interval, Jobs: jobs}),
		close: func() { queue.Close() },
	}, nil
}
