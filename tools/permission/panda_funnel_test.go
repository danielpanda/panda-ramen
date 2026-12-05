package permission

import (
	"context"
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
