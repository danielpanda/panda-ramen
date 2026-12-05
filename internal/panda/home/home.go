// Package home picks panda's home folder (~/.panda) and exports it as
// LANA_HOME, the variable every upstream package and child process reads.
package home

import (
	"os"
	"path/filepath"
	"strings"
)

// Resolve returns the home folder: $PANDA_HOME, else $LANA_HOME, else
// ~/.panda. When ~/.panda does not exist yet and a legacy ~/.lana does, it
// returns ~/.lana and a one-line notice, so an existing config, secrets.env and
// sessions database are never left behind. dir is "" when userHome is empty.
func Resolve(getenv func(string) string, userHome string, exists func(string) bool) (dir, notice string) {
	for _, name := range []string{"PANDA_HOME", "LANA_HOME"} {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v, ""
		}
	}
	if userHome == "" {
		return "", ""
	}
	panda, legacy := filepath.Join(userHome, ".panda"), filepath.Join(userHome, ".lana")
	if !exists(panda) && exists(legacy) {
		return legacy, "panda: using legacy home " + legacy + "; move it to " + panda + " or set PANDA_HOME to silence this"
	}
	return panda, ""
}

// Apply resolves the home of this process and sets LANA_HOME and PANDA_HOME
// to it. It returns the legacy notice, or "".
func Apply() string {
	userHome, _ := os.UserHomeDir()
	dir, notice := Resolve(os.Getenv, userHome, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	if dir != "" {
		_ = os.Setenv("LANA_HOME", dir)
		_ = os.Setenv("PANDA_HOME", dir)
	}
	return notice
}
