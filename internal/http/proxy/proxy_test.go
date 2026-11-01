package proxy

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	routing "github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/util"
)

func TestServerChatRewritesModelAndSetsHeaders(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			// The upstream replies with the upstream model name and an id.
			return staticResult(model, http.StatusOK, `{
				"id":"chatcmpl-up","model":"model-a","created":7,
				"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":2,"completion_tokens":1}
			}`), nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if response.Header.Get("content-type") != "application/json" {
		t.Fatalf("content type = %q", response.Header.Get("content-type"))
	}
	if response.Header.Get("x-provider-id") != "provider" {
		t.Fatalf("provider header = %q", response.Header.Get("x-provider-id"))
	}

	body := decodeBody(t, response)
	if body["model"] != "model/a" {
		t.Fatalf("model = %v", body["model"])
	}
	choices := body["choices"].([]any)
	message := choices[0].(map[string]any)["message"].(map[string]any)
	if message["content"] != "hello" {
		t.Fatalf("message = %v", message)
	}
	if body["id"] != "chatcmpl-up" {
		t.Fatalf("id = %v", body["id"])
	}

	router.mu.Lock()
	format := router.lastProtocol
	router.mu.Unlock()
	if format != wireChatCompletions {
		t.Fatalf("dispatch format = %q", format)
	}
}

func TestServerForwardsAnthropicHeaders(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{}
	server := newTestServer(t, router, nil)

	request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/messages",
		strings.NewReader(`{"model":"model/a","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`))
	request.Header.Set("x-api-key", "key-a")
	request.Header.Set("anthropic-version", "2024-01-01")
	request.Header.Set("anthropic-beta", "beta-1")
	request.Header.Set("x-request-id", "client-42")
	request.Header.Set("x-session-id", "conv-42")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer response.Body.Close()

	router.mu.Lock()
	inbound := router.lastInboundHeads
	stickyID := router.lastStickyID
	format := router.lastProtocol
	router.mu.Unlock()

	if format != wireMessages {
		t.Fatalf("format = %q", format)
	}
	if inbound["anthropic-version"] != "2024-01-01" || inbound["anthropic-beta"] != "beta-1" {
		t.Fatalf("forwarded headers = %v", inbound)
	}
	if stickyID != routing.SessionDigest("model/a", "alice", "x-session-id=conv-42") {
		t.Fatalf("sticky id = %q", stickyID)
	}
}

// Volcengine Ark speaks the OpenAI wire formats natively. Same-format traffic
// must keep the vendor extensions: built-in tools, context caching, thinking
// and the previous_response_id conversation chain.
func TestServerResponsesKeepsArkFeaturesAndPinsChain(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return &routing.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: firstUpstream(model),
				WireFormat:    wireResponses,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(
					`{"id":"resp_new","object":"response","model":"model-a","status":"completed",` +
						`"usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}`)),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/responses", strings.NewReader(
		`{"model":"model/a","input":"北京的天气怎么样？","previous_response_id":"resp_prev",`+
			`"tools":[{"type":"web_search","max_keyword":2}],`+
			`"caching":{"type":"enabled"},"thinking":{"type":"disabled"}}`))
	request.Header.Set("authorization", "Bearer key-a")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	body := decodeBody(t, response)
	if body["id"] != "resp_new" || body["model"] != "model/a" {
		t.Fatalf("body = %v", body)
	}

	router.mu.Lock()
	defer router.mu.Unlock()
	if router.lastProtocol != wireResponses {
		t.Fatalf("protocol = %q", router.lastProtocol)
	}
	if router.lastChainID != "resp_prev" {
		t.Fatalf("chain id = %q", router.lastChainID)
	}
	if tools, ok := util.AsSlice(router.lastPayload["tools"]); !ok || len(tools) != 1 {
		t.Fatalf("tools not forwarded: %v", router.lastPayload["tools"])
	}
	if router.lastPayload["caching"] == nil || router.lastPayload["thinking"] == nil {
		t.Fatalf("ark extensions dropped: %v", router.lastPayload)
	}
	if router.pinnedResponseID != "resp_new" || router.pinnedProvider != "provider" ||
		router.pinnedUpstreamModel != "model-a" {
		t.Fatalf("chain pin = %q %q %q", router.pinnedResponseID, router.pinnedProvider, router.pinnedUpstreamModel)
	}
}

