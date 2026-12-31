package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/tests/support"
)

// production holds the settings a deployment needs beyond the test defaults.
var production = map[string]string{
	"APP_ENV": "production", "WEB_APP_URL": "https://qa.acme.internal", "CORS_ORIGINS": "https://qa.acme.internal",
	"RUNNER_EXECUTOR": "docker", "SMTP_ADDR": "mail.acme.internal:587", "MAIL_FROM": "QA <qa@acme.internal>", "SEED_ADMIN_EMAIL": "admin@acme.internal",
}

func TestServerRefusesInvalidSettings(t *testing.T) {
	t.Parallel()
	storage := t.TempDir()
	for _, tc := range []struct {
		name string
		env  map[string]string
		// mention is what the error must name.
		mention string
	}{
		{"registration toggle", map[string]string{"SELF_REGISTRATION_ENABLED": "sometimes"}, "SELF_REGISTRATION_ENABLED"},
		{"no secrets key", map[string]string{"SECRETS_ENCRYPTION_KEY": ""}, "SECRETS_ENCRYPTION_KEY"},
		{"short secrets key", map[string]string{"SECRETS_ENCRYPTION_KEY": "9d41b7e2c05f4a88"}, "SECRETS_ENCRYPTION_KEY"},
		{"secrets key without hex", map[string]string{"SECRETS_ENCRYPTION_KEY": strings.Repeat("xyzw", 16)}, "SECRETS_ENCRYPTION_KEY"},
		{"secrets key shared with the outbox", map[string]string{
			"SECRETS_ENCRYPTION_KEY": "4f0e9d8c7b6a59483726150fe1d2c3b4a5968778695a4b3c2d1e0f1a2b3c4d5e",
			"OUTBOX_ENCRYPTION_KEY":  "4F0E9D8C7B6A59483726150FE1D2C3B4A5968778695A4B3C2D1E0F1A2B3C4D5E",
		}, "SECRETS_ENCRYPTION_KEY"},
		{"empty workspace root", map[string]string{"WORKSPACE_ROOT": " "}, "WORKSPACE_ROOT"},
		{"mirrors inside the workspace", map[string]string{
			"WORKSPACE_ROOT": storage, "GIT_MIRROR_ROOT": filepath.Join(storage, "nested", "..", "mirrors"),
		}, "GIT_MIRROR_ROOT"},
		{"workspace inside the mirrors", map[string]string{
			"WORKSPACE_ROOT": filepath.Join(storage, "workspaces"), "GIT_MIRROR_ROOT": storage,
		}, "GIT_MIRROR_ROOT"},
		{"artifacts share the workspace", map[string]string{"WORKSPACE_ROOT": storage, "ARTIFACT_ROOT": storage}, "ARTIFACT_ROOT"},
		{"QA Assets inside the mirrors", map[string]string{
			"GIT_MIRROR_ROOT": storage, "QA_ASSET_ROOT": filepath.Join(storage, "qa"),
		}, "QA_ASSET_ROOT"},
		{"artifacts share the QA Assets", map[string]string{"QA_ASSET_ROOT": storage, "ARTIFACT_ROOT": storage}, "ARTIFACT_ROOT"},
		{"sync timeout", map[string]string{"GIT_SYNC_TIMEOUT": "never"}, "GIT_SYNC_TIMEOUT"},
		{"file remotes in production", with(production, map[string]string{"GIT_ALLOW_LOCAL_REMOTES": "true"}), "GIT_ALLOW_LOCAL_REMOTES"},
		{"local webhooks outside tests", with(production, map[string]string{"WEBHOOK_ALLOW_LOCAL_RECEIVERS": "true"}), "WEBHOOK_ALLOW_LOCAL_RECEIVERS"},
		{"sync interval", map[string]string{"GIT_SYNC_INTERVAL": "0s"}, "GIT_SYNC_INTERVAL"},
		{"runner image", map[string]string{"RUNNER_IMAGE": ""}, "RUNNER_IMAGE"},
		{"runner network", map[string]string{"RUNNER_NETWORK": "two words"}, "RUNNER_NETWORK"},
		{"runners allowed on a name", map[string]string{"RUNNER_ALLOWED_NETWORKS": "10.1.0.0/16,staging.internal"}, "RUNNER_ALLOWED_NETWORKS"},
		{"runners allowed on a network with host bits", map[string]string{"RUNNER_ALLOWED_NETWORKS": "10.1.2.3/16"}, "RUNNER_ALLOWED_NETWORKS"},
		{"runners allowed on port 0", map[string]string{"RUNNER_ALLOWED_NETWORKS": "10.1.2.3:0"}, "RUNNER_ALLOWED_NETWORKS"},
		{"relative Workspace root on the Docker host", map[string]string{"RUNNER_HOST_WORKSPACE_ROOT": "workspaces"}, "RUNNER_HOST_WORKSPACE_ROOT"},
		{"path as the Docker host", map[string]string{"DOCKER_HOST": "/var/run/docker.sock"}, "DOCKER_HOST"},
		{"takeover lock", map[string]string{"TAKEOVER_LOCK_TTL": "500ms"}, "TAKEOVER_LOCK_TTL"},
		{"takeover grace", map[string]string{"TAKEOVER_RECONNECT_GRACE": "1h"}, "TAKEOVER_RECONNECT_GRACE"},
		{"unknown runner executor", map[string]string{"RUNNER_EXECUTOR": "podman"}, "RUNNER_EXECUTOR"},
		{"fake runners in production", with(production, map[string]string{"RUNNER_EXECUTOR": "fake"}), "RUNNER_EXECUTOR"},
		{"fake runners in development", map[string]string{"APP_ENV": "development", "RUNNER_EXECUTOR": "fake"}, "RUNNER_EXECUTOR"},
		{"fake runners without a directory", map[string]string{"RUNNER_FAKE_DIR": ""}, "RUNNER_FAKE_DIR"},
		{"no artifacts per run", map[string]string{"ARTIFACT_RUN_MAX_FILES": "0"}, "ARTIFACT_RUN_MAX_FILES"},
		{"artifact size per run", map[string]string{"ARTIFACT_RUN_MAX_MB": "1GB"}, "ARTIFACT_RUN_MAX_MB"},
		{"artifact throttle", map[string]string{"ARTIFACT_THROTTLE": "many"}, "ARTIFACT_THROTTLE"},
		{"no runners", map[string]string{"RUNNER_MAX_CONCURRENT": "0"}, "RUNNER_MAX_CONCURRENT"},
		{"turn timeout", map[string]string{"RUNNER_TURN_TIMEOUT": "soon"}, "RUNNER_TURN_TIMEOUT"},
		{"run timeout", map[string]string{"RUNNER_RUN_TIMEOUT": "-1m"}, "RUNNER_RUN_TIMEOUT"},
		{"idle timeout", map[string]string{"RUNNER_IDLE_TIMEOUT": "500ms"}, "RUNNER_IDLE_TIMEOUT"},
		{"turn timeout beyond the clean-up of Workspaces", map[string]string{"RUNNER_TURN_TIMEOUT": "9h"}, "RUNNER_TURN_TIMEOUT"},
		{"prompt budget", map[string]string{"RUNNER_MAX_PROMPT_BUDGET_USD": "NaN"}, "RUNNER_MAX_PROMPT_BUDGET_USD"},
		{"prompt turns", map[string]string{"RUNNER_MAX_PROMPT_TURNS": "many"}, "RUNNER_MAX_PROMPT_TURNS"},
		{"artifact driver", map[string]string{"ARTIFACT_DRIVER": "ftp"}, "ARTIFACT_DRIVER"},
		{"retention", map[string]string{"ARTIFACT_RETENTION_DAYS": "0"}, "ARTIFACT_RETENTION_DAYS"},
		{"S3 without settings", map[string]string{"ARTIFACT_DRIVER": "s3"}, "ARTIFACT_S3_ENDPOINT"},
		{"S3 without a secret", map[string]string{
			"ARTIFACT_DRIVER": "s3", "ARTIFACT_S3_ENDPOINT": "https://s3.acme.internal", "ARTIFACT_S3_BUCKET": "qa", "ARTIFACT_S3_ACCESS_KEY_ID": "qa-writer",
		}, "ARTIFACT_S3_SECRET_ACCESS_KEY"},
		{"redis database", map[string]string{"REDIS_DB": "-1"}, "REDIS_DB"},
		{"production without a secrets key", with(production, map[string]string{"SECRETS_ENCRYPTION_KEY": ""}), "SECRETS_ENCRYPTION_KEY"},
		{"production with a placeholder key", with(production, map[string]string{"SECRETS_ENCRYPTION_KEY": strings.Repeat("0", 64)}), "SECRETS_ENCRYPTION_KEY"},
		{"production with a relative path", with(production, map[string]string{"WORKSPACE_ROOT": ".data/workspaces"}), "WORKSPACE_ROOT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := support.StartupFailure(t, tc.env)
			if !strings.Contains(out, tc.mention) {
				t.Errorf("output does not mention %s:\n%s", tc.mention, out)
			}
			if key := tc.env["SECRETS_ENCRYPTION_KEY"]; key != "" {
				support.RequireNoSecrets(t, out, key)
			}
		})
	}
}

