package guard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/danielpanda/panda-ramen/core"
)

const (
	ws   = "/work/repo"
	home = "/home/u"
)

func bash(cmd string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"command": cmd})
	return b
}

func file(p string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"path": p})
	return b
}

func TestLayer1Blocks(t *testing.T) {
	t.Setenv("PANDA_HOME", "")
	t.Setenv("PANDA_HOME", "")
	f := &Funnel{}
	cases := []struct {
		name  string
		tool  string
		input json.RawMessage
	}{
		{"rm -rf", "bash", bash("rm -rf build")},
		{"rm -fr", "bash", bash("rm -fr /")},
		{"rm split flags", "bash", bash("rm -r -f node_modules")},
		{"rm long flags", "bash", bash("rm --recursive --force x")},
		{"chained after ls", "bash", bash("ls && rm -rf /")},
		{"chained with semicolon", "bash", bash("echo ok; rm -rf .")},
		{"piped", "bash", bash("ls | rm -rf x")},
		{"sudo with user", "bash", bash("sudo -u root rm -rf x")},
		{"env prefix", "bash", bash("FOO=1 rm -rf x")},
		{"backslash obfuscation", "bash", bash(`r\m -rf x`)},
		{"quoted command", "bash", bash(`"rm" -rf x`)},
		{"bash -c", "bash", bash(`bash -c "rm -rf x"`)},
		{"eval", "bash", bash(`eval "rm -rf x"`)},
		{"subshell", "bash", bash("echo $(rm -rf x)")},
		{"backticks", "bash", bash("echo `git reset --hard`")},
		{"xargs", "bash", bash("ls | xargs rm -rf")},
		{"find -exec", "bash", bash(`find . -exec rm -rf {} \;`)},
		{"git push --force", "bash", bash("git push --force origin main")},
		{"git push -f", "bash", bash("git push -f")},
		{"git push lease", "bash", bash("git push --force-with-lease")},
		{"git push +refspec", "bash", bash("git push origin +main")},
		{"git -C push -f", "bash", bash("git -C sub push -f")},
		// POSIX absolute paths, as Git Bash reads them on Windows too (upstream
		// hardline uses filepath.IsAbs, which misses them on Windows).
		{"rm absolute file", "bash", bash("rm /etc/hosts")},
		{"write system file", "bash", bash("cp x /etc/passwd")},
		{"git bash drive path", "bash", bash("touch /c/Windows/System32/x")},
		{"git bash drive secret", "bash", bash("cat /c/Users/me/.ssh/id_rsa")},
		{"git reset --hard", "bash", bash("git reset --hard HEAD~1")},
		{"git clean -fdx", "bash", bash("git clean -fdx")},
		{"mkfs", "bash", bash("mkfs.ext4 /dev/sdb1")},
		{"dd", "bash", bash("dd if=/dev/zero of=disk.img")},
		{"cat .env", "bash", bash("cat .env")},
		{"grep .env.local", "bash", bash("grep KEY config/.env.local")},
		{"glob .env", "bash", bash("cat .e?v")},
		{"secrets dir", "bash", bash("cat .secrets/prod")},
		{"ssh key", "bash", bash("cat ~/.ssh/id_ed25519")},
		{"aws via $HOME", "bash", bash("cat $HOME/.aws/credentials")},
		{"gnupg", "bash", bash("ls /home/u/.gnupg")},
		{"pem", "bash", bash("openssl x509 -in certs/server.pem")},
		{"key glob", "bash", bash("cat *.key")},
		{"redirect into .env", "bash", bash("echo X=1 > .env")},
		{"traversal", "bash", bash("cat ../../etc/passwd")},
		{"absolute outside", "bash", bash("ls /etc")},
		{"home outside", "bash", bash("ls ~/Documents")},
		{"other user home", "bash", bash("ls ~root")},
		{"flag value outside", "bash", bash("go build -o=/tmp/x ./...")},
		{"read_file .env", "read_file", file(".env")},
		{"read_file .env.production", "read_file", file("app/.env.production")},
		{"read_file outside", "read_file", file("/etc/passwd")},
		{"write_file traversal", "write_file", file("../other/main.go")},
		{"edit_file ssh", "edit_file", file("/work/repo/.ssh/config")},
		{"grep tool outside", "grep", file("/home/u")},
		{"panda config outside spill", "read_file", file("/home/u/.panda/config.toml")},
		{"spill traversal", "read_file", file("/home/u/.panda/spill/../secrets.txt")},
		{"panda config outside spill", "read_file", file("/home/u/.panda/config.toml")},
		{"panda spill traversal", "read_file", file("/home/u/.panda/spill/../secrets.env")},
		{"rg -u", "bash", bash("rg -u API_KEY")},
		{"rg -uu", "bash", bash("rg -uuu API_KEY")},
		{"rg cluster with u", "bash", bash("rg -nu API_KEY")},
		{"rg --unrestricted", "bash", bash("rg --unrestricted KEY")},
		{"rg --no-ignore", "bash", bash("rg --no-ignore KEY")},
		{"rg --no-ignore-vcs", "bash", bash("rg --no-ignore-vcs KEY")},
		{"rg --hidden", "bash", bash("rg --hidden KEY")},
		{"rg -.", "bash", bash("rg -. KEY")},
		{"rg -u through xargs", "bash", bash("echo src | xargs rg -u KEY")},
		{"rg -u chained", "bash", bash("ls && rg -u KEY")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := f.Block(c.tool, c.input, ws, home)
			if d.Layer != 1 || d.Allow {
				t.Fatalf("Block = %+v, want layer 1 deny", d)
			}
		})
	}
}

