package conf

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

// Artifact storage drivers.
const (
	ArtifactDriverLocal = "local"
	ArtifactDriverS3    = "s3"
)

// Runner executors.
const (
	RunnerExecutorDocker = "docker"
	RunnerExecutorFake   = "fake"
)

// maxTakeoverTime bounds how long somebody who left keeps a browser.
const maxTakeoverTime = 10 * time.Minute

// loadPlatform reads the storage, Git and runner settings into cfg.
func loadPlatform(cfg *Config, lookup func(string) string) error {
	var err error
	if cfg.WorkspaceRoot, err = storageDir(cfg.AppEnv, "WORKSPACE_ROOT", lookup); err != nil {
		return err
	}
	if cfg.GitMirrorRoot, err = storageDir(cfg.AppEnv, "GIT_MIRROR_ROOT", lookup); err != nil {
		return err
	}
	// Runners see their Workspace, so a mirror inside it would be writable.
	if overlap(cfg.WorkspaceRoot, cfg.GitMirrorRoot) {
		return errors.New("GIT_MIRROR_ROOT and WORKSPACE_ROOT must not contain each other")
	}
	if cfg.QaAssetRoot, err = storageDir(cfg.AppEnv, "QA_ASSET_ROOT", lookup); err != nil {
		return err
	}
	// Agents write QA Assets through a Workspace, never in their history.
	if overlap(cfg.QaAssetRoot, cfg.WorkspaceRoot) || overlap(cfg.QaAssetRoot, cfg.GitMirrorRoot) {
		return errors.New("QA_ASSET_ROOT must be separate from WORKSPACE_ROOT and GIT_MIRROR_ROOT")
	}
	if err := loadGit(cfg, lookup); err != nil {
		return err
	}
	if err := loadRunner(cfg, lookup); err != nil {
		return err
	}
	if err := loadTakeover(cfg, lookup); err != nil {
		return err
	}
	if cfg.WebhookAllowLocalReceivers, err = strconv.ParseBool(lookup("WEBHOOK_ALLOW_LOCAL_RECEIVERS")); err != nil {
		return errors.New("WEBHOOK_ALLOW_LOCAL_RECEIVERS must be true or false")
	}
	if cfg.WebhookAllowLocalReceivers && cfg.AppEnv != "test" {
		return errors.New("WEBHOOK_ALLOW_LOCAL_RECEIVERS must be false outside APP_ENV=test")
	}
	return loadArtifacts(cfg, lookup)
}

// loadGit reads how Tracked Repositories are fetched.
func loadGit(cfg *Config, lookup func(string) string) error {
	err := loadSeconds(lookup, map[string]*int32{"GIT_SYNC_INTERVAL": &cfg.GitSyncIntervalSeconds, "GIT_SYNC_TIMEOUT": &cfg.GitSyncTimeoutSeconds})
	if err != nil {
		return err
	}
	cfg.GitCaFile, cfg.GitSshKnownHosts = lookup("GIT_CA_FILE"), lookup("GIT_SSH_KNOWN_HOSTS")
	if cfg.GitAllowLocalRemotes, err = strconv.ParseBool(lookup("GIT_ALLOW_LOCAL_REMOTES")); err != nil {
		return errors.New("GIT_ALLOW_LOCAL_REMOTES must be true or false")
	}
	if cfg.GitAllowLocalRemotes && cfg.AppEnv == "production" {
		return errors.New("GIT_ALLOW_LOCAL_REMOTES must be false in production")
	}
	return nil
}

