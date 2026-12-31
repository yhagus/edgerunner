package support

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
)

const (
	// templateDatabase is the migrated and seeded database every Stack clones.
	templateDatabase = "platform_template"
	// redisDatabases is how many stacks one test package can create.
	redisDatabases = 1024
	// platformStartTimeout covers image pulls and a cold build.
	platformStartTimeout = 10 * time.Minute
	// startupFailureTimeout is ample: settings are checked before anything else.
	startupFailureTimeout = 10 * time.Second
)

// platform is what the tests of one package share: one PostgreSQL server
// with a template database, one Redis server and the compiled commands.
type platform struct {
	root     string // directory holding go.mod
	binaries string // directory holding the server, migrate and seed commands
	env      map[string]string

	containers []tc.Container
	objects    objectStorage
	// objectContainer is nil unless a test used ObjectStorage.
	objectContainer tc.Container
	// redisDB counts the logical Redis databases handed out.
	redisDB atomic.Int32
}

// shared is set by Main before the first test runs.
var shared *platform

// Main starts the shared platform, runs the package's tests and exits. Call
// it from TestMain, then create a Stack in each test:
//
//	func TestMain(m *testing.M) { support.Main(m) }
//
//	func TestProjects(t *testing.T) {
//		t.Parallel()
//		srv := support.NewStack(t, nil).Start(t)
//		admin := srv.SignIn(t, biz.RoleAdmin)
//		...
//	}
func Main(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	stop, err := StartPlatform()
	if err != nil {
		fmt.Fprintln(os.Stderr, "start test platform:", err)
		return 1
	}
	defer stop()
	return m.Run()
}

// StartPlatform does the part of Main before the tests, for a package whose
// TestMain prepares more than that. The caller calls stop after the tests.
func StartPlatform() (stop func(), err error) {
	ctx, cancel := context.WithTimeout(context.Background(), platformStartTimeout)
	defer cancel()
	p := &platform{}
	if err := p.start(ctx); err != nil {
		p.close()
		return nil, err
	}
	shared = p
	return p.close, nil
}

// start builds the commands while the containers boot, then prepares the
// template database.
func (p *platform) start(ctx context.Context) error {
	var err error
	if p.root, err = moduleRoot(); err != nil {
		return err
	}
	if p.binaries, err = os.MkdirTemp("", "platform-bin-"); err != nil {
		return err
	}
	var wg sync.WaitGroup
	var pg, redis tc.Container
	var dbEnv map[string]string
	var redisAddr string
	var buildErr, pgErr, redisErr error
	wg.Go(func() { buildErr = p.build(ctx) })
	wg.Go(func() {
		pg, dbEnv, pgErr = runPostgres(ctx, tc.WithCmdArgs("-c", "max_connections=500"))
	})
	wg.Go(func() { redis, redisAddr, redisErr = runRedis(ctx) })
	wg.Wait()
	p.containers = []tc.Container{pg, redis}
	if err := errors.Join(buildErr, pgErr, redisErr); err != nil {
		return err
	}
	p.env = baseEnv()
	maps.Copy(p.env, dbEnv)
	p.env["REDIS_ADDR"] = redisAddr
	return p.prepareTemplate(ctx)
}

func (p *platform) close() {
	for _, c := range p.containers {
		if c == nil {
			continue
		}
		if err := tc.TerminateContainer(c); err != nil {
			fmt.Fprintln(os.Stderr, "remove test container:", err)
		}
	}
	// Garage waits out Docker's entire grace period after serving S3 requests.
	// All clients are done and this package owns the disposable storage.
	if err := tc.TerminateContainer(p.objectContainer, tc.StopTimeout(0)); err != nil {
		fmt.Fprintln(os.Stderr, "remove test object storage:", err)
	}
	if p.binaries != "" {
		_ = os.RemoveAll(p.binaries) // a leftover temporary directory is harmless
	}
}

func (p *platform) build(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "go", "build", "-o", p.binaries, "./cmd/...")
	cmd.Dir = p.root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build commands: %w\n%s", err, out)
	}
	return nil
}

// command prepares a compiled command that sees env and nothing else of the
// test process's environment.
func (p *platform) command(ctx context.Context, env map[string]string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(p.binaries, name), args...)
	cmd.Dir = p.root // configs/ and migrations/ are read from here
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.TempDir()}
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return cmd
}

