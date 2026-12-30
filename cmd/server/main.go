package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
	"edgerunner/internal/mail"
	"edgerunner/internal/server"
	"edgerunner/internal/service"
	"edgerunner/internal/telemetry"
)

// appName names the application in logs and traces.
const appName = "edgerunner"

// Roles selected by the first argument: none runs both, "api" serves requests
// only and "worker" runs background processing only.
const (
	roleAPI    = "api"
	roleWorker = "worker"
)

func main() {
	role, err := parseRole(os.Args[1:])
	if err != nil {
		slog.Error("invalid arguments", "error", err)
		os.Exit(2)
	}
	cfg, err := conf.Load()
	if err != nil {
		logger := slog.Default()
		if os.Getenv("APP_ENV") == "production" {
			logger = newLogger("production", slog.LevelInfo)
		}
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.LogLevel)) // Validated by conf.Load.
	logger := newLogger(cfg.AppEnv, level)
	slog.SetDefault(logger)
	if err := run(cfg, logger, role); err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func parseRole(args []string) (string, error) {
	switch {
	case len(args) == 0:
		return "", nil
	case len(args) == 1 && (args[0] == roleAPI || args[0] == roleWorker):
		return args[0], nil
	default:
		return "", fmt.Errorf("usage: server [%s|%s]", roleAPI, roleWorker)
	}
}

