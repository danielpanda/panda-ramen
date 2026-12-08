// Package guard is panda-ramen's 3-layer permission funnel. It runs inside
// tools/permission's Engine:
//
//   - Layer 1 (Block): a deterministic denylist. It runs before every other
//     rule and nothing overrides it, not even the trust policy.
//   - Layer 2 (Decide): a deterministic allowlist of read-only and test
//     commands, and subagent delegation (task, task_continue); it answers
//     instead of asking the owner. No model is called.
//   - Layer 3 (Decide): a grey-area call goes to the Judge (Grok via
//     cursor-agent) with the owner's task. A judge error leaves the call to the
//     owner, as before.
package guard

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/danielpanda/panda-ramen/core"
	"github.com/danielpanda/panda-ramen/internal/pattern"
)

// Decision is the funnel's answer for one call. Layer 0 means no answer: the
// engine goes on as upstream panda does.
type Decision struct {
	Layer  int
	Allow  bool
	Reason string
}

// Request is the grey-area call the Judge decides.
type Request struct {
	Tool      string
	Input     string
	Workspace string
	Task      string
}

// Judge decides a grey-area call. reason tells the agent what to do instead
// when allow is false.
type Judge func(ctx context.Context, r Request) (allow bool, reason string, err error)

// Funnel holds the layer-3 judge. A nil *Funnel answers nothing, so the
// engine keeps upstream behavior.
type Funnel struct {
	Judge Judge
}

// New returns the funnel with the cursor-agent judge (nil when PANDA_JUDGE=off).
func New() *Funnel { return &Funnel{Judge: CursorJudge()} }

// fileTools take a "path" input that layer 1 keeps inside the workspace.
var fileTools = map[string]bool{"read_file": true, "write_file": true, "edit_file": true, "glob": true, "grep": true}

// readRootTools may also use $PANDA_READ_ROOTS. grep is not one: it reads every
// file under its path, credential files included.
var readRootTools = map[string]bool{"read_file": true, "glob": true}

// delegateTools hand work to a subagent. Layer 2 runs them without asking:
// the subagent runner refuses agents outside the caller's subagents list, and
// every call the child makes comes back through this funnel.
var delegateTools = map[string]bool{"task": true, "task_continue": true}

// judgedTools are the tools layer 3 decides; any other tool still asks the owner.
var judgedTools = map[string]bool{"bash": true, "write_file": true, "edit_file": true}

// safeCommands is the layer-2 allowlist: command -> allowed subcommands
// (nil means the command itself, with any arguments).
var safeCommands = map[string]map[string]bool{
	"git": {"status": true, "diff": true, "log": true},
	"go":  {"test": true, "vet": true},
	"bun": {"test": true}, "npm": {"test": true}, "pnpm": {"test": true},
	"ls": nil, "rg": nil, "grep": nil,
}

// unsafeFlags make an allowlisted command write a file or run another program.
var unsafeFlags = []string{"--output", "--pre", "--exec", "-exec", "-toolexec", "-vettool", "--ext-diff", "--textconv", "-O", "--open-files-in-pager"}

// Block is layer 1. home is the owner's home directory.
func (f *Funnel) Block(tool string, input json.RawMessage, workspace, home string) Decision {
	if f == nil {
		return Decision{}
	}
	reason := blockReason(tool, input, slashRoot(workspace), home)
	if reason == "" {
		return Decision{}
	}
	d := Decision{Layer: 1, Reason: "panda guard: " + reason}
	slog.Info("panda guard", "layer", 1, "tool", tool, "reason", reason)
	return d
}

// Decide is layers 2 and 3, for a call the engine would otherwise ask the
// owner about. It applies layer 1 first, so it is safe on its own.
func (f *Funnel) Decide(ctx context.Context, tool string, input json.RawMessage, workspace, home string, events []core.SessionEvent) Decision {
	if f == nil {
		return Decision{}
	}
	if d := f.Block(tool, input, workspace, home); d.Layer != 0 {
		return d
	}
	if delegateTools[tool] || (tool == "bash" && safeCommand(field(input, "command"))) {
		return Decision{Layer: 2, Allow: true}
	}
	if !judgedTools[tool] || f.Judge == nil {
		return Decision{}
	}
	allow, reason, err := f.Judge(ctx, Request{Tool: tool, Input: truncate(string(input), 4000), Workspace: workspace, Task: Task(events)})
	if err != nil {
		slog.Warn("panda guard: judge failed; asking the owner", "tool", tool, "err", err)
		return Decision{}
	}
	slog.Info("panda guard", "layer", 3, "tool", tool, "allow", allow, "reason", reason)
	if allow {
		return Decision{Layer: 3, Allow: true, Reason: reason}
	}
	return Decision{Layer: 3, Reason: "panda judge rejected the call: " + reason}
}

func blockReason(tool string, input json.RawMessage, workspace, home string) string {
	if tool == "bash" {
		return blockCommand(field(input, "command"), workspace, home, 0, nil)
	}
	if !fileTools[tool] {
		return ""
	}
	if p := field(input, "path"); p != "" {
		return Confine(p, workspace, home, readRootTools[tool])
	}
	return ""
}

// safeCommand reports whether every simple command of a bash call is on the
// layer-2 allowlist.
func safeCommand(command string) bool {
	segments, analyzable := pattern.SplitCommand(command)
	if !analyzable || len(segments) == 0 || strings.ContainsAny(command, "$`") {
		return false
	}
	for _, segment := range segments {
		var f []string
		for _, w := range words(segment) {
			if !devRedirect(w) {
				f = append(f, w)
			}
		}
		if len(f) == 0 {
			return false
		}
		subs, ok := safeCommands[f[0]]
		if !ok || (subs != nil && (len(f) < 2 || !subs[f[1]])) || (f[0] == "grep" && grepRecursive(f[1:])) {
			return false
		}
		for _, w := range f[1:] {
			for _, flag := range unsafeFlags {
				if w == flag || strings.HasPrefix(w, flag+"=") || (strings.HasPrefix(flag, "--") && strings.HasPrefix(w, flag)) {
					return false
				}
			}
		}
	}
	return true
}

// devRedirect reports whether w is a redirect the splitter allows as
// analyzable: to /dev/null or to another file descriptor (2>&1).
func devRedirect(w string) bool {
	i := strings.IndexAny(w, "<>")
	if i < 0 || strings.Trim(w[:i], "0123456789&") != "" {
		return false
	}
	target := strings.TrimLeft(w[i:], "<>&")
	return target == "/dev/null" || strings.Trim(target, "0123456789-") == ""
}

// Task returns the owner's latest message in the session, for the judge.
func Task(events []core.SessionEvent) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != core.KindUserMessage {
			continue
		}
		var msg core.UserMessage
		if json.Unmarshal(events[i].Payload, &msg) != nil || msg.Runtime {
			continue
		}
		var parts []string
		for _, b := range msg.Content {
			if b.Kind == core.BlockText {
				parts = append(parts, b.Text)
			}
		}
		if text := strings.TrimSpace(strings.Join(parts, "\n")); text != "" {
			return truncate(text, 2000)
		}
	}
	return ""
}

func field(input json.RawMessage, name string) string {
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	s, _ := m[name].(string)
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
