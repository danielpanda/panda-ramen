package cursorcli

import (
	"slices"
	"testing"

	pcursor "github.com/danielpanda/panda-ramen/internal/panda/cursorcli"
	"github.com/danielpanda/panda-ramen/router"
)

func TestKindRegistered(t *testing.T) {
	if !slices.Contains(router.Kinds(), pcursor.Kind) {
		t.Fatalf("router.Kinds() = %v, want %q", router.Kinds(), pcursor.Kind)
	}
}
