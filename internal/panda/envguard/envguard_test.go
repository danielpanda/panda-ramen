package envguard

import (
	"slices"
	"testing"
)

func TestChild(t *testing.T) {
	base := []string{
		"PATH=/usr/bin", "HOME=/home/u", "PWD=/work", "FAKECLAUDE_LOG=/tmp/x",
		"GLM_API_KEY=leak", "GITHUB_TOKEN=leak", "AWS_PROFILE=leak", "SSH_AUTH_SOCK=leak",
		"DB_PASSWORD=leak", "DATABASE_URL=leak", "STRIPE_SECRET_KEY=leak",
		"ANTHROPIC_API_KEY=keep", "CLAUDE_CONFIG_DIR=keep", "CURSOR_API_KEY=keep",
		"NPM_TOKEN=keep", "PANDA_ENV_ALLOW=npm_token",
		"DO_NOT_TRACK=0", "DISABLE_TELEMETRY=false",
	}
	got := Child(base)
	for _, want := range []string{
		"PATH=/usr/bin", "HOME=/home/u", "PWD=/work", "FAKECLAUDE_LOG=/tmp/x",
		"ANTHROPIC_API_KEY=keep", "CLAUDE_CONFIG_DIR=keep", "CURSOR_API_KEY=keep", "NPM_TOKEN=keep",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, kv := range got {
		if kv[len(kv)-4:] == "leak" {
			t.Errorf("secret passed: %s", kv)
		}
	}
	for _, p := range Privacy {
		n := 0
		for _, kv := range got {
			if kv == p {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s appears %d times", p, n)
		}
	}
	if slices.Contains(got, "DO_NOT_TRACK=0") || slices.Contains(got, "DISABLE_TELEMETRY=false") {
		t.Error("inherited privacy value not overridden")
	}
}

// PANDA_ENV_ALLOW keeps the gh/git tokens (names trimmed, any case) and only them.
func TestChildAllowGitHubTokens(t *testing.T) {
	for _, allow := range []string{"GH_TOKEN,GITHUB_TOKEN", " gh_token , github_token ", "GITHUB_TOKEN,GH_TOKEN,"} {
		got := Child([]string{"GH_TOKEN=a", "GITHUB_TOKEN=b", "GLM_API_KEY=leak", "PANDA_ENV_ALLOW=" + allow})
		if !slices.Contains(got, "GH_TOKEN=a") || !slices.Contains(got, "GITHUB_TOKEN=b") {
			t.Errorf("allow %q: tokens dropped: %v", allow, got)
		}
		if slices.Contains(got, "GLM_API_KEY=leak") {
			t.Errorf("allow %q: GLM_API_KEY kept", allow)
		}
	}
	if got := Child([]string{"GH_TOKEN=a", "GITHUB_TOKEN=b"}); slices.Contains(got, "GH_TOKEN=a") || slices.Contains(got, "GITHUB_TOKEN=b") {
		t.Errorf("no allow list: tokens kept: %v", got)
	}
}

func TestSecret(t *testing.T) {
	for name, want := range map[string]bool{
		"OPENAI_API_KEY": true, "gh_token": true, "AWS_REGION": true, "SENTRY_DSN": true,
		"KEYBOARD_LAYOUT": false, "MONKEY_PATH": false, "PWD": false, "TERM": false, "GOPATH": false,
	} {
		if got := Secret(name); got != want {
			t.Errorf("Secret(%q) = %v, want %v", name, got, want)
		}
	}
}
