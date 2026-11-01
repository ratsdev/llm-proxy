package proxy

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	"github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/util"
)

var errClientGone = errors.New("client disconnected")

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request, spec core.RouteSpec) {
	log := httpx.LogFrom(r)
	log.Enabled = true

	user, apiErr := s.authenticate(r)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}
	payload, apiErr := readJSONBody(w, r)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}

	modelID, _ := util.AsString(payload["model"])
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		s.fail(w, r, util.New(400, "'model' is required.", "", "model_required", nil))
		return
	}
	model, apiErr := s.resolveModel(modelID, user)
	if apiErr != nil {
		s.fail(w, r, apiErr)
		return
	}
	log.User = userID(user)
	log.Model = modelID
	log.ModelName = s.displayModelName(modelID)
	log.Inbound = string(spec.Wire)

	stream, _ := util.AsBool(payload["stream"])
	// Ask a Chat Completions upstream for its trailing usage chunk even when the
	// caller did not: the console needs output tokens to report throughput. The
	// relay drops that extra chunk again for callers that never asked for it.
	clientUsage := inboundStreamIncludeUsage(spec.Wire, payload)
	injectedUsage := requestStreamUsage(payload, spec.Wire, stream)
	stickyID := router.SessionKey(r.Header, payload, userID(user), model.ID)
	routeRequest := router.RouteRequest{
		Model:           model,
		Stream:          stream,
		InboundHeaders:  inboundHeaders(r),
		StickyID:        stickyID,
		ChainResponseID: strings.TrimSpace(util.StringValue(payload["previous_response_id"])),
		PreferredFormat: spec.Wire,
		Payload:         payload,
	}
	log.Stream = routeRequest.Stream

	result, err := s.router.Send(r.Context(), routeRequest)
	if err != nil {
		if r.Context().Err() != nil {
			s.logger.Debug("request canceled", "request_id", httpx.RequestIDFrom(r), "error", err)
			return
		}
		var gatewayError *util.Error
		if errors.As(err, &gatewayError) {
			s.fail(w, r, gatewayError)
			return
		}
		s.logger.Error("upstream dispatch failed", "request_id", httpx.RequestIDFrom(r), "error", err)
		s.fail(w, r, util.New(500, "Internal server error.", "api_error", "internal_error", nil))
		return
	}
	log.Provider = result.ProviderID
	log.ProviderName = s.displayProviderName(result.ProviderID)
	log.UpstreamModel = result.UpstreamModel
	log.Upstream = string(result.WireFormat)
	if !result.OK() {
		s.fail(w, r, upstreamError(result))
		_ = result.Close()
		return
	}

	w.Header().Set("x-provider-id", result.ProviderID)
	w.Header().Set("x-upstream-model", result.UpstreamModel)

	relay := &relaySpec{
		mode:           planMode(result.WireFormat == spec.Wire, isJSONResponse(result)),
		modelID:        modelID,
		inbound:        spec.Wire,
		upstream:       result.WireFormat,
		includeUsage:   clientUsage,
		dropUsageChunk: injectedUsage && !clientUsage,
		log:            log,
	}
	s.relay(w, r, result, relay)
	if relay.responseID != "" {
		s.pinResponseChain(result, relay.responseID)
	}
}

// pinResponseChain remembers the provider binding that issued one Responses
// API id, so the next turn carrying it as previous_response_id returns to the
// upstream that can resolve the chain.
func (s *Server) pinResponseChain(result *router.RouteResult, responseID string) {
	pinner, ok := s.router.(responseChainPinner)
	if !ok {
		return
	}
	pinner.PinResponse(responseID, result.ProviderID, result.UpstreamModel)
}
