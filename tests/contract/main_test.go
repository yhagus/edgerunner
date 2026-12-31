//go:build contract

// Package contract tests real runners: containers of the runner image, started
// by the Docker launcher and used through biz.RunnerExecutor. A fake LLM
// endpoint answers Claude Code. Run it with `make runner-contract`.
//
// The tests on a stage go through the API of whole servers instead, whose
// worker starts the same containers.
//
// The daemon's own view of a container is not enough evidence, so most tests
// look from inside: Playwright runs a Test Spec that tries what must fail,
// and writes down what happened.
package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/docker"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// What the tests share. Everything has a name of its own, so that suites can
// run side by side.
var (
	// runnerImage is the image to test, and probeImage the same with a catalog server
	// that tells what it sees.
	runnerImage, probeImage string
	// dockerNetwork is created by the first launcher.
	dockerNetwork = "runner-contract-" + uuid.NewString()[:8]
	// hostAddress is the Docker host for a container.
	hostAddress netip.Addr
)

func TestMain(m *testing.M) {
	code, err := testMain(m)
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

func testMain(m *testing.M) (int, error) {
	if runnerImage = os.Getenv("RUNNER_IMAGE"); runnerImage == "" {
		return 0, fmt.Errorf("RUNNER_IMAGE must name the image to test: run `make runner-contract`")
	}
	host, err := dockerCLI("run", "--rm", "--add-host=host.docker.internal:host-gateway", "--entrypoint=getent", runnerImage, "ahostsv4", "host.docker.internal")
	if err != nil {
		return 0, err
	}
	if hostAddress, err = netip.ParseAddr(strings.Fields(host)[0]); err != nil {
		return 0, err
	}
	if probeImage, err = buildProbeImage(); err != nil {
		return 0, err
	}
	return runWithProbe(probeImage, support.StartPlatform, m.Run)
}

// The probe already exists when platform startup begins. Release it even
// when startup fails before any launcher has created a network.
func runWithProbe(image string, start func() (func(), error), run func() int) (code int, err error) {
	defer func() {
		_, removeErr := dockerCLI("image", "rm", image)
		err = errors.Join(err, removeErr)
	}()
	stop, err := start()
	if err != nil {
		return 0, err
	}
	defer stop()
	code = run()
	// A focused run may never launch a container.
	networks, err := dockerCLI("network", "ls", "--format", "{{.Name}}")
	if err == nil && slices.Contains(strings.Fields(networks), dockerNetwork) {
		_, err = dockerCLI("network", "rm", dockerNetwork)
	}
	return code, err
}

func TestPlatformStartupFailureRemovesProbe(t *testing.T) {
	t.Parallel()
	image := dockerNetwork + ":failed-" + uuid.NewString()
	if _, err := dockerCLI("tag", probeImage, image); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dockerCLI("image", "rm", image) })
	failed := errors.New("platform failed to start")
	_, err := runWithProbe(image, func() (func(), error) { return nil, failed }, func() int {
		t.Fatal("tests ran after startup failed")
		return 1
	})
	if !errors.Is(err, failed) {
		t.Fatalf("startup error = %v, want %v", err, failed)
	}
	if ids, err := dockerCLI("image", "ls", "--quiet", image); err != nil || ids != "" {
		t.Fatalf("probe after failed startup = %q, %v", ids, err)
	}
}

// buildProbeImage adds testdata/probe to the MCP Catalog of the image.
func buildProbeImage() (name string, err error) {
	id, err := dockerCLI("create", runnerImage)
	if err != nil {
		return "", err
	}
	defer func() {
		_, removeErr := dockerCLI("rm", "--force", id)
		err = errors.Join(err, removeErr)
	}()
	if _, err := dockerCLI("cp", "testdata/probe", id+":"+protocol.CatalogDir+"/probe"); err != nil {
		return "", err
	}
	name = dockerNetwork + ":probe"
	_, err = dockerCLI("commit", id, name)
	return name, err
}

func dockerCLI(args ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("docker", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	if args[0] == "logs" {
		// Docker forwards the container's stderr separately from stdout.
		return string(out) + stderr.String(), nil
	}
	return strings.TrimSpace(string(out)), nil
}

// lab starts runners for one test.
type lab struct {
	*runner.Executor
	launcher *docker.Launcher
}

// newLab returns a lab whose runners may reach allowed. Options may change
// the launcher's.
func newLab(t *testing.T, allowed []protocol.Destination, options ...func(*docker.Options)) lab {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(t.Output(), nil))
	o := docker.Options{Image: runnerImage, Network: dockerNetwork, Allow: allowed, MaxAge: time.Hour, Logger: logger}
	for _, option := range options {
		option(&o)
	}
	launcher, err := docker.New(o)
	if err != nil {
		t.Fatal(err)
	}
	l := lab{Executor: runner.NewExecutor(launcher, logger), launcher: launcher}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := l.Close(ctx); err != nil {
			t.Errorf("close executor: %v", err)
		}
		launcher.Close()
	})
	return l
}