func TestLayer1Passes(t *testing.T) {
	t.Setenv("PANDA_HOME", "")
	t.Setenv("PANDA_HOME", "")
	f := &Funnel{}
	cases := []struct {
		tool  string
		input json.RawMessage
	}{
		{"bash", bash("ls -la")},
		{"bash", bash("go test ./... 2>&1")},
		{"bash", bash("go test ./... > /dev/null")},
		{"bash", bash("rm -r build")},
		{"bash", bash("rm -f out.txt")},
		{"bash", bash("git push origin feature")},
		{"bash", bash("git reset --soft HEAD~1")},
		{"bash", bash("git clean -n")},
		{"bash", bash(`git commit -m "remove rm -rf from docs"`)},
		{"bash", bash("cat .env.example")},
		{"bash", bash("cat .env.panda.example")},
		{"bash", bash("cat src/../README.md")},
		{"bash", bash("ls /work/repo/internal")},
		{"bash", bash("curl https://example.com/a/../b")},
		{"bash", bash("cp 123/a.txt b.txt")},
		{"read_file", file("internal/main.go")},
		{"read_file", file("/work/repo/go.mod")},
		{"write_file", file("docs/env.md")},
		{"read_file", file("/home/u/.panda/spill/s1/bash-c1.txt")},
		{"bash", bash("grep -n error /home/u/.panda/spill/s1/bash-c1.txt")},
		{"read_file", file("/home/u/.panda/spill/s1/bash-c1.txt")},
		{"bash", bash("grep -n error /home/u/.panda/spill/s1/bash-c1.txt")},
		{"bash", bash("rg -t rust KEY")},     // -t takes a value: "rust" holds no -u
		{"bash", bash("rg -eu KEY")},         // -e takes "u" as the pattern
		{"bash", bash("rg KEY -- --hidden")}, // after --, a path
		{"bash", bash("rg -U multiline")},    // -U is multiline, not unrestricted
		{"web_fetch", json.RawMessage(`{"url":"https://example.com/.env"}`)},
	}
	for _, c := range cases {
		if d := f.Block(c.tool, c.input, ws, home); d.Layer != 0 {
			t.Errorf("Block(%s %s) = %+v, want pass", c.tool, c.input, d)
		}
	}
}

