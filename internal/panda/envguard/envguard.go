// Package envguard builds the environment of a child agent CLI (Claude Code,
// cursor-agent): it pins the privacy switches and drops host secrets the child
// does not need.
package envguard

import "strings"

// Privacy is pinned in every child env, overriding any inherited value.
var Privacy = []string{
	"DISABLE_TELEMETRY=1",
	"DO_NOT_TRACK=1",
	"DISABLE_ERROR_REPORTING=1",
	"CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY=1",
}

// AllowEnv names the variable that lists (comma-separated) extra
// secret-looking variables a child may keep.
const AllowEnv = "PANDA_ENV_ALLOW"

// allowPrefixes are the child CLIs' own auth variables. The runtimes scrub or
// set them themselves (runtime/claudecode scrubbedEnv), so they pass here.
var allowPrefixes = []string{"ANTHROPIC_", "CLAUDE_", "CURSOR_"}

// secretParts are the name segments (split on "_") that mark a secret.
var secretParts = map[string]bool{
	"KEY": true, "APIKEY": true, "TOKEN": true, "SECRET": true, "SECRETS": true,
	"PASSWORD": true, "PASSWD": true, "CREDENTIAL": true, "CREDENTIALS": true, "PAT": true,
}

// Child returns base without host secrets and with Privacy appended.
func Child(base []string) []string {
	allow := map[string]bool{}
	for _, kv := range base {
		if name, value, _ := strings.Cut(kv, "="); name == AllowEnv {
			for _, n := range strings.Split(value, ",") {
				allow[strings.ToUpper(strings.TrimSpace(n))] = true
			}
		}
	}
	out := make([]string, 0, len(base)+len(Privacy))
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(name)
		if pinned(upper) || (Secret(upper) && !allow[upper] && !allowedPrefix(upper)) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, Privacy...)
}

// Secret reports whether a variable name looks like it holds a credential.
func Secret(name string) bool {
	n := strings.ToUpper(name)
	if strings.HasPrefix(n, "AWS_") || strings.HasSuffix(n, "_DSN") ||
		n == "SSH_AUTH_SOCK" || n == "GPG_AGENT_INFO" || n == "DATABASE_URL" {
		return true
	}
	for _, part := range strings.Split(n, "_") {
		if secretParts[part] {
			return true
		}
	}
	return false
}

func pinned(name string) bool {
	for _, kv := range Privacy {
		if n, _, _ := strings.Cut(kv, "="); n == name {
			return true
		}
	}
	return false
}

func allowedPrefix(name string) bool {
	for _, p := range allowPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
