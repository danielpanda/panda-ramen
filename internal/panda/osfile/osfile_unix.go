//go:build unix

package osfile

import (
	"errors"
	"os"
	"syscall"
)

// Lock takes an exclusive lock on f, waiting for it (flock LOCK_EX).
func Lock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}

// TryLock takes an exclusive lock on f or returns ErrLocked at once.
func TryLock(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLocked
	}
	return err
}

// Unlock releases the lock on f.
func Unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// CheckFD reports whether fd is an open descriptor (fcntl F_GETFD).
func CheckFD(fd uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_GETFD, 0); errno != 0 {
		return errno
	}
	return nil
}

// SetCloseOnExec toggles FD_CLOEXEC on fd.
func SetCloseOnExec(fd int, on bool) error {
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0)
	if errno != 0 {
		return errno
	}
	if on {
		flags |= syscall.FD_CLOEXEC
	} else {
		flags &^= syscall.FD_CLOEXEC
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_SETFD, flags); errno != 0 {
		return errno
	}
	return nil
}

// NoFileLimit returns the soft limit on open descriptors (RLIMIT_NOFILE).
func NoFileLimit() (uint64, bool) {
	var rlim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rlim); err != nil {
		return 0, false
	}
	return rlim.Cur, true
}
