//go:build contract

package contract

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner"
	"edgerunner/internal/runner/docker"
	"edgerunner/internal/runner/protocol"
)

func TestDestroyedAndIdleRunnersLeaveNoContainer(t *testing.T) {
	t.Parallel()
	l := newLab(t, nil)
	destroyed := l.create(t, newWorkspace(t))
	if containers(t, destroyed) != destroyed.ID() {
		t.Fatal("the container has another name, so the test proves nothing")
	}
	if err := destroyed.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	idle, err := l.Create(t.Context(), biz.RunnerSpec{Workspace: newWorkspace(t), Limits: limits, IdleTimeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	<-idle.Done()
	if left := containers(t, destroyed) + containers(t, idle); left != "" {
		t.Errorf("left behind: %s", left)
	}
}

func TestCrashedRunnerIsReportedAndRemoved(t *testing.T) {
	t.Parallel()
	var r biz.Runner
	model := newLLM(t, reply{hang: func() { _, _ = dockerCLI("kill", r.ID()) }})
	r = newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t))
	if _, err := r.Turn(t.Context(), model.turn("Crash"), func(biz.TurnEvent) {}); !errors.Is(err, biz.ErrRunnerLost) {
		t.Errorf("Turn: %v, want ErrRunnerLost", err)
	}
	<-r.Done()
	if left := containers(t, r); left != "" {
		t.Errorf("left behind: %s", left)
	}
}

func TestEngineLearnsNoSecrets(t *testing.T) {
	t.Parallel()
	var r biz.Runner
	var inspected, logs string
	// What the agent reads comes back over the container's output.
	model := newLLM(t, use("Read", map[string]any{"file_path": "/repos/shop/README.md"}), reply{hang: func() {
		inspected, _ = dockerCLI("inspect", r.ID())
		logs, _ = dockerCLI("logs", r.ID())
		_, _ = dockerCLI("kill", r.ID())
	}})
	r = newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t))
	_, _ = r.Turn(t.Context(), model.turn("PRIVATE-PROMPT"), func(biz.TurnEvent) {})
	if !strings.Contains(inspected, r.ID()) {
		t.Fatalf("docker inspect: %q", inspected)
	}
	for _, secret := range []string{authToken, "PRIVATE-PROMPT", "teapots"} {
		if strings.Contains(inspected+logs, secret) {
			t.Errorf("the engine knows %q", secret)
		}
	}
}

func TestCancelledCreateLeavesNoContainer(t *testing.T) {
	t.Parallel()
	label := "test=" + uuid.NewString()
	name, value, _ := strings.Cut(label, "=")
	l, w := newLab(t, nil), newWorkspace(t)
	for wait := time.Duration(0); wait <= 60*time.Millisecond; wait += 15 * time.Millisecond {
		ctx, cancel := context.WithTimeout(t.Context(), wait)
		r, err := l.Create(ctx, biz.RunnerSpec{Workspace: w, Limits: limits, Labels: map[string]string{name: value}})
		cancel()
		if err == nil {
			if err := r.Destroy(t.Context()); err != nil {
				t.Errorf("Destroy: %v", err)
			}
		} else if !errors.Is(err, biz.ErrRunnerUnavailable) {
			t.Errorf("Create: %v, want ErrRunnerUnavailable", err)
		}
	}
	if left, err := dockerCLI("ps", "--all", "--quiet", "--filter", "label="+label); err != nil || left != "" {
		t.Errorf("left behind: %q, %v", left, err)
	}
}

// TestContainerEndsWithTheControlPlane closes the connection like the kernel
// does for a process that crashed.
func TestContainerEndsWithTheControlPlane(t *testing.T) {
	t.Parallel()
	id := "runner-" + uuid.NewString()
	container, err := newLab(t, nil).launcher.Launch(t.Context(), runner.ContainerSpec{ID: id, Limits: limits, UserID: 1000, GroupID: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if err := container.Conn.Close(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		left, err := dockerCLI("ps", "--all", "--quiet", "--filter", "name="+id)
		if err != nil {
			t.Fatal(err)
		}
		if left == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the container is still there")
		}
	}
}

func TestSweepRemovesOnlyExpiredRunners(t *testing.T) {
	t.Parallel()
	sleep := func(labels ...string) string {
		args := []string{"run", "--detach", "--rm", "--entrypoint=sleep"}
		for _, label := range labels {
			args = append(args, "--label="+label)
		}
		id, err := dockerCLI(append(args, runnerImage, "600")...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = dockerCLI("rm", "--force", id) })
		return id
	}
	expired := sleep("edgerunner.runner=old", "edgerunner.runner.expires=1")
	foreign := sleep("edgerunner.runner.expires=1")
	l := newLab(t, nil)
	alive := l.create(t, newWorkspace(t))
	if err := l.launcher.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	left, err := dockerCLI("ps", "--all", "--quiet", "--no-trunc")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(left, expired) {
		t.Error("the expired runner is still there")
	}
	if !strings.Contains(left, foreign) {
		t.Error("a container that is no runner is gone")
	}
	if containers(t, alive) == "" {
		t.Error("a runner in use is gone")
	}
}

func TestLaunchFailuresSayWhatToDo(t *testing.T) {
	w := newWorkspace(t)
	missing := w
	missing.AssetsDir = w.AssetsDir + "-missing"
	for _, c := range []struct {
		name      string
		workspace biz.Workspace
		option    func(*docker.Options)
		want      string
	}{
		{"image", w, func(o *docker.Options) { o.Image = "qa-web-agent-runner:does-not-exist" }, "make runner-image"},
		{"Workspace", missing, func(*docker.Options) {}, "WORKSPACE_ROOT"},
		{"Workspace outside its root", w, func(o *docker.Options) { o.WorkspaceRoot, o.HostWorkspaceRoot = "/data/workspaces", "/srv/workspaces" }, "outside the Workspaces"},
	} {
		_, err := newLab(t, nil, c.option).Create(t.Context(), biz.RunnerSpec{Workspace: c.workspace, Limits: limits})
		if !errors.Is(err, biz.ErrRunnerUnavailable) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	t.Setenv("DOCKER_HOST", "unix://"+os.TempDir()+"/no-docker.sock")
	_, err := newLab(t, nil).Create(t.Context(), biz.RunnerSpec{Workspace: w, Limits: limits})
	if !errors.Is(err, biz.ErrRunnerUnavailable) || !strings.Contains(err.Error(), "check DOCKER_HOST") {
		t.Errorf("engine: %v", err)
	}
}
