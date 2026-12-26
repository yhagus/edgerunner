// Package docker starts runners as containers of a Docker Engine.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"edgerunner/internal/runner"
	"edgerunner/internal/runner/protocol"
)

const (
	// createTimeout bounds creating a container, startTimeout the time until
	// the daemon in it is ready, and removeTimeout removing one that failed.
	createTimeout = 30 * time.Second
	startTimeout  = 60 * time.Second
	removeTimeout = 30 * time.Second
	// checkTimeout bounds Check, which the start of the server waits for.
	checkTimeout = 5 * time.Second
	// removeInterval is the pause before removing is tried again.
	removeInterval = 250 * time.Millisecond
)

// Labels of our containers. Sweep touches no others.
const (
	labelRunner = "edgerunner.runner"
	// labelExpires is the Unix time from which a container counts as left
	// behind.
	labelExpires = "edgerunner.runner.expires"
)

// capabilities are what `runnerd start` needs to close the container. It
// drops them before anything else runs.
var capabilities = []string{"SYS_ADMIN", "NET_ADMIN", "SETUID", "SETGID", "SETPCAP"}

// Options configures a Launcher.
type Options struct {
	// Host is the URL of the engine. Empty means DOCKER_HOST of the process, or
	// else the local socket.
	Host string
	// Image is the runner image. It must be on the engine's host already.
	Image string
	// Network is the bridge network of the runners. It is created when it is
	// missing.
	Network string
	// WorkspaceRoot is the directory with all mounts, and HostWorkspaceRoot the
	// same one as the engine sees it. Empty means there is no difference.
	WorkspaceRoot, HostWorkspaceRoot string
	// Allow lists what runners may reach besides the public internet.
	Allow []protocol.Destination
	// Deny returns exceptions to Allow. It is called for every container,
	// because addresses change. Nil denies nothing more.
	Deny func(ctx context.Context) ([]protocol.Destination, error)
	// MaxAge is when a container counts as left behind by a crash. It must be
	// longer than any runner lives.
	MaxAge time.Duration
	Logger *slog.Logger
}

// Launcher implements runner.Launcher.
type Launcher struct {
	options Options
	engine  *client.Client

	mu sync.Mutex
	// prepared is set once the network exists and securityOptions are known.
	prepared        bool
	securityOptions []string
}

// New returns a Launcher for the engine at options.Host. The other variables
// of the Docker CLI count too, such as DOCKER_CERT_PATH. It does not connect
// yet. Close it at the end.
func New(options Options) (*Launcher, error) {
	settings := []client.Opt{client.FromEnv}
	if options.Host != "" {
		settings = append(settings, client.WithHost(options.Host))
	}
	engine, err := client.New(settings...)
	if err != nil {
		return nil, fmt.Errorf("configure the Docker client: %w", err)
	}
	return &Launcher{options: options, engine: engine}, nil
}

// Close closes idle connections to the engine.
func (l *Launcher) Close() error { return l.engine.Close() }

// Check reports why Launch would fail for every container: the engine does not
// answer or has no runner image.
func (l *Launcher) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	_, err := l.engine.ImageInspect(ctx, l.options.Image)
	switch {
	case err == nil:
		return nil
	case errdefs.IsNotFound(err):
		return l.explainMissingImage(err)
	default:
		return explain("look for the runner image", err)
	}
}

// Launch implements runner.Launcher.
func (l *Launcher) Launch(ctx context.Context, spec runner.ContainerSpec) (runner.Container, error) {
	securityOptions, err := l.prepare(ctx)
	if err != nil {
		return runner.Container{}, err
	}
	options, err := l.createOptions(ctx, spec, securityOptions)
	if err != nil {
		return runner.Container{}, err
	}
	// An abandoned request could still create the container later.
	createCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), createTimeout)
	defer cancel()
	created, err := l.engine.ContainerCreate(createCtx, options)
	if err != nil {
		l.forget()
		if createCtx.Err() != nil {
			err = errors.Join(err, l.discard(ctx, spec.ID)) // Nobody knows whether it exists.
		}
		return runner.Container{}, l.explainCreate(err)
	}
	for _, warning := range created.Warnings {
		l.options.Logger.Warn("Docker warns about a runner", "runner", spec.ID, "warning", warning)
	}
	conn, err := l.start(ctx, spec.ID, created.ID)
	if err != nil {
		l.forget()
		return runner.Container{}, errors.Join(err, l.discard(ctx, created.ID))
	}
	return runner.Container{Conn: conn, Remove: func(ctx context.Context) error { return l.remove(ctx, created.ID) }}, nil
}

