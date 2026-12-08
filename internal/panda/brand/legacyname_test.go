package brand

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// allow is a lana name that may stay (spec 84 REQ-PRM-002): a hit in path
// passes only when its line contains substr. substr "*" allows every line of
// path, and a path ending in "/" is a folder; both are kept for the documents
// that describe the rename itself.
type allow struct{ path, substr, reason string }

const (
	attribution = "the project Panda Ramen was forked from (AC-PRM-022)"
	legacyRead  = "read-only fallback for a pre-2.0 install (AC-PRM-008, 010, 013, 014, 020)"
	aboutRename = "describes the rename itself (spec 84, ADR 0024)"
)

var allowlist = []allow{
	{"CLAUDE.md", "hard fork of `lana-harness`", attribution},
	{"CLAUDE.md", "No `lana` name in code", aboutRename},
	{"README.md", "forked from [lana-harness](https://github.com/ridhomujizat/lana-harness)", attribution},
	{"internal/panda/brand/brand.go", `Base = "lana-harness"`, attribution},
	{"docs/specs/84-panda-ramen/", "*", aboutRename},
	{"docs/adr/0024-hard-fork-panda-ramen.md", "*", aboutRename},
	{"internal/panda/brand/legacyname_test.go", "*", aboutRename},
	{"internal/panda/home/home.go", `legacyPrefix = "LANA_"`, legacyRead},
	{"internal/panda/home/home.go", `legacyDir    = ".lana"`, legacyRead},
	{"internal/panda/home/home.go", `legacyDB     = "lana.db"`, legacyRead},
	{"internal/panda/home/home.go", `legacyLog    = "logs/lana.log"`, legacyRead},
	{"internal/panda/guard/paths.go", `home + "/.lana"`, legacyRead},
	{"internal/panda/guard/paths.go", "the legacy ~/.lana/spill", legacyRead},
	{"cmd/panda/daemon.go", `filepath.Join(userHome, ".lana")`, legacyRead},
	{"cmd/panda/migrate_home_test.go", `filepath.Join(home, "lana.db")`, legacyRead},
	{"internal/claudemcp/claudemcp.go", `legacyMarker    = ".lana-mcp-mirror-v1"`, legacyRead},
	{"internal/claudemcp/claudemcp.go", `legacyDisplaced = ".lana-mcp-displaced.json"`, legacyRead},
	{"tools/permission/hardline.go", `strings.HasPrefix(base, "lana.db")`, legacyRead},
	{"tools/permission/hardline.go", "// lana.db: a database not yet migrated", legacyRead},
	{"install.sh", "Pre-2.0 LANA_* spellings", legacyRead},
	{"install.sh", "${LANA_FROM_DIR:-}", legacyRead},
	{"install.sh", "${LANA_REPO:-", legacyRead},
	{"install.sh", "${LANA_INSTALL_DIR:-", legacyRead},
	{"install.sh", "${LANA_VERSION:-}", legacyRead},
	{"apps/macos/install-app.sh", `legacy_label="${label/panda/lana}"`, legacyRead},
}

// matches reports whether allowlist entry a covers hit h.
func (a allow) matches(h repoHit) bool {
	inPath := a.path == h.path || strings.HasSuffix(a.path, "/") && strings.HasPrefix(h.path, a.path)
	return h.line != "" && inPath && (a.substr == "*" || strings.Contains(h.line, a.substr))
}

// legacyHits returns the byte offsets in s where a lana name starts at a name
// boundary (spec 84 AC-PRM-004). "lana" counts after a non-letter, a
// backslash escape such as \n or \b, or a %XX escape; "Lana" and "LANA" count
// unless an uppercase letter comes before them. Substrings such as
// "explanation" or "bulanan" do not count.
func legacyHits(s string) []int {
	var hits []int
	for i := 0; i+4 <= len(s); i++ {
		var prev byte
		if i > 0 {
			prev = s[i-1]
		}
		switch s[i : i+4] {
		case "lana":
			escaped := i >= 2 && s[i-2] == '\\' ||
				i >= 3 && s[i-3] == '%' && isHex(s[i-2]) && isHex(prev)
			if !isLetter(prev) || escaped {
				hits = append(hits, i)
			}
		case "Lana", "LANA":
			if !(prev >= 'A' && prev <= 'Z') {
				hits = append(hits, i)
			}
		}
	}
	return hits
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func isHex(b byte) bool    { return b >= '0' && b <= '9' || b >= 'A' && b <= 'F' || b >= 'a' && b <= 'f' }

func TestLegacyHits(t *testing.T) {
	for in, want := range map[string]int{
		"lana daemon": 1, "LANA_HOME": 1, "isDefaultLanaHome": 1, "~/.lana": 1, "lana_session": 1,
		`"## x\nlana's"`: 1, "agent%3Dlana": 1, `\blana run`: 1, "explanation": 0, "bulanan": 0, "Celana": 0,
		"PLANAR": 0, "panda": 0,
	} {
		if got := len(legacyHits(in)); got != want {
			t.Errorf("legacyHits(%q) = %d hits, want %d", in, got, want)
		}
	}
}

// repoHit is one lana name in a tracked file; line is "" for a path hit.
type repoHit struct{ path, line string }

// scanRepo returns every lana name in the tracked text files and paths of the
// repository. It skips the test when git or the repository is not available.
func scanRepo(t *testing.T) []repoHit {
	t.Helper()
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("not in a git checkout")
	}
	dir := strings.TrimSpace(string(root))
	out, err := exec.Command("git", "-C", dir, "ls-files", "-z").Output()
	if err != nil {
		t.Skip("git ls-files failed: ", err)
	}
	var hits []repoHit
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if len(legacyHits(rel)) > 0 {
			hits = append(hits, repoHit{path: rel})
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
			continue // deleted in the work tree, or binary
		}
		for _, line := range strings.Split(string(data), "\n") {
			if len(legacyHits(line)) > 0 {
				hits = append(hits, repoHit{path: rel, line: strings.TrimSpace(line)})
			}
		}
	}
	return hits
}

func allowed(h repoHit) bool {
	for _, a := range allowlist {
		if a.matches(h) {
			return true
		}
	}
	return false
}

// TestNoLegacyName fails on every lana name outside the allowlist (spec 84
// AC-PRM-004, AC-PRM-005).
func TestNoLegacyName(t *testing.T) {
	var bad []repoHit
	for _, h := range scanRepo(t) {
		if !allowed(h) {
			bad = append(bad, h)
		}
	}
	for i, h := range bad {
		if i == 50 {
			t.Errorf("... and %d more", len(bad)-50)
			break
		}
		if h.line == "" {
			t.Errorf("%s: lana in the path", h.path)
		} else {
			t.Errorf("%s: %.120s", h.path, h.line)
		}
	}
}

// TestNoLegacyNameAllowlist fails on an allowlist entry that no longer matches a
// hit, so the list cannot hide anything once its reason is gone.
func TestNoLegacyNameAllowlist(t *testing.T) {
	hits := scanRepo(t)
	for _, a := range allowlist {
		if a.reason == "" || a.substr == "" {
			t.Errorf("allowlist %s: substr and reason are required", a.path)
		}
		used := false
		for _, h := range hits {
			if a.matches(h) {
				used = true
				break
			}
		}
		if !used {
			t.Errorf("allowlist %s %q matches nothing; remove it", a.path, a.substr)
		}
	}
}
