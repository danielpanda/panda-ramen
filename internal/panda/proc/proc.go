// Package proc starts panda's child CLIs (the Cursor CLI) in a process group
// of their own, so a cancel or a timeout ends the whole process tree, not only
// the direct child. Everything that differs by OS (how a group is made and
// killed, the longest argument the OS accepts) lives in proc_unix.go and
// proc_windows.go.
package proc

import (
	"context"
	"os/exec"
	"time"
)

// waitDelay bounds the wait for output after the child exits or is killed:
// a grandchild can keep stdout open.
const waitDelay = 5 * time.Second

// Command returns a command for bin that runs in its own process group. When
// ctx is done, the whole group is killed.
func Command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	setGroup(cmd)
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = waitDelay
	return cmd
}
