// Package console serves the authenticated management API used by the Web
// console. It owns sessions, registration policy, accounts, API keys and the
// dashboard view, and never touches the model proxy directly.
package console

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	"github.com/ratsdev/llm-proxy/internal/service"
	"github.com/ratsdev/llm-proxy/internal/util"
)

const (
	apiPath       = core.APIPrefix + "/console"
	apiPrefix     = apiPath + "/"
	sessionCookie = "llm_proxy_console_session"
	sessionTTL    = 12 * time.Hour
	maxSessions   = 2048
	maxLoginBody  = 8 << 10
	defaultLimit  = 200
	maxLimit      = 1000
	noStore       = "no-store"
)

// Options configures the console handler. Config is called on every request so
// a running handler observes hot-reloaded gateway configuration; Services is
// the required store-backed application layer.
type Options struct {
	Config         func() *core.Config
	Services       *service.Services
	StartedAt      time.Time
	Version        string
	DefaultTimeout time.Duration
}

// Handler serves the console's JSON API.
type Handler struct {
	configFn       func() *core.Config
	services       *service.Services
	startedAt      time.Time
	version        string
	defaultTimeout time.Duration
	ui             *state
	logins         *attemptLimiter
	registrations  *attemptLimiter
}

// New builds a console handler. The configuration callback lets a running
// handler observe hot-reloaded gateway configuration.
func New(opts Options) *Handler {
	if opts.Services == nil {
		panic("console: Options.Services is required")
	}
	startedAt := opts.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	return &Handler{
		configFn:       opts.Config,
		services:       opts.Services,
		startedAt:      startedAt,
		version:        opts.Version,
		defaultTimeout: opts.DefaultTimeout,
		ui:             newState(),
		logins:         newAttemptLimiter(loginMaxFailures, loginWindow),
		registrations:  newAttemptLimiter(registerMaxAttempts, registerWindow),
	}
}

func (h *Handler) config() *core.Config {
	if h.configFn == nil {
		return &core.Config{}
	}
	if cfg := h.configFn(); cfg != nil {
		return cfg
	}
	return &core.Config{}
}

// logLogin reports console login activity through the shared access log. Both
// outcomes are logged: a rejected attempt is exactly what an operator wants to
// see, and a successful one establishes who opened the console.
func (h *Handler) logLogin(r *http.Request, userID string) {
	log := httpx.LogFrom(r)
	if !log.Enabled {
		log.Enabled = true
		log.Add("ui", "login")
	}
	log.User = userID
}

// Register mounts the console JSON API. The page and static assets are served
// by the webui package.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+apiPrefix+"auth/session", h.handleSession)
	mux.HandleFunc("GET "+apiPrefix+"auth/registration", h.handleRegistrationStatus)
	mux.HandleFunc("POST "+apiPrefix+"auth/register", h.handleRegister)
	mux.HandleFunc("POST "+apiPrefix+"auth/login", h.handleLogin)
	mux.HandleFunc("POST "+apiPrefix+"auth/logout", h.handleLogout)
	mux.HandleFunc("POST "+apiPrefix+"auth/password", h.handleChangePassword)
	mux.HandleFunc("GET "+apiPrefix+"settings", h.handleGetSettings)
	mux.HandleFunc("PUT "+apiPrefix+"settings", h.handleSaveSettings)
	mux.HandleFunc("GET "+apiPrefix+"catalog", h.handleCatalog)
	mux.HandleFunc("GET "+apiPrefix+"overview", h.handleOverview)
	mux.HandleFunc("GET "+apiPrefix+"models", h.handleListModels)
	mux.HandleFunc("GET "+apiPrefix+"providers", h.handleListProviders)
	mux.HandleFunc("GET "+apiPrefix+"users", h.handleListUsers)
	mux.HandleFunc("GET "+apiPrefix+"requests", h.handleRequests)
	mux.HandleFunc("GET "+apiPrefix+"converters", h.handleConverters)

	mux.HandleFunc("POST "+apiPrefix+"providers", h.handleSaveProvider)
	mux.HandleFunc("GET "+apiPrefix+"providers/{id}", h.handleGetProvider)
	mux.HandleFunc("PUT "+apiPrefix+"providers/{id}", h.handleSaveProvider)
	mux.HandleFunc("DELETE "+apiPrefix+"providers/{id}", h.handleDeleteProvider)

	mux.HandleFunc("POST "+apiPrefix+"models", h.handleSaveModel)
	mux.HandleFunc("GET "+apiPrefix+"models/{id}", h.handleGetModel)
	mux.HandleFunc("PUT "+apiPrefix+"models/{id}", h.handleSaveModel)
	mux.HandleFunc("DELETE "+apiPrefix+"models/{id}", h.handleDeleteModel)

	mux.HandleFunc("POST "+apiPrefix+"users", h.handleSaveUser)
	mux.HandleFunc("GET "+apiPrefix+"users/{id}", h.handleGetUser)
	mux.HandleFunc("PUT "+apiPrefix+"users/{id}", h.handleSaveUser)
	mux.HandleFunc("DELETE "+apiPrefix+"users/{id}", h.handleDeleteUser)

	mux.HandleFunc("GET "+apiPrefix+"keys", h.handleListKeys)
	mux.HandleFunc("POST "+apiPrefix+"keys", h.handleCreateKey)
	mux.HandleFunc("PUT "+apiPrefix+"keys/{id}", h.handleUpdateKey)
	mux.HandleFunc("DELETE "+apiPrefix+"keys/{id}", h.handleDeleteKey)

	// The methodless catch-all keeps method errors and unknown console API
	// paths in the console's JSON envelope instead of ServeMux's plain text.
	mux.HandleFunc(apiPrefix, h.handleMethodNotAllowed)
}

// HTTP plumbing shared by the console handlers.

func (h *Handler) handleMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusMethodNotAllowed, "Method not allowed.", "method_not_allowed")
}

// parseInt reads a bounded query parameter, falling back to the default when
// the value is missing or unparsable.
func parseInt(raw string, fallback, minimum, maximum int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return min(max(value, minimum), maximum)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("cache-control", noStore)
	w.Header().Set("x-content-type-options", "nosniff")
	util.WriteJSON(w, status, payload)
}

func writeError(w http.ResponseWriter, status int, message, code string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"message": message,
			"code":    code,
		},
	})
}
