//go:build unix

package proc

import (
	"errors"
	"os/exec"
	"syscall"
)

// MaxArgBytes is the longest single argument panda passes to a child. Linux
// caps one argument at 128 KiB (MAX_ARG_STRLEN); the margin covers the rest.
const MaxArgBytes = 120 << 10

// ExecKeepsFDs reports whether Exec keeps the process and its descriptors
// (true: syscall.Exec replaces the image in place).
const ExecKeepsFDs = true

// Group makes cmd the leader of a new process group.
func Group(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Session starts cmd in a new session, detached from the caller.
func Session(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// Track is a no-op on Unix: the process group already holds the tree.
func Track(*exec.Cmd) {}

// SignalGroup sends sig to the process group led by pid (kill(-pid, sig));
// sig 0 checks that the group has a member.
func SignalGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return syscall.ESRCH // kill(-0) would signal our own group
	}
	return syscall.Kill(-pid, sig)
}

// Signal sends sig to the process pid alone.
func Signal(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return syscall.ESRCH
	}
	return syscall.Kill(pid, sig)
}

// Alive reports whether pid runs. EPERM means it exists but is not ours.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Exec replaces the process image (syscall.Exec). It returns only on error.
func Exec(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}

// Shell returns cmd unchanged: Unix runs sh and bash from PATH.
func Shell(cmd *exec.Cmd) *exec.Cmd { return cmd }

// Shim returns cmd unchanged: Unix has no .cmd shims.
func Shim(cmd *exec.Cmd) *exec.Cmd { return cmd }
