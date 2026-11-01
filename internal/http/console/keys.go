package console

import (
	"net/http"

	"github.com/ratsdev/llm-proxy/internal/util"
)

func (h *Handler) handleListKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUIUser(w, r)
	if !ok {
		return
	}
	keys, err := h.services.Accounts.ListAPIKeys(user.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (h *Handler) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUIUser(w, r)
	if !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	key, err := h.services.Accounts.CreateAPIKey(user.ID, util.StringValue(object["name"]))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "API key created.", map[string]any{"key": key})
}

func (h *Handler) handleUpdateKey(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUIUser(w, r)
	if !ok {
		return
	}
	object, ok := readUIObject(w, r)
	if !ok {
		return
	}
	disabled, ok := object["disabled"].(bool)
	if !ok {
		writeError(w, http.StatusBadRequest, "The 'disabled' field must be a boolean.", "invalid_body")
		return
	}
	if err := h.services.Accounts.SetAPIKeyDisabled(user.ID, r.PathValue("id"), disabled); err != nil {
		writeStoreError(w, err)
		return
	}
	message := "API key enabled."
	if disabled {
		message = "API key disabled."
	}
	h.writeSaved(w, message, nil)
}

func (h *Handler) handleDeleteKey(w http.ResponseWriter, r *http.Request) {
	user, ok := h.requireUIUser(w, r)
	if !ok {
		return
	}
	if err := h.services.Accounts.DeleteAPIKey(user.ID, r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	h.writeSaved(w, "API key deleted.", nil)
}
