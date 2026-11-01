package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/store"
)

func newTestApp(t *testing.T) (*App, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	application, err := NewApp(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(application.Close)
	return application, st
}

func newAdminApp(t *testing.T) (*App, *store.Store, *httptest.Server) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.RegisterAdmin(core.UserInput{
		ID: "owner", Name: "Owner", Password: "owner-password",
	}); err != nil {
		t.Fatalf("register admin: %v", err)
	}
	application, err := NewApp(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(application.Close)
	server := httptest.NewServer(application)
	t.Cleanup(server.Close)
	return application, st, server
}

func appHealth(t *testing.T, app *App) (status int, body map[string]any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	app.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		return recorder.Code, nil
	}
	return recorder.Code, decode(t, recorder.Result())
}

func decode(t *testing.T, response *http.Response) map[string]any {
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

func client(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &http.Client{Jar: jar}
}

func call(t *testing.T, c *http.Client, method, url, apiKey, body string) *http.Response {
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
		request.Header.Set("content-type", "application/json")
	}
	if apiKey != "" {
		request.Header.Set("authorization", "Bearer "+apiKey)
	}
	response, err := c.Do(request)
	if err != nil {
		t.Fatalf("do %s %s: %v", method, url, err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func login(t *testing.T, c *http.Client, baseURL, username, password string) *http.Response {
	t.Helper()
	return call(t, c, http.MethodPost, baseURL+"/api/console/auth/login", "",
		`{"username":"`+username+`","password":"`+password+`"}`)
}

func TestAppServesConsoleAndUnknownRoutes(t *testing.T) {
	t.Parallel()

	_, _, server := newAdminApp(t)
	response := call(t, http.DefaultClient, http.MethodGet, server.URL+"/", "", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("root status = %d", response.StatusCode)
	}
	body, _ := io.ReadAll(response.Body)
	if !strings.Contains(string(body), "/assets/js/main.js") {
		t.Fatal("root did not serve the console")
	}

	missing := call(t, http.DefaultClient, http.MethodGet, server.URL+"/nope", "", "")
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route status = %d", missing.StatusCode)
	}
	payload := decode(t, missing)
	apiError, _ := payload["error"].(map[string]any)
	if apiError == nil || apiError["code"] != "not_found" {
		t.Fatalf("unknown route body = %v, want a protocol error envelope", payload)
	}
}

func TestAppIndexAndHealth(t *testing.T) {
	t.Parallel()

	_, _, server := newAdminApp(t)
	index := decode(t, call(t, http.DefaultClient, http.MethodGet, server.URL+"/api", "", ""))
	if index["version"] != core.Version {
		t.Fatalf("index version = %v", index["version"])
	}
	health := decode(t, call(t, http.DefaultClient, http.MethodGet, server.URL+"/api/health", "", ""))
	if health["status"] != "healthy" {
		t.Fatalf("health = %v", health)
	}
}

// Reload is the hot-swap path: the new stack must be live for requests that
// start after it returns, and the old stack must not be reused.
func TestAppReloadPublishesNewConfiguration(t *testing.T) {
	t.Parallel()

	app, st := newTestApp(t)

	status, body := appHealth(t, app)
	if status != http.StatusOK {
		t.Fatalf("initial health status = %d", status)
	}
	if got, _ := body["providers"].(float64); int(got) != 0 {
		t.Fatalf("initial providers = %v", body["providers"])
	}

	if _, err := st.SaveProvider(core.ProviderInput{
		ID:        "upstream",
		BaseURL:   "https://api.example.com/v1",
		Endpoints: map[string]core.ProviderEndpointInput{"chat_completions": {Converter: convert.None}},
	}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	if _, err := st.SaveModel(core.ModelInput{
		ID:        "public",
		Providers: []core.ModelProviderInput{{ProviderID: "upstream", UpstreamModel: "up-model"}},
	}); err != nil {
		t.Fatalf("save model: %v", err)
	}
	if err := app.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}

	status, body = appHealth(t, app)
	if status != http.StatusOK {
		t.Fatalf("health after reload = %d", status)
	}
	if got, _ := body["providers"].(float64); int(got) != 1 {
		t.Fatalf("providers after reload = %v", body["providers"])
	}
	if got, _ := body["models"].(float64); int(got) != 1 {
		t.Fatalf("models after reload = %v", body["models"])
	}
	if cfg := app.Config(); len(cfg.Models) != 1 {
		t.Fatalf("config snapshot models = %d", len(cfg.Models))
	}
}

// Reload must reuse the routing memory and the upstream connection pool instead
// of building a cold stack on every administrative write.
func TestAppReloadKeepsRoutingMemory(t *testing.T) {
	t.Parallel()

	app, _ := newTestApp(t)
	state, pool := app.routing, app.pool
	if err := app.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if app.routing != state {
		t.Fatal("reload replaced the routing state")
	}
	if app.pool != pool {
		t.Fatal("reload replaced the transport pool")
	}
}

// Concurrent administrative writes must not interleave a stale snapshot: every
// reload re-reads the database, and the last one to finish wins.
func TestAppConcurrentReload(t *testing.T) {
	t.Parallel()

	app, _ := newTestApp(t)

	var wg sync.WaitGroup
	for index := 0; index < 8; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := app.Reload(); err != nil {
				t.Errorf("reload: %v", err)
			}
		}()
	}
	for index := 0; index < 16; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recorder := httptest.NewRecorder()
			app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			if recorder.Code != http.StatusOK {
				t.Errorf("health during reload = %d", recorder.Code)
			}
		}()
	}
	wg.Wait()
}

