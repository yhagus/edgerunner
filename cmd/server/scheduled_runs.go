package main

import (
	"log/slog"
	_ "time/tzdata" // The time zones of schedules, for hosts without them.

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/service"
	"edgerunner/internal/webhook"
)

// scheduledRunFeature holds the services of Run Presets and Scheduled Runs, and
// what launches and reports the scheduled ones.
type scheduledRunFeature struct {
	presets *service.RunPresetService
	service *service.ScheduledRunService
	// webhooks sends the messages about failed runs.
	webhooks *data.WebhookServer
	jobs     []biz.PeriodicJob
	// close releases the queue connection after the servers stop.
	close func()
}

// newScheduledRunFeature wires Run Presets and Scheduled Runs, which launch
// their runs through runs. The caller closes the result after the servers stop.
func newScheduledRunFeature(cfg *conf.Config, logger *slog.Logger, store *data.Store, secrets *biz.SecretCipher, runs biz.TestRunUsecase, audit *biz.Auditor) scheduledRunFeature {
	presets := biz.RunPresetUsecase{Repo: store, Runs: runs, Audit: audit}
	schedules := biz.ScheduledRunUsecase{Repo: store, Presets: presets, Users: store, Cipher: secrets, Audit: audit, AllowLocalWebhooks: cfg.WebhookAllowLocalReceivers}
	queue := data.NewWebhookQueue(cfg.RedisAddr, int(cfg.RedisDb))
	webhooks := biz.WebhookWorker{Repo: store, Queue: queue, Sender: webhook.NewSender(cfg.WebhookAllowLocalReceivers), Cipher: secrets,
		Logger: logger, Dashboard: cfg.WebAppUrl}
	return scheduledRunFeature{
		presets:  &service.RunPresetService{Presets: presets},
		service:  &service.ScheduledRunService{Schedules: schedules},
		webhooks: data.NewWebhookServer(cfg.RedisAddr, int(cfg.RedisDb), logger, webhooks.Deliver),
		jobs:     []biz.PeriodicJob{schedules.DispatchJob(), webhooks.QueueJob()},
		close:    func() { queue.Close() },
	}
}