func TestServerResponsesStreamPinsChain(t *testing.T) {
	t.Parallel()

	const stream = "event: response.created\n" +
		"data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_stream\",\"model\":\"model-a\",\"status\":\"in_progress\"}}\n\n" +
		"event: response.output_text.delta\n" +
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}\n\n" +
		"event: response.completed\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_stream\",\"model\":\"model-a\",\"status\":\"completed\"," +
		"\"usage\":{\"input_tokens\":3,\"output_tokens\":2,\"total_tokens\":5}}}\n\n"

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return &routing.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: firstUpstream(model),
				WireFormat:    wireResponses,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:          io.NopCloser(strings.NewReader(stream)),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/responses", "key-a",
		`{"model":"model/a","input":"continue the chain","previous_response_id":"resp_prev","stream":true}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	body := readBody(t, response)
	if !strings.Contains(body, "resp_stream") || !strings.Contains(body, `"model":"model/a"`) {
		t.Fatalf("stream body = %q", body)
	}

	router.mu.Lock()
	defer router.mu.Unlock()
	if router.lastChainID != "resp_prev" {
		t.Fatalf("chain id = %q", router.lastChainID)
	}
	if router.pinnedResponseID != "resp_stream" || router.pinnedUpstreamModel != "model-a" {
		t.Fatalf("chain pin = %q %q", router.pinnedResponseID, router.pinnedUpstreamModel)
	}
}

func TestServerUpstreamInvalidJSON(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return staticResult(model, http.StatusOK, `[1,2,3]`), nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if decodeBody(t, response)["error"].(map[string]any)["code"] != "upstream_error" {
		t.Fatal("expected upstream_error")
	}
}

func TestServerRejectsOversizedBody(t *testing.T) {
	t.Parallel()

	server := newTestServer(t, &fakeRouter{}, nil)
	huge := `{"model":"model/a","messages":[{"role":"user","content":"` +
		strings.Repeat("x", int(maxRequestBodyBytes)+1024) + `"}]}`
	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a", huge)
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", response.StatusCode)
	}
}

func TestServerEmbeddedJSONErrorObject(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return staticResult(model, http.StatusOK,
				`{"error":{"message":"boom","type":"server_error"}}`), nil
		},
	}
	server := newTestServer(t, router, nil)

	// A 200 reply that embeds an error must not be mistaken for success.
	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d", response.StatusCode)
	}
	data, _ := io.ReadAll(response.Body)
	if !strings.Contains(string(data), "boom") {
		t.Fatalf("error body = %s", data)
	}
}

// usageStream returns a Chat Completions SSE reply shaped like the one an
// upstream sends when stream_options.include_usage is set.
func usageStream() *routing.RouteResult {
	return &routing.RouteResult{
		ProviderID:    "provider",
		UpstreamModel: "model-a",
		WireFormat:    wireChatCompletions,
		Status:        http.StatusOK,
		Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"id\":\"c\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hi\"}}]}\n\n" +
				"data: {\"id\":\"c\",\"model\":\"model-a\",\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":5}}\n\n" +
				"data: [DONE]\n\n")),
	}
}

// The gateway asks a Chat Completions upstream for the trailing usage chunk so
// the console can report throughput, then hides it from a caller that never
// requested usage.
func TestServerRequestsStreamUsageAndHidesTheChunk(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return usageStream(), nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	body := readBody(t, response)

	router.mu.Lock()
	sent := router.lastPayload
	router.mu.Unlock()
	options, _ := util.AsMap(sent["stream_options"])
	if !util.Truthy(options["include_usage"]) {
		t.Fatalf("upstream payload = %v", sent)
	}
	if strings.Contains(body, "usage") {
		t.Fatalf("usage chunk leaked to the caller: %s", body)
	}
	if strings.Count(body, "data:") != 2 {
		t.Fatalf("stream was not filtered: %s", body)
	}
}

