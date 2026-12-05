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

// The default panda profile is valid, runs GLM 5.3 Flash with GLM 5.3 as the
// fallback, routes calls through the funnel (ask), and enables no other
// executor.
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
	agent := cfg.Agents["default"]
	if agent.Model != "panda" || agent.Permission != string(core.PolicyAsk) {
		t.Errorf("default agent = model %q permission %q", agent.Model, agent.Permission)
	}
	// glm-5.3-flash reasons before it answers; a small budget leaves the text empty.
	if agent.MaxTokens < minMaxTokens {
		t.Errorf("default agent max_tokens = %d, want >= %d", agent.MaxTokens, minMaxTokens)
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
