package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResponseStatusReportsAbandonedRequest(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx)

	recorder := &responseRecorder{ResponseWriter: httptest.NewRecorder()}
	if status := responseStatus(recorder, request); status != StatusClientClosedRequest {
		t.Fatalf("abandoned request status = %d", status)
	}

	recorder.WriteHeader(http.StatusCreated)
	if status := responseStatus(recorder, request); status != http.StatusCreated {
		t.Fatalf("committed response status = %d", status)
	}
}

// timeToFirstByte must stay unset until the handler actually writes a body: a
// stream that only commits headers has not produced its first token yet.
func TestResponseRecorderTracksFirstByte(t *testing.T) {
	t.Parallel()

	started := time.Now().Add(-50 * time.Millisecond)
	recorder := &responseRecorder{ResponseWriter: httptest.NewRecorder()}
	if ttft := recorder.timeToFirstByte(started); ttft != 0 {
		t.Fatalf("ttft before first write = %d", ttft)
	}

	recorder.WriteHeader(http.StatusOK)
	if ttft := recorder.timeToFirstByte(started); ttft != 0 {
		t.Fatalf("ttft after headers only = %d", ttft)
	}

	if _, err := recorder.Write([]byte("data: {}\n\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	first := recorder.firstWrite
	if first.IsZero() {
		t.Fatal("first write was not timestamped")
	}
	if ttft := recorder.timeToFirstByte(started); ttft < 45 {
		t.Fatalf("ttft = %d, want at least 45ms", ttft)
	}

	time.Sleep(2 * time.Millisecond)
	if _, err := recorder.Write([]byte("more")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !recorder.firstWrite.Equal(first) {
		t.Fatal("first write timestamp moved on a later write")
	}
}

func TestObserveInstallsRequestIDAndCompletion(t *testing.T) {
	t.Parallel()

	var completed *Completion
	handler := Observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestIDFrom(r) == "" {
			t.Error("request id missing from context")
		}
		w.WriteHeader(http.StatusAccepted)
	}), ObserveOptions{
		OnComplete: func(completion Completion) { completed = &completion },
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("x-request-id", "client-request")
	handler.ServeHTTP(recorder, request)

	if got := recorder.Header().Get("x-request-id"); got != "client-request" {
		t.Fatalf("request id = %q", got)
	}
	if completed == nil || completed.Status != http.StatusAccepted {
		t.Fatalf("completion = %+v", completed)
	}
}