// A caller that asked for usage still receives the chunk the gateway requested.
func TestServerKeepsRequestedStreamUsage(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return usageStream(), nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","stream":true,"stream_options":{"include_usage":true},`+
			`"messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if body := readBody(t, response); !strings.Contains(body, `"usage"`) {
		t.Fatalf("requested usage chunk was dropped: %s", body)
	}
}

// Middleware: request ids, CORS, upstream body caps and concurrency limits.

func TestServerPreservesClientRequestID(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			return errorResult(model, http.StatusTooManyRequests, `{"error":{"message":"slow down","type":"rate_limit_error"}}`), nil
		},
	}
	server := newTestServer(t, router, nil)

	request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/chat/completions",
		strings.NewReader(`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`))
	request.Header.Set("Authorization", "Bearer key-a")
	request.Header.Set("x-request-id", "client-req_1")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if got := response.Header.Get("x-request-id"); got != "client-req_1" {
		t.Fatalf("request id = %q", got)
	}
	if got := response.Header.Get("x-provider-id"); got != "provider" {
		t.Fatalf("provider header = %q", got)
	}
	if got := response.Header.Get("x-upstream-model"); got != "model-a" {
		t.Fatalf("upstream header = %q", got)
	}
	errorObject := decodeBody(t, response)["error"].(map[string]any)
	if errorObject["message"] != "slow down" || errorObject["type"] != "rate_limit_error" {
		t.Fatalf("error = %v", errorObject)
	}

	router.mu.Lock()
	stickyID := router.lastStickyID
	router.mu.Unlock()
	if stickyID != routing.SessionDigest("model/a", "alice", "first-user=hi") {
		t.Fatalf("sticky id = %q", stickyID)
	}
}

// Console logins are access-log operations too: an operator has to see who
// opened the console, not only the attempts that failed.
func TestServerRecoversFromPanic(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*routing.RouteResult, error) {
			panic("boom")
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", response.StatusCode)
	}
	errorObject := decodeBody(t, response)["error"].(map[string]any)
	if errorObject["code"] != "internal_error" {
		t.Fatalf("error = %v", errorObject)
	}
}

func TestServerGeneratesRequestID(t *testing.T) {
	t.Parallel()

	server := newTestServer(t, &fakeRouter{}, nil)
	response := doJSON(t, http.MethodGet, server.URL+"/api/health", "", "")
	id := response.Header.Get("x-request-id")
	if !strings.HasPrefix(id, "req_") || len(id) != len("req_")+32 {
		t.Fatalf("generated request id = %q", id)
	}

	request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/health", nil)
	request.Header.Set("x-request-id", "bad id with spaces")
	response2, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer response2.Body.Close()
	if got := response2.Header.Get("x-request-id"); !strings.HasPrefix(got, "req_") {
		t.Fatalf("invalid client id must be replaced: %q", got)
	}
}

// Requests failing before the relay (authentication, body parsing, model
// resolution) must still produce an access-log line with status and duration.
func TestServerLogsFailedRequests(t *testing.T) {
	t.Parallel()

	logs := &syncBuffer{}
	cfg := &core.Config{UsersByKey: map[string]*core.User{
		"key-a": {ID: "alice"},
	}}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	server := New(cfg, &fakeRouter{}, logger, time.Now())
	mux := http.NewServeMux()
	server.Register(mux)
	httpServer := httptest.NewServer(httpx.Observe(mux, httpx.ObserveOptions{
		Logger:        logger,
		PanicResponse: testPanicResponse,
	}))
	t.Cleanup(httpServer.Close)

	response := doJSON(t, http.MethodPost, httpServer.URL+"/api/v1/chat/completions", "",
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, response.Body)

	deadline := time.Now().Add(time.Second)
	for {
		output := logs.String()
		if strings.Contains(output, "request completed") && strings.Contains(output, "status=401") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("access log = %q", output)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