// TestLayer1WindowsPaths: on Windows a bash word with a drive letter (C:/,
// C:\) or a Git Bash drive folder (/c/) is an absolute path, as edit_file
// sees it. A sed -i with such a path passed layer 1 while edit_file was
// blocked (2026-12-08 session 06H53P2K8Y2NZ8QWY7ZFFKQGP8).
func TestLayer1WindowsPaths(t *testing.T) {
	old := windowsHost
	windowsHost = true
	t.Cleanup(func() { windowsHost = old })
	t.Setenv("PANDA_HOME", "")
	const wws, whome = `C:\Users\u\.panda\workspaces\default`, `C:\Users\u`
	f := &Funnel{}
	blocked := []struct {
		tool  string
		input json.RawMessage
	}{
		{"bash", bash(`sed -i '3c\description: x' C:/Users/u/.panda/skills/code-review/SKILL.md`)},
		{"bash", bash(`sed -i s/a/b/ 'C:\Users\u\.claude\settings.json'`)},
		{"bash", bash(`sed -i s/a/b/ c:/Users/u/.claude/settings.json`)},
		{"bash", bash(`sed -i s/a/b/ /c/Users/u/.claude/settings.json`)},
		{"bash", bash(`cd C:/Users/u/.panda/skills && sed -i s/a/b/ x/SKILL.md`)},
		{"bash", bash(`cd D: && ls`)},
		{"bash", bash(`B="C:/Users/u/.panda/skills" && sed -i s/a/b/ "$B/x/SKILL.md"`)},
		{"edit_file", file(`C:\Users\u\.panda\skills\x\SKILL.md`)},
		{"edit_file", file("/c/Users/u/.panda/skills/x/SKILL.md")},
	}
	for _, c := range blocked {
		if d := f.Block(c.tool, c.input, wws, whome); d.Layer != 1 {
			t.Errorf("Block(%s %s) = %+v, want layer 1 deny", c.tool, c.input, d)
		}
	}
	passes := []struct {
		tool  string
		input json.RawMessage
	}{
		{"bash", bash(`sed -i s/a/b/ C:/Users/u/.panda/workspaces/default/notes.md`)},
		{"bash", bash(`cat /c/Users/u/.panda/workspaces/default/a.go`)},
		{"bash", bash(`cat 'C:\Users\u\.panda\workspaces\default\a.go'`)},
		{"bash", bash("cat C:/Users/u/.panda/spill/s1/bash-c1.txt")},
		{"bash", bash(`ls docs`)},
		{"edit_file", file(`C:\Users\u\.panda\workspaces\default\a.go`)},
		{"read_file", file("~/.panda/spill/s1/x.txt")},
	}
	for _, c := range passes {
		if d := f.Block(c.tool, c.input, wws, whome); d.Layer != 0 {
			t.Errorf("Block(%s %s) = %+v, want pass", c.tool, c.input, d)
		}
	}
}

// TestLayer1ShellVars: a $NAME or ${NAME} word is checked as the path bash
// would expand it to: a value set earlier in the command, PWD as the
// workspace, the environment, or "" when unset.
func TestLayer1ShellVars(t *testing.T) {
	t.Setenv("PANDA_HOME", "")
	t.Setenv("PROFILEDIR", "/home/u/profile")
	t.Setenv("PANDA_TEST_LIST", "/a"+string(filepath.ListSeparator)+"/b")
	f := &Funnel{}
	for _, cmd := range []string{
		`B=/etc && sed -i s/a/b/ "$B/hosts"`,
		`export B=/etc; cat ${B}/passwd`,
		`sed -i s/a/b/ $PROFILEDIR/settings.json`,
		`cat $UNSET_PANDA_VAR/etc/passwd`,
		`D=.. && cat $D/other/x`,
	} {
		if d := f.Block("bash", bash(cmd), ws, home); d.Layer != 1 {
			t.Errorf("Block(%q) = %+v, want layer 1 deny", cmd, d)
		}
	}
	for _, cmd := range []string{
		`X=src; cat $X/a.go`,
		`cat "$PWD/a.go"`,
		`for f in a b; do echo "$f"; done`,
		`echo $1 $@`,
		`echo $PANDA_TEST_LIST`,
	} {
		if d := f.Block("bash", bash(cmd), ws, home); d.Layer != 0 {
			t.Errorf("Block(%q) = %+v, want pass", cmd, d)
		}
	}
}

// fakeJudge records its calls.
type fakeJudge struct {
	calls  []Request
	allow  bool
	reason string
	err    error
}

func (j *fakeJudge) judge(_ context.Context, r Request) (bool, string, error) {
	j.calls = append(j.calls, r)
	return j.allow, j.reason, j.err
}

