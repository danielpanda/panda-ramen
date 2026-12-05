//go:build windows

package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MaxArgBytes is the longest single argument panda passes to a child. A
// Windows command line holds at most 32767 characters in all.
const MaxArgBytes = 30 << 10

// ExecKeepsFDs reports whether Exec keeps the process and its descriptors
// (false: Windows has no exec; Exec starts a replacement process and exits).
const ExecKeepsFDs = false

const (
	stillActive             = 259 // GetExitCodeProcess of a running process
	jobMsgActiveProcessZero = 4   // JOB_OBJECT_MSG_ACTIVE_PROCESS_ZERO
)

// jobAssociateCompletionPort is JOBOBJECT_ASSOCIATE_COMPLETION_PORT.
type jobAssociateCompletionPort struct {
	CompletionKey  uintptr
	CompletionPort windows.Handle
}

func addFlags(cmd *exec.Cmd, flags uint32) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= flags
}

// Group starts cmd in a new process group, so console Ctrl events sent to
// panda do not reach it. Track then puts its tree in a Job Object.
func Group(cmd *exec.Cmd) { addFlags(cmd, windows.CREATE_NEW_PROCESS_GROUP) }

// Session starts cmd in a new process group. The child keeps the console, so
// a daemon started from a terminal still logs there; it outlives the caller.
func Session(cmd *exec.Cmd) { addFlags(cmd, windows.CREATE_NEW_PROCESS_GROUP) }

// tracked holds the Job Object of each tracked process tree.
var tracked = struct {
	sync.Mutex
	next  uintptr
	port  windows.Handle
	byPID map[int]uintptr
	jobs  map[uintptr]trackedJob
}{byPID: map[int]uintptr{}, jobs: map[uintptr]trackedJob{}}

type trackedJob struct {
	pid int
	job windows.Handle
}

// Track puts the started cmd in a new Job Object with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE: SignalGroup ends the whole tree with
// TerminateJobObject, and if panda itself dies the OS closes the job and kills
// the tree. Children left behind when the leader exits keep running, as in a
// Unix process group; the job handle is closed once the tree is empty.
// Processes the leader started before Track are not in the job; SignalGroup
// falls back to taskkill /T for them. Track is best effort and never fails the
// command.
func Track(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	tracked.Lock()
	defer tracked.Unlock()
	tracked.next++
	key := tracked.next
	// The port is associated before the process joins, so the "tree empty"
	// message cannot be missed.
	if port := jobPort(); port != 0 {
		assoc := jobAssociateCompletionPort{CompletionKey: key, CompletionPort: port}
		_, _ = windows.SetInformationJobObject(job, windows.JobObjectAssociateCompletionPortInformation,
			uintptr(unsafe.Pointer(&assoc)), uint32(unsafe.Sizeof(assoc)))
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	err = windows.AssignProcessToJobObject(job, h)
	_ = windows.CloseHandle(h)
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	if old, ok := tracked.byPID[pid]; ok { // a reused pid: forget the old entry
		delete(tracked.jobs, old)
	}
	tracked.byPID[pid] = key
	tracked.jobs[key] = trackedJob{pid: pid, job: job}
}

// jobPort returns the completion port that reports empty jobs, starting its
// reader on first use. The caller holds tracked.
func jobPort() windows.Handle {
	if tracked.port == 0 {
		port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
		if err != nil {
			return 0
		}
		tracked.port = port
		go readJobPort(port)
	}
	return tracked.port
}

func readJobPort(port windows.Handle) {
	for {
		var msg uint32
		var key uintptr
		var overlapped *windows.Overlapped
		if err := windows.GetQueuedCompletionStatus(port, &msg, &key, &overlapped, windows.INFINITE); err != nil {
			return
		}
		if msg == jobMsgActiveProcessZero {
			forget(key)
		}
	}
}

// forget closes the job of key and drops it.
func forget(key uintptr) {
	tracked.Lock()
	t, ok := tracked.jobs[key]
	if ok {
		delete(tracked.jobs, key)
		if tracked.byPID[t.pid] == key {
			delete(tracked.byPID, t.pid)
		}
	}
	tracked.Unlock()
	if ok {
		_ = windows.CloseHandle(t.job)
	}
}

func jobOf(pid int) (windows.Handle, bool) {
	tracked.Lock()
	defer tracked.Unlock()
	key, ok := tracked.byPID[pid]
	if !ok {
		return 0, false
	}
	return tracked.jobs[key].job, true
}

// SignalGroup ends the tree led by pid; Windows has no graceful signal, so any
// sig other than 0 kills it: TerminateJobObject when the tree is tracked, else
// taskkill /T /F. sig 0 checks that the tree (or pid) still runs.
func SignalGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return syscall.ESRCH
	}
	job, ok := jobOf(pid)
	if sig == 0 {
		if ok || Alive(pid) {
			return nil
		}
		return syscall.ESRCH
	}
	if ok && windows.TerminateJobObject(job, 1) == nil {
		return nil
	}
	if !Alive(pid) {
		return syscall.ESRCH
	}
	return taskkill(pid)
}

