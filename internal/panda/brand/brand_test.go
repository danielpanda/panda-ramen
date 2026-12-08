package brand

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestColorLogo(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(Logo(true), "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("color logo has %d lines, want 6", len(lines))
	}
	for i, line := range lines {
		if !strings.HasSuffix(line, reset) {
			t.Errorf("line %d does not end with a reset: %q", i, line)
		}
		if !strings.Contains(line, "▀") && !strings.Contains(line, "▄") {
			t.Errorf("line %d has no half-block: %q", i, line)
		}
		if !strings.Contains(line, "\x1b[38;5;") {
			t.Errorf("line %d has no 256-color foreground: %q", i, line)
		}
	}
	if !strings.Contains(lines[2], Word) || !strings.Contains(lines[3], Tagline) {
		t.Fatalf("wordmark and tagline must be on lines 3 and 4:\n%s", Logo(true))
	}
	for _, c := range []string{"38;5;240", "38;5;255", "48;5;250", "38;5;233"} {
		if !strings.Contains(Logo(true), c) {
			t.Errorf("logo is missing color %s", c)
		}
	}
}

func TestMarkCellWidth(t *testing.T) {
	for _, row := range Mark(false) {
		if n := utf8.RuneCountInString(row); n != Width {
			t.Fatalf("mono row %q is %d cells, want %d", row, n, Width)
		}
	}
	for _, row := range pixels {
		if len(row) != Width {
			t.Fatalf("pixel row %q is %d wide, want %d", row, len(row), Width)
		}
	}
}

func TestMonoLogo(t *testing.T) {
	logo := Logo(false)
	if strings.Contains(logo, "\x1b") {
		t.Fatalf("mono logo has ANSI escapes: %q", logo)
	}
	lines := strings.Split(strings.TrimSuffix(logo, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("mono logo has %d lines, want 6", len(lines))
	}
	if lines[2] != "  ███▀▀        ▀▀███     P Λ N D Λ" || lines[3] != "  █▀  ██▄    ▄██  ▀█     ramen-shop coding agent" {
		t.Fatalf("mono logo lines 3-4 changed:\n%s", logo)
	}
}

func TestUseColorNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if UseColor(nil) {
		t.Fatal("NO_COLOR must turn color off")
	}
}

func TestVersionLine(t *testing.T) {
	if got, want := VersionLine("0.6.0", "abc123"), "panda "+Version+" (fork of "+Base+" 0.6.0, abc123)"; got != want {
		t.Fatalf("VersionLine() = %q, want %q", got, want)
	}
}
