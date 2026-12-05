package glm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	_ "github.com/ridhomujizat/lana-harness" // registers the modules config.Check validates
	"github.com/ridhomujizat/lana-harness/config"
	"github.com/ridhomujizat/lana-harness/core"
	"github.com/ridhomujizat/lana-harness/providers/openai"
)

const examplePath = "../../../configs/panda.example.toml"

// minMaxTokens is the smallest output budget at which GLM's reasoning still
// leaves room for the answer (live test, glm-5.3-flash).
const minMaxTokens = 8192

// The default panda profile is valid: Claude Opus 5.5 at high effort is the
// brain, GLM 5.3 Flash (then GLM 5.3) the executor, Grok through the Cursor
// CLI the read-only reviewer; calls go through the funnel (ask), and no other
// executor is enabled.
func TestExampleProfile(t *testing.T) {
	data, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GLM_API_KEY", "test-key")
	res, err := config.Check(context.Background(), t.TempDir(), data)
	if err != nil {
		t.Fatalf("config check: %v", err)
	}
	cfg := res.Config
	glm := cfg.Providers["glm"]
	if glm.Kind != "openai_compat" || glm.APIKeyEnv != "GLM_API_KEY" || !strings.HasPrefix(glm.BaseURL, "https://") {
		t.Errorf("glm provider = %+v", glm)
	}
	if got := cfg.Combos["panda"].Models; !slices.Equal(got, []string{"glm/glm-5.3-flash", "glm/glm-5.3"}) {
		t.Errorf("panda combo = %v", got)
	}
	brain := cfg.Agents["default"]
	if brain.Model != "claude-code/claude-opus-5-5" || brain.ReasoningEffort != "high" || brain.Permission != string(core.PolicyAsk) ||
		!slices.Equal(brain.Subagents, []string{"glm", "grok"}) {
		t.Errorf("default agent = model %q effort %q permission %q subagents %v",
			brain.Model, brain.ReasoningEffort, brain.Permission, brain.Subagents)
	}
	executor := cfg.Agents["glm"]
	if executor.Model != "panda" || executor.Permission != string(core.PolicyAsk) {
		t.Errorf("glm agent = model %q permission %q", executor.Model, executor.Permission)
	}
	// glm-5.3-flash reasons before it answers; a small budget leaves the text empty.
	if executor.MaxTokens < minMaxTokens {
		t.Errorf("glm agent max_tokens = %d, want >= %d", executor.MaxTokens, minMaxTokens)
	}
	if p := cfg.Providers["cursor"]; p.Kind != "cursor_cli" {
		t.Errorf("cursor provider kind = %q", p.Kind)
	}
	if reviewer := cfg.Agents["grok"]; reviewer.Model != "cursor/grok-4.7-medium-fast" || len(reviewer.Tools) != 0 || reviewer.Toolset != core.ToolsetCustom {
		t.Errorf("grok agent = model %q toolset %q tools %v", reviewer.Model, reviewer.Toolset, reviewer.Tools)
	}
	for name, p := range cfg.Providers {
		if p.Disabled {
			continue
		}
		if p.Kind == "deepseek" || p.Kind == "commandcode" || p.Kind == core.AntigravityKind || name == core.AntigravityKind {
			t.Errorf("provider %s (kind %q) is enabled", name, p.Kind)
		}
	}
}

type secrets map[string]string

func (s secrets) Lookup(name string) (core.Secret, bool) {
	v, ok := s[name]
	return core.NewSecret(v), ok
}

func TestMaxTokensFloor(t *testing.T) {
	for model, want := range map[string]int{
		"glm-5.3-flash": Floor, "glm-5.3": Floor, "GLM-4.6": Floor, "z-ai/glm-4.6": Floor,
		"gpt-5-mini": 0, "deepseek/deepseek-v4-flash": 0, "": 0, "myglm-1": 0,
	} {
		if got := MaxTokensFloor("glm", model); got != want {
			t.Errorf("MaxTokensFloor(%q) = %d, want %d", model, got, want)
		}
	}
}

// With panda's hook set, the adapter raises a small GLM budget (a session
// title asks for 48) to Floor and leaves other models alone.
func TestFloorRaisesSmallGLMBudget(t *testing.T) {
	old := openai.MaxTokensFloor
	openai.MaxTokensFloor = MaxTokensFloor
	t.Cleanup(func() { openai.MaxTokensFloor = old })
	for model, want := range map[string]int{"glm-5.3-flash": Floor, "gpt-5-mini": 48} {
		got := sentMaxTokens(t, model, 48)
		if got == nil || *got != want {
			t.Errorf("%s: max_tokens sent = %v, want %d", model, got, want)
		}
	}
}

// sentMaxTokens streams one request with maxTokens through an openai_compat
// adapter and returns the max_tokens the server received.
func sentMaxTokens(t *testing.T, model string, maxTokens int) *int {
	t.Helper()
	var got *int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MaxTokens *int `json:"max_tokens"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = body.MaxTokens
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"id":"1","choices":[{"index":0,"delta":{"content":"t"},"finish_reason":"stop"}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	adapter, err := openai.NewAdapter("glm", openai.Config{Kind: "openai_compat", BaseURL: srv.URL, APIKeyEnv: "GLM_API_KEY"},
		secrets{"GLM_API_KEY": "k"})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := adapter.Stream(context.Background(), core.ChatRequest{Model: model, MaxTokens: maxTokens,
		Messages: []core.Message{{Role: core.RoleUser, Content: []core.ContentBlock{{Kind: core.BlockText, Text: "hi"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range stream {
		if err != nil {
			t.Fatal(err)
		}
	}
	return got
}

// The GLM provider speaks the OpenAI chat-completions wire to GLM_BASE_URL with
// GLM_API_KEY as the bearer token.
func TestGLMChatCompletion(t *testing.T) {
	var gotPath, gotAuth, gotModel string
	var gotMaxTokens *int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		var body struct {
			Model     string `json:"model"`
			MaxTokens *int   `json:"max_tokens"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, gotMaxTokens = body.Model, body.MaxTokens
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"id":"1","model":"glm-5.3-flash","choices":[{"index":0,"delta":{"role":"assistant","content":"hello from glm"}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"id":"1","model":"glm-5.3-flash","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":3}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	adapter, err := openai.NewAdapter("glm", openai.Config{
		Kind: "openai_compat", BaseURL: srv.URL + "/api/coding/paas/v4", APIKeyEnv: "GLM_API_KEY",
	}, secrets{"GLM_API_KEY": "glm-test-key"})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := adapter.Stream(context.Background(), core.ChatRequest{
		Model:     "glm-5.3-flash",
		Messages:  []core.Message{{Role: core.RoleUser, Content: []core.ContentBlock{{Kind: core.BlockText, Text: "hi"}}}},
		MaxTokens: minMaxTokens,
	})
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for ev, err := range stream {
		if err != nil {
			t.Fatal(err)
		}
		text.WriteString(ev.Text)
	}
	if gotPath != "/api/coding/paas/v4/chat/completions" || gotAuth != "Bearer glm-test-key" || gotModel != "glm-5.3-flash" {
		t.Errorf("request: path %q auth %q model %q", gotPath, gotAuth, gotModel)
	}
	if !strings.Contains(text.String(), "hello from glm") {
		t.Errorf("stream text = %q", text.String())
	}
	// openai_compat sends the agent's max_tokens as is (not max_completion_tokens).
	if gotMaxTokens == nil || *gotMaxTokens != minMaxTokens {
		t.Errorf("max_tokens sent = %v, want %d", gotMaxTokens, minMaxTokens)
	}
}
