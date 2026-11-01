package console

import (
	"net/http"
	"time"

	"github.com/ratsdev/llm-proxy/internal/convert"
	"github.com/ratsdev/llm-proxy/internal/core"
	"github.com/ratsdev/llm-proxy/internal/service"
)

func (h *Handler) handleOverview(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	records := h.recordsFor(user)
	summary, series, byModel, byProvider := service.Summarize(records, time.Now())
	recent := records
	if len(recent) > 8 {
		recent = recent[:8]
	}

	cfg := h.config()
	modelCount := 0
	for _, model := range cfg.Models {
		if user.CanUse(model.ID) {
			modelCount++
		}
	}
	counts := map[string]any{"models": modelCount}
	if user.IsAdmin {
		counts["providers"] = len(cfg.Providers)
	}

	payload := map[string]any{
		"gateway": map[string]any{
			"name":           "llm-proxy",
			"version":        h.version,
			"started_at":     h.startedAt.UTC(),
			"uptime_seconds": int64(time.Since(h.startedAt).Seconds()),
			"converters":     convert.Definitions(),
		},
		"counts":   counts,
		"summary":  summary,
		"series":   series,
		"by_model": byModel,
		"recent":   requestPayloads(recent, user.IsAdmin),
		"history": map[string]any{
			"size":     len(records),
			"capacity": h.services.Traffic.Capacity(),
			"full":     h.services.Traffic.Full(),
		},
	}
	if user.IsAdmin {
		payload["by_provider"] = byProvider
	}
	writeJSON(w, http.StatusOK, payload)
}

// recordsFor scopes the in-memory request window to what the caller may see.
// Administrators see every account; members see only their own requests.
func (h *Handler) recordsFor(user *core.User) []service.Record {
	if user.IsAdmin {
		return h.services.Traffic.Snapshot("")
	}
	return h.services.Traffic.Snapshot(user.ID)
}

func requestPayloads(records []service.Record, includeProvider bool) []service.Record {
	out := make([]service.Record, 0, len(records))
	for _, record := range records {
		out = append(out, recordForViewer(record, includeProvider))
	}
	return out
}

// recordForViewer blanks the provider fields a member may not see. Provider
// names, upstream model IDs and provider IDs are administrator-only, and the
// JSON tags omit the empty fields.
func recordForViewer(record service.Record, includeProvider bool) service.Record {
	if !includeProvider {
		record.Provider = ""
		record.ProviderName = ""
		record.UpstreamModel = ""
	}
	return record
}

func (h *Handler) handleRequests(w http.ResponseWriter, r *http.Request) {
	user, _, ok := h.requireUser(w, r)
	if !ok {
		return
	}

	capacity := h.services.Traffic.Capacity()
	limit := parseInt(r.URL.Query().Get("limit"), defaultLimit, 1, maxLimit)
	offset := parseInt(r.URL.Query().Get("offset"), 0, 0, capacity)
	records := h.recordsFor(user)
	total := len(records)
	if offset >= total {
		records = nil
	} else {
		records = records[offset:]
		if len(records) > limit {
			records = records[:limit]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":    total,
		"offset":   offset,
		"limit":    limit,
		"capacity": capacity,
		"records":  requestPayloads(records, user.IsAdmin),
	})
}
