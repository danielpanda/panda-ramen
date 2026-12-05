//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// MaxArgBytes is the longest single argument panda passes to a child. Linux
// caps one argument at 128 KiB (MAX_ARG_STRLEN); the margin covers the rest.
const MaxArgBytes = 120 << 10

func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killGroup sends SIGKILL to the child's process group (pgid = child pid).
func killGroup(cmd *exec.Cmd) error {
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