// taskkill runs %SystemRoot%\System32\taskkill.exe /T /F /PID pid; the full
// path keeps a taskkill.exe in the workspace or on PATH from running instead.
func taskkill(pid int) error {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	cmd := exec.Command(filepath.Join(root, "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(pid))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("taskkill %d: %v: %s", pid, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Signal ends the process pid alone (TerminateProcess); sig 0 checks it runs.
func Signal(pid int, sig syscall.Signal) error {
	if pid <= 0 || !Alive(pid) {
		return syscall.ESRCH
	}
	if sig == 0 {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// Alive reports whether pid runs: OpenProcess, then GetExitCodeProcess is
// STILL_ACTIVE. Access denied means the process exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == stillActive
}

// Exec emulates exec: it starts path with args[1:] and env as a new process
// group that keeps panda's console and standard streams, then exits this
// process. Descriptors are not inherited (ExecKeepsFDs is false), so the
// caller releases its locks first. It returns only on error.
func Exec(path string, args, env []string) error {
	var rest []string
	if len(args) > 1 {
		rest = args[1:]
	}
	cmd := exec.Command(path, rest...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	Session(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	os.Exit(0)
	return nil
}

// Shell points a "sh" or "bash" command at Git Bash. Without Git Bash the
// command fails to start with a clear error: panda never runs shell commands
// through cmd.exe or PowerShell, whose syntax the permission funnel does not
// check.
func Shell(cmd *exec.Cmd) *exec.Cmd {
	bash, err := findGitBash(os.Getenv, exec.LookPath, fileExists)
	if err != nil {
		cmd.Err = err
		return cmd
	}
	cmd.Path, cmd.Args[0], cmd.Err = bash, bash, nil
	return cmd
}

// Shim runs a .cmd or .bat shim (npm's claude.cmd, the Cursor CLI's agent.cmd)
// as the program it wraps, so arguments never pass through cmd.exe: cmd.exe
// would expand % and & in them and cut a multi-line prompt at its first
// newline. A shim panda cannot read safely makes the command fail to start.
func Shim(cmd *exec.Cmd) *exec.Cmd {
	if cmd.Err != nil {
		return cmd
	}
	ext := strings.ToLower(filepath.Ext(cmd.Path))
	if ext != ".cmd" && ext != ".bat" {
		return cmd
	}
	data, err := os.ReadFile(cmd.Path)
	if err == nil {
		var argv []string
		if argv, err = parseShim(string(data), filepath.Dir(cmd.Path), exec.LookPath, fileExists, dirNames); err == nil {
			cmd.Path = argv[0]
			cmd.Args = append(argv, cmd.Args[1:]...)
			return cmd
		}
	}
	cmd.Err = fmt.Errorf("%s is a %s shim panda will not run through cmd.exe (%v); set the binary to the program it starts (an .exe)", cmd.Path, ext, err)
	return cmd
}

func dirNames(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, err
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