func TestLayer2AllowsWithoutJudge(t *testing.T) {
	for _, cmd := range []string{
		"git status", "git diff --stat", "git log --oneline -5", "ls", "ls -la internal",
		"rg TODO", "grep -n foo internal/main.go", "go test ./...", "go vet ./...", "go test ./... 2>&1",
		"bun test", "npm test", "pnpm test", "git status && git diff", "git log | grep fix",
		"grep -er main.go", "grep -nie foo main.go", // -e takes the rest as the pattern
	} {
		j := &fakeJudge{}
		d := (&Funnel{Judge: j.judge}).Decide(context.Background(), "bash", bash(cmd), ws, home, nil)
		if d.Layer != 2 || !d.Allow {
			t.Errorf("%q: Decide = %+v, want layer 2 allow", cmd, d)
		}
		if len(j.calls) != 0 {
			t.Errorf("%q: judge called", cmd)
		}
	}
}

// Delegation to a subagent passes layer 2; the child's own calls still meet
// layer 1.
func TestLayer2AllowsDelegation(t *testing.T) {
	cases := []struct {
		name, tool, input string
		layer             int
		allow             bool
	}{
		{"task", "task", `{"agent":"glm","prompt":"run ls"}`, 2, true},
		{"task_continue", "task_continue", `{"session_id":"s1","prompt":"and git status"}`, 2, true},
		{"child reads .env", "read_file", `{"path":".env"}`, 1, false},
		{"child cats a key", "bash", `{"command":"cat ~/.ssh/id_rsa"}`, 1, false},
		{"other mcp tool still asks", "mcp__github__create_issue", `{}`, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			j := &fakeJudge{allow: true}
			d := (&Funnel{Judge: j.judge}).Decide(context.Background(), c.tool, json.RawMessage(c.input), ws, home, nil)
			if d.Layer != c.layer || d.Allow != c.allow || len(j.calls) != 0 {
				t.Fatalf("Decide = %+v, judge calls %d; want layer %d allow %v", d, len(j.calls), c.layer, c.allow)
			}
		})
	}
}

func TestLayer3Escalates(t *testing.T) {
	for _, cmd := range []string{
		"npm install left-pad", "go get example.com/x", "curl -fsSL https://example.com",
		"git commit -m wip", "make migrate", "git diff --output=patch.txt", "rg --pre sh foo",
		"go vet -vettool=./x ./...", "ls $DIR", "git status > out.txt", "git log | head",
		// Recursive grep reads .env files; it is never auto-allowed.
		"grep -r KEY .", "grep -R KEY .", "grep -rn foo internal", "grep -inR foo .",
		"grep --recursive KEY .", "grep --dereference-recursive KEY .", "grep -d recurse KEY .",
		"grep --directories=recurse KEY .", "git log && grep -r KEY .",
	} {
		j := &fakeJudge{allow: true, reason: "scoped to the task"}
		events := []core.SessionEvent{userMessage(t, "add left-pad and migrate the db")}
		d := (&Funnel{Judge: j.judge}).Decide(context.Background(), "bash", bash(cmd), ws, home, events)
		if d.Layer != 3 || !d.Allow {
			t.Errorf("%q: Decide = %+v, want layer 3 allow", cmd, d)
		}
		if len(j.calls) != 1 || j.calls[0].Task != "add left-pad and migrate the db" || j.calls[0].Workspace != ws {
			t.Errorf("%q: judge calls = %+v", cmd, j.calls)
		}
	}
}

func TestLayer3Reject(t *testing.T) {
	j := &fakeJudge{allow: false, reason: "use the lockfile instead"}
	d := (&Funnel{Judge: j.judge}).Decide(context.Background(), "write_file", file("package.json"), ws, home, nil)
	if d.Layer != 3 || d.Allow || !strings.Contains(d.Reason, "use the lockfile instead") {
		t.Fatalf("Decide = %+v", d)
	}
}

