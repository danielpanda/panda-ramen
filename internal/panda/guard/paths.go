package guard

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// windowsHost turns on the Windows path forms: drive letters (C:/, C:\) and
// Git Bash drive folders (/c/). A variable so tests run them on any host.
var windowsHost = runtime.GOOS == "windows"

// winPath returns p with a drive path in slash form and an upper-case drive
// letter, and a Git Bash drive folder (/c/x) as C:/x. Other paths, and every
// path off Windows, are returned as they are.
// shortcut: a drive-relative word (C:x) stays relative; treat it as absolute if
// an agent ever uses that form.
func winPath(p string) string {
	if !windowsHost {
		return p
	}
	if len(p) >= 2 && p[0] == '/' && asciiLetter(p[1]) && (len(p) == 2 || p[2] == '/') {
		p = p[1:2] + ":" + p[2:]
	}
	if len(p) >= 2 && asciiLetter(p[0]) && p[1] == ':' && (len(p) == 2 || p[2] == '/' || p[2] == '\\') {
		p = strings.ToUpper(p[:1]) + strings.ReplaceAll(p[1:], `\`, "/")
	}
	return p
}

// driveAbs reports whether p, after winPath, is a Windows drive path.
func driveAbs(p string) bool {
	return windowsHost && len(p) >= 2 && asciiLetter(p[0]) && p[1] == ':' && (len(p) == 2 || p[2] == '/')
}

func asciiLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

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
	p := winPath(filepath.ToSlash(w))
	home = winPath(filepath.ToSlash(home))
	switch {
	case p == "~" || strings.HasPrefix(p, "~/"):
		p = home + p[1:]
	case strings.HasPrefix(p, "~"):
		return true // another user's home
	case strings.HasPrefix(p, "${HOME}"):
		p = home + p[len("${HOME}"):]
	case strings.HasPrefix(p, "$HOME"):
		p = home + p[len("$HOME"):]
	case strings.HasPrefix(p, "/") || driveAbs(p):
	case dotDot(p):
		p = workspace + "/" + p
	default:
		return false
	}
	p = path.Clean(p)
	return !devPaths[p] && !within(workspace, p) && !inSpill(home, p)
}

// Confine is the path jail: it returns why a file path may not be used from
// workspace (a secret, or outside workspace and $PANDA_HOME/spill), or "".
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
	p = winPath(filepath.ToSlash(p))
	switch {
	case strings.HasPrefix(p, "~"):
		p = winPath(filepath.ToSlash(home)) + "/" + strings.TrimPrefix(p[1:], "/")
	case !strings.HasPrefix(p, "/") && !driveAbs(p) && !filepath.IsAbs(p):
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

// inSpill reports whether p is under a spill folder, where panda saves large
// tool outputs (agent/toolrunner.go) and tells the model to read them back:
// $PANDA_HOME/spill, ~/.panda/spill or the legacy ~/.lana/spill.
func inSpill(home, p string) bool {
	for _, h := range []string{os.Getenv("PANDA_HOME"), home + "/.panda", home + "/.lana"} {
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
	if w := winPath(workspace); driveAbs(w) {
		return path.Clean(w)
	}
	if strings.HasPrefix(workspace, "/") {
		return path.Clean(workspace)
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	return path.Clean(filepath.ToSlash(workspace))
}