// withProbe adds the catalog server "probe", see testdata.
func withProbe(o *docker.Options) { o.Image = probeImage }

// limits are small, because several runners share the machine.
var limits = biz.RunnerLimits{MemoryBytes: 1 << 30, CPUs: 2, Processes: 256}

func (l lab) create(t *testing.T, workspace biz.Workspace) biz.Runner {
	t.Helper()
	r, err := l.Create(t.Context(), biz.RunnerSpec{Workspace: workspace, Limits: limits})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return r
}

// newWorkspace returns a Workspace with one Tracked Repository, "shop", whose
// run.sh is executable.
func newWorkspace(t *testing.T) biz.Workspace {
	t.Helper()
	dir := t.TempDir()
	w := biz.Workspace{ID: uuid.NewString(), AssetsDir: filepath.Join(dir, "qa"), ArtifactsDir: filepath.Join(dir, "artifacts"),
		UserID: os.Getuid(), GroupID: max(os.Getgid(), 1)}
	shop := filepath.Join(dir, "shop")
	w.Repositories = []biz.WorkspaceRepository{{RepositoryRef: biz.RepositoryRef{RepositoryName: "Shop", Ref: "main"}, Name: "shop", Dir: shop}}
	for _, path := range []string{w.AssetsDir, w.ArtifactsDir, shop} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(shop, "README.md"), "The shop sells teapots.\n")
	write(t, filepath.Join(shop, "run.sh"), "#!/bin/sh\necho ran\n")
	if err := os.Chmod(filepath.Join(shop, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	return w
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// onHost is how a container reaches a listener of the test, and the rule that
// allows it.
func onHost(t *testing.T, address net.Addr) (hostPort string, rule protocol.Destination) {
	t.Helper()
	port := address.(*net.TCPAddr).AddrPort().Port()
	return fmt.Sprintf("host.docker.internal:%d", port), protocol.Destination{Network: netip.PrefixFrom(hostAddress, 32), Port: port}
}

// inspect runs the body of a test in the runner and decodes what it assigns
// to found. The code is that of a Test Spec, so it runs as programs do that
// an agent writes. It can use fs, net, run(command, ...args) and
// attempt(function), which returns an error's code instead of throwing.
func inspect(t *testing.T, r biz.Runner, w biz.Workspace, run biz.PlaywrightRun, body string, found any) {
	t.Helper()
	name := "tests/api/inspect-" + uuid.NewString()[:8] + ".spec.ts"
	write(t, filepath.Join(w.AssetsDir, name), `
import { test } from '@playwright/test';
import fs from 'node:fs';
import net from 'node:net';
import { spawnSync } from 'node:child_process';
const run = (command: string, ...args: string[]) => {
  const { status, stdout, stderr, error } = spawnSync(command, args, { encoding: 'utf8' });
  return (error as any)?.code ?? (stdout + stderr).trim() + ' [' + status + ']';
};
const attempt = (action: () => unknown) => {
  try { return String(action() ?? 'done'); } catch (error: any) { return error.code ?? String(error); }
};
const connect = (host: string, port: number) => new Promise<string>((resolve) => {
  const socket = net.connect({ host, port, timeout: 5000 });
  socket.once('connect', () => { socket.destroy(); resolve('connected'); });
  socket.once('timeout', () => { socket.destroy(); resolve('timeout'); });
  socket.once('error', (error: any) => resolve(error.code));
});
void [fs, run, attempt, connect];
test('inspect', async ({}) => {
  let found: any;
`+body+`
  fs.writeFileSync('/artifacts/found.json', JSON.stringify(found));
});
`)
	run.Mode, run.Files = biz.PlaywrightAPI, []string{name}
	if run.Timeout == 0 {
		run.Timeout = time.Minute
	}
	var log strings.Builder
	result, err := r.Playwright(t.Context(), run, func(event biz.PlaywrightEvent) { fmt.Fprintf(&log, "%+v\n", event) })
	if err != nil || result.Outcome != biz.RunCompleted || result.Passed != 1 {
		t.Fatalf("inspect: %+v, %v\n%s", result, err, log.String())
	}
	if err := os.Remove(filepath.Join(w.AssetsDir, name)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(w.ArtifactsDir, "found.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, found); err != nil {
		t.Fatal(err)
	}
}

// containers returns the names of the containers that belong to r.
func containers(t *testing.T, r biz.Runner) string {
	t.Helper()
	out, err := dockerCLI("ps", "--all", "--filter", "name="+r.ID(), "--format", "{{.Names}}")
	if err != nil {
		t.Fatal(err)
	}
	return out
}
