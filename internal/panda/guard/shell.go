package guard

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/danielpanda/panda-ramen/internal/pattern"
)

// maxDepth bounds the re-parse of nested command strings (bash -c, eval).
const maxDepth = 3

// wrappers run the command in their arguments. Every suffix of their argv is
// checked as a command, so flags with values (sudo -u root rm ...) cannot hide
// the inner command.
var wrappers = map[string]bool{
	"sudo": true, "doas": true, "command": true, "builtin": true, "exec": true, "nohup": true,
	"time": true, "nice": true, "env": true, "timeout": true, "xargs": true, "find": true,
	"watch": true, "strace": true,
}

// shells run a command string; an argument with spaces is re-parsed.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "eval": true}

// rawRules catch the same commands in text the splitter cannot analyze
// ($(...), backticks, process substitution).
var rawRules = []struct {
	re     *regexp.Regexp
	reason string
}{
	{regexp.MustCompile(`\brm\b[^;&|\n]*\s-(?:[a-zA-Z]*[rR][a-zA-Z]*f|[a-zA-Z]*f[a-zA-Z]*[rR])`), "rm -rf"},
	{regexp.MustCompile(`\bgit\b[^;&|\n]*\bpush\b[^;&|\n]*(?:\s--force|\s-[a-zA-Z]*f\b|\s\+)`), "git push --force"},
	{regexp.MustCompile(`\bgit\b[^;&|\n]*\breset\b[^;&|\n]*\s--hard`), "git reset --hard"},
	{regexp.MustCompile(`\bgit\b[^;&|\n]*\bclean\b[^;&|\n]*(?:\s-[a-zA-Z]*f|\s--force)`), "git clean -f"},
	{regexp.MustCompile(`\bmkfs`), "mkfs"},
	{regexp.MustCompile(`\bdd\s`), "dd"},
}

// blockCommand returns why a bash command is blocked, or "". vars are the
// variables an enclosing command set; nil at the top.
func blockCommand(command, workspace, home string, depth int, vars map[string]string) string {
	if depth > maxDepth {
		return "command nests too deep to analyze"
	}
	segments, analyzable := pattern.SplitCommand(command)
	if !analyzable {
		for _, r := range rawRules {
			if r.re.MatchString(command) {
				return r.reason + " is blocked"
			}
		}
	}
	vars = shellVars(segments, vars)
	for _, segment := range segments {
		if reason := blockFields(words(segment), workspace, home, depth, vars); reason != "" {
			return reason
		}
	}
	return ""
}

// varRef is a $NAME or ${NAME} reference.
var varRef = regexp.MustCompile(`\$(?:\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)`)

// shellVars returns parent plus every NAME=value word of segments (leading
// assignments, export, env), so a later $NAME is checked as the path it holds:
// B=C:/x && sed -i ... "$B/f".
func shellVars(segments []string, parent map[string]string) map[string]string {
	vars := map[string]string{}
	for k, v := range parent {
		vars[k] = v
	}
	for _, s := range segments {
		for _, w := range words(s) {
			if isAssignment(w) {
				name, value, _ := strings.Cut(w, "=")
				vars[name] = value
			}
		}
	}
	return vars
}

// expandVars replaces $NAME and ${NAME} in w as bash would: a value the
// command set, PWD as the workspace, HOME as home, the environment, else "".
// An environment list (PATH) is not one path, so it expands to "".
func expandVars(w, workspace, home string, vars map[string]string) string {
	return varRef.ReplaceAllStringFunc(w, func(ref string) string {
		name := strings.Trim(ref, "${}")
		if v, ok := vars[name]; ok {
			return v
		}
		switch name {
		case "PWD":
			return workspace
		case "HOME":
			return home
		}
		if v := os.Getenv(name); !strings.ContainsRune(v, filepath.ListSeparator) {
			return v
		}
		return ""
	})
}

// blockFields checks one simple command.
func blockFields(f []string, workspace, home string, depth int, vars map[string]string) string {
	for _, w := range f {
		if reason := blockWord(w, workspace, home, vars); reason != "" {
			return reason
		}
	}
	f = stripAssignments(f)
	if len(f) == 0 {
		return ""
	}
	cmd, args := path.Base(f[0]), f[1:]
	switch {
	case wrappers[cmd]:
		for i := range args {
			if reason := blockFields(args[i:], workspace, home, depth, vars); reason != "" {
				return reason
			}
		}
	case shells[cmd]:
		for _, a := range args {
			if strings.ContainsAny(a, " \t\n;&|") {
				if reason := blockCommand(a, workspace, home, depth+1, vars); reason != "" {
					return reason
				}
			}
		}
	case cmd == "rm" && recursiveForce(args):
		return "rm -rf is blocked"
	case cmd == "dd":
		return "dd is blocked"
	case strings.HasPrefix(cmd, "mkfs"):
		return "mkfs is blocked"
	case cmd == "git":
		return blockGit(args)
	case cmd == "rg" && rgUnignored(args):
		return "rg flags that skip .gitignore (-u, --unrestricted, --no-ignore*, --hidden, -.) are blocked; they reach .env files"
	}
	return ""
}

