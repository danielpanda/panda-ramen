// Package osfile holds the OS-specific file handling upstream code calls
// through panda hooks: whole-file advisory locks and descriptor flags. On Unix
// each helper is the syscall the upstream code made inline (flock, fcntl);
// osfile_windows.go maps them to LockFileEx and handle flags.
package osfile

import "errors"

// ErrLocked is returned by TryLock when another holder has the lock.
var ErrLocked = errors.New("file is locked by another process")
