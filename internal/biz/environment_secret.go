package biz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EnvironmentSecret is a test credential of a Target Environment. Test
// processes get it as an environment variable; the agent learns its key only.
type EnvironmentSecret struct {
	// UpdatedAt is when the value was last set.
	CreatedAt, UpdatedAt     time.Time
	ID                       string
	ProjectID, EnvironmentID string
	// Key is unique in the Target Environment and never changes.
	Key string
	// SealedValue is the value encrypted for the row ID.
	SealedValue []byte
}

// EnvironmentSecretRepo stores Environment Secrets.
type EnvironmentSecretRepo interface {
	// EnvironmentSecrets returns the secrets of a Target Environment ordered
	// by key, or NotFound when the Project has no such environment.
	EnvironmentSecrets(ctx context.Context, projectID, environmentID string) ([]EnvironmentSecret, error)
	// InsertEnvironmentSecret returns NotFound when the Project has no such
	// environment, and EnvironmentSecretKeyTaken.
	InsertEnvironmentSecret(ctx context.Context, s EnvironmentSecret) (EnvironmentSecret, error)
	// UpdateEnvironmentSecret stores a new value, which seal encrypts for the
	// ID of the row.
	UpdateEnvironmentSecret(ctx context.Context, projectID, environmentID, key string, seal func(id string) []byte) (EnvironmentSecret, error)
	DeleteEnvironmentSecret(ctx context.Context, projectID, environmentID, key string) error
}

// EnvironmentSecretUsecase manages the Environment Secrets of a Target
// Environment and hands them to test processes.
type EnvironmentSecretUsecase struct {
	Repo   EnvironmentSecretRepo
	Cipher *SecretCipher
	Audit  *Auditor
}

// Create stores a secret under a new key.
func (uc EnvironmentSecretUsecase) Create(ctx context.Context, projectID, environmentID, key, value string) (_ EnvironmentSecret, err error) {
	defer func() { uc.audit(ctx, AuditEnvironmentSecretCreate, projectID, environmentID, key, err) }()
	if reservedVariable(key) {
		return EnvironmentSecret{}, &InvalidField{Code: EnvironmentSecretKeyReserved, Field: "key",
			Reason: "This name configures the test process itself. Choose another, such as one starting with QA_"}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return EnvironmentSecret{}, err
	}
	return uc.Repo.InsertEnvironmentSecret(ctx, EnvironmentSecret{ID: id.String(), ProjectID: projectID, EnvironmentID: environmentID,
		Key: key, SealedValue: uc.Cipher.Seal(id.String(), []byte(value))})
}

// Rotate replaces the value of a secret.
func (uc EnvironmentSecretUsecase) Rotate(ctx context.Context, projectID, environmentID, key, value string) (_ EnvironmentSecret, err error) {
	defer func() { uc.audit(ctx, AuditEnvironmentSecretRotate, projectID, environmentID, key, err) }()
	return uc.Repo.UpdateEnvironmentSecret(ctx, projectID, environmentID, key, func(id string) []byte {
		return uc.Cipher.Seal(id, []byte(value))
	})
}

// Delete removes a secret.
func (uc EnvironmentSecretUsecase) Delete(ctx context.Context, projectID, environmentID, key string) (err error) {
	defer func() { uc.audit(ctx, AuditEnvironmentSecretDelete, projectID, environmentID, key, err) }()
	return uc.Repo.DeleteEnvironmentSecret(ctx, projectID, environmentID, key)
}

// audit records the operation. The key goes by "name", because the logger
// hides attributes that sound like a key.
func (uc EnvironmentSecretUsecase) audit(ctx context.Context, action AuditAction, projectID, environmentID, key string, err error) {
	event := projectEvent(action, TargetTargetEnvironment, projectID, environmentID)
	event.Details["name"] = key
	uc.Audit.Result(ctx, event, err)
}

