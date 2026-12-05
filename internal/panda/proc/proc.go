// Package proc holds the OS-specific process handling panda and its upstream
// hooks share: process groups and their signals, liveness checks, exec, the
// mandatory Git Bash on Windows, and safe Windows .cmd shims. Everything that
// differs by OS lives in proc_unix.go and proc_windows.go; on Unix every helper
// does exactly what the upstream code did inline (Setpgid, Setsid,
// kill(-pgid, sig), kill(pid, 0), syscall.Exec).
package proc

import (
	"bytes"
	"context"
	"os/exec"
	"syscall"
	"time"
)

// waitDelay bounds the wait for output after the child exits or is killed:
// a grandchild can keep stdout open.
const waitDelay = 5 * time.Second

// Command returns a command for bin that runs in its own process group. When
// ctx is done, the whole group is killed. On Windows a .cmd shim is resolved
// to the program it wraps (Shim).
func Command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := Shim(exec.CommandContext(ctx, bin, args...))
	Group(cmd)
	cmd.Cancel = func() error { return SignalGroup(cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = waitDelay
	return cmd
}

// Output is cmd.Output with Track after Start, so on Windows the whole tree
// is in a Job Object. The stderr of a failed run is in the *exec.ExitError.
func Output(cmd *exec.Cmd) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	if cmd.Stderr == nil {
		cmd.Stderr = &stderr
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	Track(cmd)
	err := cmd.Wait()
	if exit, ok := err.(*exec.ExitError); ok {
		exit.Stderr = stderr.Bytes()
	}
	return stdout.Bytes(), err
}
