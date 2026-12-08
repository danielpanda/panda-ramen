package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danielpanda/panda-ramen/internal/panda/osfile"
)

// TestMigrateHomeDaemonRunning covers spec 84 AC-PRM-011: with the old
// database still held by a running daemon, commands exit 1 and move nothing,
// while version, help and daemon stop still run.
func TestMigrateHomeDaemonRunning(t *testing.T) {
	home := t.TempDir()
	old := filepath.Join(home, "lana.db")
	if err := os.WriteFile(old, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(home, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := osfile.Lock(f); err != nil {
		t.Fatal(err)
	}
	defer osfile.Unlock(f)

	if code := migrateHome([]string{"chat"}, home); code != 1 {
		t.Errorf("chat: exit %d, want 1", code)
	}
	for _, args := range [][]string{{"version"}, {"help"}, {"daemon", "stop"}} {
		if code := migrateHome(args, home); code != 0 {
			t.Errorf("%v: exit %d, want 0", args, code)
		}
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("old database moved while the daemon ran: %v", err)
	}
}
