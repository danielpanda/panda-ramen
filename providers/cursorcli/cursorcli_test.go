package cursorcli

import (
	"slices"
	"testing"

	pcursor "github.com/ridhomujizat/lana-harness/internal/panda/cursorcli"
	"github.com/ridhomujizat/lana-harness/router"
)

func TestKindRegistered(t *testing.T) {
	if !slices.Contains(router.Kinds(), pcursor.Kind) {
		t.Fatalf("router.Kinds() = %v, want %q", router.Kinds(), pcursor.Kind)
	}
}
