package permission

import (
	"context"
	"strings"
	"testing"

	"github.com/ridhomujizat/lana-harness/core"
	"github.com/ridhomujizat/lana-harness/internal/panda/guard"
)

// panda-harness: the funnel's wiring into Engine.Handle (docs/specs/panda-harness-v1.md).
func TestPandaFunnelWiring(t *testing.T) {
	judged := 0
	funnel := &guard.Funnel{Judge: func(context.Context, guard.Request) (bool, string, error) {
		judged++
		return false, "pin the version instead", nil
	}}
	cases := []struct {
		name      string
		policy    core.Policy
		command   string
		allowed   bool
		approvals int32
		judged    int
	}{
		{"L1 beats trust", core.PolicyTrust, "ls && rm -rf /", false, 0, 0},
		{"L1 beats an owner who would allow", core.PolicyAsk, "git push --force", false, 0, 0},
		{"L2 under ask skips the owner", core.PolicyAsk, "go test ./...", true, 0, 0},
		{"L3 under ask rejects for the owner", core.PolicyAsk, "npm install left-pad", false, 0, 1},
		{"trust still runs grey area unjudged", core.PolicyTrust, "npm install left-pad", true, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			judged = 0
			s := setup(t, core.AgentConfig{Permission: string(c.policy)}, false)
			approval := &fakeApproval{outcome: core.OutcomeAllowedOnce}
			engine := &Engine{Store: s.store, Config: s.config, Approval: approval, Funnel: funnel, Home: func() string { return t.TempDir() }}
			got, err := engine.Handle(context.Background(), callInput(s.session.ID, "bash", `{"command":"`+c.command+`"}`), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Allowed != c.allowed || approval.calls.Load() != c.approvals || judged != c.judged {
				t.Fatalf("allowed=%v approvals=%d judged=%d reason=%q", got.Allowed, approval.calls.Load(), judged, got.Reason)
			}
		})
	}
}

// Under ask with no approver (one-shot `run`), delegation runs; the child's
// secret reads are still refused by layer 1 before the owner is asked.
func TestPandaFunnelDelegation(t *testing.T) {
	funnel := &guard.Funnel{Judge: func(context.Context, guard.Request) (bool, string, error) {
		t.Error("judge called")
		return false, "", nil
	}}
	cases := []struct {
		name, tool, input string
		child, allowed    bool
	}{
		{"brain delegates", "task", `{"agent":"glm","prompt":"run ls"}`, false, true},
		{"brain continues", "task_continue", `{"session_id":"s1","prompt":"go on"}`, false, true},
		{"child lists files", "bash", `{"command":"ls"}`, true, true},
		{"child reads .env", "read_file", `{"path":".env"}`, true, false},
		{"child cats .env", "bash", `{"command":"cat .env"}`, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(t, core.AgentConfig{Permission: string(core.PolicyAsk)}, false)
			s.config.Agents["glm"] = core.AgentConfig{Permission: string(core.PolicyAsk)}
			sessionID, agent := s.session.ID, "coder"
			if c.child {
				sessionID, agent = newChildSession(t, s, "glm").ID, "glm"
			}
			in := callInputFor(sessionID, agent, c.tool, c.input)
			if c.tool == "task" || c.tool == "task_continue" || c.tool == "bash" {
				in.Call.Risk = core.RiskExec
			}
			approval := &fakeApproval{outcome: core.OutcomeUnavailable}
			engine := &Engine{Store: s.store, Config: s.config, Approval: approval, Funnel: funnel, Home: func() string { return t.TempDir() }}
			got, err := engine.Handle(context.Background(), in, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Allowed != c.allowed || approval.calls.Load() != 0 {
				t.Fatalf("allowed=%v approvals=%d reason=%q", got.Allowed, approval.calls.Load(), got.Reason)
			}
			if !c.allowed && !strings.Contains(got.Reason, "panda guard") {
				t.Fatalf("reason %q, want a layer-1 block", got.Reason)
			}
		})
	}
}
