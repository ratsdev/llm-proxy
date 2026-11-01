// Package httpx holds the HTTP plumbing shared by the model proxy and the
// console: request identifiers, the access-log record and the response
// recorder. It deliberately knows nothing about wire formats or persistence.
package httpx

import (
	"net/http"
	"regexp"

	"github.com/ratsdev/llm-proxy/internal/util"
)

// StatusClientClosedRequest is the conventional status for a request whose
// client disconnected before a response was committed.
const StatusClientClosedRequest = 499

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// Usage is the token accounting reported to the access log.
type Usage struct {
	Input  int
	Output int
	Total  int
}

// RequestLog accumulates the access-log fields a handler wants to report. The
// outermost middleware owns the single "request completed" line, so failures
// that never reach a relay are logged with the same shape as successes.
type RequestLog struct {
	Enabled bool
	Attrs   []any

	RequestID string
	User      string

	Model         string
	ModelName     string
	Provider      string
	ProviderName  string
	UpstreamModel string

	Inbound  string
	Upstream string
	Stream   bool
	// Streamed reports that the relay actually wrote an SSE body. An upstream
	// JSON reply to a streaming request is buffered, so it has no first-token
	// timing even though the client asked for a stream.
	Streamed bool

	Usage *Usage
}

// Add appends ad-hoc access-log attributes.
func (l *RequestLog) Add(attrs ...any) {
	l.Attrs = append(l.Attrs, attrs...)
}

// Fields renders the access-log attributes. Handlers only record state on the
// struct, so the log shape cannot drift between the code that sets a field and
// the code that reports it.
func (l *RequestLog) Fields() []any {
	attrs := make([]any, 0, len(l.Attrs)+12)
	attrs = append(attrs, l.Attrs...)
	if l.User != "" {
		attrs = append(attrs, "user", l.User)
	}
	if l.Model != "" {
		attrs = append(attrs, "model", l.Model)
	}
	if l.Provider != "" {
		attrs = append(attrs, "provider", l.Provider)
	}
	if l.UpstreamModel != "" {
		attrs = append(attrs, "upstream_model", l.UpstreamModel)
	}
	if l.Inbound != "" {
		attrs = append(attrs, "client_format", l.Inbound)
	}
	if l.Upstream != "" {
		attrs = append(attrs, "upstream_format", l.Upstream)
	}
	if l.Model != "" {
		attrs = append(attrs, "stream", l.Stream)
	}
	return attrs
}

type requestLogKey struct{}

// LogFrom returns the request-scoped access-log record, creating a scratch one
// when the request was not wrapped by Observe (handlers mounted in isolation).
func LogFrom(r *http.Request) *RequestLog {
	log, _ := r.Context().Value(requestLogKey{}).(*RequestLog)
	if log == nil {
		log = &RequestLog{}
	}
	return log
}

// RequestIDFrom returns the correlation id installed by Observe, or a generated
// one when the request was not wrapped.
func RequestIDFrom(r *http.Request) string {
	log := LogFrom(r)
	if log.RequestID == "" {
		log.RequestID = NewRequestID("")
	}
	return log.RequestID
}

// NewRequestID returns the validated client request id or a generated one.
func NewRequestID(raw string) string {
	if requestIDPattern.MatchString(raw) {
		return raw
	}
	return "req_" + util.CorrelationHex(32)
}