func TestServerStartsInProduction(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, production).Start(t)
	srv.SignIn(t, biz.RoleViewer)
}

// TestPlatformSettings reads the settings later features consume. It is not
// parallel because it changes the process environment.
func TestPlatformSettings(t *testing.T) {
	t.Chdir("../..")
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("JWT_SECRET", "test-only-generated-project-settings-suite")
	t.Setenv("OUTBOX_ENCRYPTION_KEY", "6c0f3e1a9b2d4c58e7f0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f6")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "9d41b7e2c05f4a8893d6172fbe60c4a5718e2d3fa94b06c7d8e15f2a3b4c6d70")
	t.Setenv("DB_PASSWORD", "test-pg-secret")
	t.Setenv("DOCKER_HOST", "") // Developers may export it.
	// The contract suite may have a custom image. Read the actual config
	// default here, then exercise the override below. Setenv restores it.
	t.Setenv("RUNNER_IMAGE", "")
	if err := os.Unsetenv("RUNNER_IMAGE"); err != nil {
		t.Fatal(err)
	}
	load := func() *conf.Config {
		t.Helper()
		cfg, err := conf.Load()
		if err != nil {
			t.Fatal(err)
		}
		// Compare the settings of this ticket only.
		return &conf.Config{WorkspaceRoot: cfg.WorkspaceRoot, GitMirrorRoot: cfg.GitMirrorRoot,
			QaAssetRoot: cfg.QaAssetRoot, GitSyncIntervalSeconds: cfg.GitSyncIntervalSeconds, GitSyncTimeoutSeconds: cfg.GitSyncTimeoutSeconds,
			TakeoverLockTtlSeconds: cfg.TakeoverLockTtlSeconds, TakeoverReconnectGraceSeconds: cfg.TakeoverReconnectGraceSeconds,
			GitCaFile: cfg.GitCaFile, GitSshKnownHosts: cfg.GitSshKnownHosts, GitAllowLocalRemotes: cfg.GitAllowLocalRemotes, Runner: cfg.Runner, Artifacts: cfg.Artifacts}
	}

	want := &conf.Config{
		WorkspaceRoot: filepath.Join(root, ".data/workspaces"), GitMirrorRoot: filepath.Join(root, ".data/mirrors"),
		QaAssetRoot: filepath.Join(root, ".data/qa-assets"), GitSyncIntervalSeconds: 300, GitSyncTimeoutSeconds: 600,
		TakeoverLockTtlSeconds: 30, TakeoverReconnectGraceSeconds: 10,
		Runner: &conf.Runner{Executor: "docker", Image: "edgerunner-runner:latest", Network: "edgerunner-runner", MaxConcurrent: 2,
			TurnTimeoutSeconds: 900, RunTimeoutSeconds: 1800, IdleTimeoutSeconds: 600, MaxPromptTurns: 50},
		Artifacts: &conf.Artifacts{Driver: "local", Root: filepath.Join(root, ".data/artifacts"), RetentionDays: 30, RunMaxFiles: 1000, RunMaxMb: 500},
	}
	if got := load(); !proto.Equal(got, want) {
		t.Errorf("default settings = %v, want %v", got, want)
	}

	for key, value := range map[string]string{
		"WORKSPACE_ROOT": "/srv/qa/workspaces", "GIT_MIRROR_ROOT": "/srv/qa/mirrors/", "GIT_SYNC_INTERVAL": "90s",
		"QA_ASSET_ROOT": "/srv/qa/assets", "GIT_SYNC_TIMEOUT": "30m", "GIT_CA_FILE": "/etc/qa/ca.pem", "GIT_SSH_KNOWN_HOSTS": "/etc/qa/known_hosts", "GIT_ALLOW_LOCAL_REMOTES": "true",
		"TAKEOVER_LOCK_TTL": "1m", "TAKEOVER_RECONNECT_GRACE": "5s",
		"RUNNER_EXECUTOR": "fake", "RUNNER_FAKE_DIR": "/srv/qa/fake",
		"RUNNER_IMAGE": "registry.acme.internal/runner:2", "RUNNER_NETWORK": "qa", "RUNNER_MAX_CONCURRENT": "8",
		"RUNNER_ALLOWED_NETWORKS": "10.1.0.0/16, 10.2.3.4:8443,fd12::/16,[fd34::1]:443", "RUNNER_HOST_WORKSPACE_ROOT": "/var/lib/docker/volumes/qa/_data/workspaces",
		"DOCKER_HOST":         "tcp://10.1.2.3:2376",
		"RUNNER_TURN_TIMEOUT": "20m", "RUNNER_RUN_TIMEOUT": "1h", "RUNNER_IDLE_TIMEOUT": "2m", "RUNNER_MAX_PROMPT_TURNS": "12", "RUNNER_MAX_PROMPT_BUDGET_USD": "2.5",
		"ARTIFACT_DRIVER": "s3", "ARTIFACT_RETENTION_DAYS": "7", "ARTIFACT_RUN_MAX_FILES": "20", "ARTIFACT_RUN_MAX_MB": "30", "ARTIFACT_S3_ENDPOINT": "https://s3.acme.internal/", "ARTIFACT_S3_REGION": "auto",
		"ARTIFACT_S3_BUCKET": "qa-artifacts", "ARTIFACT_S3_ACCESS_KEY_ID": "qa-writer", "ARTIFACT_S3_SECRET_ACCESS_KEY": "s3-signing-value",
	} {
		t.Setenv(key, value)
	}
	want = &conf.Config{
		WorkspaceRoot: "/srv/qa/workspaces", GitMirrorRoot: "/srv/qa/mirrors",
		QaAssetRoot: "/srv/qa/assets", GitSyncIntervalSeconds: 90, GitSyncTimeoutSeconds: 1800,
		TakeoverLockTtlSeconds: 60, TakeoverReconnectGraceSeconds: 5,
		GitCaFile: "/etc/qa/ca.pem", GitSshKnownHosts: "/etc/qa/known_hosts", GitAllowLocalRemotes: true,
		Runner: &conf.Runner{Executor: "fake", FakeDir: "/srv/qa/fake", Image: "registry.acme.internal/runner:2", Network: "qa", MaxConcurrent: 8,
			AllowedNetworks: []string{"10.1.0.0/16", "10.2.3.4/32:8443", "fd12::/16", "[fd34::1/128]:443"}, HostWorkspaceRoot: "/var/lib/docker/volumes/qa/_data/workspaces", DockerHost: "tcp://10.1.2.3:2376",
			TurnTimeoutSeconds: 1200, RunTimeoutSeconds: 3600, IdleTimeoutSeconds: 120, MaxPromptTurns: 12, MaxPromptBudgetUsd: 2.5},
		Artifacts: &conf.Artifacts{Driver: "s3", RetentionDays: 7, RunMaxFiles: 20, RunMaxMb: 30, S3: &conf.S3{Endpoint: "https://s3.acme.internal", Region: "auto",
			Bucket: "qa-artifacts", AccessKeyId: "qa-writer", SecretAccessKey: "s3-signing-value"}},
	}
	if got := load(); !proto.Equal(got, want) {
		t.Errorf("custom settings = %v, want %v", got, want)
	}
}