func loadRunner(cfg *Config, lookup func(string) string) error {
	cfg.Runner = &Runner{}
	for key, target := range map[string]*string{"RUNNER_IMAGE": &cfg.Runner.Image, "RUNNER_NETWORK": &cfg.Runner.Network} {
		*target = lookup(key)
		if *target == "" || strings.ContainsAny(*target, " \t\r\n") {
			return fmt.Errorf("%s must be a Docker name without spaces", key)
		}
	}
	timeouts := map[string]*int32{
		"RUNNER_TURN_TIMEOUT": &cfg.Runner.TurnTimeoutSeconds,
		"RUNNER_RUN_TIMEOUT":  &cfg.Runner.RunTimeoutSeconds,
		"RUNNER_IDLE_TIMEOUT": &cfg.Runner.IdleTimeoutSeconds,
	}
	if err := loadSeconds(lookup, timeouts); err != nil {
		return err
	}
	for key, target := range timeouts {
		if *target > int32(biz.MaxRunnerTimeout/time.Second) {
			return fmt.Errorf("%s must be at most %s", key, biz.MaxRunnerTimeout)
		}
	}
	for value := range strings.SplitSeq(lookup("RUNNER_ALLOWED_NETWORKS"), ",") {
		if value = strings.TrimSpace(value); value == "" {
			continue
		}
		destination, err := protocol.ParseDestination(value)
		if err != nil {
			return fmt.Errorf("RUNNER_ALLOWED_NETWORKS: %w", err)
		}
		cfg.Runner.AllowedNetworks = append(cfg.Runner.AllowedNetworks, destination.String())
	}
	cfg.Runner.HostWorkspaceRoot = lookup("RUNNER_HOST_WORKSPACE_ROOT")
	if cfg.Runner.HostWorkspaceRoot != "" && !filepath.IsAbs(cfg.Runner.HostWorkspaceRoot) {
		return errors.New("RUNNER_HOST_WORKSPACE_ROOT must be an absolute path on the Docker host")
	}
	cfg.Runner.DockerHost = lookup("DOCKER_HOST")
	if scheme, address, _ := strings.Cut(cfg.Runner.DockerHost, "://"); cfg.Runner.DockerHost != "" && (scheme == "" || address == "") {
		return errors.New("DOCKER_HOST must be a URL such as unix:///var/run/docker.sock or tcp://10.1.2.3:2376")
	}
	var err error
	switch cfg.Runner.Executor = lookup("RUNNER_EXECUTOR"); {
	case cfg.Runner.Executor == RunnerExecutorDocker:
	case cfg.Runner.Executor != RunnerExecutorFake:
		return errors.New("RUNNER_EXECUTOR must be docker")
	case cfg.AppEnv != "test":
		return errors.New("RUNNER_EXECUTOR must be docker outside APP_ENV=test: the fake one isolates nothing and records credentials")
	default:
		if cfg.Runner.FakeDir, err = storageDir(cfg.AppEnv, "RUNNER_FAKE_DIR", lookup); err != nil {
			return err
		}
	}
	if cfg.Runner.MaxConcurrent, err = parseCount(lookup("RUNNER_MAX_CONCURRENT"), biz.MaxRunners); err != nil {
		return fmt.Errorf("RUNNER_MAX_CONCURRENT %w", err)
	}
	if cfg.Runner.MaxPromptTurns, err = parseCount(lookup("RUNNER_MAX_PROMPT_TURNS"), biz.MaxPromptTurns); err != nil {
		return fmt.Errorf("RUNNER_MAX_PROMPT_TURNS %w", err)
	}
	budget, err := strconv.ParseFloat(lookup("RUNNER_MAX_PROMPT_BUDGET_USD"), 64)
	if err != nil || !(budget >= 0 && budget <= biz.MaxPromptBudgetUSD) { // NaN is neither.
		return fmt.Errorf("RUNNER_MAX_PROMPT_BUDGET_USD must be a number from 0, for no budget, to %d", biz.MaxPromptBudgetUSD)
	}
	cfg.Runner.MaxPromptBudgetUsd = budget
	return nil
}

// loadTakeover reads how long somebody keeps control of a live browser.
func loadTakeover(cfg *Config, lookup func(string) string) error {
	times := map[string]*int32{"TAKEOVER_LOCK_TTL": &cfg.TakeoverLockTtlSeconds, "TAKEOVER_RECONNECT_GRACE": &cfg.TakeoverReconnectGraceSeconds}
	if err := loadSeconds(lookup, times); err != nil {
		return err
	}
	for key, target := range times {
		if time.Duration(*target)*time.Second > maxTakeoverTime {
			return fmt.Errorf("%s must be at most %s: the automation waits for as long", key, maxTakeoverTime)
		}
	}
	return nil
}

