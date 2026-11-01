package proxy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/convert/ir"
	"github.com/ratsdev/llm-proxy/internal/convert/protocols"
	"github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/util"
)

// relaySSE forwards upstream SSE bytes verbatim except for the model name
// embedded in JSON data lines. Interruptions still produce the protocol's
// error event so clients are not left with a truncated stream.
func (s *Server) relaySSE(w http.ResponseWriter, r *http.Request, result *router.RouteResult, spec *relaySpec) {
	encoder := convert.AdapterFor(spec.inbound).NewEncoder(spec.modelID, spec.includeUsage)
	reader := bufio.NewReaderSize(result.Body, 64<<10)
	lineBuffer := make([]byte, 0, 4<<10)
	tracker := sseTerminalTracker{format: spec.inbound}
	terminalSeen := false
	for {
		chunk, readErr := reader.ReadSlice('\n')
		lineBuffer = append(lineBuffer, chunk...)
		if len(lineBuffer) > util.DefaultMaxSSELineBytes {
			s.logger.Warn("stream line too long", append(spec.log.Fields(),
				"limit", util.DefaultMaxSSELineBytes)...)
			writeStreamError(w, encoder, fmt.Sprintf("sse line exceeds %d bytes", util.DefaultMaxSSELineBytes))
			return
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}

		line := lineBuffer
		if rewritten, ok := rewriteStreamModel(line, spec.modelID); ok {
			line = rewritten
		}
		if usage, ok := usageFromStreamLine(line); ok {
			spec.trackUsage(usage)
		}
		if spec.inbound == convert.Responses && spec.responseID == "" &&
			bytes.Contains(line, []byte(`"response.created"`)) {
			spec.responseID = responseIDFromStreamLine(line)
		}
		if tracker.Line(line) {
			terminalSeen = true
		}
		if len(line) > 0 && (!spec.dropUsageChunk || !isUsageOnlyChunk(line)) {
			if _, writeErr := writeToClient(w, line); writeErr != nil {
				s.logger.Debug("client disconnected during stream", append(spec.log.Fields(), "error", writeErr)...)
				return
			}
			flush(w)
		}
		lineBuffer = lineBuffer[:0]

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				// A clean EOF is only a successful end when the upstream sent the
				// protocol's terminal marker. Otherwise the caller sees a terminal
				// error event instead of a silently truncated reply.
				if !terminalSeen && tracker.Finish() {
					terminalSeen = true
				}
				if !terminalSeen && r.Context().Err() == nil {
					s.logger.Warn("stream ended without terminal event", append(spec.log.Fields(), "error", errStreamIncomplete)...)
					writeStreamError(w, encoder, errStreamIncomplete.Error())
				}
				return
			}
			if r.Context().Err() == nil {
				s.logger.Warn("stream interrupted", append(spec.log.Fields(), "error", readErr)...)
				writeStreamError(w, encoder, readErr.Error())
			}
			return
		}
	}
}

// errStreamTerminal stops parsing once a protocol-native error event has been
// emitted; appending finish events afterwards would corrupt the stream.
var errStreamTerminal = errors.New("stream already terminated")

// errStreamIncomplete reports a clean upstream EOF that arrived before the
// wire format's terminal marker.
var errStreamIncomplete = errors.New("upstream stream ended before the terminal event")

// sseTerminalTracker watches raw SSE lines for the terminal marker of one wire
// format. The passthrough relay uses it so it can keep forwarding bytes
// unchanged while still knowing whether the stream actually completed.
type sseTerminalTracker struct {
	format convert.Format
	event  string
	data   []string
}

// Line consumes one physical SSE line, including its line terminator.
func (t *sseTerminalTracker) Line(line []byte) bool {
	trimmed := bytes.TrimRight(line, "\r\n")
	if len(trimmed) == 0 {
		terminal := streamTerminalEvent(t.format, t.event, strings.Join(t.data, "\n"))
		t.event = ""
		t.data = t.data[:0]
		return terminal
	}
	if trimmed[0] == ':' {
		return false
	}
	field, value, _ := bytes.Cut(trimmed, []byte(":"))
	value = bytes.TrimPrefix(value, []byte(" "))
	switch string(field) {
	case "event":
		t.event = string(value)
	case "data":
		t.data = append(t.data, string(value))
	}
	return false
}

