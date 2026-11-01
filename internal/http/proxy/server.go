// Package proxy serves the model-facing HTTP API: the OpenAI and Claude
// endpoints, the model catalogue and API-key authentication. It owns no
// console state; the app mounts the console and the static UI beside it.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	"github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/util"
)

const (
	apiPrefix                 = core.APIPrefix
	maxRequestBodyBytes int64 = 64 << 20

	wireChatCompletions = core.WireChatCompletions
	wireResponses       = core.WireResponses
	wireMessages        = core.WireMessages
)

var routeSpecs = core.RouteSpecs()

type routerAPI interface {
	Send(ctx context.Context, request router.RouteRequest) (*router.RouteResult, error)
}

// responseChainPinner is implemented by routers that remember which provider
// issued a Responses API id, so a continuation carrying previous_response_id
// is routed back to the upstream that owns the conversation chain.
type responseChainPinner interface {
	PinResponse(responseID, providerID, upstreamModel string)
}

// Server exposes the model-facing HTTP API.
type Server struct {
	cfg       *core.Config
	router    routerAPI
	logger    *slog.Logger
	startedAt time.Time
}

// New builds the model API server for one configuration snapshot.
func New(cfg *core.Config, router routerAPI, logger *slog.Logger, startedAt time.Time) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	return &Server{cfg: cfg, router: router, logger: logger, startedAt: startedAt}
}

// Register mounts the model API routes on the shared mux. The app owns the
// catch-all route and the console/static routes.
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+apiPrefix, s.handleIndex)
	mux.HandleFunc("GET "+apiPrefix+"/{$}", s.handleIndex)
	mux.HandleFunc(apiPrefix, s.methodNotAllowed(http.MethodGet))
	mux.HandleFunc(apiPrefix+"/{$}", s.methodNotAllowed(http.MethodGet))
	mux.HandleFunc("GET "+apiPrefix+"/health", s.handleHealth)
	mux.HandleFunc(apiPrefix+"/health", s.methodNotAllowed(http.MethodGet))
	mux.HandleFunc("GET "+apiPrefix+"/v1/models", s.handleListModels)
	mux.HandleFunc(apiPrefix+"/v1/models", s.methodNotAllowed(http.MethodGet))
	mux.HandleFunc("GET "+apiPrefix+"/v1/models/{model_id...}", s.handleRetrieveModel)
	mux.HandleFunc(apiPrefix+"/v1/models/{model_id...}", s.methodNotAllowed(http.MethodGet))
	for _, spec := range routeSpecs {
		mux.HandleFunc("POST "+spec.Inbound, s.proxyHandler(spec))
		mux.HandleFunc(spec.Inbound, s.methodNotAllowed(http.MethodPost))
	}
}

func (s *Server) proxyHandler(spec core.RouteSpec) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.handleProxy(w, r, spec)
	}
}

// methodNotAllowed answers a wrong method on a known path with the gateway's
// JSON error envelope instead of ServeMux's plain-text 405. The methodless
// pattern is always outranked by the method-specific one for valid calls.
func (s *Server) methodNotAllowed(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		httpx.LogFrom(r).Enabled = true
		w.Header().Set("Allow", allowed)
		s.fail(w, r, util.New(http.StatusMethodNotAllowed, "Method Not Allowed.",
			"invalid_request_error", "method_not_allowed", nil))
	}
}

// The index document describes the gateway itself: version, route table and the
// converters an operator can select.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	util.WriteJSON(w, http.StatusOK, map[string]any{
		"name":       "llm-proxy",
		"version":    core.Version,
		"models":     len(s.cfg.Models),
		"endpoints":  advertisedEndpoints(),
		"converters": convert.Definitions(),
		"ui":         "/",
	})
}

func advertisedEndpoints() map[string][]string {
	endpoints := make(map[string][]string)
	for _, spec := range routeSpecs {
		if spec.Advertise {
			key := string(spec.Wire)
			endpoints[key] = append(endpoints[key], spec.Inbound)
		}
	}
	return endpoints
}

// handleHealth reports liveness and the size of the loaded snapshot.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	util.WriteJSON(w, http.StatusOK, map[string]any{
		"status":    "healthy",
		"models":    len(s.cfg.Models),
		"providers": len(s.cfg.Providers),
	})
}

// Model listing for the OpenAI-compatible catalogue endpoint.

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	log := httpx.LogFrom(r)
	log.Enabled = true

	user, apiErr := s.authenticate(r)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}
	log.User = userID(user)

	ids := make([]string, 0, len(s.cfg.Models))
	for id, model := range s.cfg.Models {
		if user == nil || user.CanUse(model.ID) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	data := make([]any, 0, len(ids))
	for _, id := range ids {
		data = append(data, modelPayload(s.cfg.Models[id], s.startedAt))
	}
	util.WriteJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (s *Server) handleRetrieveModel(w http.ResponseWriter, r *http.Request) {
	log := httpx.LogFrom(r)
	log.Enabled = true

	user, apiErr := s.authenticate(r)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}
	log.User = userID(user)
	model, apiErr := s.resolveModel(r.PathValue("model_id"), user)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}
	log.Model = model.ID
	util.WriteJSON(w, http.StatusOK, modelPayload(model, s.startedAt))
}

