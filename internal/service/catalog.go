package service

import (
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/store"
)

// Catalog wraps provider and model CRUD. Every successful write reloads the
// live configuration; a reload failure is reported as ErrReload while the
// stored value remains saved.
type Catalog struct {
	store  *store.Store
	reload Reloader
}

// GetProvider returns one provider for the administrator edit form.
func (c *Catalog) GetProvider(id string) (core.ProviderInput, error) {
	return c.store.GetProvider(id)
}

// SaveProvider validates and stores a provider, then activates the snapshot.
func (c *Catalog) SaveProvider(input core.ProviderInput) (core.ProviderInput, error) {
	saved, err := c.store.SaveProvider(input)
	if err != nil {
		return core.ProviderInput{}, err
	}
	return saved, reloadAfterWrite(c.reload)
}

// DeleteProvider removes an unused provider, then activates the snapshot.
func (c *Catalog) DeleteProvider(id string) error {
	if err := c.store.DeleteProvider(id); err != nil {
		return err
	}
	return reloadAfterWrite(c.reload)
}

// GetModel returns one model with its provider bindings.
func (c *Catalog) GetModel(id string) (core.ModelInput, error) {
	return c.store.GetModel(id)
}

// SaveModel validates and stores a model and its bindings, then activates the
// snapshot.
func (c *Catalog) SaveModel(input core.ModelInput) (core.ModelInput, error) {
	saved, err := c.store.SaveModel(input)
	if err != nil {
		return core.ModelInput{}, err
	}
	return saved, reloadAfterWrite(c.reload)
}

// DeleteModel removes a model and its bindings, then activates the snapshot.
func (c *Catalog) DeleteModel(id string) error {
	if err := c.store.DeleteModel(id); err != nil {
		return err
	}
	return reloadAfterWrite(c.reload)
}
