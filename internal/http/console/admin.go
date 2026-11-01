package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/service"
	"github.com/ratsdev/llm-proxy/internal/util"
)

const maxAdminBody = 1 << 20

// requireUIUser requires a signed-in account.
func (h *Handler) requireUIUser(w http.ResponseWriter, r *http.Request) (*core.User, bool) {
	user, _, ok := h.requireUser(w, r)
	return user, ok
}

// requireUIAdmin additionally requires administrator privileges.
func (h *Handler) requireUIAdmin(w http.ResponseWriter, r *http.Request) (*core.User, bool) {
	user, ok := h.requireUIUser(w, r)
	if !ok {
		return nil, false
	}
	if !user.IsAdmin {
		writeError(w, http.StatusForbidden, "Administrator access is required.", "forbidden")
		return nil, false
	}
	return user, true
}

func readUIObject(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	return readObjectLimited(w, r, maxAdminBody)
}

// readObjectLimited decodes a console JSON body. Callers choose the limit so
// sign-in and registration stay small without loosening administrative writes.
func readObjectLimited(w http.ResponseWriter, r *http.Request, limit int64) (map[string]any, bool) {
	object, err := util.ReadJSONObject(w, r, limit)
	switch {
	case err == nil:
		return object, true
	case errors.Is(err, util.ErrBodyTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "Request body is too large.", "invalid_body")
	case errors.Is(err, util.ErrBodyUnreadable):
		writeError(w, http.StatusBadRequest, "Could not read the request body.", "invalid_body")
	default:
		writeError(w, http.StatusBadRequest, "Request body must be a JSON object.", "invalid_json")
	}
	return nil, false
}

func decodeUI[T any](w http.ResponseWriter, object map[string]any) (T, bool) {
	var target T
	encoded, err := util.Marshal(object)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Request body could not be encoded.", "invalid_body")
		return target, false
	}
	if err := json.Unmarshal(encoded, &target); err != nil {
		writeError(w, http.StatusBadRequest, "Request body has the wrong shape.", "invalid_body")
		return target, false
	}
	return target, true
}

func (h *Handler) writeSaved(w http.ResponseWriter, message string, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	payload["ok"] = true
	if message != "" {
		payload["message"] = message
	}
	writeJSON(w, http.StatusOK, payload)
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrReload) {
		writeError(w, http.StatusInternalServerError,
			"The configuration was saved, but "+err.Error(), "reload_failed")
		return
	}
	if errors.Is(err, core.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Not found.", "not_found")
		return
	}
	writeError(w, http.StatusBadRequest, err.Error(), "invalid_configuration")
}

// writeRegistrationError maps account-registration failures onto the statuses
// the sign-in screen distinguishes. Registration never confirms whether a
// username exists: a taken name returns the same generic conflict as any other
// rejected attempt, so the public form cannot be used to enumerate accounts.
// The remaining failures come from the store or the entropy source, so they are
// internal errors rather than bad input.
func writeRegistrationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrAdminExists):
		writeError(w, http.StatusConflict, "The console is already set up. Sign in instead.", "registration_closed")
	case errors.Is(err, core.ErrUserIDTaken):
		writeError(w, http.StatusConflict,
			"The account could not be created. Sign in if you already have an account.", "registration_failed")
	default:
		slog.Error("console registration failed", "error", err)
		writeError(w, http.StatusInternalServerError, "The account could not be created.", "internal_error")
	}
}

// ---------------------------------------------------------------- providers

// redactProviderKey keeps the stored upstream credential out of console
// responses. The edit form treats a blank key as "keep the stored value".
func redactProviderKey(input core.ProviderInput) core.ProviderInput {
	input.APIKey = ""
	return input
}

func (h *Handler) handleGetProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	input, err := h.services.Catalog.GetProvider(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": redactProviderKey(input)})
}

func (h *Handler) handleSaveProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	input, ok := decodeUI[core.ProviderInput](w, object)
	if !ok {
		return
	}
	if id := r.PathValue("id"); id != "" {
		input.ID = id
	}
	saved, err := h.services.Catalog.SaveProvider(input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "Provider saved.", map[string]any{"provider": redactProviderKey(saved)})
}

func (h *Handler) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	if err := h.services.Catalog.DeleteProvider(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "Provider deleted.", nil)
}

// ------------------------------------------------------------------- models

func (h *Handler) handleGetModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	input, err := h.services.Catalog.GetModel(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": input})
}

func (h *Handler) handleSaveModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	input, ok := decodeUI[core.ModelInput](w, object)
	if !ok {
		return
	}
	if id := r.PathValue("id"); id != "" {
		input.ID = id
	}
	saved, err := h.services.Catalog.SaveModel(input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "Model saved.", map[string]any{"model": saved})
}

func (h *Handler) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	if err := h.services.Catalog.DeleteModel(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "Model deleted.", nil)
}

// -------------------------------------------------------------------- users

func (h *Handler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	users, err := h.services.Accounts.ListUsers()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) handleGetUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	user, err := h.services.Accounts.GetUser(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) handleSaveUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	input, ok := decodeUI[core.UserInput](w, object)
	if !ok {
		return
	}
	if id := r.PathValue("id"); id != "" {
		input.ID = id
	}
	saved, err := h.services.Accounts.SaveUser(input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "User saved.", map[string]any{"user": saved})
}

func (h *Handler) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	if err := h.services.Accounts.DeleteUser(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "User deleted.", nil)
}

// ---------------------------------------------------------------- settings

func (h *Handler) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	settings, err := h.services.Accounts.RegistrationSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (h *Handler) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	input, ok := decodeUI[core.RegistrationSettings](w, object)
	if !ok {
		return
	}
	saved, err := h.services.Accounts.SaveRegistrationSettings(input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "Registration settings saved.", map[string]any{"settings": saved})
}

// ----------------------------------------------------------------- password

func (h *Handler) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	current := util.StringValue(object["current_password"])
	next := util.StringValue(object["new_password"])
	if !core.VerifyPassword(user.PasswordHash, current) {
		writeError(w, http.StatusUnauthorized, "The current password isn't valid.", "invalid_password")
		return
	}
	if len(next) < core.MinPasswordLength {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("The new password must be at least %d characters.", core.MinPasswordLength), "weak_password")
		return
	}
	if err := h.services.Accounts.SetPassword(user.ID, next); err != nil {
		if errors.Is(err, service.ErrReload) {
			writeError(w, http.StatusInternalServerError,
				"The password was saved but the configuration could not be activated: "+err.Error(), "reload_failed")
			return
		}
		writeStoreError(w, err)
		return
	}
	// Every other session for this account must re-authenticate with the new
	// password. The current session is kept so the UI stays usable.
	h.ui.deleteOtherSessions(user.ID, h.currentSessionToken(r))
	h.writeSaved(w, "Password updated.", nil)
}

func (h *Handler) currentSessionToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// --------------------------------------------------------------- converters

func (h *Handler) handleConverters(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireUIAdmin(w, r); !ok {
		return
	}
	formats := make([]string, 0, len(convert.Formats()))
	for _, format := range convert.Formats() {
		formats = append(formats, string(format))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"formats":    formats,
		"converters": convert.Definitions(),
		"policy":     "Converters are configured per endpoint. Choose \"none\" to forward the client protocol unchanged; cross-protocol converters map requests, responses and SSE events.",
	})
}
