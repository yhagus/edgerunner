//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"edgerunner/internal/runner/protocol"
)

// memoryMounts are the writable directories without a disk behind them, with
// their size in MiB and mode. They count towards the container's memory.
var memoryMounts = []struct {
	target string
	size   int
	mode   string
}{
	{protocol.RunDir, 256, "0700"},
	{socketDir, 1, "0700"},
	{temporaryDir, 1024, "1777"},
	{sharedMemoryDir, 1024, "1777"},
}

const (
	temporaryDir    = "/tmp"
	sharedMemoryDir = "/dev/shm"
)

// closedFlags are on every mount that programs can write to, and on those of
// Tracked Repositories.
const closedFlags = unix.MS_NOSUID | unix.MS_NODEV | unix.MS_NOEXEC

// start closes the container as root and replaces itself with the daemon,
// which has no privileges to open it again. When a step fails, or has no
// effect, the process and with it the container ends.
func start(encoded string) error {
	var setup protocol.Setup
	if err := json.Unmarshal([]byte(encoded), &setup); err != nil {
		return fmt.Errorf("read setup: %w", err)
	}
	if setup.UserID <= 0 || setup.GroupID <= 0 {
		return errors.New("programs must not run as root")
	}
	if err := closeMounts(setup); err != nil {
		return err
	}
	if err := closeNetwork(setup); err != nil {
		return fmt.Errorf("close the network: %w", err)
	}
	return unix.Exec("/usr/bin/setpriv", []string{"setpriv",
		"--reuid=" + strconv.Itoa(setup.UserID), "--regid=" + strconv.Itoa(setup.GroupID), "--clear-groups",
		"--inh-caps=-all", "--ambient-caps=-all", "--bounding-set=-all", "--no-new-privs",
		protocol.DaemonPath, commandServe}, []string{"PATH=" + protocol.SearchPath})
}

// closeMounts makes the Workspace noexec and Tracked Repositories read-only.
// Engines ignore these options or lack them, so it does not rely on what the
// container was created with.
func closeMounts(setup protocol.Setup) error {
	if err := nameUser(setup); err != nil {
		return fmt.Errorf("name the user: %w", err)
	}
	writable := slices.Clone(setup.Writable)
	for _, m := range memoryMounts {
		options := fmt.Sprintf("size=%dm,mode=%s,uid=%d,gid=%d", m.size, m.mode, setup.UserID, setup.GroupID)
		if err := unix.Mount("tmpfs", m.target, "tmpfs", closedFlags, options); err != nil {
			return fmt.Errorf("mount %s: %w", m.target, err)
		}
		writable = append(writable, m.target)
	}
	for _, target := range setup.ReadOnly {
		if err := unix.Mount("", target, "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY|closedFlags, ""); err != nil {
			return fmt.Errorf("make %s read-only: %w", target, mountHint(err))
		}
	}
	for _, target := range setup.Writable {
		if err := unix.Mount("", target, "", unix.MS_REMOUNT|unix.MS_BIND|closedFlags, ""); err != nil {
			return fmt.Errorf("make %s noexec: %w", target, mountHint(err))
		}
	}
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	return checkMounts(string(mounts), setup.ReadOnly, writable)
}

// nameUser covers /etc/passwd with one that has an entry for the user, whom
// Node programs look up. The image cannot know the ID.
func nameUser(setup protocol.Setup) error {
	// Any directory will do that closeMounts covers later.
	if err := unix.Mount("tmpfs", socketDir, "tmpfs", closedFlags, "size=1m,mode=0755"); err != nil {
		return err
	}
	file := path.Join(socketDir, "passwd")
	content := fmt.Sprintf("root:x:0:0:root:/root:/usr/sbin/nologin\nrunner:x:%d:%d::%s:/usr/sbin/nologin\n",
		setup.UserID, setup.GroupID, protocol.RunDir)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return err
	}
	if err := unix.Mount(file, "/etc/passwd", "", unix.MS_BIND, ""); err != nil {
		return err
	}
	return unix.Mount("", "/etc/passwd", "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY|closedFlags, "")
}

// mountHint explains the refusal that a security module causes.
func mountHint(err error) error {
	if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
		return fmt.Errorf("%w (AppArmor or another security module of the host forbids mounting)", err)
	}
	return err
}

// checkMounts verifies what the kernel made of the mounts. mountinfo has the
// format of /proc/self/mountinfo.
func checkMounts(mountinfo string, readOnly, writable []string) error {
	options := map[string][]string{}
	for line := range strings.Lines(mountinfo) {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			return fmt.Errorf("unreadable mount %q", line)
		}
		// A later mount at the same point covers the earlier one.
		options[fields[4]] = strings.Split(fields[5], ",")
	}
	if !slices.Contains(options["/"], "ro") {
		return errors.New("the root file system is writable")
	}
	for _, target := range slices.Concat(readOnly, writable) {
		access := "rw"
		if slices.Contains(readOnly, target) {
			access = "ro"
		}
		for _, option := range []string{access, "noexec", "nosuid", "nodev"} {
			if !slices.Contains(options[target], option) {
				return fmt.Errorf("%s is not mounted %s", target, option)
			}
		}
	}
	for target := range options {
		if slices.Contains(readOnly, target) || slices.Contains(writable, target) {
			continue
		}
		for _, parent := range []string{protocol.RepositoriesDir, protocol.AssetsDir, protocol.ArtifactsDir} {
			if target == parent || strings.HasPrefix(target, parent+"/") {
				return fmt.Errorf("unexpected mount at %s", path.Clean(target))
			}
		}
	}
	return nil
}