func run(cfg *conf.Config, logger *slog.Logger, role string) error {
	logger.Debug("configuration loaded", "role", role)
	pool, err := data.Open(cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	cache := data.OpenRedis(cfg.RedisAddr, int(cfg.RedisDb))
	defer cache.Close()
	health := &service.HealthService{Redis: cache.Ping, Database: pool.PingContext}
	store, err := data.NewStore(pool)
	if err != nil {
		return err
	}
	audit := &biz.Auditor{Repo: store, Logger: logger, Context: service.AuditContext}
	auth := &service.AuthService{SecureCookies: cfg.AppEnv == "production", Auth: &biz.AuthUsecase{
		Repo: store, Cache: cache, Audit: audit, Changes: &data.AccessChanges{Redis: cache}, Secret: []byte(cfg.JwtSecret), RequireVerified: cfg.EmailVerificationEnabled,
		AccessTTL: time.Duration(cfg.AccessTokenSeconds) * time.Second, RefreshTTL: time.Duration(cfg.RefreshTokenSeconds) * time.Second, AbsoluteTTL: time.Duration(cfg.SessionAbsoluteSeconds) * time.Second,
	}}
	users, roles := newUserServices(store, auth.Auth, audit)
	auth.Users = users
	outbox, err := newOutbox(cfg, logger)
	if err != nil {
		return err
	}
	auth.Accounts = biz.AccountUsecase{Repo: store, Outbox: outbox, Auth: auth.Auth, Audit: audit,
		SelfRegistration: cfg.SelfRegistrationEnabled, VerifyOnRegister: cfg.EmailVerificationEnabled,
		VerificationTTL: time.Duration(cfg.EmailVerificationSeconds) * time.Second,
		ResetTTL:        time.Duration(cfg.PasswordResetSeconds) * time.Second}
	secrets, err := newSecretCipher(cfg, logger)
	if err != nil {
		return err
	}
	sharedAuthProfiles, personalAuthProfiles := newAuthProfileServices(store, secrets, audit)
	guard := server.NewGuard(cfg, cache)
	tel, err := telemetry.New(context.Background(), appName, cfg.OtlpEndpoint)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), telemetry.ShutdownTimeout)
		defer cancel()
		if err := tel.Shutdown(ctx); err != nil {
			logger.Warn("telemetry flush failed", "error", err)
		}
	}()
	observer := server.NewObserver(cfg, tel.Metrics)
	artifacts, err := newArtifactStore(cfg.Artifacts, store)
	if err != nil {
		return err
	}
	git, err := newGitFeature(cfg, logger, store, secrets, audit, tel.Metrics)
	if err != nil {
		return err
	}
	defer git.close()
	runners, err := newRunnerFeature(cfg, logger, store, cache, audit, git, secrets)
	if err != nil {
		return err
	}
	defer runners.close()
	testRuns := newTestRunFeature(cfg, logger, store, cache, secrets, auth.Auth, artifacts, git, runners, tel.Metrics)
	defer testRuns.close()
	schedules := newScheduledRunFeature(cfg, logger, store, secrets, testRuns.service.Runs, audit)
	defer schedules.close()
	findings := newQAFindingService(cfg, store, artifacts, git, audit, secrets, testRuns.service.Runs, auth.Auth)
	imports := biz.AcceptanceImportUsecase{Repo: store, Reviews: store, Library: store, Audit: audit}
	assets := &biz.AssetIndex{Assets: git.assetStore}
	assistance := biz.AcceptanceAssistanceUsecase{Repo: store, Reviews: store, Verification: biz.VerificationUsecase{Repo: store, Reviews: store, Audit: audit},
		Decisions: store, Index: assets, Audit: audit}
	impacts := biz.ChangeImpactUsecase{Repo: store, Assistance: assistance, Code: biz.RepositoryExplorerUsecase{Repositories: store, Mirrors: git.mirrors},
		Runs: testRuns.service.Runs, Evidence: store, Audit: audit}
	chat := newChatFeature(cfg, logger, store, cache, secrets, auth.Auth, artifacts, git, runners, tel.Metrics, testRuns.tools, findings.Findings.ForTurn, imports.ForTurn, assistance.ForTurn, impacts.ForTurn)
	defer chat.close()
	members, lostAccess := newProjectMemberService(store, auth.Auth, chat.threads.Chats, testRuns.service.Runs, logger)
	services := server.Services{Health: health, Auth: auth, Users: users, Roles: roles,
		SharedAuthProfiles: sharedAuthProfiles, PersonalAuthProfiles: personalAuthProfiles,
		MCPCatalog: newMCPCatalogService(store, audit), AgentProfile: newAgentProfileService(store, secrets, audit),
		Projects: git.projects, ProjectMembers: members, GitCredentials: git.credentials, TrackedRepositories: git.repositories, QAAssets: git.assets,
		RepositoryExplorer: git.explorer, TargetEnvironments: git.environments, EnvironmentSecrets: newEnvironmentSecretService(store, secrets, audit),
		Artifacts: &service.ArtifactService{Store: artifacts, Auth: auth.Auth},
		TestRuns:  testRuns.service,

		InteractiveTakeovers: testRuns.takeovers, BrowserAuthStates: testRuns.authStates,

		ChatThreads:    chat.threads,
		RunnerSettings: &service.RunnerSettingsService{Settings: runners.settings}, Usage: &service.UsageService{Usage: store},
		QAFindings:           findings,
		BusinessRequirements: &service.BusinessRequirementService{Requirements: biz.BusinessRequirementUsecase{Repo: store, Audit: audit}},
		AcceptanceImports:    &service.AcceptanceImportService{Imports: imports},
		AcceptanceAssistance: &service.AcceptanceAssistanceService{Assistance: assistance},
		ChangeImpacts:        &service.ChangeImpactService{Impacts: impacts},
		AcceptanceReviews:    &service.AcceptanceReviewService{Reviews: biz.AcceptanceReviewUsecase{Repo: store, Library: store, Audit: audit}},
		Verification:         &service.VerificationService{Verification: biz.VerificationUsecase{Repo: store, Reviews: store, Audit: audit}},
		Progress: &service.ProgressService{
			Progress: biz.ProgressUsecase{Repo: store, Reviews: store, Audit: audit},
			Overview: biz.OverviewUsecase{Progress: biz.ProgressUsecase{Repo: store, Reviews: store, Audit: audit},
				Decisions: biz.DecisionUsecase{Repo: store, Reviews: store, Audit: audit}},
		},
		Decisions:  &service.DecisionService{Decisions: biz.DecisionUsecase{Repo: store, Reviews: store, Audit: audit}},
		Scenarios:  &service.ScenarioService{Index: assets},
		RunPresets: schedules.presets, ScheduledRuns: schedules.service,
		Raw: slices.Concat(server.ArtifactRoutes(artifacts, cfg.CorsOrigins), server.TestRunRoutes(testRuns.service.Runs, cfg.CorsOrigins),
			server.ChatRoutes(chat.threads.Chats))}
	var servers []transport.Server
	if role != roleWorker {
		servers = append(servers, server.NewTransports(cfg, services, guard, observer)...)
	}
	if role != roleAPI {
		runners.warnUnavailable(context.Background(), logger)
		periodic := slices.Concat([]biz.PeriodicJob{artifacts.RetentionJob(), git.syncDue, runners.workspaces.CleanUpJob(), testRuns.recover, lostAccess.StopJob()},
			runners.sweep, chat.jobs, schedules.jobs)
		worker, cleanup := newWorker(cfg, logger, store, outbox, tel.Metrics, periodic)
		defer cleanup()
		servers = append(servers, worker, git.worker, testRuns.worker, chat.worker, schedules.webhooks)
	}
	app := kratos.New(
		kratos.Name(appName),
		kratos.Logger(logger),
		kratos.Server(servers...),
		kratos.StopTimeout(15*time.Second),
	)
	return app.Run()
}

