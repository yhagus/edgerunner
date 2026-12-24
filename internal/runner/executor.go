// Package runner is the control plane's side of the runners: it starts them,
// talks to the daemon inside and turns what comes back into typed events. A
// Launcher supplies the container, so that everything else also works with
// the fake one that tests use.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

const (
	// describeTimeout is how long a started daemon may take to answer.
	describeTimeout = 30 * time.Second
	// removeTimeout bounds removing a container.
	removeTimeout = 30 * time.Second
)

// The limits of a container that a RunnerSpec leaves open. Claude Code asks
// for 4 GB, and Chromium runs next to it.
const (
	defaultMemoryBytes = 4 << 30
	defaultCPUs        = 2
	defaultProcesses   = 1024
)

// Launcher starts containers with the runner daemon as their main process.
type Launcher interface {
	// Launch returns a started container. When it fails, or when ctx ends
	// first, it leaves nothing behind.
	Launch(ctx context.Context, spec ContainerSpec) (Container, error)
}

// ContainerSpec is what a Launcher needs to know about one container.
type ContainerSpec struct {
	// ID is unique and valid in a container name.
	ID     string
	Mounts []Mount
	Limits biz.RunnerLimits
	Labels map[string]string
	// UserID and GroupID are those of the programs in the container.
	UserID, GroupID int
}

// Mount makes a directory of the control plane visible in a container. All
// mounts are noexec.
type Mount struct {
	// Source is a path on the control plane's disk and Target one in the
	// container.
	Source, Target string
	ReadOnly       bool
}

// Container is a running container.
type Container struct {
	// Conn is attached to the daemon's standard input and output.
	Conn net.Conn
	// Remove stops and deletes the container. The Executor calls it once,
	// after it closed Conn.
	Remove func(ctx context.Context) error
}

// Executor implements biz.RunnerExecutor. Close it before the process exits.
type Executor struct {
	launcher Launcher
	logger   *slog.Logger

	mu      sync.Mutex
	runners map[string]*runner
	closed  bool
}

// NewExecutor returns an Executor whose runners live in the containers of
// launcher.
func NewExecutor(launcher Launcher, logger *slog.Logger) *Executor {
	return &Executor{launcher: launcher, logger: logger.With("component", "runner"), runners: map[string]*runner{}}
}

// Create implements biz.RunnerExecutor.
func (e *Executor) Create(ctx context.Context, spec biz.RunnerSpec) (biz.Runner, error) {
	container := ContainerSpec{ID: "runner-" + uuid.NewString(), Mounts: mounts(spec.Workspace), Limits: withDefaults(spec.Limits),
		Labels: maps.Clone(spec.Labels), UserID: spec.Workspace.UserID, GroupID: spec.Workspace.GroupID}
	if container.UserID == 0 || container.GroupID == 0 {
		return nil, fmt.Errorf("%w: the Workspace belongs to root", biz.ErrRunnerUnavailable)
	}
	launched, err := e.launcher.Launch(ctx, container)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", biz.ErrRunnerUnavailable, err)
	}
	r, err := e.adopt(ctx, spec, container.ID, launched)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", biz.ErrRunnerUnavailable, err)
	}
	return r, nil
}

// adopt takes over a started container. It removes the container when the
// daemon does not answer as expected.
func (e *Executor) adopt(ctx context.Context, spec biz.RunnerSpec, id string, container Container) (*runner, error) {
	client, err := protocol.Dial(container.Conn)
	if err != nil {
		return nil, errors.Join(err, remove(container))
	}
	describeCtx, cancel := context.WithTimeout(ctx, describeTimeout)
	defer cancel()
	described, err := client.Describe(describeCtx, &protocol.DescribeRequest{})
	if err == nil && described.GetVersion() != protocol.Version {
		err = fmt.Errorf("the runner image speaks protocol version %d instead of %d", described.GetVersion(), protocol.Version)
	}
	if err != nil {
		return nil, errors.Join(err, client.Close(), remove(container))
	}
	r := newRunner(spec, id, client, container, e.logger)
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, errors.Join(errors.New("the executor is closed"), client.Close(), remove(container))
	}
	e.runners[id] = r
	e.mu.Unlock()
	go func() {
		r.supervise()
		e.mu.Lock()
		delete(e.runners, id)
		e.mu.Unlock()
		close(r.done)
	}()
	e.logger.Info("runner started", "runner", id)
	return r, nil
}

