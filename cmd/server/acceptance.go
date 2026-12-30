package main

import (
	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
)

// acceptanceFeature is the services of Acceptance Reviews.
type acceptanceFeature struct {
	reviews      *service.AcceptanceReviewService
	verification *service.VerificationService
	progress     *service.ProgressService
	decisions    *service.DecisionService
	completions  *service.CompletionService
}

func newAcceptanceFeature(store *data.Store, audit *biz.Auditor) acceptanceFeature {
	f := acceptanceFeature{
		reviews:      &service.AcceptanceReviewService{Reviews: biz.AcceptanceReviewUsecase{Repo: store, Library: store, Audit: audit}},
		verification: &service.VerificationService{Verification: biz.VerificationUsecase{Repo: store, Reviews: store, Audit: audit}},
		decisions:    &service.DecisionService{Decisions: biz.DecisionUsecase{Repo: store, Reviews: store, Audit: audit}},
	}
	progress := biz.ProgressUsecase{Repo: store, Reviews: store, Audit: audit}
	f.progress = &service.ProgressService{Progress: progress,
		Overview: biz.OverviewUsecase{Progress: progress, Decisions: f.decisions.Decisions}}
	f.completions = &service.CompletionService{Completion: biz.CompletionUsecase{Repo: store, Audit: audit},
		Reviews: f.reviews, Verification: f.verification, Progress: f.progress, Decisions: f.decisions}
	return f
}
