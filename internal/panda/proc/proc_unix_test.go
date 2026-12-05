//go:build unix

package proc

import (
	"context"
	"testing"
	"time"
)

// A cancel kills the whole group: the shell's background sleep holds stdout
// open, so Output would block until waitDelay (5 s) if only the shell died.
func TestCommandKillsGroup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Command(ctx, "sh", "-c", "sleep 30 & wait").Output()
	if err == nil {
		t.Fatal("want an error from the killed command")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("command took %v; the group was not killed", d)
	}
}
