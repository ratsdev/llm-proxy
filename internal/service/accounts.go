package service

import (
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/store"
)

// Accounts wraps console accounts, API keys and registration settings. Writes
// reload the live configuration so a new account or key takes effect at once.
type Accounts struct {
	store  *store.Store
	reload Reloader
}

// ListUsers returns every account with its API-key count.
func (a *Accounts) ListUsers() ([]core.UserInput, error) {
	return a.store.ListUsers()
}

// GetUser returns one account.
func (a *Accounts) GetUser(id string) (core.UserInput, error) {
	return a.store.GetUser(id)
}

// SaveUser validates and stores an account, then activates the snapshot.
func (a *Accounts) SaveUser(input core.UserInput) (core.UserInput, error) {
	saved, err := a.store.SaveUser(input)
	if err != nil {
		return core.UserInput{}, err
	}
	return saved, reloadAfterWrite(a.reload)
}

// DeleteUser removes a member account, then activates the snapshot.
func (a *Accounts) DeleteUser(id string) error {
	if err := a.store.DeleteUser(id); err != nil {
		return err
	}
	return reloadAfterWrite(a.reload)
}

// RegisterAdmin creates the first administrator account.
func (a *Accounts) RegisterAdmin(input core.UserInput) (core.UserInput, error) {
	saved, err := a.store.RegisterAdmin(input)
	if err != nil {
		return core.UserInput{}, err
	}
	return saved, reloadAfterWrite(a.reload)
}

// RegisterUser creates a self-service member account with the given allow-list.
func (a *Accounts) RegisterUser(input core.UserInput, allowedModels []string) (core.UserInput, error) {
	saved, err := a.store.RegisterUser(input, allowedModels)
	if err != nil {
		return core.UserInput{}, err
	}
	return saved, reloadAfterWrite(a.reload)
}

// RegistrationSettings returns the stored registration policy.
func (a *Accounts) RegistrationSettings() (core.RegistrationSettings, error) {
	return a.store.RegistrationSettings()
}

// SaveRegistrationSettings stores the registration policy and activates it.
func (a *Accounts) SaveRegistrationSettings(input core.RegistrationSettings) (core.RegistrationSettings, error) {
	saved, err := a.store.SaveRegistrationSettings(input)
	if err != nil {
		return core.RegistrationSettings{}, err
	}
	return saved, reloadAfterWrite(a.reload)
}

// SetPassword replaces an account's password verifier and activates the
// snapshot.
func (a *Accounts) SetPassword(userID, password string) error {
	if err := a.store.SetPassword(userID, password); err != nil {
		return err
	}
	return reloadAfterWrite(a.reload)
}

// ListAPIKeys returns one account's keys, newest first.
func (a *Accounts) ListAPIKeys(userID string) ([]core.APIKeyInput, error) {
	return a.store.ListAPIKeys(userID)
}

// CreateAPIKey issues a new gateway credential for one account.
func (a *Accounts) CreateAPIKey(userID, name string) (core.APIKeyInput, error) {
	key, err := a.store.CreateAPIKey(userID, name)
	if err != nil {
		return core.APIKeyInput{}, err
	}
	return key, reloadAfterWrite(a.reload)
}

// SetAPIKeyDisabled suspends or restores one of the account's keys.
func (a *Accounts) SetAPIKeyDisabled(userID, keyID string, disabled bool) error {
	if err := a.store.SetAPIKeyDisabled(userID, keyID, disabled); err != nil {
		return err
	}
	return reloadAfterWrite(a.reload)
}

// DeleteAPIKey removes one of the account's keys.
func (a *Accounts) DeleteAPIKey(userID, keyID string) error {
	if err := a.store.DeleteAPIKey(userID, keyID); err != nil {
		return err
	}
	return reloadAfterWrite(a.reload)
}
