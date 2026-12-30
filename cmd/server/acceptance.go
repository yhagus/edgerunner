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

// newReportService is apart from acceptanceFeature because the chat needs its
// agent tools.
func newReportService(store *data.Store, audit *biz.Auditor, assistance biz.AcceptanceAssistanceUsecase,
	artifacts *biz.ArtifactStore, cipher *biz.SecretCipher) *service.ReportService {
	return &service.ReportService{Reports: biz.ReportUsecase{Repo: store,
		Progress:  biz.ProgressUsecase{Repo: store, Reviews: store, Audit: audit},
		Decisions: biz.DecisionUsecase{Repo: store, Reviews: store, Audit: audit},
		Encode:    service.EncodeReportSnapshot, Digest: service.DigestReportSnapshot,
		Texts: service.ReportTexts, Recipient: service.ReportRecipient, Records: store, Artifacts: artifacts,
		Text: biz.PublicationTextChecker{Environments: store,
			Secrets: biz.EnvironmentSecretUsecase{Repo: store, Cipher: cipher}},
		Assistance: assistance, Audit: audit}}
}

// newReportSchedules returns the service of report schedules and the job that
// prepares their drafts.
func newReportSchedules(store *data.Store, audit *biz.Auditor, reports biz.ReportUsecase) (*service.ReportScheduleService, biz.PeriodicJob) {
	schedules := biz.ReportScheduleUsecase{Repo: store, Reports: reports, Users: store, Audit: audit}
	return &service.ReportScheduleService{Schedules: schedules}, schedules.DispatchJob()
}
