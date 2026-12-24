//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// giveUpPrivileges makes sure that neither the daemon nor what it starts can
// open the container again, and hides the daemon's connection from its
// children, which run as the same user.
func giveUpPrivileges() error {
	if err := forbidUserNamespaces(); err != nil {
		return fmt.Errorf("forbid user namespaces: %w", err)
	}
	// Makes /proc/<pid> belong to root and forbids ptrace.
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return err
	}
	status, err := os.ReadFile("/proc/thread-self/status")
	if err != nil {
		return err
	}
	return checkPrivileges(string(status))
}

// checkPrivileges reads the format of /proc/<pid>/status.
func checkPrivileges(status string) error {
	want := map[string]string{"NoNewPrivs": "1", "Seccomp": "2"}
	for _, set := range []string{"CapInh", "CapPrm", "CapEff", "CapBnd", "CapAmb"} {
		want[set] = "0000000000000000"
	}
	for line := range strings.Lines(status) {
		name, value, _ := strings.Cut(line, ":")
		values := strings.Fields(value)
		if (name == "Uid" || name == "Gid") && (len(values) != 4 || slices.Contains(values, "0")) {
			return errors.New("the daemon runs as root")
		}
		if expected, ok := want[name]; ok {
			if len(values) != 1 || values[0] != expected {
				return fmt.Errorf("the daemon has privileges left: %s", strings.TrimSpace(line))
			}
			delete(want, name)
		}
	}
	if len(want) > 0 {
		return errors.New("the kernel does not report all privileges")
	}
	return nil
}

// Offsets in struct seccomp_data.
const (
	seccompNumber   = 0
	seccompArch     = 4
	seccompArgument = 16
)

// x32SyscallBit marks calls of another ABI, which numbers them differently.
const x32SyscallBit = 0x40000000

// forbidUserNamespaces denies creating one: inside it, a program would have
// all capabilities, and with them the kernel's largest attack surface. Docker
// denies that by default, but not in a container that may mount.
func forbidUserNamespaces() error {
	load := func(offset uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: offset}
	}
	// A jump skips yes or no instructions.
	jump := func(test uint16, value uint32, yes, no uint8) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_JMP | test | unix.BPF_K, K: value, Jt: yes, Jf: no}
	}
	answer := func(value uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: value}
	}
	filter := []unix.SockFilter{
		load(seccompArch),
		jump(unix.BPF_JEQ, auditArch, 0, 8), // to ENOSYS
		load(seccompNumber),
		jump(unix.BPF_JGE, x32SyscallBit, 6, 0),    // to ENOSYS
		jump(unix.BPF_JEQ, unix.SYS_CLONE3, 5, 0),  // to ENOSYS; libraries fall back to clone
		jump(unix.BPF_JEQ, unix.SYS_UNSHARE, 1, 0), // to the flags
		jump(unix.BPF_JEQ, unix.SYS_CLONE, 0, 4),   // to ALLOW
		load(seccompArgument),
		jump(unix.BPF_JSET, unix.CLONE_NEWUSER, 0, 2), // to ALLOW
		answer(unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)),
		answer(unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)),
		answer(unix.SECCOMP_RET_ALLOW),
	}
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	// TSYNC applies the filter to all threads of the process.
	_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC,
		uintptr(unsafe.Pointer(&program)))
	if errno != 0 {
		return errno
	}
	return nil
}