// After Close there is no live stack, so requests must fail closed rather than
// reach a half-released router.
func TestAppServeHTTPAfterClose(t *testing.T) {
	t.Parallel()

	app, _ := newTestApp(t)
	app.Close()

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status after close = %d", recorder.Code)
	}
}

// newTrafficApp wires one provider, one model and one member account, so a
// test can post a completion and then read the dashboard. The returned API key
// belongs to the member account.
func newTrafficApp(t *testing.T, upstream http.Handler) (*httptest.Server, string) {
	t.Helper()

	upstreamServer := httptest.NewServer(upstream)
	t.Cleanup(upstreamServer.Close)

	application, st, server := newAdminApp(t)
	if _, err := st.SaveProvider(core.ProviderInput{
		ID:        "provider",
		Name:      "Upstream One",
		BaseURL:   upstreamServer.URL,
		Endpoints: map[string]core.ProviderEndpointInput{"chat_completions": {Converter: convert.None}},
	}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	if _, err := st.SaveModel(core.ModelInput{
		ID:        "model/a",
		Name:      "Public Model",
		Providers: []core.ModelProviderInput{{ProviderID: "provider", UpstreamModel: "up-a"}},
	}); err != nil {
		t.Fatalf("save model: %v", err)
	}
	if _, err := st.SaveUser(core.UserInput{
		ID: "alice", Password: "alice-password", AllowedModels: []string{"model/a"},
	}); err != nil {
		t.Fatalf("save user: %v", err)
	}
	key, err := st.CreateAPIKey("alice", "test")
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	if err := application.Reload(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	return server, key.Key
}

// The proxy writes a completed request into the shared traffic window, and the
// console renders it with operator-facing names and usage.
func TestAppRecordsDashboardTraffic(t *testing.T) {
	t.Parallel()

	server, key := newTrafficApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = io.WriteString(w, `{"id":"up","model":"up-a","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`)
	}))

	response := call(t, http.DefaultClient, http.MethodPost, server.URL+"/api/v1/chat/completions", key,
		`{"model":"model/a","messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("completion status = %d", response.StatusCode)
	}

	admin := client(t)
	if status := login(t, admin, server.URL, "owner", "owner-password").StatusCode; status != http.StatusOK {
		t.Fatalf("admin login status = %d", status)
	}
	overview := decode(t, call(t, admin, http.MethodGet, server.URL+"/api/console/overview", "", ""))
	recent, _ := overview["recent"].([]any)
	if len(recent) == 0 {
		t.Fatalf("overview has no recent record: %v", overview)
	}
	record, _ := recent[0].(map[string]any)
	if record["model_name"] != "Public Model" || record["provider_name"] != "Upstream One" {
		t.Fatalf("record names = %v", record)
	}
	if record["input_tokens"] != float64(5) || record["output_tokens"] != float64(2) || record["total_tokens"] != float64(7) {
		t.Fatalf("record usage = %v", record)
	}
	if series, _ := overview["series"].([]any); len(series) != 24 {
		t.Fatalf("activity series length = %d, want 24", len(series))
	}
	if _, ok := overview["by_provider"]; !ok {
		t.Fatal("administrator overview is missing provider breakdown")
	}

	member := client(t)
	if status := login(t, member, server.URL, "alice", "alice-password").StatusCode; status != http.StatusOK {
		t.Fatalf("member login status = %d", status)
	}
	memberOverview := decode(t, call(t, member, http.MethodGet, server.URL+"/api/console/overview", "", ""))
	memberRecent, _ := memberOverview["recent"].([]any)
	if len(memberRecent) != 1 {
		t.Fatalf("member overview records = %v", memberOverview["recent"])
	}
	memberRecord, _ := memberRecent[0].(map[string]any)
	if _, ok := memberRecord["provider"]; ok {
		t.Fatal("member record exposed the provider")
	}
	if _, ok := memberOverview["by_provider"]; ok {
		t.Fatal("member overview exposed the provider breakdown")
	}
}

// A streamed reply must reach the dashboard with a TTFT measured at the first
// frame, and with throughput derived from the time spent after that frame.
func TestAppRecordsStreamTiming(t *testing.T) {
	t.Parallel()

	const firstFrame = "data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hi\"}}]}\n\n"
	const lastFrames = "data: {\"id\":\"chatcmpl-1\",\"model\":\"model-a\",\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":20}}\n\n" +
		"data: [DONE]\n\n"

	server, key := newTrafficApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "text/event-stream")
		controller := http.NewResponseController(w)
		_ = controller.Flush()
		time.Sleep(80 * time.Millisecond)
		_, _ = io.WriteString(w, firstFrame)
		_ = controller.Flush()
		time.Sleep(120 * time.Millisecond)
		_, _ = io.WriteString(w, lastFrames)
	}))

	response := call(t, http.DefaultClient, http.MethodPost, server.URL+"/api/v1/chat/completions", key,
		`{"model":"model/a","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("completion status = %d", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, response.Body)

	record, overview := firstDashboardRecord(t, server)
	ttft, _ := record["ttft_ms"].(float64)
	duration, _ := record["duration_ms"].(float64)
	if ttft < 70 || ttft >= duration {
		t.Fatalf("ttft = %v, duration = %v", ttft, duration)
	}
	summary, _ := overview["summary"].(map[string]any)
	if avg, _ := summary["avg_ttft_ms"].(float64); avg != ttft {
		t.Fatalf("summary avg ttft = %v, record ttft = %v", avg, ttft)
	}
	if tps, _ := summary["avg_output_tps"].(float64); tps <= 0 {
		t.Fatalf("summary output throughput = %v", tps)
	}
}

// An upstream that ignores stream and answers with buffered JSON has no
// first-token timing, so the dashboard must report TTFT as unknown.
func TestAppSkipsTTFTForBufferedReplies(t *testing.T) {
	t.Parallel()

	server, key := newTrafficApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = io.WriteString(w, `{"id":"up","model":"up-a","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`)
	}))

	response := call(t, http.DefaultClient, http.MethodPost, server.URL+"/api/v1/chat/completions", key,
		`{"model":"model/a","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("completion status = %d", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, response.Body)

	record, _ := firstDashboardRecord(t, server)
	if ttft, _ := record["ttft_ms"].(float64); ttft != 0 {
		t.Fatalf("buffered reply ttft = %v", ttft)
	}
}

// Model metadata reads carry a model id in the access log but never reach the
// upstream, so they must not appear in the dashboard's model traffic.
func TestAppDoesNotRecordModelMetadataAsTraffic(t *testing.T) {
	t.Parallel()

	server, key := newTrafficApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("metadata request reached the upstream: %s", r.URL.Path)
	}))

	response := call(t, http.DefaultClient, http.MethodGet, server.URL+"/api/v1/models/model/a", key, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("model status = %d", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, response.Body)

	admin := client(t)
	if status := login(t, admin, server.URL, "owner", "owner-password").StatusCode; status != http.StatusOK {
		t.Fatalf("admin login status = %d", status)
	}
	overview := decode(t, call(t, admin, http.MethodGet, server.URL+"/api/console/overview", "", ""))
	if recent, _ := overview["recent"].([]any); len(recent) != 0 {
		t.Fatalf("metadata call was recorded as traffic: %v", recent)
	}
}

// firstDashboardRecord signs in as the administrator and waits for the traffic
// window to report one completed request.
func firstDashboardRecord(t *testing.T, server *httptest.Server) (map[string]any, map[string]any) {
	t.Helper()

	admin := client(t)
	if status := login(t, admin, server.URL, "owner", "owner-password").StatusCode; status != http.StatusOK {
		t.Fatalf("admin login status = %d", status)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		overview := decode(t, call(t, admin, http.MethodGet, server.URL+"/api/console/overview", "", ""))
		if recent, _ := overview["recent"].([]any); len(recent) > 0 {
			record, _ := recent[0].(map[string]any)
			return record, overview
		}
		if time.Now().After(deadline) {
			t.Fatal("request was not recorded")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Console logins are access-log operations too: an operator has to see who
// opened the console, not only the attempts that failed.
func TestAppLogsSuccessfulConsoleLogin(t *testing.T) {
	t.Parallel()

	server, logs := newLoggedApp(t)

	response := login(t, client(t), server.URL, "owner", "owner-password")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, response.Body)

	waitLog(t, logs, "status=200")
	waitLog(t, logs, "user=owner")
	if count := strings.Count(logs.String(), "ui=login"); count != 1 {
		t.Fatalf("ui attribute reported %d times: %q", count, logs.String())
	}
}

// Method-not-allowed and not-found responses never reach a proxy handler, so
// they must opt into logging explicitly or an operator cannot see scans and
// misrouted clients.
func TestAppLogsRejectedPaths(t *testing.T) {
	t.Parallel()

	server, logs := newLoggedApp(t)
	cases := []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/api/v1/chat/completions", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/missing", http.StatusNotFound},
	}
	for _, test := range cases {
		response := call(t, http.DefaultClient, test.method, server.URL+test.path, "", "")
		if response.StatusCode != test.status {
			t.Fatalf("%s %s: status = %d, want %d", test.method, test.path, response.StatusCode, test.status)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		waitLog(t, logs, "status="+strconv.Itoa(test.status))
	}
}

// newLoggedApp starts the gateway with its access log captured in memory.
func newLoggedApp(t *testing.T) (*httptest.Server, *syncBuffer) {
	t.Helper()

	logs := &syncBuffer{}
	st, err := store.Open(filepath.Join(t.TempDir(), "proxy.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.RegisterAdmin(core.UserInput{ID: "owner", Password: "owner-password"}); err != nil {
		t.Fatalf("register admin: %v", err)
	}
	application, err := NewApp(st, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(application.Close)
	server := httptest.NewServer(application)
	t.Cleanup(server.Close)
	return server, logs
}

// waitLog blocks until the access log contains needle.
func waitLog(t *testing.T, logs *syncBuffer, needle string) {
	t.Helper()

	deadline := time.Now().Add(time.Second)
	for !strings.Contains(logs.String(), needle) {
		if time.Now().After(deadline) {
			t.Fatalf("access log is missing %q: %q", needle, logs.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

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
