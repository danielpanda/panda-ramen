//go:build windows

package osfile

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockOffsetHigh places the one locked byte far past any data: a Windows byte
// lock is mandatory, so locking the content would stop other processes from
// reading the file (panda reads daemon.lock for the holder's pid).
const lockOffsetHigh = 0x40000000

func lockRange() *windows.Overlapped { return &windows.Overlapped{OffsetHigh: lockOffsetHigh} }

// Lock takes an exclusive lock on f, waiting for it (LockFileEx).
func Lock(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, lockRange())
}

// TryLock takes an exclusive lock on f or returns ErrLocked at once.
func TryLock(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, lockRange())
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrLocked
	}
	return err
}

// Unlock releases the lock on f.
func Unlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, lockRange())
}

// CheckFD reports whether fd is an open handle (GetFileType fails on a closed
// one).
func CheckFD(fd uintptr) error {
	_, err := windows.GetFileType(windows.Handle(fd))
	return err
}

// SetCloseOnExec maps close-on-exec to the handle's inherit flag. Go starts
// Windows children with an explicit handle list, so this only matters to
// callers that pass the handle on themselves.
func SetCloseOnExec(fd int, on bool) error {
	var flags uint32
	if !on {
		flags = windows.HANDLE_FLAG_INHERIT
	}
	return windows.SetHandleInformation(windows.Handle(fd), windows.HANDLE_FLAG_INHERIT, flags)
}

// NoFileLimit reports no limit: Windows has no RLIMIT_NOFILE.
func NoFileLimit() (uint64, bool) { return 0, false }
