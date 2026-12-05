package cursorcli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ridhomujizat/lana-harness/core"
)

type call struct {
	dir, bin string
	env      []string
	args     []string
	cliJSON  string
}

// fakeRun replaces run for one test and records the call.
func fakeRun(t *testing.T, out string, err error) *call {
	t.Helper()
	got := &call{}
	old := run
	run = func(ctx context.Context, dir string, env []string, bin string, args ...string) ([]byte, error) {
		data, _ := os.ReadFile(filepath.Join(dir, ".cursor", "cli.json"))
		*got = call{dir: dir, bin: bin, env: env, args: args, cliJSON: string(data)}
		return []byte(out), err
	}
	t.Cleanup(func() { run = old })
	return got
}

func newTestAdapter(t *testing.T, timeout string) *Provider {
	t.Helper()
	p, err := New("cursor", timeout)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func collect(t *testing.T, s core.ChatStream) (string, string) {
	t.Helper()
	var text, stop string
	for ev, err := range s {
		if err != nil {
			t.Fatal(err)
		}
		switch ev.Kind {
		case core.ChatTextDelta:
			text += ev.Text
		case core.ChatStop:
			stop = ev.StopReason
		}
	}
	return text, stop
}

// One read-only run: --mode ask, --trust, the model, an empty temp workspace
// with the deny-all permissions file, and a scrubbed env.
func TestStreamRunsReadOnlyCLI(t *testing.T) {
	t.Setenv("PANDA_CURSOR_BIN", "fake-agent")
	t.Setenv("SOME_API_KEY", "secret-value")
	got := fakeRun(t, "  the answer \n", nil)
	a := newTestAdapter(t, "")
	stream, err := a.Stream(context.Background(), core.ChatRequest{
		Model:    "grok-4.7-medium-fast",
		System:   "be brief",
		Messages: []core.Message{{Role: core.RoleUser, Content: []core.ContentBlock{{Kind: core.BlockText, Text: "hi"}}}},
		Tools:    []core.ToolSpec{{Name: "bash"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	text, stop := collect(t, stream)
	if text != "the answer" || stop != "end_turn" {
		t.Errorf("reply = %q stop %q", text, stop)
	}
	if got.bin != "fake-agent" {
		t.Errorf("bin = %q", got.bin)
	}
	want := []string{"-p", "--mode", "ask", "--trust", "--output-format", "text", "--model", "grok-4.7-medium-fast"}
	if len(got.args) != len(want)+1 || !slices.Equal(got.args[:len(want)], want) {
		t.Fatalf("args = %q", got.args)
	}
	prompt := got.args[len(want)]
	if !strings.Contains(prompt, "be brief") || !strings.Contains(prompt, "[user]\nhi") || strings.HasPrefix(prompt, "-") {
		t.Errorf("prompt = %q", prompt)
	}
	if got.cliJSON != denyAll {
		t.Errorf(".cursor/cli.json = %q", got.cliJSON)
	}
	for _, kv := range got.env {
		if strings.HasPrefix(kv, "SOME_API_KEY=") {
			t.Error("secret env reached the CLI")
		}
	}
	if _, err := os.Stat(got.dir); !os.IsNotExist(err) {
		t.Errorf("temp workspace %s was not removed", got.dir)
	}
}

func TestStreamDefaultModel(t *testing.T) {
	got := fakeRun(t, "ok", nil)
	if _, err := newTestAdapter(t, "").Stream(context.Background(), core.ChatRequest{}); err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(got.args, "--model"); i < 0 || got.args[i+1] != DefaultModel {
		t.Errorf("args = %q", got.args)
	}
}

func TestStreamErrors(t *testing.T) {
	exitErr := func(stderr string) error {
		return &exec.ExitError{Stderr: []byte(stderr)}
	}
	cases := []struct {
		name, model string
		err         error
		out         string
		class       string
	}{
		{"flag model", "-rf", nil, "ok", "client"},
		{"empty reply", "m", nil, "  \n", "server"},
		{"not installed", "m", exec.ErrNotFound, "", core.ErrorClassNotFound},
		{"login", "m", exitErr("Error: not logged in, run agent login"), "", "auth"},
		{"usage limit", "m", exitErr("You hit your usage limit"), "", "rate_limit"},
		{"crash", "m", exitErr("panic"), "", "server"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fakeRun(t, c.out, c.err)
			_, err := newTestAdapter(t, "").Stream(context.Background(), core.ChatRequest{Model: c.model})
			var pe *core.ProviderError
			if !errors.As(err, &pe) || pe.Class != c.class {
				t.Fatalf("err = %v, want class %q", err, c.class)
			}
		})
	}
}

// The run's own timeout is a server error (the chain moves on); a cancel by
// the caller is returned as is (no fallback).
func TestStreamTimeoutAndCancel(t *testing.T) {
	old := run
	t.Cleanup(func() { run = old })
	run = func(ctx context.Context, _ string, _ []string, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	_, err := newTestAdapter(t, "10ms").Stream(context.Background(), core.ChatRequest{})
	var pe *core.ProviderError
	if !errors.As(err, &pe) || pe.Class != "server" {
		t.Fatalf("timeout err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	if _, err := newTestAdapter(t, "1m").Stream(ctx, core.ChatRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v", err)
	}
}

func TestBadTimeout(t *testing.T) {
	for _, v := range []string{"soon", "-1s"} {
		if _, err := New("cursor", v); err == nil {
			t.Errorf("timeout %q accepted", v)
		}
	}
}

func TestPromptRendersBlocks(t *testing.T) {
	p := Prompt(core.ChatRequest{Messages: []core.Message{
		{Role: core.RoleAssistant, Content: []core.ContentBlock{
			{Kind: core.BlockThinking, Text: "hidden"},
			{Kind: core.BlockToolUse, Name: "read_file", Input: []byte(`{"path":"a.go"}`)},
		}},
		{Role: core.RoleUser, Content: []core.ContentBlock{
			{Kind: core.BlockToolResult, Output: "package a"},
			{Kind: core.BlockImage},
		}},
	}}, 1<<20)
	for _, want := range []string{`[tool call read_file] {"path":"a.go"}`, "[tool result] package a", "[image omitted]"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "hidden") || strings.Contains(p, "<system>\n") {
		t.Errorf("prompt has thinking or an empty system block:\n%s", p)
	}
}

// A long prompt keeps the system prompt and the newest message, stays within
// max, and is cut on rune boundaries.
func TestPromptCut(t *testing.T) {
	msg := func(text string) core.Message {
		return core.Message{Role: core.RoleUser, Content: []core.ContentBlock{{Kind: core.BlockText, Text: text}}}
	}
	req := core.ChatRequest{System: "SYSTEM RULES", Messages: []core.Message{
		msg("OLDEST " + strings.Repeat("é", 4000)), msg("NEWEST question"),
	}}
	const max = 3000
	p := Prompt(req, max)
	if len(p) > max || !utf8.ValidString(p) {
		t.Fatalf("len %d (max %d), valid UTF-8 %v", len(p), max, utf8.ValidString(p))
	}
	for _, want := range []string{"SYSTEM RULES", cutMarker, "NEWEST question", "</transcript>"} {
		if !strings.Contains(p, want) {
			t.Errorf("cut prompt lacks %q", want)
		}
	}
	if strings.Contains(p, "OLDEST") {
		t.Error("the oldest message was not cut")
	}

	// A huge system prompt is cut from its end, leaving the transcript half.
	req.System = "RULES " + strings.Repeat("s", 10000)
	p = Prompt(req, max)
	if len(p) > max || !strings.Contains(p, "RULES ") || !strings.Contains(p, "NEWEST question") || !strings.Contains(p, "</system>") {
		t.Errorf("huge-system prompt: len %d\n%.300s", len(p), p)
	}
}
