package service

import (
	"net/http"
	"sort"
	"sync"
	"time"
)

// DefaultCapacity is the number of completed model requests kept in memory.
const DefaultCapacity = 5000

// Record is one completed model request kept in the in-memory window that
// feeds the console dashboard and request log.
type Record struct {
	Time          time.Time `json:"time"`
	RequestID     string    `json:"request_id"`
	User          string    `json:"user"`
	Model         string    `json:"model"`
	ModelName     string    `json:"model_name"`
	Provider      string    `json:"provider,omitempty"`
	ProviderName  string    `json:"provider_name,omitempty"`
	UpstreamModel string    `json:"upstream_model,omitempty"`
	Inbound       string    `json:"inbound"`
	Upstream      string    `json:"upstream"`
	Stream        bool      `json:"stream"`
	Status        int       `json:"status"`
	DurationMS    int64     `json:"duration_ms"`
	// TTFTMS is the time from request start to the first response byte, which
	// for a stream is effectively time-to-first-token. Zero means nothing was
	// written, so no latency sample exists for this record.
	TTFTMS       int64 `json:"ttft_ms"`
	InputTokens  int   `json:"input_tokens"`
	OutputTokens int   `json:"output_tokens"`
	TotalTokens  int   `json:"total_tokens"`
}

// Breakdown aggregates one model or provider.
type Breakdown struct {
	Name          string  `json:"name"`
	Requests      int     `json:"requests"`
	Errors        int     `json:"errors"`
	TotalTokens   int     `json:"total_tokens"`
	AvgDurationMS float64 `json:"avg_duration_ms"`
	AvgTTFTMS     float64 `json:"avg_ttft_ms"`
	AvgOutputTPS  float64 `json:"avg_output_tps"`

	timing latency
}

// Summary is the dashboard's aggregate over the in-memory window.
type Summary struct {
	Requests      int     `json:"requests"`
	Errors        int     `json:"errors"`
	Success       int     `json:"success"`
	SuccessRate   float64 `json:"success_rate"`
	InputTokens   int     `json:"input_tokens"`
	OutputTokens  int     `json:"output_tokens"`
	TotalTokens   int     `json:"total_tokens"`
	AvgDurationMS float64 `json:"avg_duration_ms"`
	AvgTTFTMS     float64 `json:"avg_ttft_ms"`
	AvgOutputTPS  float64 `json:"avg_output_tps"`

	timing latency
}

// SeriesBucket is one hour of the 24-hour activity series.
type SeriesBucket struct {
	Start       time.Time `json:"start"`
	Requests    int       `json:"requests"`
	Errors      int       `json:"errors"`
	TotalTokens int       `json:"total_tokens"`
}

// latency accumulates streaming latency samples. Time-to-first-token and the
// decode rate only make sense while a reply is generated incrementally: a
// buffered JSON reply arrives as one write, so the gateway records no TTFT for
// it and these accumulators skip records without one.
type latency struct {
	ttftMS    int64
	ttftCount int
	genTokens int
	genTimeMS int64
}

func (t *latency) add(record Record) {
	if record.Status >= http.StatusBadRequest {
		return
	}
	if record.TTFTMS <= 0 || record.DurationMS <= record.TTFTMS {
		return
	}
	t.ttftMS += record.TTFTMS
	t.ttftCount++
	if record.OutputTokens > 0 {
		t.genTokens += record.OutputTokens
		t.genTimeMS += record.DurationMS - record.TTFTMS
	}
}

func (t latency) avgTTFT() float64 {
	if t.ttftCount == 0 {
		return 0
	}
	return float64(t.ttftMS) / float64(t.ttftCount)
}

func (t latency) outputTPS() float64 {
	if t.genTimeMS <= 0 || t.genTokens == 0 {
		return 0
	}
	return float64(t.genTokens) / (float64(t.genTimeMS) / 1000)
}

// Traffic is the bounded, in-memory request window shared by the proxy and the
// console. It survives configuration reloads and resets on process restart.
type Traffic struct {
	mu       sync.Mutex
	records  []Record
	next     int
	capacity int
}

// NewTraffic builds a window with the given capacity.
func NewTraffic(capacity int) *Traffic {
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	return &Traffic{records: make([]Record, 0, capacity), capacity: capacity}
}