// Close destroys all runners and refuses new ones. It returns the error of
// ctx when that ends first.
func (e *Executor) Close(ctx context.Context) error {
	e.mu.Lock()
	e.closed = true
	runners := slices.Collect(maps.Values(e.runners))
	e.mu.Unlock()
	for _, r := range runners {
		r.end() // Together, not one after the other.
	}
	var errs []error
	for _, r := range runners {
		errs = append(errs, r.Destroy(ctx))
	}
	return errors.Join(errs...)
}

func remove(container Container) error {
	ctx, cancel := context.WithTimeout(context.Background(), removeTimeout)
	defer cancel()
	return container.Remove(ctx)
}

// mounts returns what a runner sees of the control plane's disk. Mirrors and
// the history of the QA Assets are not among it.
func mounts(w biz.Workspace) []Mount {
	out := []Mount{{Source: w.AssetsDir, Target: protocol.AssetsDir}, {Source: w.ArtifactsDir, Target: protocol.ArtifactsDir}}
	for _, repository := range w.Repositories {
		out = append(out, Mount{Source: repository.Dir, Target: path.Join(protocol.RepositoriesDir, repository.Name), ReadOnly: true})
	}
	return out
}

func withDefaults(limits biz.RunnerLimits) biz.RunnerLimits {
	if limits.MemoryBytes == 0 {
		limits.MemoryBytes = defaultMemoryBytes
	}
	if limits.CPUs == 0 {
		limits.CPUs = defaultCPUs
	}
	if limits.Processes == 0 {
		limits.Processes = defaultProcesses
	}
	return limits
}

// runner implements biz.Runner.
type runner struct {
	id        string
	workspace biz.Workspace
	client    *protocol.Client
	container Container
	logger    *slog.Logger

	// alive ends when the runner must go, by a call of end.
	alive context.Context
	end   context.CancelFunc
	// done is closed after the container is gone and removeErr is set.
	done      chan struct{}
	removeErr error

	idleTimeout time.Duration
	mu          sync.Mutex
	busy        bool
	// idle ends the runner. It is nil without a timeout.
	idle *time.Timer
}

func newRunner(spec biz.RunnerSpec, id string, client *protocol.Client, container Container, logger *slog.Logger) *runner {
	r := &runner{id: id, workspace: spec.Workspace, client: client, container: container,
		logger: logger.With("runner", id), done: make(chan struct{}), idleTimeout: spec.IdleTimeout}
	r.alive, r.end = context.WithCancel(context.Background())
	if r.idleTimeout > 0 {
		r.idle = time.AfterFunc(r.idleTimeout, r.recycle)
	}
	return r
}

// supervise waits for the end of the runner and cleans up.
func (r *runner) supervise() {
	select {
	case <-r.client.Closed():
		if r.alive.Err() == nil {
			r.logger.Warn("runner lost")
		}
		r.end()
	case <-r.alive.Done():
	}
	_ = r.client.Close() // Nobody is left to use the connection.
	if r.removeErr = remove(r.container); r.removeErr != nil {
		r.logger.Error("runner container left behind", "error", r.removeErr)
		return
	}
	r.logger.Info("runner removed")
}

// ID implements biz.Runner.
func (r *runner) ID() string { return r.id }

// Done implements biz.Runner.
func (r *runner) Done() <-chan struct{} { return r.done }

// Destroy implements biz.Runner.
func (r *runner) Destroy(ctx context.Context) error {
	r.end()
	select {
	case <-r.done:
		return r.removeErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// acquire makes the caller the only user of the runner until it calls
// release.
func (r *runner) acquire() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.alive.Err() != nil {
		return biz.ErrRunnerLost
	}
	if r.busy {
		return biz.ErrRunnerBusy
	}
	r.busy = true
	if r.idle != nil {
		r.idle.Stop()
	}
	return nil
}

func (r *runner) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.busy = false
	if r.idle != nil && r.alive.Err() == nil {
		r.idle.Reset(r.idleTimeout)
	}
}

// recycle ends an idle runner.
func (r *runner) recycle() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.busy { // Otherwise acquire came first.
		r.logger.Info("runner idle for too long")
		r.end()
	}
}