// rgUnignored reports whether rg args make it read ignored or hidden files.
func rgUnignored(args []string) bool {
	for _, a := range args {
		switch {
		case a == "--":
			return false
		case a == "--unrestricted" || a == "--hidden" || strings.HasPrefix(a, "--no-ignore"):
			return true
		case clusterHas(a, "u.", "ABCEMTdefgjmrt"):
			return true
		}
	}
	return false
}

// grepRecursive reports whether grep args search directories recursively;
// grep -r reads .env files that rg would skip.
func grepRecursive(args []string) bool {
	for i, a := range args {
		switch {
		case a == "--":
			return false
		case a == "--recursive" || a == "--dereference-recursive" || a == "--directories=recurse" || a == "-drecurse":
			return true
		case a == "-d" || a == "--directories":
			if i+1 < len(args) && args[i+1] == "recurse" {
				return true
			}
		case clusterHas(a, "rR", "ABCDdefm"):
			return true
		}
	}
	return false
}

// clusterHas reports whether a short-flag cluster (-nr) holds one of flags
// before the first flag that takes a value (valued), whose rest is that value.
func clusterHas(a, flags, valued string) bool {
	if len(a) < 2 || a[0] != '-' || a[1] == '-' {
		return false
	}
	for _, c := range a[1:] {
		if strings.ContainsRune(flags, c) {
			return true
		}
		if strings.ContainsRune(valued, c) {
			return false
		}
	}
	return false
}

func blockGit(args []string) string {
	sub, rest := gitSubcommand(args)
	switch sub {
	case "push":
		for _, a := range rest {
			if strings.HasPrefix(a, "--force") || shortFlag(a, 'f') || strings.HasPrefix(a, "+") {
				return "git push --force is blocked"
			}
		}
	case "reset":
		for _, a := range rest {
			if a == "--hard" {
				return "git reset --hard is blocked"
			}
		}
	case "clean":
		for _, a := range rest {
			if a == "--force" || shortFlag(a, 'f') {
				return "git clean -f is blocked"
			}
		}
	}
	return ""
}

// blockWord checks one word for a secret path or a path outside the workspace.
func blockWord(w, workspace, home string, vars map[string]string) string {
	if strings.ContainsAny(w, " \t\n") || strings.Contains(w, "://") {
		return ""
	}
	w = expandVars(w, workspace, home, vars)
	// --out=PATH, NAME=PATH, 2>PATH: the path is after the last = or redirect.
	if i := strings.LastIndex(w, "="); i >= 0 {
		w = w[i+1:]
	}
	if i := strings.IndexAny(w, "<>"); i >= 0 && strings.Trim(w[:i], "0123456789&") == "" {
		w = strings.TrimLeft(w[i:], "<>&")
	}
	if w == "" {
		return ""
	}
	if secretPath(w) {
		return "access to a secret file is blocked: " + w
	}
	if outside(w, workspace, home) {
		return "path outside the workspace is blocked: " + w
	}
	return ""
}

// words splits a simple command into words, honoring quotes and backslashes.
func words(s string) []string {
	var out []string
	var b strings.Builder
	in := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else {
				b.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, in = c, true
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
			in = true
		case c == ' ' || c == '\t' || c == '\n':
			if in {
				out = append(out, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteByte(c)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

func stripAssignments(f []string) []string {
	for len(f) > 0 && isAssignment(f[0]) {
		f = f[1:]
	}
	return f
}

func isAssignment(w string) bool {
	name, _, ok := strings.Cut(w, "=")
	if !ok || name == "" {
		return false
	}
	for _, c := range name {
		if c != '_' && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func recursiveForce(args []string) bool {
	r, f := false, false
	for _, a := range args {
		if a == "--" {
			break
		}
		switch {
		case a == "--recursive":
			r = true
		case a == "--force":
			f = true
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--"):
			r = r || strings.ContainsAny(a, "rR")
			f = f || strings.Contains(a, "f")
		}
	}
	return r && f
}

// shortFlag reports whether a is a short-flag cluster (-uf) containing c.
func shortFlag(a string, c byte) bool {
	return len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.IndexByte(a[1:], c) >= 0
}

func gitSubcommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace":
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return a, args[i+1:]
		}
	}
	return "", nil
}
