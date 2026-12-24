//go:build linux

package main

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"edgerunner/internal/runner/protocol"
)

// killTimeout is how long killed processes may take to disappear. Only one
// that hangs in the kernel takes longer.
const killTimeout = 10 * time.Second

// processes is everything that runs in the container next to the daemon. The
// daemon is the init process of the container, so it inherits every orphan,
// and it alone collects ended processes.
type processes struct {
	mu sync.Mutex
	// waiting gets the status of the processes that the daemon started.
	waiting map[int]chan syscall.WaitStatus
	// reaped gets a value after processes ended.
	reaped chan struct{}
}

func newProcesses() *processes {
	p := &processes{waiting: map[int]chan syscall.WaitStatus{}, reaped: make(chan struct{}, 1)}
	children := make(chan os.Signal, 1)
	signal.Notify(children, unix.SIGCHLD)
	go func() { // It lives as long as the daemon.
		for range children {
			p.reap()
		}
	}()
	return p
}

// child is a program with its environment and streams.
type child struct {
	path string
	// args include the name of the program.
	args  []string
	env   []string
	files [3]*os.File
}

// start starts c. The status arrives on the returned channel.
func (p *processes) start(c child) (pid int, ended <-chan syscall.WaitStatus, err error) {
	p.mu.Lock() // The process must not be reaped before it is known.
	defer p.mu.Unlock()
	process, err := os.StartProcess(c.path, c.args, &os.ProcAttr{Dir: protocol.AssetsDir, Env: c.env, Files: c.files[:]})
	if err != nil {
		return 0, nil, err
	}
	pid = process.Pid
	_ = process.Release() // reap waits for it.
	status := make(chan syscall.WaitStatus, 1)
	p.waiting[pid] = status
	return pid, status, nil
}

// reap collects all ended processes. It reports whether others remain.
func (p *processes) reap() (remain bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() {
		select {
		case p.reaped <- struct{}{}:
		default:
		}
	}()
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return false
		case pid == 0:
			return true
		case p.waiting[pid] != nil:
			p.waiting[pid] <- status
			delete(p.waiting, pid)
		}
	}
}

// killAll ends all processes but the daemon and waits until they are gone.
func (p *processes) killAll() error {
	deadline := time.After(killTimeout)
	for {
		// -1 is everything the daemon may signal but itself. A process that was
		// just forking needs another round.
		if err := unix.Kill(-1, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) {
			return err
		}
		if !p.reap() {
			return nil
		}
		select {
		case <-p.reaped:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			return errors.New("processes survive being killed")
		}
	}
}

// exitCode returns what a shell reports for status.
func exitCode(status syscall.WaitStatus) int {
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}