// TestDockerHostFromTheLocalFile covers a setting that other programs read
// from the process environment only. It is not parallel because it changes the
// process environment.
func TestDockerHostFromTheLocalFile(t *testing.T) {
	defaults, err := os.ReadFile("../../configs/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("configs", 0o700); err != nil {
		t.Fatal(err)
	}
	local := strings.Join([]string{
		"DOCKER_HOST=unix:///run/user/1000/docker.sock",
		"JWT_SECRET=test-only-generated-project-settings-suite",
		"OUTBOX_ENCRYPTION_KEY=6c0f3e1a9b2d4c58e7f0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f6",
		"SECRETS_ENCRYPTION_KEY=9d41b7e2c05f4a8893d6172fbe60c4a5718e2d3fa94b06c7d8e15f2a3b4c6d70",
		"DB_PASSWORD=test-pg-secret",
	}, "\n")
	for name, content := range map[string]string{"configs/config.yaml": string(defaults), ".env.test": local} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("APP_ENV", "test")
	requireHost := func(want string) {
		t.Helper()
		cfg, err := conf.Load()
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Runner.DockerHost; got != want {
			t.Errorf("Docker host = %q, want %q", got, want)
		}
	}

	t.Setenv("DOCKER_HOST", "tcp://10.1.2.3:2376")
	requireHost("tcp://10.1.2.3:2376")
	if err := os.Unsetenv("DOCKER_HOST"); err != nil { // t.Setenv restores it.
		t.Fatal(err)
	}
	requireHost("unix:///run/user/1000/docker.sock")
}

// TestServerWarnsWithoutDocker requires that a missing Docker Engine is
// reported at once and stops nothing else.
func TestServerWarnsWithoutDocker(t *testing.T) {
	t.Parallel()
	const warning = "no runner can start"
	stack := support.NewStack(t, map[string]string{
		"RUNNER_EXECUTOR": "docker", "DOCKER_HOST": "unix://" + filepath.Join(t.TempDir(), "docker.sock"),
	})
	both := stack.Start(t)
	both.SignIn(t, biz.RoleViewer)
	if logs := both.Logs(); !strings.Contains(logs, warning) || !strings.Contains(logs, "check DOCKER_HOST") {
		t.Errorf("the server does not warn about Docker:\n%s", logs)
	}
	if logs := stack.Start(t, "api").Logs(); strings.Contains(logs, warning) {
		t.Errorf("a process that starts no runners warns about Docker:\n%s", logs)
	}
}

// with returns base extended by overrides.
func with(base, overrides map[string]string) map[string]string {
	merged := map[string]string{}
	for _, env := range []map[string]string{base, overrides} {
		for key, value := range env {
			merged[key] = value
		}
	}
	return merged
}
