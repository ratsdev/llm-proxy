package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	"github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/util"
)

// This file holds the fixtures and HTTP helpers shared by the proxy tests.

// ------------------------------------------------------------------ fixtures

func testProvider(id, baseURL string, endpoints ...string) *core.Provider {
	configured := make(map[core.WireFormat]core.ProviderEndpoint, len(endpoints))
	for _, path := range endpoints {
		spec, ok := testRouteSpec(path)
		if !ok {
			panic("testProvider: unknown endpoint " + path)
		}
		configured[spec.Wire] = core.ProviderEndpoint{Path: spec.Endpoint, Converter: convert.None}
	}
	return &core.Provider{
		ID:         id,
		BaseURL:    baseURL,
		MaxRetries: 2,
		Endpoints:  configured,
		Headers:    map[string]string{},
	}
}

func testRouteSpec(path string) (core.RouteSpec, bool) {
	for _, spec := range core.RouteSpecs() {
		if spec.Endpoint == path {
			return spec, true
		}
	}
	return core.RouteSpec{}, false
}

func testConfig(providers []*core.Provider, model *core.Model) *core.Config {
	registry := make(map[string]*core.Provider, len(providers))
	for _, provider := range providers {
		registry[provider.ID] = provider
	}
	return &core.Config{
		Providers:  registry,
		Models:     map[string]*core.Model{model.ID: model},
		UsersByKey: map[string]*core.User{},
	}
}

// ------------------------------------------------------------- fake upstream

type fakeRouter struct {
	mu sync.Mutex

	send func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*router.RouteResult, error)

	lastStickyID     string
	lastChainID      string
	lastProtocol     core.WireFormat
	lastInboundHeads map[string]string
	lastPayload      map[string]any

	pinnedResponseID    string
	pinnedProvider      string
	pinnedUpstreamModel string
}

func (f *fakeRouter) Send(_ context.Context, request router.RouteRequest) (*router.RouteResult, error) {
	f.mu.Lock()
	f.lastStickyID = request.StickyID
	f.lastChainID = request.ChainResponseID
	f.lastInboundHeads = request.InboundHeaders
	f.lastProtocol = request.PreferredFormat
	f.lastPayload = request.Payload
	f.mu.Unlock()

	if f.send == nil {
		return staticResult(request.Model, http.StatusOK, `{"ok":true}`), nil
	}
	return f.send(request.Model, request.Payload, request.StickyID, string(request.PreferredFormat))
}

// PinResponse makes the fake satisfy responseChainPinner so the relay's
// previous_response_id chain pinning is observable in tests.
func (f *fakeRouter) PinResponse(responseID, providerID, upstreamModel string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinnedResponseID = responseID
	f.pinnedProvider = providerID
	f.pinnedUpstreamModel = upstreamModel
}

func staticResult(model *core.Model, status int, body string) *router.RouteResult {
	return &router.RouteResult{
		ProviderID:    "provider",
		UpstreamModel: firstUpstream(model),
		WireFormat:    core.WireChatCompletions,
		Status:        status,
		Header:        http.Header{"Content-Type": []string{"application/json"}},
		Body:          io.NopCloser(strings.NewReader(body)),
	}
}

func errorResult(model *core.Model, status int, body string) *router.RouteResult {
	return &router.RouteResult{
		ProviderID:    "provider",
		UpstreamModel: firstUpstream(model),
		WireFormat:    core.WireChatCompletions,
		Status:        status,
		Header:        http.Header{},
		Body:          io.NopCloser(strings.NewReader(body)),
	}
}

func firstUpstream(model *core.Model) string {
	if model == nil || len(model.Providers) == 0 {
		return "upstream"
	}
	return model.Providers[0].UpstreamModel
}

// ------------------------------------------------------------ http plumbing

func upstream(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func newTestServer(t *testing.T, routerAPI routerAPI, mutate func(*core.Config)) *httptest.Server {
	t.Helper()
	return newTestServerWithLogger(t, routerAPI, mutate, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func newTestServerWithLogger(t *testing.T, routerAPI routerAPI, mutate func(*core.Config), logger *slog.Logger) *httptest.Server {
	t.Helper()
	cfg := &core.Config{
		Providers: map[string]*core.Provider{
			"provider": testProvider("provider", "http://upstream", "/chat/completions"),
		},
		Models: map[string]*core.Model{
			"model/a": {ID: "model/a", Modalities: []string{"text"},
				Providers: []core.ModelProvider{{ProviderID: "provider", UpstreamModel: "model-a"}}},
			"model-b": {ID: "model-b", Modalities: []string{"text"},
				Providers: []core.ModelProvider{{ProviderID: "provider", UpstreamModel: "model-b"}}},
		},
		UsersByKey: map[string]*core.User{
			"key-a": {ID: "alice", AllowedModels: []string{"model/a"}},
			"key-b": {ID: "bob", AllowedModels: []string{"*"}},
		},
	}
	if mutate != nil {
		mutate(cfg)
	}
	server := New(cfg, routerAPI, logger, time.Now())
	mux := http.NewServeMux()
	server.Register(mux)
	handler := httpx.Observe(mux, httpx.ObserveOptions{
		Logger:        logger,
		PanicResponse: testPanicResponse,
	})
	httptestServer := httptest.NewServer(handler)
	t.Cleanup(httptestServer.Close)
	return httptestServer
}

func testPanicResponse(w http.ResponseWriter, r *http.Request) {
	if strings.Contains(w.Header().Get("content-type"), "text/event-stream") {
		for _, frame := range convert.StreamErrorFrames(core.WireForPath(r.URL.Path), "Internal server error.") {
			if _, err := w.Write(frame); err != nil {
				return
			}
		}
		return
	}
	util.WriteJSON(w, http.StatusInternalServerError, convert.FormatError(
		core.WireForPath(r.URL.Path), http.StatusInternalServerError,
		"Internal server error.", "api_error", "internal_error", httpx.RequestIDFrom(r)))
}

func doJSON(t *testing.T, method, url, apiKey string, body string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// readBody returns the raw response body, for assertions about non-JSON replies
// such as event streams.
func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(data)
}

func decodeBody(t *testing.T, response *http.Response) map[string]any {
	t.Helper()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return object
}

// syncBuffer is a goroutine-safe slog writer used by the access-log tests.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(data)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