// newOutbox encrypts pending mail with OUTBOX_ENCRYPTION_KEY.
func newOutbox(cfg *conf.Config, logger *slog.Logger) (*biz.Outbox, error) {
	key, err := encryptionKey("OUTBOX_ENCRYPTION_KEY", cfg.OutboxEncryptionKey, logger)
	if err != nil {
		return nil, err
	}
	return biz.NewOutbox(key)
}

// newSecretCipher encrypts stored credentials and secrets with
// SECRETS_ENCRYPTION_KEY.
func newSecretCipher(cfg *conf.Config, logger *slog.Logger) (*biz.SecretCipher, error) {
	key, err := encryptionKey("SECRETS_ENCRYPTION_KEY", cfg.SecretsEncryptionKey, logger)
	if err != nil {
		return nil, err
	}
	return biz.NewSecretCipher(key)
}

// encryptionKey decodes the hex value of the named setting. Development may
// run without one; it then gets a key for this process only, so what it
// encrypts is unreadable elsewhere.
func encryptionKey(name, value string, logger *slog.Logger) ([]byte, error) {
	key, err := hex.DecodeString(value)
	if err != nil {
		return nil, errors.New("invalid " + name)
	}
	if len(key) == 0 {
		logger.Warn("encryption key unset: encrypted data will not survive a restart", "setting", name)
		key = make([]byte, 32)
		rand.Read(key)
	}
	return key, nil
}

// newWorker wires the outbox dispatcher, the scheduler of the periodic jobs
// and the queue processor. The returned cleanup closes the queue client after the worker stops.
func newWorker(cfg *conf.Config, logger *slog.Logger, store *data.Store, outbox *biz.Outbox, recorder biz.JobRecorder, periodic []biz.PeriodicJob) (*server.Worker, func()) {
	logger = logger.With("component", "worker")
	queue := data.NewQueue(cfg.RedisAddr, int(cfg.RedisDb))
	sender := &mail.SMTPSender{Addr: cfg.SmtpAddr, Username: cfg.SmtpUsername, Password: cfg.SmtpPassword,
		From: cfg.MailFrom, WebAppURL: cfg.WebAppUrl, Links: biz.TokenLinks{Store: store}}
	deliveries := &biz.OutboxWorker{Repo: store, Outbox: outbox, Sender: sender, Logger: logger, Jobs: recorder}
	dispatcher := &biz.OutboxDispatcher{Repo: store, Queue: queue, Logger: logger,
		Interval: time.Duration(cfg.OutboxDispatchIntervalSeconds) * time.Second}
	processor := data.NewQueueServer(cfg.RedisAddr, int(cfg.RedisDb), int(cfg.WorkerConcurrency), logger, deliveries.Deliver, periodic, recorder)
	scheduler := &data.PeriodicScheduler{Queue: queue, Jobs: periodic, Logger: logger}
	return server.NewWorker(processor, dispatcher, scheduler), func() { queue.Close() }
}

func newLogger(mode string, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: redact}
	var handler slog.Handler = slog.NewTextHandler(os.Stderr, opts)
	if mode == "production" {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	}
	return slog.New(telemetry.LogHandler{Handler: handler}).With("environment", mode)
}

func redact(_ []string, attr slog.Attr) slog.Attr {
	key := strings.ToLower(attr.Key)
	for _, sensitive := range []string{"password", "secret", "token", "authorization", "cookie", "key", "credential", "dsn"} {
		if strings.Contains(key, sensitive) {
			return slog.String(attr.Key, "[REDACTED]")
		}
	}
	return attr
}
