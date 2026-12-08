package guard

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// devPaths are the device files a command may use outside the workspace.
var devPaths = map[string]bool{"/dev/null": true, "/dev/stdout": true, "/dev/stderr": true, "/dev/stdin": true}

// secretGlobs are matched against a glob word, so cat .e?v is caught too.
var secretGlobs = []string{".env", ".env.local", ".secrets", "id.pem", "id.key", ".ssh", ".aws", ".gnupg"}

// secretPath reports whether p names a credential file or directory: .env*,
// .secrets*, *.pem, *.key, or anything under .ssh, .aws, .gnupg. Templates
// (.example, .sample, .template) are not secrets.
func secretPath(p string) bool {
	p = strings.ToLower(filepath.ToSlash(p))
	for _, seg := range strings.Split(p, "/") {
		if seg == ".ssh" || seg == ".aws" || seg == ".gnupg" || strings.HasPrefix(seg, ".secrets") {
			return true
		}
	}
	base := path.Base(p)
	if strings.ContainsAny(base, "*?[") {
		for _, g := range secretGlobs {
			if ok, _ := path.Match(base, g); ok {
				return true
			}
		}
	}
	for _, s := range []string{".example", ".sample", ".template"} {
		if strings.HasSuffix(base, s) {
			return false
		}
	}
	return strings.HasPrefix(base, ".env") || strings.HasPrefix(base, ".secrets") ||
		strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key")
}

// outside reports whether a command word is a path that leaves the
// workspace. Only words that can leave it are paths here: absolute, ~ or
// $HOME, or with a .. segment; a plain relative word stays inside.
// shortcut: symlinks inside the workspace are not resolved; resolve them if a
// workspace ever holds links the agent did not create.
func outside(w, workspace, home string) bool {
	p := filepath.ToSlash(w)
	switch {
	case p == "~" || strings.HasPrefix(p, "~/"):
		p = home + p[1:]
	case strings.HasPrefix(p, "~"):
		return true // another user's home
	case strings.HasPrefix(p, "${HOME}"):
		p = home + p[len("${HOME}"):]
	case strings.HasPrefix(p, "$HOME"):
		p = home + p[len("$HOME"):]
	case strings.HasPrefix(p, "/"):
	case dotDot(p):
		p = workspace + "/" + p
	default:
		return false
	}
	p = path.Clean(p)
	return !devPaths[p] && !within(workspace, p) && !inSpill(home, p)
}

// Confine is the path jail: it returns why a file path may not be used from
// workspace (a secret, or outside workspace and $LANA_HOME/spill), or "".
// A relative p is taken from workspace. read also allows $PANDA_READ_ROOTS.
func Confine(p, workspace, home string, read bool) string {
	if secretPath(p) {
		return "access to a secret file is blocked: " + p
	}
	workspace = slashRoot(workspace)
	abs := toolPath(p, workspace, home)
	if !within(workspace, abs) && !inSpill(home, abs) && !(read && inReadRoot(abs)) {
		return "path outside the workspace is blocked: " + p
	}
	return ""
}

// toolPath returns a file tool's path, absolute and in slash form. A leading ~
// is home, as tools/guard.go expands it; any other relative path is taken from
// the workspace.
func toolPath(p, workspace, home string) string {
	p = filepath.ToSlash(p)
	switch {
	case strings.HasPrefix(p, "~"):
		p = filepath.ToSlash(home) + "/" + strings.TrimPrefix(p[1:], "/")
	case !strings.HasPrefix(p, "/") && !filepath.IsAbs(p):
		p = workspace + "/" + p
	}
	return path.Clean(p)
}

// readRootSecrets are names under a read root that hold credentials or a
// captured shell environment (Claude Code, Codex).
var readRootSecrets = map[string]bool{".credentials.json": true, "auth.json": true, "session-env": true, "shell-snapshots": true}

// inReadRoot reports whether p is under a folder in $PANDA_READ_ROOTS (split by
// the OS list separator: ";" on Windows, ":" elsewhere) and names no secret.
// Symlinks are resolved first, so a link cannot lead out of a read root.
func inReadRoot(p string) bool {
	p = resolved(p)
	if secretPath(p) {
		return false
	}
	for _, seg := range strings.Split(strings.ToLower(p), "/") {
		if readRootSecrets[seg] {
			return false
		}
	}
	for _, r := range filepath.SplitList(os.Getenv("PANDA_READ_ROOTS")) {
		if r != "" && within(resolved(slashRoot(r)), p) {
			return true
		}
	}
	return false
}

// resolved returns p with symlinks resolved, or p when it does not exist.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(filepath.FromSlash(p)); err == nil {
		return path.Clean(filepath.ToSlash(r))
	}
	return p
}

// inSpill reports whether p is under a spill folder, where lana saves large
// tool outputs (agent/toolrunner.go) and tells the model to read them back:
// $PANDA_HOME/spill, $LANA_HOME/spill, ~/.panda/spill or the legacy
// ~/.lana/spill.
func inSpill(home, p string) bool {
	for _, h := range []string{os.Getenv("PANDA_HOME"), os.Getenv("LANA_HOME"), home + "/.panda", home + "/.lana"} {
		if h != "" && within(slashRoot(h)+"/spill", p) {
			return true
		}
	}
	return false
}

func within(workspace, p string) bool {
	return workspace == "/" || p == workspace || strings.HasPrefix(p, workspace+"/")
}

func dotDot(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// slashRoot returns an absolute workspace in slash form. A POSIX absolute
// path is kept as is, so the rules behave the same on every host.
func slashRoot(workspace string) string {
	if strings.HasPrefix(workspace, "/") {
		return path.Clean(workspace)
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	return path.Clean(filepath.ToSlash(workspace))
}
