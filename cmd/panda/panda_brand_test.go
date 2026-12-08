package main

import (
	"strings"
	"testing"

	"github.com/danielpanda/panda-ramen/internal/panda/brand"
)

// Old command names in help are caught repo-wide by brand.TestNoLegacyName.
func TestPandaHelp(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, _ := captureStdout(t, func() int { help(); return 0 })
	if strings.Contains(out, "\x1b") {
		t.Fatalf("piped help has ANSI escapes:\n%s", out)
	}
	for _, want := range []string{brand.Word, "panda - " + brand.Tagline, "panda run", "panda chat", "panda --version", "recipes (skills)"} {
		if !strings.Contains(out, want) {
			t.Errorf("help misses %q:\n%s", want, out)
		}
	}
}

func TestPandaVersion(t *testing.T) {
	out, _ := captureStdout(t, func() int { return run([]string{"--version"}) })
	if !strings.HasPrefix(out, "panda "+brand.Version+" (fork of "+brand.Base+" ") {
		t.Fatalf("--version = %q", out)
	}
}

func TestPandaSelfUpdateOff(t *testing.T) {
	selfUpdateOff = brand.SelfUpdateOff
	t.Cleanup(func() { selfUpdateOff = "" })
	if code := cmdUpdate([]string{"rollback"}); code != 1 {
		t.Fatalf("panda update rollback exit = %d, want 1", code)
	}
	s := &updateService{current: "1.2.3"}
	if s.supported() {
		t.Fatal("self-update must be unsupported")
	}
	if ok, reason := s.canApply(); ok || reason != brand.SelfUpdateOff {
		t.Fatalf("canApply() = %v, %q", ok, reason)
	}
}