// processEnv returns the default environment with storage directories of its
// own and fake runners, removed when t ends.
func (p *platform) processEnv(t *testing.T) map[string]string {
	t.Helper()
	env, storage := maps.Clone(p.env), t.TempDir()
	env["WORKSPACE_ROOT"] = filepath.Join(storage, "workspaces")
	env["GIT_MIRROR_ROOT"] = filepath.Join(storage, "mirrors")
	env["QA_ASSET_ROOT"] = filepath.Join(storage, "qa-assets")
	env["ARTIFACT_ROOT"] = filepath.Join(storage, "artifacts")
	env["RUNNER_EXECUTOR"] = "fake" // See ScriptRunner.
	env["RUNNER_FAKE_DIR"] = filepath.Join(storage, "fake-runner")
	return env
}

// prepareTemplate creates the template database, migrates and seeds it with
// the application's own commands and adds one account per system role.
func (p *platform) prepareTemplate(ctx context.Context) error {
	if err := p.execAdmin(ctx, `CREATE DATABASE "`+templateDatabase+`"`); err != nil {
		return err
	}
	env := maps.Clone(p.env)
	env["DB_NAME"] = templateDatabase
	for _, step := range [][]string{{"migrate", "up"}, {"seed"}} {
		if out, err := p.command(ctx, env, step[0], step[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w\n%s", strings.Join(step, " "), err, out)
		}
	}
	pool, err := data.Open(storageConfig(env))
	if err != nil {
		return err
	}
	// PostgreSQL refuses to clone a database that has connections.
	defer pool.Close()
	store, err := data.NewStore(pool)
	if err != nil {
		return err
	}
	roles, err := store.Roles(ctx, "")
	if err != nil {
		return err
	}
	users := biz.UserUsecase{Repo: store}
	for _, role := range roles {
		if role.Name == biz.RoleAdmin {
			continue // The seed created this account.
		}
		account := biz.User{Email: roleEmail(role.Name), Name: role.Name, EmailVerified: true}
		if _, err := users.Create(ctx, account, accountPassword, []string{role.ID}); err != nil {
			return fmt.Errorf("create %s account: %w", role.Name, err)
		}
	}
	return nil
}

// execAdmin runs one statement on the server's maintenance database.
func (p *platform) execAdmin(ctx context.Context, statement string) error {
	pool, err := data.Open(storageConfig(p.env))
	if err != nil {
		return err
	}
	defer pool.Close()
	_, err = pool.ExecContext(ctx, statement)
	return err
}

// Stack is one test's isolated environment: its own database, cloned from a
// migrated and seeded template, its own logical Redis database and its own
// storage directories. Redis Pub/Sub channels are the exception: a Redis
// server shares them between logical databases, so name them after unique IDs.
type Stack struct {
	// Env is the complete environment of the processes Start runs. Tests may
	// change it before a Start.
	Env map[string]string
	// State reads and adjusts stored records directly.
	State *State

	mu      sync.Mutex
	secrets []string
}

// NewStack creates an isolated environment that lasts until t ends, with
// overrides applied on top of the defaults. The package needs Main.
func NewStack(t *testing.T, overrides map[string]string) *Stack {
	t.Helper()
	p := requirePlatform(t)
	redisDB := p.redisDB.Add(1)
	if redisDB >= redisDatabases {
		t.Fatalf("more than %d stacks in one package", redisDatabases-1)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := p.execAdmin(t.Context(), `CREATE DATABASE "`+name+`" TEMPLATE "`+templateDatabase+`"`); err != nil {
		t.Fatalf("clone database: %v", err)
	}
	t.Cleanup(func() {
		if err := p.execAdmin(context.Background(), `DROP DATABASE "`+name+`" WITH (FORCE)`); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})
	env := p.processEnv(t)
	env["DB_NAME"], env["REDIS_DB"] = name, strconv.Itoa(int(redisDB))
	maps.Copy(env, overrides)
	s := &Stack{Env: env, State: OpenState(t, storageConfig(env))}
	s.KeepSecret(accountPassword)
	for _, key := range []string{"JWT_SECRET", "OUTBOX_ENCRYPTION_KEY", "SECRETS_ENCRYPTION_KEY", "DB_PASSWORD", "ARTIFACT_S3_SECRET_ACCESS_KEY"} {
		s.KeepSecret(env[key])
	}
	return s
}

// Seed runs the application's seed command against the stack.
func (s *Stack) Seed(t *testing.T) {
	t.Helper()
	if out, err := requirePlatform(t).command(t.Context(), s.Env, "seed").CombinedOutput(); err != nil {
		t.Fatalf("seed: %v\n%s", err, out)
	}
}

// OpenDB connects to the stack's database until t ends.
func (s *Stack) OpenDB(t *testing.T) *sql.DB {
	t.Helper()
	return open(t, storageConfig(s.Env))
}

// KeepSecret adds values that must never reach the logs of the stack's
// servers. Each server's logs are checked when it stops for the last time.
func (s *Stack) KeepSecret(values ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, value := range values {
		if value != "" {
			s.secrets = append(s.secrets, value)
		}
	}
}

func (s *Stack) keptSecrets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.secrets...)
}

