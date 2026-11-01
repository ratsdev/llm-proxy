package proxy

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ratsdev/llm-proxy/internal/core"
	route "github.com/ratsdev/llm-proxy/internal/router"
)

// A clean upstream EOF is not a successful stream end unless the wire format's
// terminal marker arrived first. The passthrough relay must report the
// truncation instead of forwarding a partial reply as if it were complete.
func TestPassthroughStreamCleanEOFWithoutTerminalEmitsError(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*route.RouteResult, error) {
			return &route.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: "model-a",
				WireFormat:    wireChatCompletions,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(
					"data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"}}]}\n\n")),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	body := readBody(t, response)

	if !strings.Contains(body, `"content":"partial"`) {
		t.Fatalf("relayed bytes were lost:\n%s", body)
	}
	if !strings.Contains(body, `"error"`) || !strings.Contains(body, errStreamIncomplete.Error()) {
		t.Fatalf("clean EOF without [DONE] did not report a terminal error:\n%s", body)
	}
	if !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("error stream must end with the DONE marker:\n%s", body)
	}
}

// A converted stream must not run decoder.Finish/encoder.Finish after a clean
// EOF that skipped the upstream terminal marker: those calls would fabricate a
// successful message_stop/end_turn completion for a truncated reply.
func TestConvertedStreamCleanEOFWithoutTerminalEmitsError(t *testing.T) {
	t.Parallel()

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*route.RouteResult, error) {
			return &route.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: "model-a",
				WireFormat:    wireChatCompletions,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(
					"data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"}}]}\n\n")),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/messages", "key-a",
		`{"model":"model/a","max_tokens":32,"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	body := readBody(t, response)

	if !strings.Contains(body, `"text":"partial"`) {
		t.Fatalf("converted partial content was lost:\n%s", body)
	}
	if !strings.Contains(body, "event: error") || !strings.Contains(body, `"type":"error"`) {
		t.Fatalf("clean EOF without [DONE] did not report a terminal error:\n%s", body)
	}
	if strings.Contains(body, "message_stop") || strings.Contains(body, `"stop_reason":"end_turn"`) {
		t.Fatalf("truncated stream fabricated a successful completion:\n%s", body)
	}
}

// A complete Chat stream still ends normally and must not gain an error event.
func TestPassthroughStreamCompleteChatEndsWithoutError(t *testing.T) {
	t.Parallel()

	const completeStream = "data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"done\"}}]}\n\n" +
		"data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n" +
		"data: [DONE]\n\n"

	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*route.RouteResult, error) {
			return &route.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: "model-a",
				WireFormat:    wireChatCompletions,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:          io.NopCloser(strings.NewReader(completeStream)),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+"/api/v1/chat/completions", "key-a",
		`{"model":"model/a","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	body := readBody(t, response)

	if !strings.Contains(body, `"content":"done"`) {
		t.Fatalf("complete stream lost content:\n%s", body)
	}
	if strings.Contains(body, `"error"`) {
		t.Fatalf("complete stream gained an error event:\n%s", body)
	}
	if !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("complete stream did not end with DONE:\n%s", body)
	}
}

// Responses terminals are detected from response.completed, so a normal
// Responses passthrough stream keeps its successful completion.
func TestPassthroughStreamCompleteResponsesEndsWithoutError(t *testing.T) {
	t.Parallel()

	body := upstreamSSE(t, wireResponses)
	router := &fakeRouter{
		send: func(model *core.Model, payload map[string]any, stickyID, inboundProtocol string) (*route.RouteResult, error) {
			return &route.RouteResult{
				ProviderID:    "provider",
				UpstreamModel: "model-a",
				WireFormat:    wireResponses,
				Status:        http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:          io.NopCloser(strings.NewReader(body)),
			}, nil
		},
	}
	server := newTestServer(t, router, nil)

	response := doJSON(t, http.MethodPost, server.URL+conversionRoute(wireResponses), "key-a",
		conversionRequest(wireResponses, true))
	output := readBody(t, response)

	if !strings.Contains(output, "response.completed") {
		t.Fatalf("complete Responses stream lost its terminal event:\n%s", output)
	}
	if strings.Contains(output, "response.failed") || strings.Contains(output, "event: error") {
		t.Fatalf("complete Responses stream gained an error event:\n%s", output)
	}
}
