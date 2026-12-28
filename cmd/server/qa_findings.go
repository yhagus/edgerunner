package main

import (
	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
)

// newQAFindingService builds the service of QA Findings. The agent drafts them
// with the same use case.
func newQAFindingService(cfg *conf.Config, store *data.Store, artifacts *biz.ArtifactStore, git gitFeature, audit *biz.Auditor) *service.QAFindingService {
	return &service.QAFindingService{Chats: store, Projects: store, Findings: biz.QAFindingUsecase{Repo: store,
		Code:      biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: git.mirrors},
		Artifacts: artifacts, Audit: audit, Dashboard: cfg.WebAppUrl}}
}
