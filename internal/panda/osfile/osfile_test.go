package osfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A second handle on the same file cannot take the lock while the first holds
// it, and can after Unlock. Other handles can still read the file.
func TestTryLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.lock")
	a, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := TryLock(a); err != nil {
		t.Fatalf("first TryLock: %v", err)
	}
	if _, err := a.WriteAt([]byte("123\n"), 0); err != nil {
		t.Fatal(err)
	}
	if err := TryLock(b); !errors.Is(err, ErrLocked) {
		t.Fatalf("second TryLock = %v, want ErrLocked", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "123\n" {
		t.Fatalf("reading the locked file = %q, %v", data, err)
	}
	if err := Unlock(a); err != nil {
		t.Fatal(err)
	}
	if err := TryLock(b); err != nil {
		t.Fatalf("TryLock after Unlock: %v", err)
	}
	if err := Unlock(b); err != nil {
		t.Fatal(err)
	}
	if err := Lock(a); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	_ = Unlock(a)
}

func TestFDFlags(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "fd")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := CheckFD(f.Fd()); err != nil {
		t.Fatalf("CheckFD(open) = %v", err)
	}
	for _, on := range []bool{false, true} {
		if err := SetCloseOnExec(int(f.Fd()), on); err != nil {
			t.Fatalf("SetCloseOnExec(%v) = %v", on, err)
		}
	}
}
