// Package cursorcli is the router provider kind "cursor_cli": each model call
// is one read-only Cursor CLI run (agent -p --mode ask). It sends no tools and
// returns text only, so it is a target for reasoning, review, and fallback;
// GLM stays the tool-calling executor. The run gets an empty temp directory as
// its workspace and an envguard.Child env, so the CLI has no project files or
// host secrets to read.
//
// providers/cursorcli registers Provider as a router kind (only providers/*
// may import router, ADR 0019); cmd/lana imports that package.
package cursorcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ridhomujizat/lana-harness/core"
	"github.com/ridhomujizat/lana-harness/internal/panda/envguard"
	"github.com/ridhomujizat/lana-harness/internal/panda/guard"
	"github.com/ridhomujizat/lana-harness/internal/panda/proc"
)

// Kind is the providers.<name>.kind value.
const Kind = "cursor_cli"

// DefaultModel is used when a call names no model.
const DefaultModel = "grok-4.7-medium-fast"

// defaultTimeout bounds one run unless the provider sets timeout.
const defaultTimeout = 5 * time.Minute

// denyAll is written as the run's .cursor/cli.json. Defense in depth on top of
// --mode ask and the empty workspace: the CLI may use no shell, read, or write.
const denyAll = `{"permissions":{"allow":[],"deny":["Shell(*)","Read(**)","Read(/**)","Read(~/**)","Write(**)","Write(/**)","Write(~/**)"]}}`

// Provider is the cursor_cli provider (a core.Provider).
type Provider struct {
	timeout time.Duration
}

// New returns the provider named name; timeout is the provider's timeout
// value ("" means 5m).
func New(name, timeout string) (*Provider, error) {
	d := defaultTimeout
	if timeout != "" {
		var err error
		d, err = time.ParseDuration(timeout)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("timeout of provider '%s' is invalid", name)
		}
	}
	return &Provider{timeout: d}, nil
}

// run executes the CLI in dir and returns its stdout. Tests replace it.
var run = func(ctx context.Context, dir string, env []string, bin string, args ...string) ([]byte, error) {
	cmd := proc.Command(ctx, bin, args...)
	cmd.Dir, cmd.Env = dir, env
	return proc.Output(cmd)
}

// Stream runs the CLI once and returns its reply as one text delta.
func (a *Provider) Stream(ctx context.Context, req core.ChatRequest) (core.ChatStream, error) {
	model := req.Model
	if model == "" {
		model = DefaultModel
	}
	if strings.HasPrefix(model, "-") {
		return nil, &core.ProviderError{Class: "client", Message: fmt.Sprintf("invalid model %q", model)}
	}
	dir, err := os.MkdirTemp("", "panda-cursor-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.Mkdir(filepath.Join(dir, ".cursor"), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, ".cursor", "cli.json"), []byte(denyAll), 0o600); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	bin := guard.CursorBin()
	out, err := run(runCtx, dir, envguard.Child(os.Environ()), bin,
		"-p", "--mode", "ask", "--trust", "--output-format", "text", "--model", model, Prompt(req, proc.MaxArgBytes))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // the caller stopped: no fallback
		}
		return nil, classify(bin, runCtx, err)
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return nil, &core.ProviderError{Class: "server", Message: "cursor_cli: empty reply"}
	}
	return func(yield func(core.ChatEvent, error) bool) {
		if !yield(core.ChatEvent{Kind: core.ChatTextDelta, Text: text}, nil) {
			return
		}
		yield(core.ChatEvent{Kind: core.ChatStop, StopReason: "end_turn"}, nil)
	}, nil
}

// classify maps a failed run to a router error class, so the chain moves on:
// a missing binary is not_found, a login problem auth, a usage limit
// rate_limit, and anything else (a crash, the timeout) server.
func classify(bin string, runCtx context.Context, err error) error {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return &core.ProviderError{Class: core.ErrorClassNotFound, Message: "cursor_cli: " + bin + " is not installed"}
	}
	if runCtx.Err() != nil {
		return &core.ProviderError{Class: "server", Message: "cursor_cli: timed out"}
	}
	msg := err.Error()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		msg = strings.TrimSpace(string(exit.Stderr))
	}
	msg = keepHead(msg, 500)
	lower := strings.ToLower(msg)
	class := "server"
	switch {
	case strings.Contains(lower, "login") || strings.Contains(lower, "logged in") ||
		strings.Contains(lower, "unauthorized") || strings.Contains(lower, "api key"):
		class = "auth"
	case strings.Contains(lower, "rate limit") || strings.Contains(lower, "usage limit") ||
		strings.Contains(lower, "too many requests"):
		class = "rate_limit"
	}
	return &core.ProviderError{Class: class, Message: "cursor_cli: " + msg}
}