// loadArtifacts reads the settings of the selected driver and ignores those
// of the other one.
func loadArtifacts(cfg *Config, lookup func(string) string) error {
	cfg.Artifacts = &Artifacts{Driver: lookup("ARTIFACT_DRIVER")}
	var err error
	if cfg.Artifacts.RetentionDays, err = parseCount(lookup("ARTIFACT_RETENTION_DAYS"), 3650); err != nil {
		return fmt.Errorf("ARTIFACT_RETENTION_DAYS %w", err)
	}
	if cfg.Artifacts.RunMaxFiles, err = parseCount(lookup("ARTIFACT_RUN_MAX_FILES"), 100_000); err != nil {
		return fmt.Errorf("ARTIFACT_RUN_MAX_FILES %w", err)
	}
	if cfg.Artifacts.RunMaxMb, err = parseCount(lookup("ARTIFACT_RUN_MAX_MB"), 1_000_000); err != nil {
		return fmt.Errorf("ARTIFACT_RUN_MAX_MB %w", err)
	}
	switch cfg.Artifacts.Driver {
	case ArtifactDriverLocal:
		if cfg.Artifacts.Root, err = storageDir(cfg.AppEnv, "ARTIFACT_ROOT", lookup); err != nil {
			return err
		}
		if overlap(cfg.Artifacts.Root, cfg.WorkspaceRoot) || overlap(cfg.Artifacts.Root, cfg.GitMirrorRoot) || overlap(cfg.Artifacts.Root, cfg.QaAssetRoot) {
			return errors.New("ARTIFACT_ROOT must be separate from WORKSPACE_ROOT, GIT_MIRROR_ROOT and QA_ASSET_ROOT")
		}
		return nil
	case ArtifactDriverS3:
		cfg.Artifacts.S3, err = loadS3(lookup)
		return err
	default:
		return errors.New("ARTIFACT_DRIVER must be local or s3")
	}
}

func loadS3(lookup func(string) string) (*S3, error) {
	endpoint, err := url.Parse(lookup("ARTIFACT_S3_ENDPOINT"))
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" || endpoint.User != nil || strings.TrimSuffix(endpoint.Path, "/") != "" || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, errors.New("ARTIFACT_S3_ENDPOINT must be an http or https URL such as https://s3.eu-west-1.amazonaws.com")
	}
	s3 := &S3{Endpoint: endpoint.Scheme + "://" + endpoint.Host}
	for key, target := range map[string]*string{
		"ARTIFACT_S3_REGION": &s3.Region, "ARTIFACT_S3_BUCKET": &s3.Bucket,
		"ARTIFACT_S3_ACCESS_KEY_ID": &s3.AccessKeyId, "ARTIFACT_S3_SECRET_ACCESS_KEY": &s3.SecretAccessKey,
	} {
		if *target = lookup(key); *target == "" {
			return nil, fmt.Errorf("%s is required when ARTIFACT_DRIVER is s3", key)
		}
	}
	return s3, nil
}

// storageDir returns the directory configured under key as an absolute path.
// Relative paths start at the working directory, which a deployment cannot
// write to or loses with its container, so production refuses them.
func storageDir(mode, key string, lookup func(string) string) (string, error) {
	value := strings.TrimSpace(lookup(key))
	if value == "" {
		return "", fmt.Errorf("%s must name a directory", key)
	}
	if mode == "production" && !filepath.IsAbs(value) {
		return "", fmt.Errorf("%s must be an absolute path on persistent storage in production", key)
	}
	dir, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}
	return dir, nil
}

// overlap reports whether one of two absolute directories is or contains the
// other. It compares names only and does not resolve symbolic links.
func overlap(a, b string) bool {
	within := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return within(a, b) || within(b, a)
}

func parseCount(value string, highest int32) (int32, error) {
	n, err := strconv.ParseInt(value, 10, 32)
	if err != nil || n < 1 || n > int64(highest) {
		return 0, fmt.Errorf("must be a whole number from 1 to %d", highest)
	}
	return int32(n), nil
}

// checkSecretsKey requires 32 random bytes that protect nothing else, so a
// leaked signing or outbox key does not open stored secrets.
func checkSecretsKey(cfg *Config) error {
	key, err := hex.DecodeString(cfg.SecretsEncryptionKey)
	if err != nil || len(key) != 32 || placeholder(cfg.SecretsEncryptionKey) ||
		strings.EqualFold(cfg.SecretsEncryptionKey, cfg.OutboxEncryptionKey) ||
		strings.EqualFold(cfg.SecretsEncryptionKey, cfg.JwtSecret) || cfg.JwtSecret == string(key) {
		return errors.New("SECRETS_ENCRYPTION_KEY requires 32 independent random bytes encoded as hex")
	}
	return nil
}