// modelPayload renders one model entry. created is the process start time, so
// the listing is stable for the lifetime of the process instead of changing on
// every call.
func modelPayload(model *core.Model, created time.Time) map[string]any {
	return map[string]any{
		"id":                model.ID,
		"name":              model.Name,
		"object":            "model",
		"created":           created.Unix(),
		"owned_by":          "llm-proxy",
		"modalities":        model.Modalities,
		"output_modalities": model.OutputModalities,
		"reasoning":         model.Reasoning,
		"tools":             model.Tools,
		"context_length":    util.Nullable(model.ContextLength),
		"max_output_length": util.Nullable(model.MaxOutputLength),
	}
}

// Request helpers: JSON bodies and error envelopes in the inbound protocol's shape.

// fail renders a gateway error in the inbound protocol's error envelope.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, gatewayError *util.Error) {
	for key, value := range gatewayError.Headers {
		w.Header().Set(key, value)
	}
	payload := convert.FormatError(core.WireForPath(r.URL.Path),
		gatewayError.Status, gatewayError.Message,
		gatewayError.Type, gatewayError.Code, httpx.RequestIDFrom(r))
	util.WriteJSON(w, gatewayError.Status, payload)
}

// readJSONBody reads the request body and renders failures in the gateway's
// JSON error envelope.
func readJSONBody(w http.ResponseWriter, r *http.Request) (map[string]any, *util.Error) {
	object, err := util.ReadJSONObject(w, r, maxRequestBodyBytes)
	switch {
	case err == nil:
		return object, nil
	case errors.Is(err, util.ErrBodyTooLarge):
		return nil, util.New(413, "Request body too large.", "", "request_too_large", nil)
	case errors.Is(err, util.ErrBodyNotObject):
		return nil, util.New(400, "Request body must be a JSON object.", "", "invalid_body", nil)
	default:
		return nil, util.New(400, "Request body is not valid JSON.", "", "invalid_json", nil)
	}
}

// inboundHeaders forwards the Anthropic protocol headers a caller may set.
func inboundHeaders(r *http.Request) map[string]string {
	headers := make(map[string]string, 2)
	for _, name := range []string{"anthropic-version", "anthropic-beta"} {
		if value := r.Header.Get(name); value != "" {
			headers[name] = value
		}
	}
	return headers
}

// authenticate resolves the caller's API key. An empty key table disables
// authentication entirely, which is what a fresh deployment looks like.
func (s *Server) authenticate(r *http.Request) (*core.User, *util.Error) {
	if !s.cfg.AuthEnabled() {
		return nil, nil
	}
	authorization := r.Header.Get("Authorization")
	var token string
	if strings.HasPrefix(strings.ToLower(authorization), "bearer ") {
		token = strings.TrimSpace(authorization[7:])
	} else {
		token = strings.TrimSpace(r.Header.Get("x-api-key"))
	}
	if token == "" {
		return nil, util.New(401,
			"Missing API key. Pass it as 'Authorization: Bearer <key>' or 'x-api-key'.",
			"authentication_error", "missing_api_key", nil)
	}
	user, ok := s.cfg.UsersByKey[token]
	if !ok {
		return nil, util.New(401, "Invalid API key.", "authentication_error", "invalid_api_key", nil)
	}
	// Suspended keys stay in the lookup table; see Config.DisabledKeys.
	if s.cfg.DisabledKeys[token] {
		return nil, util.New(401, "This API key is disabled.", "authentication_error", "api_key_disabled", nil)
	}
	return user, nil
}

// resolveModel enforces the account's model allow-list.
func (s *Server) resolveModel(modelID string, user *core.User) (*core.Model, *util.Error) {
	model, ok := s.cfg.Models[modelID]
	if !ok {
		return nil, util.New(404, fmt.Sprintf("Model '%s' not found.", modelID),
			"model_not_found", "model_not_found", nil)
	}
	if user != nil && !user.CanUse(model.ID) {
		return nil, util.New(403, fmt.Sprintf("User '%s' is not allowed to use model '%s'.", user.ID, model.ID),
			"permission_error", "model_not_allowed", nil)
	}
	return model, nil
}

func userID(user *core.User) string {
	if user == nil {
		return "-"
	}
	return user.ID
}

// displayModelName resolves a model id to the operator-facing name.
func (s *Server) displayModelName(id string) string {
	if model, ok := s.cfg.Models[id]; ok && model.Name != "" {
		return model.Name
	}
	return id
}

// displayProviderName resolves a provider id to the operator-facing name.
func (s *Server) displayProviderName(id string) string {
	if provider, ok := s.cfg.Providers[id]; ok && provider.Name != "" {
		return provider.Name
	}
	return id
}
