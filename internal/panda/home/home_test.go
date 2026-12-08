package home

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/danielpanda/panda-ramen/internal/panda/osfile"
)

func TestResolve(t *testing.T) {
	user := filepath.Join("u", "me")
	panda, legacy := filepath.Join(user, ".panda"), filepath.Join(user, legacyDir)
	cases := []struct {
		name       string
		env        map[string]string
		existing   []string
		want       string
		wantNotice bool
	}{
		{name: "fresh install", want: panda},
		{name: "panda home exists", existing: []string{panda, legacy}, want: panda},
		{name: "legacy only", existing: []string{legacy}, want: legacy, wantNotice: true},
		{name: "PANDA_HOME wins", env: map[string]string{"PANDA_HOME": "/p"}, existing: []string{legacy}, want: "/p"},
		{name: "blank PANDA_HOME ignored", env: map[string]string{"PANDA_HOME": "  "}, want: panda},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exists := func(p string) bool {
				for _, e := range tc.existing {
					if e == p {
						return true
					}
				}
				return false
			}
			got, notice := Resolve(func(k string) string { return tc.env[k] }, user, exists)
			if got != tc.want || (notice != "") != tc.wantNotice {
				t.Fatalf("Resolve() = %q, %q; want %q, notice %v", got, notice, tc.want, tc.wantNotice)
			}
		})
	}
	if got, _ := Resolve(func(string) string { return "" }, "", func(string) bool { return false }); got != "" {
		t.Fatalf("no user home: got %q, want empty", got)
	}
}

// TestApplyLegacyEnv covers spec 84 AC-PRM-008, AC-PRM-009 and AC-PRM-014:
// a legacy variable fills an unset panda one, panda wins, and the legacy
// spelling is gone from the process env afterwards.
func TestApplyLegacyEnv(t *testing.T) {
	cases := []struct {
		name          string
		panda, legacy string
		want          string
	}{
		{name: "legacy only", legacy: "/l", want: "/l"},
		{name: "both set", panda: "/p", legacy: "/l", want: "/p"},
		{name: "blank panda", panda: " ", legacy: "/l", want: "/l"},
		{name: "panda only", panda: "/p", want: "/p"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, x := range legacyEnv {
				t.Setenv("PANDA_"+x, tc.panda)
				t.Setenv(legacyPrefix+x, tc.legacy)
			}
			Apply()
			for _, x := range legacyEnv {
				if got := os.Getenv("PANDA_" + x); got != tc.want {
					t.Errorf("PANDA_%s = %q, want %q", x, got, tc.want)
				}
				if _, ok := os.LookupEnv(legacyPrefix + x); ok {
					t.Errorf("%s%s still set", legacyPrefix, x)
				}
			}
		})
	}
}

// write creates each name under dir with its name as content.
func write(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// content returns the content of dir/name, or "" when it does not exist.
func content(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	return string(b)
}

// TestMigrateRenames covers spec 84 AC-PRM-010.
func TestMigrateRenames(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, legacyDB, legacyDB+"-wal", legacyDB+"-shm", legacyLog)
	notice, err := Migrate(dir)
	if err != nil || notice == "" {
		t.Fatalf("Migrate() = %q, %v; want a notice and no error", notice, err)
	}
	for legacy, panda := range map[string]string{
		legacyDB: "panda.db", legacyDB + "-wal": "panda.db-wal", legacyDB + "-shm": "panda.db-shm", legacyLog: "logs/panda.log",
	} {
		if got := content(dir, panda); got != legacy {
			t.Errorf("%s holds %q, want the old %s", panda, got, legacy)
		}
		if content(dir, legacy) != "" {
			t.Errorf("%s still exists", legacy)
		}
	}
	if notice, err := Migrate(dir); notice != "" || err != nil {
		t.Errorf("second Migrate() = %q, %v; want nothing to do", notice, err)
	}
}

// TestMigrateResumes covers spec 84 AC-PRM-012: a run that stopped after the
// WAL moved finishes, and the database file moves last.
func TestMigrateResumes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "panda.db-wal", legacyDB)
	if _, err := Migrate(dir); err != nil {
		t.Fatal(err)
	}
	if content(dir, "panda.db") != legacyDB || content(dir, "panda.db-wal") != "panda.db-wal" {
		t.Fatalf("resume did not finish: panda.db=%q", content(dir, "panda.db"))
	}
}

// TestMigrateBothExist: panda.db wins and the leftover legacy file is named.
func TestMigrateBothExist(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "panda.db", legacyDB)
	notice, err := Migrate(dir)
	if err != nil || notice == "" || content(dir, legacyDB) != legacyDB || content(dir, "panda.db") != "panda.db" {
		t.Fatalf("Migrate() = %q, %v; want both files kept and a notice", notice, err)
	}
}

// TestMigrateLockBusy covers spec 84 AC-PRM-011.
func TestMigrateLockBusy(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, legacyDB)
	f, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := osfile.Lock(f); err != nil {
		t.Fatal(err)
	}
	defer osfile.Unlock(f)
	if _, err := Migrate(dir); !errors.Is(err, ErrDaemonRunning) {
		t.Fatalf("Migrate() error = %v, want ErrDaemonRunning", err)
	}
	if content(dir, legacyDB) != legacyDB || content(dir, "panda.db") != "" {
		t.Fatal("a file moved while the daemon lock was held")
	}
}

func TestMigrateFresh(t *testing.T) {
	if notice, err := Migrate(t.TempDir()); notice != "" || err != nil {
		t.Fatalf("Migrate() = %q, %v; want nothing", notice, err)
	}
}
