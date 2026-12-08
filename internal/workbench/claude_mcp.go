package workbench

import (
	"path/filepath"

	"github.com/danielpanda/panda-ramen/internal/claudemcp"
)

// mirrorClaudeMCP is the spec 81 REQ-SMC-004 mirror; tests may replace it.
var mirrorClaudeMCP = claudemcp.Mirror

// mirrorRestoredClaude mirrors the built-in account's MCP servers
// (home/.claude.json) into the account of a restored claude pane before its
// resume line is typed (spec 81 REQ-SMC-005), when the pane's config dir is a
// named Panda account's: directly under <pandaHome>/claude. Any other agent or
// config dir (the built-in account, a claude-swap profile) is left alone. It
// reports whether the mirror ran; a failure leaves the account as it was and
// never stops the resume.
func mirrorRestoredClaude(agent, configDir, pandaHome, home string) bool {
	if agent != "claude" || !namedClaudeAccountDir(configDir, pandaHome) || home == "" {
		return false
	}
	_, _ = mirrorClaudeMCP(home, configDir)
	return true
}

// namedClaudeAccountDir reports whether configDir is <pandaHome>/claude/<name>.
func namedClaudeAccountDir(configDir, pandaHome string) bool {
	return namedAccountDir(configDir, pandaHome, "claude")
}

// namedAccountDir reports whether dir is <pandaHome>/<kind>/<name>.
func namedAccountDir(configDir, pandaHome, kind string) bool {
	if configDir == "" || pandaHome == "" || !filepath.IsAbs(configDir) {
		return false
	}
	root, err := filepath.Abs(pandaHome)
	if err != nil {
		return false
	}
	dir := filepath.Clean(configDir)
	name := filepath.Base(dir)
	return filepath.Dir(dir) == filepath.Join(root, kind) && name != "." && name != ".."
}