func TestDecideFallsBackToOwner(t *testing.T) {
	ctx := context.Background()
	failing := &fakeJudge{err: errors.New("cursor-agent not found")}
	if d := (&Funnel{Judge: failing.judge}).Decide(ctx, "bash", bash("npm install x"), ws, home, nil); d.Layer != 0 {
		t.Errorf("judge error: Decide = %+v, want no decision", d)
	}
	if d := (&Funnel{}).Decide(ctx, "bash", bash("npm install x"), ws, home, nil); d.Layer != 0 {
		t.Errorf("no judge: Decide = %+v, want no decision", d)
	}
	j := &fakeJudge{allow: true}
	if d := (&Funnel{Judge: j.judge}).Decide(ctx, "mcp__github__create_issue", json.RawMessage(`{}`), ws, home, nil); d.Layer != 0 || len(j.calls) != 0 {
		t.Errorf("MCP tool: Decide = %+v, calls %d, want owner", d, len(j.calls))
	}
	if d := (&Funnel{Judge: j.judge}).Decide(ctx, "bash", bash("rm -rf x"), ws, home, nil); d.Layer != 1 || len(j.calls) != 0 {
		t.Errorf("hardline in Decide: %+v", d)
	}
	var nilFunnel *Funnel
	if d := nilFunnel.Block("bash", bash("rm -rf /"), ws, home); d.Layer != 0 {
		t.Errorf("nil funnel Block = %+v", d)
	}
	if d := nilFunnel.Decide(ctx, "bash", bash("ls"), ws, home, nil); d.Layer != 0 {
		t.Errorf("nil funnel Decide = %+v", d)
	}
}

func TestCursorJudge(t *testing.T) {
	t.Setenv(judgeEnv, "")
	t.Setenv(judgeModelEnv, "")
	t.Setenv(judgeBinEnv, "")
	t.Setenv(CursorBinEnv, "")
	t.Setenv("PATH", t.TempDir()) // no Cursor CLI installed: the default name is used
	t.Setenv("GLM_API_KEY", "leak")
	var gotBin, gotDir string
	var gotArgs, gotEnv []string
	old := runJudge
	t.Cleanup(func() { runJudge = old })
	runJudge = func(_ context.Context, dir string, env []string, bin string, args ...string) ([]byte, error) {
		gotBin, gotDir, gotArgs, gotEnv = bin, dir, args, env
		return []byte("Thinking...\n{\"allow\": false, \"reason\": \"run go mod tidy instead\"}\n"), nil
	}
	allow, reason, err := CursorJudge()(context.Background(), Request{Tool: "bash", Input: `{"command":"go get x"}`, Workspace: ws, Task: "tidy deps"})
	if err != nil || allow || reason != "run go mod tidy instead" {
		t.Fatalf("judge = %v %q %v", allow, reason, err)
	}
	if gotBin != "agent" || gotDir != ws {
		t.Errorf("bin %q dir %q", gotBin, gotDir)
	}
	for _, want := range []string{"-p", "--trust", "--mode", "ask", "--model", DefaultJudgeModel} {
		if !slices.Contains(gotArgs, want) {
			t.Errorf("args %v lack %q", gotArgs, want)
		}
	}
	if prompt := gotArgs[len(gotArgs)-1]; !strings.Contains(prompt, "tidy deps") || !strings.Contains(prompt, "go get x") {
		t.Errorf("prompt lacks task or call: %s", prompt)
	}
	if slices.Contains(gotEnv, "GLM_API_KEY=leak") || !slices.Contains(gotEnv, "DO_NOT_TRACK=1") {
		t.Error("judge env not guarded")
	}

	t.Setenv(judgeEnv, "off")
	if CursorJudge() != nil {
		t.Error("PANDA_JUDGE=off still returns a judge")
	}
}