// Record appends one completed request, evicting the oldest entry when full.
func (t *Traffic) Record(record Record) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.records) < t.capacity {
		t.records = append(t.records, record)
		return
	}
	t.records[t.next] = record
	t.next = (t.next + 1) % t.capacity
}

// Full reports whether the window has started evicting records.
func (t *Traffic) Full() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.records) >= t.capacity
}

// Capacity reports the maximum number of retained records.
func (t *Traffic) Capacity() int { return t.capacity }

// Snapshot returns the shared request history newest-first. A non-empty userID
// keeps only that account's records, which is what a member sees; the filter
// runs while collecting, so the caller never copies traffic it may not read.
func (t *Traffic) Snapshot(userID string) []Record {
	t.mu.Lock()
	defer t.mu.Unlock()

	size := len(t.records)
	out := make([]Record, 0, size)
	for offset := 0; offset < size; offset++ {
		record := t.records[(t.next+size-offset-1)%size]
		if userID != "" && record.User != userID {
			continue
		}
		out = append(out, record)
	}
	return out
}

// Summarize aggregates the window into the dashboard summary, the 24-hour
// series, and per-model and per-provider breakdowns.
func Summarize(records []Record, now time.Time) (Summary, []SeriesBucket, []Breakdown, []Breakdown) {
	start := now.Truncate(time.Hour).Add(-23 * time.Hour)
	buckets := make([]SeriesBucket, 24)
	for index := range buckets {
		buckets[index].Start = start.Add(time.Duration(index) * time.Hour)
	}

	summary := Summary{Requests: len(records)}
	modelStats := make(map[string]*Breakdown)
	providerStats := make(map[string]*Breakdown)
	var totalDuration int64

	for _, record := range records {
		if record.Status >= http.StatusBadRequest {
			summary.Errors++
		}
		summary.InputTokens += record.InputTokens
		summary.OutputTokens += record.OutputTokens
		summary.TotalTokens += record.TotalTokens
		totalDuration += record.DurationMS
		summary.timing.add(record)

		if !record.Time.Before(start) {
			index := int(record.Time.Sub(start) / time.Hour)
			if index >= 0 && index < len(buckets) {
				buckets[index].Requests++
				buckets[index].TotalTokens += record.TotalTokens
				if record.Status >= http.StatusBadRequest {
					buckets[index].Errors++
				}
			}
		}

		addBreakdown(modelStats, record.Model, record.ModelName, "No model", record)
		addBreakdown(providerStats, record.Provider, record.ProviderName, "No provider", record)
	}

	summary.Success = summary.Requests - summary.Errors
	if summary.Requests > 0 {
		summary.SuccessRate = float64(summary.Success) / float64(summary.Requests) * 100
		summary.AvgDurationMS = float64(totalDuration) / float64(summary.Requests)
	}
	summary.AvgTTFTMS = summary.timing.avgTTFT()
	summary.AvgOutputTPS = summary.timing.outputTPS()
	return summary, buckets, sortedBreakdowns(modelStats), sortedBreakdowns(providerStats)
}

// addBreakdown aggregates by canonical ID while labeling the group with the
// human-readable name, so two entries that share a name stay separate. An empty
// ID falls back to emptyLabel so the row is still identifiable.
func addBreakdown(stats map[string]*Breakdown, id, name, emptyLabel string, record Record) {
	if id == "" {
		id = emptyLabel
	}
	if name == "" {
		name = id
	}
	entry, ok := stats[id]
	if !ok {
		entry = &Breakdown{Name: name}
		stats[id] = entry
	}
	entry.Requests++
	entry.TotalTokens += record.TotalTokens
	entry.AvgDurationMS += float64(record.DurationMS)
	entry.timing.add(record)
	if record.Status >= http.StatusBadRequest {
		entry.Errors++
	}
}

func sortedBreakdowns(stats map[string]*Breakdown) []Breakdown {
	out := make([]Breakdown, 0, len(stats))
	for _, entry := range stats {
		if entry.Requests > 0 {
			entry.AvgDurationMS /= float64(entry.Requests)
		}
		entry.AvgTTFTMS = entry.timing.avgTTFT()
		entry.AvgOutputTPS = entry.timing.outputTPS()
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests != out[j].Requests {
			return out[i].Requests > out[j].Requests
		}
		return out[i].Name < out[j].Name
	})
	return out
}
