package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// Completion is the observable outcome of one request, handed to OnComplete
// before the access-log line is written.
type Completion struct {
	Log      *RequestLog
	Started  time.Time
	Status   int
	Duration time.Duration
	TTFT     time.Duration
}

// ObserveOptions configures the single outermost middleware.
type ObserveOptions struct {
	Logger *slog.Logger
	// OnComplete receives every finished request. The app uses it to append
	// model traffic to the in-memory history; console-only requests have an
	// empty Log.Model and are ignored there.
	OnComplete func(Completion)
	// PanicResponse writes a protocol-appropriate terminal response after a
	// panic. It is called when nothing was written yet, or when an SSE stream
	// is in flight.
	PanicResponse func(http.ResponseWriter, *http.Request)
}

// Observe installs the request id, the response recorder, panic recovery and
// the single access-log line. It is the only middleware the app wraps around
// its whole mux.
func Observe(next http.Handler, opts ObserveOptions) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The caller's request id is trusted only as a correlation label. It is
		// echoed back, but never used for routing affinity: a client that mints
		// a unique id per request would evict real conversations from the pin
		// cache.
		id := NewRequestID(strings.TrimSpace(r.Header.Get("x-request-id")))
		w.Header().Set("x-request-id", id)
		log := &RequestLog{RequestID: id}
		log.Add("request_id", id)
		ctx := context.WithValue(r.Context(), requestLogKey{}, log)
		r = r.WithContext(ctx)

		started := time.Now()
		recorder := &responseRecorder{ResponseWriter: w}
		defer func() {
			// Snapshot the first-byte time before the recovery path can write a
			// synthetic error frame: that frame must not become the TTFT sample.
			ttftMS := recorder.timeToFirstByte(started)
			if value := recover(); value != nil {
				opts.Logger.Error("panic recovered",
					"panic", value,
					"path", r.URL.Path,
					"stack", string(debug.Stack()))
				switch {
				case opts.PanicResponse != nil && (!recorder.wroteHeader || isEventStream(recorder)):
					opts.PanicResponse(recorder, r)
				case !recorder.wroteHeader:
					http.Error(recorder, "Internal server error.", http.StatusInternalServerError)
				}
			}

			status := responseStatus(recorder, r)
			duration := time.Since(started)
			if opts.OnComplete != nil {
				opts.OnComplete(Completion{
					Log:      log,
					Started:  started,
					Status:   status,
					Duration: duration,
					TTFT:     time.Duration(ttftMS) * time.Millisecond,
				})
			}
			if !log.Enabled {
				return
			}
			attrs := log.Fields()
			attrs = append(attrs, "status", status, "duration_ms", duration.Milliseconds())
			if log.Streamed && ttftMS > 0 {
				attrs = append(attrs, "ttft_ms", ttftMS)
			}
			if log.Usage != nil {
				// Structured attributes instead of a formatted string: log
				// pipelines can sum and alert on these without parsing prose.
				attrs = append(attrs,
					"input_tokens", log.Usage.Input,
					"output_tokens", log.Usage.Output,
					"total_tokens", log.Usage.Total)
			}
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelWarn
			}
			opts.Logger.Log(r.Context(), level, "request completed", attrs...)
		}()

		next.ServeHTTP(recorder, r)
	})
}

func isEventStream(w http.ResponseWriter) bool {
	return strings.Contains(w.Header().Get("content-type"), "text/event-stream")
}

type responseRecorder struct {
	http.ResponseWriter
	wroteHeader bool
	status      int
	// firstWrite is when the handler produced its first response byte. It is
	// the closest observable proxy for time-to-first-token, because relay
	// writes each SSE frame as soon as the upstream emits it.
	firstWrite time.Time
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	if r.firstWrite.IsZero() && len(data) > 0 {
		r.firstWrite = time.Now()
	}
	return r.ResponseWriter.Write(data)
}

// timeToFirstByte reports how long the handler took to produce its first
// response byte. Zero means nothing was written, so no latency is known and
// the sample must be skipped when aggregating.
func (r *responseRecorder) timeToFirstByte(started time.Time) int64 {
	if r.firstWrite.IsZero() {
		return 0
	}
	return r.firstWrite.Sub(started).Milliseconds()
}

// statusCode reports the status actually sent to the client.
func (r *responseRecorder) statusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// responseStatus reports the status for logs and UI records. Nothing was sent
// when the caller disconnected before the handler committed a response, so such
// an abandoned request must not be counted as a 200.
func responseStatus(recorder *responseRecorder, r *http.Request) int {
	if !recorder.wroteHeader && r.Context().Err() != nil {
		return StatusClientClosedRequest
	}
	return recorder.statusCode()
}

// Unwrap lets http.NewResponseController reach the underlying writer.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