// prepare makes sure that the network exists and returns the engine's
// security options.
func (l *Launcher) prepare(ctx context.Context) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prepared {
		return l.securityOptions, nil
	}
	info, err := l.engine.Info(ctx, client.InfoOptions{})
	if err != nil {
		return nil, explain("ask the Docker Engine about itself", err)
	}
	securityOptions := []string{"no-new-privileges"}
	for _, option := range info.Info.SecurityOptions {
		// Docker's profile forbids mounting, which `runnerd start` has to do.
		if strings.Contains(option, "name=apparmor") {
			securityOptions = append(securityOptions, "apparmor=unconfined")
		}
	}
	if err := l.ensureNetwork(ctx); err != nil {
		return nil, err
	}
	l.securityOptions, l.prepared = securityOptions, true
	return securityOptions, nil
}

// forget makes the next Launch prepare again: the cause of a failure may be
// that somebody removed the network.
func (l *Launcher) forget() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prepared = false
}

func (l *Launcher) ensureNetwork(ctx context.Context) error {
	name := l.options.Network
	found, err := l.engine.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err == nil {
		if driver := found.Network.Driver; driver == "host" || driver == "null" {
			// The rules of the runners would apply to the whole host.
			return fmt.Errorf("the Docker network %q is no network for runners, check RUNNER_NETWORK", name)
		}
		return nil
	}
	if !errdefs.IsNotFound(err) {
		return explain(fmt.Sprintf("find the Docker network %q", name), err)
	}
	// Runners already refuse each other's packets. This is a second barrier.
	_, err = l.engine.NetworkCreate(ctx, name, client.NetworkCreateOptions{Driver: "bridge",
		Options: map[string]string{"com.docker.network.bridge.enable_icc": "false"}, Labels: map[string]string{labelRunner: "network"}})
	if err != nil && !errdefs.IsConflict(err) && !errdefs.IsAlreadyExists(err) { // Another process may be faster.
		return explain(fmt.Sprintf("create the Docker network %q", name), err)
	}
	return nil
}

func (l *Launcher) createOptions(ctx context.Context, spec runner.ContainerSpec, securityOptions []string) (client.ContainerCreateOptions, error) {
	setup := protocol.Setup{UserID: spec.UserID, GroupID: spec.GroupID, Allow: l.options.Allow}
	if l.options.Deny != nil {
		var err error
		if setup.Deny, err = l.options.Deny(ctx); err != nil {
			return client.ContainerCreateOptions{}, fmt.Errorf("find the addresses that runners must not reach: %w", err)
		}
	}
	var mounts []mount.Mount
	for _, m := range spec.Mounts {
		source, err := l.hostPath(m.Source)
		if err != nil {
			return client.ContainerCreateOptions{}, err
		}
		mounts = append(mounts, mount.Mount{Type: mount.TypeBind, Source: source, Target: m.Target, ReadOnly: m.ReadOnly,
			BindOptions: &mount.BindOptions{Propagation: mount.PropagationRPrivate}})
		if m.ReadOnly {
			setup.ReadOnly = append(setup.ReadOnly, m.Target)
		} else {
			setup.Writable = append(setup.Writable, m.Target)
		}
	}
	encoded, err := json.Marshal(setup)
	if err != nil {
		return client.ContainerCreateOptions{}, err
	}
	labels := maps.Clone(spec.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[labelRunner] = spec.ID
	labels[labelExpires] = strconv.FormatInt(time.Now().Add(l.options.MaxAge).Unix(), 10)
	return client.ContainerCreateOptions{
		Name: spec.ID,
		Config: &container.Config{
			Image: l.options.Image, User: "0:0", Cmd: []string{protocol.CommandStart, string(encoded)}, Labels: labels,
			// The daemon's input ends with the connection of this process, and the
			// daemon with it, also when this process crashes.
			OpenStdin: true, StdinOnce: true, AttachStdin: true, AttachStdout: true, AttachStderr: true,
		},
		HostConfig: &container.HostConfig{
			NetworkMode: container.NetworkMode(l.options.Network), Mounts: mounts, ReadonlyRootfs: true, AutoRemove: true,
			// The connection runs over the container's output, which holds
			// everything that the agent and the tests see.
			LogConfig: container.LogConfig{Type: "none"},
			// For servers on the Docker host, if the rules allow them.
			ExtraHosts: []string{"host.docker.internal:host-gateway"},
			CapDrop:    []string{"ALL"}, CapAdd: capabilities, SecurityOpt: securityOptions,
			Resources: container.Resources{Memory: spec.Limits.MemoryBytes, MemorySwap: spec.Limits.MemoryBytes, // No swap.
				NanoCPUs: int64(spec.Limits.CPUs * 1e9), PidsLimit: &spec.Limits.Processes},
		},
	}, nil
}

// hostPath returns the path of a directory for the engine.
func (l *Launcher) hostPath(source string) (string, error) {
	if l.options.HostWorkspaceRoot == "" {
		return source, nil
	}
	relative, err := filepath.Rel(l.options.WorkspaceRoot, source)
	if err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("%s is outside the Workspaces in %s", source, l.options.WorkspaceRoot)
	}
	return filepath.Join(l.options.HostWorkspaceRoot, relative), nil
}

