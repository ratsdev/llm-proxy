// Package app is the composition root: it owns the store, the hot-reloaded
// configuration snapshot, the shared routing memory and the HTTP stack made of
// the model proxy, the console API and the static console.
package app

import (
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/http/console"
	"github.com/ratsdev/llm-proxy/internal/http/httpx"
	"github.com/ratsdev/llm-proxy/internal/http/proxy"
	"github.com/ratsdev/llm-proxy/internal/http/webui"
	"github.com/ratsdev/llm-proxy/internal/router"
	"github.com/ratsdev/llm-proxy/internal/service"
	"github.com/ratsdev/llm-proxy/internal/store"
	"github.com/ratsdev/llm-proxy/internal/util"
)

// App is the top-level HTTP handler. It owns the database, the live
// configuration snapshot and the route table, and swaps the whole routing stack
// after an administrative change.
//
// The routing memory (conversation pins, 429 cooldowns, round-robin cursors) and
// the upstream connection pool are owned here rather than by a Router, so a
// configuration change replaces the routing stack without losing affinity or
// forcing every upstream connection to be re-established.
type App struct {
	store    *store.Store
	logger   *slog.Logger
	services *service.Services
	console  *console.Handler
	webui    *webui.Handler

	reloadMu sync.Mutex
	mu       sync.RWMutex
	current  *appState
	config   *core.Config
	started  time.Time

	routing *router.State
	pool    *router.TransportPool
}

type appState struct {
	handler http.Handler
}

// NewApp loads the current configuration from the store and builds the first
// routing stack.
func NewApp(store *store.Store, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}
	app := &App{
		store:   store,
		logger:  logger,
		started: time.Now(),
		routing: router.NewState(),
		pool:    router.NewTransportPool(),
	}
	app.services = service.New(store, app.Reload, service.DefaultCapacity)
	app.console = console.New(console.Options{
		Config:         app.Config,
		Services:       app.services,
		StartedAt:      app.started,
		Version:        core.Version,
		DefaultTimeout: router.DefaultReadTimeout,
	})
	app.webui = webui.New()
	if err := app.Reload(); err != nil {
		return nil, err
	}
	return app, nil
}

// Reload rebuilds the configuration snapshot and HTTP stack. In-flight
// requests keep the stack they started with. The routing memory and the
// upstream connection pool are shared with the previous generation, so a
// configuration change never moves a conversation to another provider.
func (a *App) Reload() error {
	// Two concurrent administrative writes must not race to install an older
	// snapshot: whoever read the database last wins.
	a.reloadMu.Lock()
	defer a.reloadMu.Unlock()

	cfg, err := a.store.LoadConfig()
	if err != nil {
		return err
	}
	routing, err := router.NewRouter(cfg,
		router.WithLogger(a.logger),
		router.WithState(a.routing),
		router.WithTransportPool(a.pool),
	)
	if err != nil {
		return err
	}
	state := &appState{handler: a.handler(cfg, routing)}

	a.mu.Lock()
	a.current = state
	a.config = cfg
	a.mu.Unlock()

	// The new stack reuses the shared pool, so in-flight requests keep their
	// sockets and only the proxies that are no longer configured are released.
	a.pool.Prune(configuredProxies(cfg))
	a.routing.PruneModels(configuredModels(cfg))
	return nil
}

// handler composes the model proxy, the console API and the static console
// behind one access-logged mux.
func (a *App) handler(cfg *core.Config, routing *router.Router) http.Handler {
	mux := http.NewServeMux()
	proxy.New(cfg, routing, a.logger, a.started).Register(mux)
	a.console.Register(mux)
	a.webui.Register(mux)
	mux.HandleFunc("/", a.handleNotFound)
	return httpx.Observe(mux, httpx.ObserveOptions{
		Logger:        a.logger,
		OnComplete:    a.recordTraffic,
		PanicResponse: writePanicResponse,
	})
}

// recordTraffic feeds the in-memory dashboard window. Only requests that went
// through the routing engine reach this point: the proxy sets Inbound just
// before dispatch, so health probes, model metadata reads, the console and
// static assets stay out of the traffic statistics.
func (a *App) recordTraffic(completion httpx.Completion) {
	log := completion.Log
	if log == nil || log.Inbound == "" {
		return
	}
	record := service.Record{
		Time:          completion.Started.UTC(),
		RequestID:     log.RequestID,
		User:          log.User,
		Model:         log.Model,
		ModelName:     log.ModelName,
		Provider:      log.Provider,
		ProviderName:  log.ProviderName,
		UpstreamModel: log.UpstreamModel,
		Inbound:       log.Inbound,
		Upstream:      log.Upstream,
		Stream:        log.Stream,
		Status:        completion.Status,
		DurationMS:    completion.Duration.Milliseconds(),
	}
	if log.Usage != nil {
		record.InputTokens = log.Usage.Input
		record.OutputTokens = log.Usage.Output
		record.TotalTokens = log.Usage.Total
	}
	if log.Streamed {
		record.TTFTMS = completion.TTFT.Milliseconds()
	}
	a.services.Traffic.Record(record)
}

// writePanicResponse ends a panicking request in the inbound protocol's shape:
// a terminal stream event when the stream is already in flight, otherwise the
// protocol's JSON error envelope.
func writePanicResponse(w http.ResponseWriter, r *http.Request) {
	wire := core.WireForPath(r.URL.Path)
	if strings.Contains(w.Header().Get("content-type"), "text/event-stream") {
		for _, frame := range convert.StreamErrorFrames(wire, "Internal server error.") {
			if _, err := w.Write(frame); err != nil {
				break
			}
		}
		return
	}
	payload := convert.FormatError(wire, http.StatusInternalServerError,
		"Internal server error.", "api_error", "internal_error", httpx.RequestIDFrom(r))
	util.WriteJSON(w, http.StatusInternalServerError, payload)
}

func (a *App) handleNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.LogFrom(r).Enabled = true
	payload := convert.FormatError(core.WireForPath(r.URL.Path), http.StatusNotFound,
		"Not Found.", "invalid_request_error", "not_found", httpx.RequestIDFrom(r))
	util.WriteJSON(w, http.StatusNotFound, payload)
}

// configuredProxies lists the proxy URLs the current configuration can use, so
// the pool can drop the clients of providers that were removed.
func configuredProxies(cfg *core.Config) map[string]bool {
	proxies := map[string]bool{"": true}
	for _, provider := range cfg.Providers {
		if provider.Proxy != "" {
			proxies[provider.Proxy] = true
		}
	}
	return proxies
}

// configuredModels lists the model aliases the current configuration serves, so
// the routing memory can drop state for deleted models.
func configuredModels(cfg *core.Config) map[string]bool {
	models := make(map[string]bool, len(cfg.Models))
	for id := range cfg.Models {
		models[id] = true
	}
	return models
}

// ServeHTTP delegates to the current stack.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	state := a.current
	a.mu.RUnlock()
	if state == nil {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	state.handler.ServeHTTP(w, r)
}

// Config returns the latest configuration snapshot.
func (a *App) Config() *core.Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config
}

// Close stops serving and releases the shared upstream connection pool.
func (a *App) Close() {
	a.mu.Lock()
	a.current = nil
	a.mu.Unlock()
	a.pool.Close()
}