// Finish reports whether an event pending at EOF carried the terminal marker.
// SSE permits the final event to omit its blank-line delimiter.
func (t *sseTerminalTracker) Finish() bool {
	if len(t.data) == 0 && t.event == "" {
		return false
	}
	return streamTerminalEvent(t.format, t.event, strings.Join(t.data, "\n"))
}

// streamTerminalEvent reports whether one upstream SSE event is the terminal
// marker for its wire format. Protocol-native error events count as terminal so
// the relay never appends a second error after the upstream already sent one.
func streamTerminalEvent(format convert.Format, event, data string) bool {
	data = strings.TrimSpace(data)
	event = strings.TrimSpace(event)
	switch format {
	case convert.ChatCompletions:
		if data == "[DONE]" {
			return true
		}
		// Chat Completions has no named error event; an error envelope is sent
		// as a regular data chunk.
		if !strings.Contains(data, `"error"`) {
			return false
		}
		if payload, ok := decodeStreamObject(data); ok {
			raw, exists := payload["error"]
			return exists && util.Truthy(raw)
		}
		return false
	case convert.Messages:
		if event == "message_stop" || event == "error" {
			return true
		}
	case convert.Responses:
		switch event {
		case "response.completed", "response.incomplete", "response.failed", "error":
			return true
		}
	default:
		return false
	}
	if data == "" || !strings.Contains(data, `"type"`) {
		return false
	}
	payload, ok := decodeStreamObject(data)
	if !ok {
		return false
	}
	switch util.StringValue(payload["type"]) {
	case "message_stop", "error",
		"response.completed", "response.incomplete", "response.failed":
		return true
	}
	return false
}

func decodeStreamObject(data string) (map[string]any, bool) {
	value, err := util.Decode([]byte(data))
	if err != nil {
		return nil, false
	}
	return util.AsMap(value)
}

// usageFromSSEEventData extracts token accounting from one parsed upstream
// event. Conversion already decodes the payload, but some decoders (Chat
// Completions in particular) keep the usage internally until Finish, which is
// deliberately skipped for an incomplete stream; reading it here keeps the
// access log accurate even when the upstream never sent its terminal marker.
func usageFromSSEEventData(data string) (ir.Usage, bool) {
	data = strings.TrimSpace(data)
	if data == "" || data == "[DONE]" || !strings.Contains(data, `"usage"`) {
		return ir.Usage{}, false
	}
	payload, ok := decodeStreamObject(data)
	if !ok {
		return ir.Usage{}, false
	}
	return usageFromObject(payload)
}

