// Non-HTTP console tests: the provider view, the session store and the
// constructor contract. The JSON API is covered in api_test.go; the dashboard
// window lives in internal/service/traffic_test.go and the embedded bundle in
// webui.

package console

import (
	"testing"
	"time"

	"github.com/ratsdev/llm-proxy/internal/core"
)

func TestNewRequiresServices(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("New accepted a nil Services")
		}
	}()
	New(Options{})
}

// Provider view.

// A model can bind the same provider twice with different upstream names. The
// provider view must still list that model once.
func TestProviderModelsDeduplicatesRepeatedBindings(t *testing.T) {
	t.Parallel()

	model := &core.Model{ID: "alias", Providers: []core.ModelProvider{
		{ProviderID: "p", UpstreamModel: "up-a"},
		{ProviderID: "p", UpstreamModel: "up-b"},
	}}
	cfg := &core.Config{
		Providers: map[string]*core.Provider{"p": {ID: "p"}},
		Models:    map[string]*core.Model{"alias": model},
	}
	grouped := providerModels(cfg)
	if ids := grouped["p"]; len(ids) != 1 || ids[0].ID != "alias" {
		t.Fatalf("provider models = %v", ids)
	}
}

// Sessions.

func TestUISessionExpiry(t *testing.T) {
	t.Parallel()

	store := newState()
	now := time.Now()
	token, expires, err := store.createSession("alice", now)
	if err != nil {
		t.Fatalf("createSession() error = %v", err)
	}
	if _, ok := store.lookupSession(token, now.Add(time.Minute)); !ok {
		t.Fatal("session missing before expiry")
	}
	if _, ok := store.lookupSession(token, expires.Add(time.Second)); ok {
		t.Fatal("session still valid after expiry")
	}
	if _, ok := store.lookupSession(token, now); ok {
		t.Fatal("expired session was not pruned")
	}
}
