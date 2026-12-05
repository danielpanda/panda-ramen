//go:build windows

package proc

import "os/exec"

// MaxArgBytes is the longest single argument panda passes to a child. A
// Windows command line holds at most 32767 characters in all.
const MaxArgBytes = 30 << 10

// shortcut: no process group on Windows yet, so a cancel kills only the direct
// child, not its tree; Phase 3 replaces this with a Job Object.
func setGroup(cmd *exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error {
	return cmd.Process.Kill()
}
