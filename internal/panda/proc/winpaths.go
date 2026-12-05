package proc

// Windows path logic, kept free of OS calls so it is tested on every OS.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// GitBashEnv names Git Bash's bash.exe explicitly.
const GitBashEnv = "PANDA_GIT_BASH"

// findGitBash returns Git Bash's bash.exe: $PANDA_GIT_BASH, else a bash on
// PATH that is not the WSL launcher (System32\bash.exe, WindowsApps), else the
// usual Git for Windows install folders.
func findGitBash(getenv func(string) string, lookPath func(string) (string, error), exists func(string) bool) (string, error) {
	if p := getenv(GitBashEnv); p != "" {
		if exists(p) {
			return p, nil
		}
		return "", fmt.Errorf("%s=%s does not exist; point it at Git Bash's bash.exe", GitBashEnv, p)
	}
	if p, err := lookPath("bash"); err == nil {
		lower := strings.ToLower(p)
		if !strings.Contains(lower, `\windows\system32\`) && !strings.Contains(lower, `\windowsapps\`) {
			return p, nil
		}
	}
	var dirs []string
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if v := getenv(env); v != "" {
			dirs = append(dirs, v+`\Git`)
		}
	}
	if v := getenv("LOCALAPPDATA"); v != "" {
		dirs = append(dirs, v+`\Programs\Git`)
	}
	dirs = append(dirs, `C:\Program Files\Git`)
	for _, dir := range dirs {
		if p := dir + `\bin\bash.exe`; exists(p) {
			return p, nil
		}
	}
	return "", errors.New("Git Bash not found: install Git for Windows or set " + GitBashEnv +
		" to its bash.exe (panda runs shell commands only through Git Bash, never cmd.exe or PowerShell)")
}

// parseShim reads a .cmd shim and returns the argv it runs before the caller's
// own arguments (%*). It handles npm's cmd-shim ("%_prog%" "%dp0%\cli.js" %*)
// and plain "%~dp0prog.exe" "%~dp0script.js" %* shims. The program must be an
// .exe, and not cmd, PowerShell, or another shim; any variable left after
// substitution is an error.
func parseShim(content, dir string, lookPath func(string) (string, error), exists func(string) bool, readDir func(string) ([]string, error)) ([]string, error) {
	dir = strings.TrimRight(dir, `\/`) + `\`
	if strings.Contains(content, "cursor-agent.ps1") {
		return cursorLauncher(dir, exists, readDir)
	}
	var line string
	for _, l := range strings.Split(content, "\n") {
		if strings.Contains(l, "%*") {
			line = l
		}
	}
	if line == "" {
		return nil, errors.New("no line passes %*")
	}
	line = line[:strings.LastIndex(line, "%*")]
	if i := strings.LastIndex(line, "&"); i >= 0 { // npm: "... || title %COMSPEC% & "%_prog%" ..."
		line = line[i+1:]
	}
	tokens := shimTokens(line)
	if len(tokens) == 0 {
		return nil, errors.New("no program before %*")
	}
	prog := dir + "node.exe"
	if !exists(prog) {
		prog = "node"
	}
	for i, t := range tokens {
		t = strings.NewReplacer("%~dp0", dir, "%dp0%", dir, "%_prog%", prog).Replace(t)
		for strings.Contains(t[min(2, len(t)):], `\\`) { // %dp0%\x doubles the separator
			t = t[:2] + strings.ReplaceAll(t[2:], `\\`, `\`)
		}
		if strings.Contains(t, "%") {
			return nil, fmt.Errorf("unsupported variable in %q", t)
		}
		tokens[i] = t
	}
	if !strings.ContainsAny(tokens[0], `\/`) {
		p, err := lookPath(tokens[0])
		if err != nil {
			return nil, fmt.Errorf("%s not found: %v", tokens[0], err)
		}
		tokens[0] = p
	}
	base := strings.ToLower(tokens[0][strings.LastIndexAny(tokens[0], `\/`)+1:])
	switch base {
	case "cmd.exe", "powershell.exe", "pwsh.exe":
		return nil, fmt.Errorf("the shim runs %s", base)
	}
	if !strings.HasSuffix(base, ".exe") {
		return nil, fmt.Errorf("the shim runs %s, not an .exe", tokens[0])
	}
	return tokens, nil
}

// cursorVersion matches a Cursor CLI version folder: YYYY.MM.DD-commit or
// YYYY.MM.DD-HH-MM-SS-commit (the pattern cursor-agent.ps1 uses).
var cursorVersion = regexp.MustCompile(`^(\d{4})\.(\d{1,2})\.(\d{1,2})(-\d{2}-\d{2}-\d{2})?-[a-f0-9]+$`)

// cursorLauncher resolves the Cursor CLI's agent.cmd, which runs PowerShell on
// cursor-agent.ps1, to what that script runs: node.exe and index.js from the
// install folder itself, else from the newest versions\ folder (by date, then
// name). It skips the script's staged-update promotion; a run of `agent` in a
// terminal still does that.
func cursorLauncher(dir string, exists func(string) bool, readDir func(string) ([]string, error)) ([]string, error) {
	if exists(dir + "node.exe") {
		return []string{dir + "node.exe", dir + "index.js"}, nil
	}
	names, err := readDir(dir + "versions")
	if err != nil {
		return nil, fmt.Errorf("Cursor CLI versions folder: %v", err)
	}
	best, bestKey := "", ""
	for _, name := range names {
		m := cursorVersion.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		pad := func(s string) string { return strings.Repeat("0", 2-len(s)) + s }
		key := m[1] + pad(m[2]) + pad(m[3]) + "|" + name
		if key > bestKey {
			best, bestKey = name, key
		}
	}
	if best == "" {
		return nil, errors.New("no Cursor CLI version folder")
	}
	v := dir + `versions\` + best + `\`
	if !exists(v + "node.exe") {
		return nil, fmt.Errorf("%snode.exe not found", v)
	}
	return []string{v + "node.exe", v + "index.js"}, nil
}

// shimTokens splits a cmd line into words; double quotes group, and are
// removed.
func shimTokens(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote, started := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote, started = !inQuote, true
		case (r == ' ' || r == '\t' || r == '\r') && !inQuote:
			if started {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		out = append(out, cur.String())
	}
	return out
}