// relayConvertSSE decodes the upstream stream into IR events and re-encodes
// them for the caller's protocol.
func (s *Server) relayConvertSSE(w http.ResponseWriter, r *http.Request, result *router.RouteResult, spec *relaySpec) {
	decoder := convert.AdapterFor(spec.upstream).NewDecoder()
	encoder := convert.AdapterFor(spec.inbound).NewEncoder(spec.modelID, spec.includeUsage)

	trackUsage := func(usage *ir.Usage) {
		if usage == nil {
			return
		}
		spec.trackUsage(*usage)
	}

	errored := false
	terminalSeen := false
	parseErr := util.Parse(result.Body, util.DefaultMaxSSELineBytes, func(event, data string) error {
		events, feedErr := decoder.Feed(event, data)
		if feedErr != nil {
			return feedErr
		}
		if streamTerminalEvent(spec.upstream, event, data) {
			terminalSeen = true
		}
		if usage, ok := usageFromSSEEventData(data); ok {
			spec.trackUsage(usage)
		}
		for _, streamEvent := range events {
			trackUsage(streamEvent.Usage)
			terminal := streamEvent.Type == ir.StreamError
			frames, encodeErr := encoder.Encode(streamEvent)
			if encodeErr != nil {
				return encodeErr
			}
			if err := writeFrames(w, frames); err != nil {
				return err
			}
			if terminal {
				errored = true
				return errStreamTerminal
			}
		}
		return nil
	})

	if parseErr != nil && !errors.Is(parseErr, errStreamTerminal) {
		switch {
		case errors.Is(parseErr, context.Canceled), r.Context().Err() != nil:
			return
		case errors.Is(parseErr, errClientGone):
			s.logger.Debug("client disconnected during stream", append(spec.log.Fields(), "error", parseErr)...)
			return
		default:
			s.logger.Warn("stream interrupted", append(spec.log.Fields(), "error", parseErr)...)
			if frames, encodeErr := encoder.Encode(ir.StreamEvent{
				Type:      ir.StreamError,
				Error:     parseErr.Error(),
				ErrorType: "api_error",
			}); encodeErr == nil {
				_ = writeFrames(w, frames)
			}
			errored = true
		}
	}
	if errored {
		return
	}

	if !terminalSeen {
		// Clean EOF without the upstream's terminal marker: report a terminal
		// error instead of letting the decoders fabricate a successful finish.
		if r.Context().Err() != nil {
			return
		}
		s.logger.Warn("stream ended without terminal event", append(spec.log.Fields(), "error", errStreamIncomplete)...)
		if frames, encodeErr := encoder.Encode(ir.StreamEvent{
			Type:      ir.StreamError,
			Error:     errStreamIncomplete.Error(),
			ErrorType: "api_error",
		}); encodeErr == nil {
			_ = writeFrames(w, frames)
		}
		return
	}

	for _, event := range decoder.Finish() {
		trackUsage(event.Usage)
		if frames, encodeErr := encoder.Encode(event); encodeErr == nil {
			_ = writeFrames(w, frames)
		}
	}
	_ = writeFrames(w, encoder.Finish())
}

// writeStreamError emits the inbound protocol's stream error event.
func writeStreamError(w http.ResponseWriter, encoder protocols.Encoder, message string) {
	for _, frame := range encoder.EncodeStreamError(message) {
		if len(frame) == 0 {
			continue
		}
		if err := writeFrame(w, frame); err != nil {
			return
		}
	}
}

// rewriteStreamModel rewrites the JSON "model" field of one SSE data line in
// place. The line keeps its original field prefix and line terminator, so a
// same-protocol stream stays byte-identical apart from the model name. Only the
// first data line of a multi-line event is rewritten, which is how every
// supported upstream emits JSON payloads.
func rewriteStreamModel(line []byte, modelID string) ([]byte, bool) {
	payload := line
	suffix := []byte(nil)
	switch {
	case bytes.HasSuffix(payload, []byte("\r\n")):
		payload, suffix = payload[:len(payload)-2], []byte("\r\n")
	case bytes.HasSuffix(payload, []byte("\n")):
		payload, suffix = payload[:len(payload)-1], []byte("\n")
	}
	const prefix = "data:"
	if !bytes.HasPrefix(payload, []byte(prefix)) {
		return nil, false
	}
	rest := payload[len(prefix):]
	spaces := 0
	for spaces < len(rest) && rest[spaces] == ' ' {
		spaces++
	}
	body := rest[spaces:]
	if len(body) == 0 || bytes.Equal(body, []byte("[DONE]")) || !bytes.Contains(body, []byte(`"model"`)) {
		return nil, false
	}
	rewritten, ok := util.ReplaceJSONStringField(body, "model", modelID)
	if !ok {
		return nil, false
	}
	out := make([]byte, 0, len(payload)+len(rewritten)-len(body)+len(suffix))
	out = append(out, prefix...)
	out = append(out, rest[:spaces]...)
	out = append(out, rewritten...)
	out = append(out, suffix...)
	return out, true
}