// StartupFailure runs the server with the default environment plus
// overrides, requires that it refuses to start and returns its output. It
// needs no Stack: configuration is checked before anything is reached.
func StartupFailure(t *testing.T, overrides map[string]string) string {
	t.Helper()
	p := requirePlatform(t)
	env := p.processEnv(t)
	maps.Copy(env, overrides)
	ctx, cancel := context.WithTimeout(t.Context(), startupFailureTimeout)
	defer cancel()
	out, err := p.command(ctx, env, "server").CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || ctx.Err() != nil {
		t.Fatalf("server started, want a startup failure (%v)\n%s", err, out)
	}
	return string(out)
}

func requirePlatform(t *testing.T) *platform {
	t.Helper()
	if shared == nil {
		t.Fatal("call support.Main from this package's TestMain")
	}
	return shared
}

// baseEnv holds the settings every stack starts from. Throttles are out of
// the way because all tests share one client address.
func baseEnv() map[string]string {
	const unlimited = "1000000/1m"
	return map[string]string{
		"APP_ENV":                "test",
		"HTTP_ADDR":              "127.0.0.1:0",
		"GRPC_ADDR":              "127.0.0.1:0",
		"LOG_LEVEL":              "debug",
		"JWT_SECRET":             "test-only-generated-project-platform-suite",
		"OUTBOX_ENCRYPTION_KEY":  "6c0f3e1a9b2d4c58e7f0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f6",
		"SECRETS_ENCRYPTION_KEY": hex.EncodeToString(SecretsKey()),
		"SEED_ADMIN_EMAIL":       roleEmail(biz.RoleAdmin),
		"SEED_ADMIN_PASSWORD":    accountPassword,
		"SMTP_ADDR":              "127.0.0.1:1", // Nothing listens: mail stays in the outbox.
		"THROTTLE_LIMIT":         "1000000",
		"AUTH_THROTTLE_REGISTER": unlimited,
		"AUTH_THROTTLE_LOGIN":    unlimited,
		"AUTH_THROTTLE_MAIL":     unlimited,
		"AUTH_THROTTLE_RESET":    unlimited,
	}
}

// SecretsKey returns the SECRETS_ENCRYPTION_KEY of every stack, for tests
// that read stored ciphertext.
func SecretsKey() []byte {
	key, err := hex.DecodeString("9d41b7e2c05f4a8893d6172fbe60c4a5718e2d3fa94b06c7d8e15f2a3b4c6d70")
	if err != nil {
		panic(err)
	}
	return key
}

// storageConfig selects the database described by env.
func storageConfig(env map[string]string) *conf.Config {
	return &conf.Config{DbAddr: env["DB_ADDR"], DbUser: env["DB_USER"], DbPassword: env["DB_PASSWORD"],
		DbName: env["DB_NAME"], DbSslmode: env["DB_SSLMODE"]}
}

func runRedis(ctx context.Context) (tc.Container, string, error) {
	c, err := tc.Run(ctx, "redis:7-alpine", tc.WithExposedPorts("6379/tcp"),
		tc.WithCmd("redis-server", "--save", "", "--appendonly", "no", "--databases", strconv.Itoa(redisDatabases)),
		tc.WithWaitStrategy(wait.ForLog("Ready to accept connections")))
	if err != nil {
		return c, "", fmt.Errorf("start redis: %w", err)
	}
	addr, err := c.Endpoint(ctx, "")
	return c, addr, err
}

// runPostgres starts a database server and returns the settings that point
// the application at it. The caller removes the container, even on error.
func runPostgres(ctx context.Context, opts ...tc.ContainerCustomizer) (tc.Container, map[string]string, error) {
	pg, err := postgres.Run(ctx, "postgres:16-alpine", append([]tc.ContainerCustomizer{
		postgres.WithUsername("starter"),
		postgres.WithDatabase("starter"),
		postgres.WithPassword(password),
		postgres.BasicWaitStrategies(),
	}, opts...)...)
	if pg == nil {
		return nil, nil, fmt.Errorf("start postgres: %w", err)
	}
	if err != nil {
		return pg, nil, fmt.Errorf("start postgres: %w", err)
	}
	addr, err := pg.Endpoint(ctx, "")
	if err != nil {
		return pg, nil, err
	}
	return pg, map[string]string{
		"DB_ADDR": addr, "DB_PASSWORD": password, "DB_NAME": "starter", "DB_USER": "starter", "DB_SSLMODE": "disable",
	}, nil
}

// moduleRoot returns the closest parent directory holding go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the test directory")
		}
		dir = parent
	}
}