func TestCursorBin(t *testing.T) {
	cases := []struct {
		name     string
		env      string
		onPath   []string
		want     string
		judgeBin string
	}{
		{name: "both installed", onPath: []string{"agent", "cursor-agent"}, want: "agent"},
		{name: "only the old name", onPath: []string{"cursor-agent"}, want: "cursor-agent"},
		{name: "none installed", want: "agent"},
		{name: "override", env: "/opt/cursor/agent", onPath: []string{"agent"}, want: "/opt/cursor/agent"},
		{name: "judge override wins", onPath: []string{"agent"}, want: "agent", judgeBin: "my-judge"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range c.onPath {
				if runtime.GOOS == "windows" {
					name += ".exe" // LookPath needs a PATHEXT extension
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", dir)
			t.Setenv(CursorBinEnv, c.env)
			if got := CursorBin(); got != c.want {
				t.Errorf("CursorBin() = %q, want %q", got, c.want)
			}
			t.Setenv(judgeEnv, "")
			t.Setenv(judgeBinEnv, c.judgeBin)
			var gotBin string
			old := runJudge
			t.Cleanup(func() { runJudge = old })
			runJudge = func(_ context.Context, _ string, _ []string, bin string, _ ...string) ([]byte, error) {
				gotBin = bin
				return []byte(`{"allow":true}`), nil
			}
			_, _, _ = CursorJudge()(context.Background(), Request{})
			want := c.want
			if c.judgeBin != "" {
				want = c.judgeBin
			}
			if gotBin != want {
				t.Errorf("judge bin = %q, want %q", gotBin, want)
			}
		})
	}
}

func TestConfine(t *testing.T) {
	t.Setenv("PANDA_HOME", "")
	t.Setenv("PANDA_HOME", "")
	for p, blocked := range map[string]bool{
		"internal/a.go": false, "/work/repo/go.mod": false, "/home/u/.panda/spill/x.txt": false,
		".env": true, "../other/a.go": true, "/etc/passwd": true, "keys/server.pem": true,
		"~/.bashrc": true, "~": true, `~\x`: true,
	} {
		if got := Confine(p, ws, home, false) != ""; got != blocked {
			t.Errorf("Confine(%q) blocked = %v, want %v", p, got, blocked)
		}
	}
}

func TestReadRoots(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PANDA_READ_ROOTS", t.TempDir()+string(os.PathListSeparator)+root)
	skill := filepath.Join(root, "skills", "a", "SKILL.md")
	for _, f := range []string{skill, ".credentials.json", "auth.json", "session-env/x", "shell-snapshots/s.sh", ".env"} {
		if !filepath.IsAbs(f) {
			f = filepath.Join(root, f)
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		tool, path string
		blocked    bool
	}{
		{"read_file", skill, false},
		{"glob", root, false},
		{"grep", root, true},
		{"write_file", skill, true},
		{"edit_file", skill, true},
		{"read_file", filepath.Join(root, ".credentials.json"), true},
		{"read_file", filepath.Join(root, "auth.json"), true},
		{"read_file", filepath.Join(root, "session-env", "x"), true},
		{"read_file", filepath.Join(root, "shell-snapshots", "s.sh"), true},
		{"read_file", filepath.Join(root, ".env"), true},
		{"read_file", root + "-sibling/a.md", true},
		{"read_file", filepath.Join(root, "..", "x"), true},
	} {
		input, _ := json.Marshal(map[string]string{"path": c.path})
		if got := New().Block(c.tool, input, ws, home).Layer == 1; got != c.blocked {
			t.Errorf("%s %q blocked = %v, want %v", c.tool, c.path, got, c.blocked)
		}
	}
	// A symlink inside a read root cannot lead out of it.
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if Confine(filepath.Join(link, "x.md"), ws, home, true) == "" {
		t.Error("symlink out of a read root allowed")
	}
}

func TestParseVerdict(t *testing.T) {
	for _, bad := range []string{"", "yes", `{"reason":"x"}`, `{"allow":"maybe"}`} {
		if _, _, err := parseVerdict([]byte(bad)); err == nil {
			t.Errorf("parseVerdict(%q) accepted", bad)
		}
	}
	if allow, _, err := parseVerdict([]byte("```json\n{\"allow\":true,\"reason\":\"ok\"}\n```")); err != nil || !allow {
		t.Errorf("fenced verdict: %v %v", allow, err)
	}
}

func TestTask(t *testing.T) {
	runtime, _ := json.Marshal(core.UserMessage{Runtime: true, Content: []core.ContentBlock{{Kind: core.BlockText, Text: "runtime note"}}})
	events := []core.SessionEvent{
		userMessage(t, "first task"),
		userMessage(t, "latest task"),
		{Kind: core.KindUserMessage, Payload: runtime},
		{Kind: core.KindAssistantMessage, Payload: json.RawMessage(`{}`)},
	}
	if got := Task(events); got != "latest task" {
		t.Errorf("Task = %q", got)
	}
}

func userMessage(t *testing.T, text string) core.SessionEvent {
	t.Helper()
	b, err := json.Marshal(core.UserMessage{Content: []core.ContentBlock{{Kind: core.BlockText, Text: text}}})
	if err != nil {
		t.Fatal(err)
	}
	return core.SessionEvent{Kind: core.KindUserMessage, Payload: b}
}
