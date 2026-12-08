// Package home picks panda's home folder (~/.panda), exports it as
// PANDA_HOME, and moves pre-2.0 data files to their panda names (spec 84
// REQ-PRM-003, REQ-PRM-004).
package home

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/danielpanda/panda-ramen/internal/panda/osfile"
)

// Pre-2.0 names that are still read, never written (spec 84 AC-PRM-008,
// AC-PRM-010, AC-PRM-014).
const (
	legacyPrefix = "LANA_"
	legacyDir    = ".lana"
	legacyDB     = "lana.db"
	legacyLog    = "logs/lana.log"
)

// legacyEnv are the owner-set variables whose legacy spelling still fills an
// unset PANDA_<X>.
var legacyEnv = []string{"HOME", "LOG", "SHARE_HISTORY"}

// ErrDaemonRunning means a running daemon holds daemon.lock, so the legacy
// database cannot be moved yet.
var ErrDaemonRunning = errors.New("a running daemon still uses the old database")

// Resolve returns the home folder: $PANDA_HOME, else ~/.panda. When ~/.panda
// does not exist yet and a legacy home does, it returns the legacy home and a
// one-line notice, so an existing config, secrets.env and sessions database
// are never left behind. dir is "" when userHome is empty.
func Resolve(getenv func(string) string, userHome string, exists func(string) bool) (dir, notice string) {
	if v := strings.TrimSpace(getenv("PANDA_HOME")); v != "" {
		return v, ""
	}
	if userHome == "" {
		return "", ""
	}
	panda, legacy := filepath.Join(userHome, ".panda"), filepath.Join(userHome, legacyDir)
	if !exists(panda) && exists(legacy) {
		return legacy, "panda: using legacy home " + legacy + "; move it to " + panda + " or set PANDA_HOME to silence this"
	}
	return panda, ""
}

// Apply copies each legacy variable into its unset PANDA_<X> and removes the
// legacy one, so child processes see only PANDA_* names. Then it resolves the
// home of this process and sets PANDA_HOME to it. It returns the legacy-home
// notice, or "".
func Apply() string {
	for _, x := range legacyEnv {
		if v := os.Getenv(legacyPrefix + x); v != "" && strings.TrimSpace(os.Getenv("PANDA_"+x)) == "" {
			_ = os.Setenv("PANDA_"+x, v)
		}
		_ = os.Unsetenv(legacyPrefix + x)
	}
	userHome, _ := os.UserHomeDir()
	dir, notice := Resolve(os.Getenv, userHome, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	if dir != "" {
		_ = os.Setenv("PANDA_HOME", dir)
	}
	return notice
}

// Migrate renames the legacy database and log in dir to panda.db and
// logs/panda.log once. The WAL and shared-memory files move before the
// database, so panda.db never appears beside a WAL under the old name, and a
// run that stopped halfway finishes on the next call. It moves nothing and
// returns ErrDaemonRunning while another process holds daemon.lock.
func Migrate(dir string) (notice string, err error) {
	legacy, panda := filepath.Join(dir, legacyDB), filepath.Join(dir, "panda.db")
	if !exists(legacy) {
		return "", nil
	}
	if exists(panda) {
		return "panda: using " + panda + "; the old " + legacy + " is no longer read", nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if osfile.TryLock(f) != nil {
		return "", ErrDaemonRunning
	}
	defer osfile.Unlock(f)
	for _, ext := range []string{"-wal", "-shm", ""} {
		if exists(legacy + ext) {
			if err := os.Rename(legacy+ext, panda+ext); err != nil {
				return "", err
			}
		}
	}
	if log := filepath.Join(dir, filepath.FromSlash(legacyLog)); exists(log) {
		if err := os.Rename(log, filepath.Join(dir, "logs", "panda.log")); err != nil {
			return "", err
		}
	}
	return "panda: moved " + legacy + " to " + panda, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
