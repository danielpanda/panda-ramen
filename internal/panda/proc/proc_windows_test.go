//go:build windows

package proc

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func gitBashOrSkip(t *testing.T) {
	t.Helper()
	if cmd := Shell(exec.Command("sh")); cmd.Err != nil {
		t.Skipf("no Git Bash on this machine: %v", cmd.Err)
	}
}

// Shell runs POSIX sh syntax through Git Bash.
func TestShellRunsGitBash(t *testing.T) {
	gitBashOrSkip(t)
	out, err := Shell(exec.Command("sh", "-c", `echo $((40+2)) "$0"`)).Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), "42") {
		t.Fatalf("output %q, err %v", out, err)
	}
}

// Without Git Bash the command fails to start; it never falls back.
func TestShellFailsFastWithoutGitBash(t *testing.T) {
	t.Setenv(GitBashEnv, `C:\nowhere\bash.exe`)
	cmd := Shell(exec.Command("sh", "-c", "echo hi"))
	if cmd.Err == nil || !strings.Contains(cmd.Err.Error(), GitBashEnv) {
		t.Fatalf("Err = %v", cmd.Err)
	}
	if err := cmd.Run(); err == nil {
		t.Fatal("the command ran without Git Bash")
	}
}

// A tracked tree is ended by SignalGroup: the background sleep holds stdout,
// so Wait would block until WaitDelay if only bash died.
func TestTrackAndSignalGroupKillTree(t *testing.T) {
	gitBashOrSkip(t)
	cmd := Shell(exec.Command("sh", "-c", "sleep 30 & wait"))
	Group(cmd)
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	Track(cmd)
	pid := cmd.Process.Pid
	if !Alive(pid) || SignalGroup(pid, 0) != nil {
		t.Fatal("tracked tree not reported alive")
	}
	time.Sleep(300 * time.Millisecond) // let bash start sleep inside the job
	start := time.Now()
	if err := SignalGroup(pid, syscall.SIGTERM); err != nil {
		t.Fatalf("SignalGroup: %v", err)
	}
	_ = cmd.Wait()
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("tree took %v to end; the sleep survived", d)
	}
	deadline := time.Now().Add(2 * time.Second)
	for SignalGroup(pid, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if SignalGroup(pid, 0) == nil {
		t.Error("job still tracked after the tree ended")
	}
}

// Live check against the installed Cursor CLI (PANDA_LIVE=1): its agent.cmd
// shim resolves to node.exe + index.js and `--version` runs without cmd.exe.
func TestLiveCursorShim(t *testing.T) {
	if os.Getenv("PANDA_LIVE") != "1" {
		t.Skip("set PANDA_LIVE=1 to run against the installed Cursor CLI")
	}
	cmd := Shim(exec.Command("agent", "--version"))
	if cmd.Err != nil {
		t.Fatalf("Shim: %v", cmd.Err)
	}
	if !strings.HasSuffix(strings.ToLower(cmd.Path), `node.exe`) {
		t.Fatalf("Path = %s, want the bundled node.exe", cmd.Path)
	}
	out, err := cmd.CombinedOutput()
	t.Logf("argv %q\noutput %s", cmd.Args, out)
	if err != nil {
		t.Fatal(err)
	}
}
