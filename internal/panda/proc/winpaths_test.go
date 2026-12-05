package proc

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func set(paths ...string) func(string) bool {
	return func(p string) bool { return slices.Contains(paths, p) }
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func noPath(string) (string, error) { return "", errors.New("not found") }

func TestFindGitBash(t *testing.T) {
	gitBin := `C:\Program Files\Git\bin\bash.exe`
	cases := []struct {
		name    string
		env     map[string]string
		path    string
		exists  []string
		want    string
		wantErr string
	}{
		{"env wins", map[string]string{GitBashEnv: `D:\git\bin\bash.exe`}, `C:\x\bash.exe`, []string{`D:\git\bin\bash.exe`}, `D:\git\bin\bash.exe`, ""},
		{"env missing fails fast", map[string]string{GitBashEnv: `D:\nope.exe`}, `C:\x\bash.exe`, nil, "", GitBashEnv},
		{"PATH bash", nil, `C:\Tools\Git\usr\bin\bash.exe`, nil, `C:\Tools\Git\usr\bin\bash.exe`, ""},
		{"WSL launcher skipped", map[string]string{"ProgramFiles": `C:\Program Files`}, `C:\WINDOWS\System32\bash.exe`, []string{gitBin}, gitBin, ""},
		{"WindowsApps skipped", nil, `C:\Users\u\AppData\Local\Microsoft\WindowsApps\bash.exe`, []string{gitBin}, gitBin, ""},
		{"user install", map[string]string{"LOCALAPPDATA": `C:\Users\u\AppData\Local`}, "", []string{`C:\Users\u\AppData\Local\Programs\Git\bin\bash.exe`}, `C:\Users\u\AppData\Local\Programs\Git\bin\bash.exe`, ""},
		{"none: no cmd or powershell fallback", nil, "", nil, "", "never cmd.exe or PowerShell"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			look := noPath
			if c.path != "" {
				look = func(string) (string, error) { return c.path, nil }
			}
			got, err := findGitBash(env(c.env), look, set(c.exists...))
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("got %q, %v; want error with %q", got, err, c.wantErr)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

const npmShim = "@ECHO off\r\nGOTO start\r\n:find_dp0\r\nSET dp0=%~dp0\r\nEXIT /b\r\n:start\r\nSETLOCAL\r\nCALL :find_dp0\r\n\r\n" +
	"IF EXIST \"%dp0%\\node.exe\" (\r\n  SET \"_prog=%dp0%\\node.exe\"\r\n) ELSE (\r\n  SET \"_prog=node\"\r\n  SET PATHEXT=%PATHEXT:;.JS;=;%\r\n)\r\n\r\n" +
	"endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  \"%dp0%\\node_modules\\@anthropic-ai\\claude-code\\cli.js\" %*\r\n"

func TestParseShim(t *testing.T) {
	dir := `C:\Users\u\AppData\Roaming\npm`
	nodePath := func(string) (string, error) { return `C:\Program Files\nodejs\node.exe`, nil }
	cases := []struct {
		name, content string
		look          func(string) (string, error)
		exists        []string
		want          []string
		wantErr       string
	}{
		{"npm shim, node on PATH", npmShim, nodePath, nil,
			[]string{`C:\Program Files\nodejs\node.exe`, dir + `\node_modules\@anthropic-ai\claude-code\cli.js`}, ""},
		{"npm shim, bundled node", npmShim, noPath, []string{dir + `\node.exe`},
			[]string{dir + `\node.exe`, dir + `\node_modules\@anthropic-ai\claude-code\cli.js`}, ""},
		{"plain shim", "@echo off\r\n\"%~dp0versions\\1.0\\node.exe\" \"%~dp0versions\\1.0\\index.js\" %*\r\n", noPath, nil,
			[]string{dir + `\versions\1.0\node.exe`, dir + `\versions\1.0\index.js`}, ""},
		{"powershell refused", "@echo off\r\npowershell -NoProfile -File \"%~dp0agent.ps1\" %*\r\n",
			func(string) (string, error) { return `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, nil }, nil, nil, "powershell.exe"},
		{"another shim refused", "@echo off\r\n\"%~dp0other.cmd\" %*\r\n", noPath, nil, nil, "not an .exe"},
		{"unknown variable", "@echo off\r\n\"%AGENT_HOME%\\agent.exe\" %*\r\n", noPath, nil, nil, "unsupported variable"},
		{"no %*", "@echo off\r\necho hi\r\n", noPath, nil, nil, "%*"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseShim(c.content, dir, c.look, set(c.exists...), noDirs)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("got %q, %v; want error with %q", got, err, c.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, c.want) {
				t.Fatalf("got %q, %v\nwant %q", got, err, c.want)
			}
		})
	}
}

func noDirs(string) ([]string, error) { return nil, errors.New("no dir") }

// The Cursor CLI's agent.cmd runs PowerShell; Shim resolves it to the node.exe
// and index.js of the newest version folder instead.
func TestCursorShim(t *testing.T) {
	dir := `C:\Users\u\AppData\Local\cursor-agent`
	content := "@echo off\r\n" + `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%SCRIPT_DIR%\cursor-agent.ps1" %*` + "\r\n"
	dirs := func(p string) ([]string, error) {
		if p != dir+`\versions` {
			t.Fatalf("readDir(%q)", p)
		}
		// By name, 12.9 sorts after 12.10; by date, 12.10 is newer.
		return []string{"2026.11.22-e9042b2", "2026.12.9-5c6ebdc", "2026.12.10-01-02-03-3564be9", "pending-launchers"}, nil
	}
	newest := dir + `\versions\2026.12.10-01-02-03-3564be9\`
	got, err := parseShim(content, dir, noPath, set(newest+"node.exe"), dirs)
	if err != nil || !slices.Equal(got, []string{newest + "node.exe", newest + "index.js"}) {
		t.Fatalf("got %q, %v; want the newest version folder", got, err)
	}
	if _, err := parseShim(content, dir, noPath, set(), dirs); err == nil {
		t.Fatal("a version folder without node.exe was accepted")
	}
	inDir := dir + `\node.exe`
	if got, err := parseShim(content, dir, noPath, set(inDir), dirs); err != nil || got[0] != inDir {
		t.Fatalf("node.exe next to the shim: got %q, %v", got, err)
	}
}