// start attaches to the container, starts it and waits until its daemon is
// ready.
func (l *Launcher) start(ctx context.Context, name, id string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	// Output from before the attachment would be lost.
	attached, err := l.engine.ContainerAttach(ctx, id, client.ContainerAttachOptions{Stream: true, Stdin: true, Stdout: true, Stderr: true})
	if err != nil {
		return nil, explain("attach to the runner container", err)
	}
	stdout, output := io.Pipe()
	log := &daemonLog{logger: l.options.Logger.With("runner", name)}
	go func() { // It ends with the connection.
		_, err := stdcopy.StdCopy(output, log, attached.Reader)
		output.CloseWithError(errors.Join(io.EOF, err))
	}()
	conn := protocol.NewConn(stdout, attached.Conn, func() error {
		attached.Close()
		return stdout.Close()
	})
	if _, err := l.engine.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return nil, errors.Join(explain("start the runner container", err), conn.Close())
	}
	defer context.AfterFunc(ctx, func() { stdout.Close() })()
	ready := make([]byte, len(protocol.ReadyLine))
	if _, err = io.ReadFull(stdout, ready); err == nil && string(ready) == protocol.ReadyLine {
		return conn, nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("the runner container did not get ready: %w", ctx.Err())
	} else {
		err = fmt.Errorf("the runner container ended during its setup: %s", log.last())
	}
	return nil, errors.Join(err, conn.Close())
}

// discard removes a container that is of no use, even when ctx has ended.
func (l *Launcher) discard(ctx context.Context, container string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
	defer cancel()
	return l.remove(ctx, container)
}

// remove deletes a container with everything in it, whatever state it is in.
// It tries until ctx ends. After that, Sweep gets it.
func (l *Launcher) remove(ctx context.Context, container string) error {
	for {
		_, err := l.engine.ContainerRemove(ctx, container, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		if err == nil || errdefs.IsNotFound(err) {
			return nil
		}
		// A conflict means that the engine is removing it already.
		select {
		case <-ctx.Done():
			return explain("remove the runner container "+container, err)
		case <-time.After(removeInterval):
		}
	}
}

// explainCreate adds what an operator can do about a failure to create a
// container.
func (l *Launcher) explainCreate(err error) error {
	switch {
	case errdefs.IsNotFound(err) && strings.Contains(err.Error(), "image"):
		return l.explainMissingImage(err)
	case strings.Contains(err.Error(), "bind source path"):
		return fmt.Errorf("the Docker host has no such Workspace: check that WORKSPACE_ROOT is on it, or set RUNNER_HOST_WORKSPACE_ROOT: %w", err)
	default:
		return explain("create the runner container", err)
	}
}

func (l *Launcher) explainMissingImage(err error) error {
	return fmt.Errorf("the runner image %q is not on the Docker host: build it with `make runner-image` or pull it, and check RUNNER_IMAGE: %w", l.options.Image, err)
}

func explain(action string, err error) error {
	if client.IsErrConnectionFailed(err) {
		return fmt.Errorf("%s: the Docker Engine does not answer, check DOCKER_HOST: %w", action, err)
	}
	return fmt.Errorf("%s: %w", action, err)
}

// daemonLog reads the daemon's standard error.
type daemonLog struct {
	logger *slog.Logger

	mu      sync.Mutex
	partial []byte
	// recent is the last whole line.
	recent string
}

// maxLogLine is where longer lines of the daemon are cut.
const maxLogLine = 4 << 10

// Write implements io.Writer.
func (d *daemonLog) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range p {
		if c != '\n' {
			if len(d.partial) < maxLogLine {
				d.partial = append(d.partial, c)
			}
			continue
		}
		line := strings.ToValidUTF8(string(d.partial), "\uFFFD")
		d.partial = d.partial[:0]
		d.recent = line
		d.logger.Warn("runner daemon", "message", line)
	}
	return len(p), nil
}

// last returns the latest line.
func (d *daemonLog) last() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.recent == "" {
		return "it gave no reason"
	}
	return d.recent
}
