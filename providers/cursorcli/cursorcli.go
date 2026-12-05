// Package cursorcli registers the panda-harness provider kind "cursor_cli"
// with the router. The provider itself is internal/panda/cursorcli; this
// package only adapts it, because only providers/* may import router
// (ADR 0019).
package cursorcli

import (
	"context"

	"github.com/ridhomujizat/lana-harness/core"
	pcursor "github.com/ridhomujizat/lana-harness/internal/panda/cursorcli"
	"github.com/ridhomujizat/lana-harness/router"
)

func init() {
	router.RegisterKind(pcursor.Kind, func(name string, cfg core.ProviderConfig, _ router.Deps) (router.Adapter, error) {
		p, err := pcursor.New(name, cfg.Timeout)
		if err != nil {
			return nil, err
		}
		return adapter{p}, nil
	})
}

type adapter struct{ *pcursor.Provider }

// ListModels is not offered: the Cursor CLI has no models endpoint.
func (adapter) ListModels(context.Context) ([]router.ModelInfo, error) {
	return nil, router.ErrNotSupported
}