// ForPlaywright returns the decrypted secrets of a Target Environment by
// environment variable name. They belong in the environment of a Playwright
// process and nowhere else: not in the agent's process, a prompt, a file or a
// queue. The agent gets Names instead.
//
// It returns NotFound when the Project has no such environment, and no
// secrets at all when one cannot be decrypted. The caller has already checked
// that the user may start a Test Run.
func (uc EnvironmentSecretUsecase) ForPlaywright(ctx context.Context, projectID, environmentID string) (map[string]Secret, error) {
	stored, err := uc.stored(ctx, projectID, environmentID)
	if err != nil {
		return nil, err
	}
	secrets := make(map[string]Secret, len(stored))
	for _, s := range stored {
		value, err := uc.Cipher.Open(s.ID, s.SealedValue)
		if err != nil {
			return nil, fmt.Errorf("environment secret %s of %s: %w", s.Key, environmentID, err)
		}
		secrets[s.Key] = NewSecret(string(value))
	}
	return secrets, nil
}

// Names returns the environment variable names of a Target Environment's
// secrets in order, for the agent to write tests with. It decrypts nothing.
func (uc EnvironmentSecretUsecase) Names(ctx context.Context, projectID, environmentID string) ([]string, error) {
	stored, err := uc.stored(ctx, projectID, environmentID)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(stored))
	for i, s := range stored {
		names[i] = s.Key
	}
	return names, nil
}

func (uc EnvironmentSecretUsecase) stored(ctx context.Context, projectID, environmentID string) ([]EnvironmentSecret, error) {
	if uuid.Validate(projectID) != nil || uuid.Validate(environmentID) != nil {
		return nil, NotFound
	}
	return uc.Repo.EnvironmentSecrets(ctx, projectID, environmentID)
}

// reservedVariables and reservedPrefixes name environment variables that
// change how a test process runs or what it reveals: DEBUG, for one, makes
// Playwright log the text it types. Keys are upper case, so lower-case
// variants such as http_proxy cannot occur.
var (
	reservedVariables = []string{
		// The operating system, the shell and the C library.
		"PATH", "HOME", "USER", "LOGNAME", "SHELL", "HOSTNAME", "PWD", "OLDPWD", "TMPDIR", "TMP", "TEMP", "TERM", "TZ", "LANG", "LANGUAGE",
		"IFS", "ENV", "GCONV_PATH", "GLIBC_TUNABLES", "LOCPATH", "NLSPATH", "HOSTALIASES", "RES_OPTIONS",
		// The network and the display.
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSLKEYLOGFILE", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY",
		// Node.js and Playwright.
		"CI", "DEBUG", "NO_COLOR", "FORCE_COLOR", "INIT_CWD", "TEST_WORKER_INDEX", "TEST_PARALLEL_INDEX", "JEST_WORKER_ID",
		// The Target Environment's addresses, which the platform passes to tests.
		"BASE_URL", "WEB_BASE_URL", "API_BASE_URL",
		"CLAUDECODE",
	}
	reservedPrefixes = []string{
		"LD_", "DYLD_", "LC_", "MALLOC_", "BASH_", "XDG_", "DBUS_", "GTK_", "FONTCONFIG_",
		"SSL_", "OPENSSL_", "NODE_", "NPM_", "UV_", "BABEL_", "BROWSERSLIST", "DOTENV_", "DEBUG_",
		"PLAYWRIGHT_", "PW_", "PWDEBUG", "PWTEST_", "PWMCP_", "SELENIUM_", "CHROME_", "CHROMIUM_",
		// The platform and the agent.
		"EDGERUNNER_", "RUNNER_", "ANTHROPIC_", "CLAUDE_",
	}
)

// reservedVariable reports whether an Environment Secret cannot have the key.
func reservedVariable(key string) bool {
	return slices.Contains(reservedVariables, key) ||
		slices.ContainsFunc(reservedPrefixes, func(prefix string) bool { return strings.HasPrefix(key, prefix) })
}
