// Package service holds the application services between the HTTP surface and
// the SQLite store. Handlers never talk to the database directly, and the
// in-memory traffic window is shared by the proxy (writer) and the console
// (reader) without either importing the other.
package service

import (
	"errors"
	"fmt"

	"github.com/ratsdev/llm-proxy/internal/store"
)

// Reloader rebuilds the live configuration after an administrative write.
type Reloader func() error

// ErrReload reports that a write was stored but the live configuration could
// not be rebuilt. Handlers map it to the console's reload_failed error instead
// of pretending the write failed.
var ErrReload = errors.New("the gateway could not activate the new settings")

// Services bundles the three application services so a handler takes one
// dependency instead of three.
type Services struct {
	Catalog  *Catalog
	Accounts *Accounts
	Traffic  *Traffic
}

// New builds the service bundle around a store.
func New(st *store.Store, reload Reloader, trafficCapacity int) *Services {
	if trafficCapacity <= 0 {
		trafficCapacity = DefaultCapacity
	}
	return &Services{
		Catalog:  &Catalog{store: st, reload: reload},
		Accounts: &Accounts{store: st, reload: reload},
		Traffic:  NewTraffic(trafficCapacity),
	}
}

func reloadAfterWrite(reload Reloader) error {
	if reload == nil {
		return nil
	}
	if err := reload(); err != nil {
		return fmt.Errorf("%w: %w", ErrReload, err)
	}
	return nil
}
