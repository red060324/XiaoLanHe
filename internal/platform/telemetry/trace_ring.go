package telemetry

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	DefaultTraceRingCapacity   = 100
	DefaultTraceInflightCap    = 128
	DefaultTraceInflightTTL    = 5 * time.Minute
	DefaultTraceMaxSpans       = 48
	DefaultTraceCompletedCache = 256
	DefaultTraceMaxAttrs       = 12
	DefaultTraceAttrRunes      = 64
	DefaultTraceRingMaxBytes   = 3 << 20 // 3 MiB hard cap (1 MiB logs + 3 MiB traces <= 4 MiB)
	DefaultTraceQueryLimit     = 50
)

// allowedSpanAttrs enumerates the exact low-cardinality diagnostic span
// attributes emitted across XiaoLanHe's HTTP, Assistant, LightRAG, DeepSearch,
// Web, and Steam boundaries. User queries (e.g. game.query) and raw content are
// strictly excluded.
var allowedSpanAttrs = map[string]bool{
	// HTTP
	"http.method":      true,
	"http.route":       true,
	"http.status_code": true,
	"http.request_id":  true,
	"error.class":      true,
	// Assistant orchestration & synthesis
	"assistant.tier":            true,
	"assistant.route":           true,
	"assistant.skill_id":        true,
	"assistant.response_mode":   true,
	"assistant.evidence_count":  true,
	"assistant.citations_count": true,
	"assistant.fallback_reason": true,
	"replan_units":              true,
	"missing_facets":            true,
	// LightRAG
	"lightrag.mode":    true,
	"lightrag.limit":   true,
	"lightrag.results": true,
	// DeepSearch / ReAct
	"react.turn":           true,
	"react.max_iterations": true,
	"react.turns":          true,
	"react.evidence_count": true,
	"react.stop_reason":    true,
	"react.tool_calls":     true,
	"tool.name":            true,
	"tool.status":          true,
	"evidence.added":       true,
	"max_queries":          true,
	"sub_queries":          true,
	"followup_queries":     true,
	"target_chars":         true,
	"extracted_runes":      true,
	// Web & Steam
	"web.enabled":      true,
	"search.mode":      true,
	"search.provider":  true,
	"search.freshness": true,
	"search.degraded":  true,
	"search.results":   true,
	"fetch.provider":   true,
	"fetch.truncated":  true,
	"fetch.cache_hit":  true,
	"steam.found":      true,
	"steam.app_id":     true,
	"steam.regions":    true,
}

type TraceSpan struct {
	SpanID       string
	ParentSpanID string
	Name         string
	StartTime    time.Time
	EndTime      time.Time
	DurationMs   float64
	Status       string // ok | error
	ErrorClass   string
	Attrs        map[string]string
}

type TraceRecord struct {
	TraceID        string
	RequestID      string
	RootName       string
	Method         string
	Route          string
	HTTPStatus     int
	Status         string // ok | error
	StartTime      time.Time
	EndTime        time.Time
	DurationMs     float64
	SpanCount      int
	TruncatedSpans int
	Spans          []TraceSpan
}

type TraceFilter struct {
	RequestID string
	TraceID   string
	Route     string
	Status    string // all | ok | error
	Limit     int
}

type TraceSnapshot struct {
	Items          []TraceRecord
	TotalBuffered  int
	Capacity       int
	InflightCount  int
	DroppedTotal   uint64
	EstimatedBytes int
}

type inflightTrace struct {
	traceID        string
	spans          []TraceSpan
	truncatedSpans int
	lastUpdated    time.Time
	order          uint64
	bytes          int
}

type storedTrace struct {
	record TraceRecord
	bytes  int
}

type TraceRingBuffer struct {
	mu            sync.RWMutex
	capacity      int
	inflightCap   int
	inflightTTL   time.Duration
	maxSpans      int
	maxBytes      int
	completedCap  int
	ring          []storedTrace
	inflight      map[string]*inflightTrace
	inflightSeq   uint64
	completedRing []string
	completedSet  map[string]struct{}
	droppedTotal  uint64
	ringBytes     int
	inflightBytes int
	now           func() time.Time
}

func NewTraceRingBuffer(capacity int) *TraceRingBuffer {
	if capacity <= 0 {
		capacity = DefaultTraceRingCapacity
	}
	return &TraceRingBuffer{
		capacity:      capacity,
		inflightCap:   DefaultTraceInflightCap,
		inflightTTL:   DefaultTraceInflightTTL,
		maxSpans:      DefaultTraceMaxSpans,
		maxBytes:      DefaultTraceRingMaxBytes,
		completedCap:  DefaultTraceCompletedCache,
		ring:          make([]storedTrace, 0, min(capacity, 32)),
		inflight:      make(map[string]*inflightTrace),
		completedRing: make([]string, 0, 32),
		completedSet:  make(map[string]struct{}),
		now:           time.Now,
	}
}

func (b *TraceRingBuffer) SetClock(now func() time.Time) {
	if b == nil || now == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.now = now
}

func (b *TraceRingBuffer) SetLimits(inflightCap, maxSpans, maxBytes int, ttl time.Duration) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if inflightCap > 0 {
		b.inflightCap = inflightCap
	}
	if maxSpans > 1 {
		b.maxSpans = maxSpans
	}
	if maxBytes > 0 {
		b.maxBytes = maxBytes
	}
	if ttl > 0 {
		b.inflightTTL = ttl
	}
}

func (b *TraceRingBuffer) SweepExpired() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sweepExpiredLocked(b.now())
}

func (b *TraceRingBuffer) RecordSpan(s sdktrace.ReadOnlySpan) {
	if b == nil || s == nil {
		return
	}
	sc := s.SpanContext()
	if !sc.IsValid() {
		return
	}
	traceID := sc.TraceID().String()
	spanID := sc.SpanID().String()
	parentID := ""
	isRoot := true
	if p := s.Parent(); p.IsValid() && !p.IsRemote() {
		parentID = p.SpanID().String()
		isRoot = false
	}

	attrs := filterSpanAttributes(s.Attributes())
	status := "ok"
	errClass := attrs["error.class"]
	if s.Status().Code == codes.Error {
		status = "error"
		if errClass == "" {
			errClass = sanitizeErrorClassLabel(s.Status().Description)
		}
	}
	start := s.StartTime().UTC()
	end := s.EndTime().UTC()
	durMs := float64(end.Sub(start).Microseconds()) / 1000.0
	if durMs < 0 {
		durMs = 0
	}

	span := TraceSpan{
		SpanID:       spanID,
		ParentSpanID: parentID,
		Name:         SanitizeString(s.Name(), 96),
		StartTime:    start,
		EndTime:      end,
		DurationMs:   durMs,
		Status:       status,
		ErrorClass:   errClass,
		Attrs:        attrs,
	}
	b.recordConvertedSpan(traceID, isRoot, span)
}

func (b *TraceRingBuffer) recordConvertedSpan(traceID string, isRoot bool, span TraceSpan) {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	b.sweepExpiredLocked(now)

	// Drop late async child spans arriving after the root trace completed.
	if !isRoot {
		if _, done := b.completedSet[traceID]; done {
			return
		}
	}

	spanBytes := estimateTraceSpanBytes(span)
	entry, exists := b.inflight[traceID]
	if isRoot {
		var childSpans []TraceSpan
		truncated := 0
		if exists {
			// Root slot is permanently reserved because non-root spans stop at maxSpans-1.
			delete(b.inflight, traceID)
			b.inflightBytes -= entry.bytes
			childSpans = entry.spans
			truncated = entry.truncatedSpans
		}

		spans := make([]TraceSpan, 0, len(childSpans)+1)
		spans = append(spans, span)
		spans = append(spans, childSpans...)
		sortTraceSpans(spans, span.SpanID)

		record := buildTraceRecord(traceID, span, spans, truncated)
		recBytes := estimateTraceRecordBytes(record)
		b.markCompletedLocked(traceID)

		for len(b.ring) >= b.capacity || (b.maxBytes > 0 && len(b.ring) > 0 && b.ringBytes+b.inflightBytes+recBytes > b.maxBytes) {
			b.ringBytes -= b.ring[0].bytes
			b.ring[0] = storedTrace{}
			b.ring = b.ring[1:]
			b.droppedTotal++
		}
		for b.maxBytes > 0 && len(b.inflight) > 0 && b.ringBytes+b.inflightBytes+recBytes > b.maxBytes {
			b.evictOldestInflightLocked()
		}
		b.ring = append(b.ring, storedTrace{record: record, bytes: recBytes})
		b.ringBytes += recBytes
		return
	}

	if !exists {
		for len(b.inflight) >= b.inflightCap {
			b.evictOldestInflightLocked()
		}
		b.inflightSeq++
		entry = &inflightTrace{
			traceID:     traceID,
			spans:       make([]TraceSpan, 0, 4),
			lastUpdated: now,
			order:       b.inflightSeq,
			bytes:       96 + len(traceID),
		}
		b.inflight[traceID] = entry
		b.inflightBytes += entry.bytes
	}
	entry.lastUpdated = now

	// Reserve 1 slot permanently for the Root Span that ends last in OnEnd.
	if len(entry.spans) < b.maxSpans-1 {
		entry.spans = append(entry.spans, span)
		entry.bytes += spanBytes
		b.inflightBytes += spanBytes
		b.enforceGlobalByteCapLocked(traceID)
	} else {
		entry.truncatedSpans++
	}
}

func (b *TraceRingBuffer) enforceGlobalByteCapLocked(keepTraceID string) {
	if b.maxBytes <= 0 {
		return
	}
	for b.ringBytes+b.inflightBytes > b.maxBytes {
		if len(b.ring) > 0 {
			b.ringBytes -= b.ring[0].bytes
			b.ring = b.ring[1:]
			b.droppedTotal++
			continue
		}
		if len(b.inflight) > 1 {
			b.evictOldestInflightExceptLocked(keepTraceID)
			continue
		}
		break
	}
}

func (b *TraceRingBuffer) sweepExpiredLocked(now time.Time) int {
	if b.inflightTTL <= 0 || len(b.inflight) == 0 {
		return 0
	}
	evicted := 0
	for id, item := range b.inflight {
		if now.Sub(item.lastUpdated) > b.inflightTTL {
			b.inflightBytes -= item.bytes
			delete(b.inflight, id)
			evicted++
		}
	}
	return evicted
}

func (b *TraceRingBuffer) evictOldestInflightLocked() {
	b.evictOldestInflightExceptLocked("")
}

func (b *TraceRingBuffer) evictOldestInflightExceptLocked(except string) {
	var oldestID string
	var oldestOrder uint64
	first := true
	for id, item := range b.inflight {
		if id == except {
			continue
		}
		if first || item.order < oldestOrder {
			oldestID = id
			oldestOrder = item.order
			first = false
		}
	}
	if !first {
		b.inflightBytes -= b.inflight[oldestID].bytes
		delete(b.inflight, oldestID)
	}
}

func (b *TraceRingBuffer) markCompletedLocked(traceID string) {
	if _, exists := b.completedSet[traceID]; exists {
		return
	}
	if len(b.completedRing) >= b.completedCap {
		oldest := b.completedRing[0]
		b.completedRing = b.completedRing[1:]
		delete(b.completedSet, oldest)
	}
	b.completedRing = append(b.completedRing, traceID)
	b.completedSet[traceID] = struct{}{}
}

func (b *TraceRingBuffer) List(filter TraceFilter) TraceSnapshot {
	if b == nil {
		return TraceSnapshot{}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultTraceQueryLimit
	}
	if limit > b.capacity {
		limit = b.capacity
	}
	reqID := strings.TrimSpace(filter.RequestID)
	traceID := strings.ToLower(strings.TrimSpace(filter.TraceID))
	route := strings.TrimSpace(filter.Route)
	status := strings.ToLower(strings.TrimSpace(filter.Status))

	b.mu.Lock()
	b.sweepExpiredLocked(b.now())
	b.mu.Unlock()

	b.mu.RLock()
	defer b.mu.RUnlock()

	items := make([]TraceRecord, 0, min(limit, len(b.ring)))
	for i := len(b.ring) - 1; i >= 0 && len(items) < limit; i-- {
		rec := b.ring[i].record
		if reqID != "" && rec.RequestID != reqID {
			continue
		}
		if traceID != "" && strings.ToLower(rec.TraceID) != traceID {
			continue
		}
		if route != "" && rec.Route != route {
			continue
		}
		if (status == "ok" || status == "error") && rec.Status != status {
			continue
		}
		items = append(items, cloneTraceRecord(rec, false))
	}

	return TraceSnapshot{
		Items:          items,
		TotalBuffered:  len(b.ring),
		Capacity:       b.capacity,
		InflightCount:  len(b.inflight),
		DroppedTotal:   b.droppedTotal,
		EstimatedBytes: b.ringBytes + b.inflightBytes,
	}
}

func (b *TraceRingBuffer) Get(traceID string) (TraceRecord, bool) {
	if b == nil {
		return TraceRecord{}, false
	}
	target := strings.ToLower(strings.TrimSpace(traceID))
	if target == "" {
		return TraceRecord{}, false
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	for i := len(b.ring) - 1; i >= 0; i-- {
		if strings.ToLower(b.ring[i].record.TraceID) == target {
			return cloneTraceRecord(b.ring[i].record, true), true
		}
	}
	return TraceRecord{}, false
}

func (b *TraceRingBuffer) Stats() (buffered, capacity, inflight int, dropped uint64, estimatedBytes int) {
	if b == nil {
		return 0, 0, 0, 0, 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.ring), b.capacity, len(b.inflight), b.droppedTotal, b.ringBytes + b.inflightBytes
}

func filterSpanAttributes(attrs []attribute.KeyValue) map[string]string {
	if len(attrs) == 0 {
		return nil
	}
	out := make(map[string]string, min(len(attrs), DefaultTraceMaxAttrs))
	for _, kv := range attrs {
		if len(out) >= DefaultTraceMaxAttrs {
			break
		}
		key := string(kv.Key)
		if !allowedSpanAttrs[key] {
			continue
		}
		out[key] = formatSpanAttributeValue(kv.Value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatSpanAttributeValue(v attribute.Value) string {
	switch v.Type() {
	case attribute.BOOL:
		return strconv.FormatBool(v.AsBool())
	case attribute.INT64:
		return strconv.FormatInt(v.AsInt64(), 10)
	case attribute.FLOAT64:
		return strconv.FormatFloat(v.AsFloat64(), 'f', -1, 64)
	case attribute.STRING:
		return SanitizeString(v.AsString(), DefaultTraceAttrRunes)
	default:
		return SanitizeString(fmt.Sprint(v.AsInterface()), DefaultTraceAttrRunes)
	}
}

func buildTraceRecord(traceID string, root TraceSpan, spans []TraceSpan, truncatedSpans int) TraceRecord {
	httpStatus := 0
	if rawStatus := root.Attrs["http.status_code"]; rawStatus != "" {
		if parsed, err := strconv.Atoi(rawStatus); err == nil {
			httpStatus = parsed
		}
	}
	overallStatus := "ok"
	if root.Status == "error" || httpStatus >= 500 {
		overallStatus = "error"
	} else {
		for _, sp := range spans {
			if sp.Status == "error" {
				overallStatus = "error"
				break
			}
		}
	}
	return TraceRecord{
		TraceID:        traceID,
		RequestID:      root.Attrs["http.request_id"],
		RootName:       root.Name,
		Method:         root.Attrs["http.method"],
		Route:          root.Attrs["http.route"],
		HTTPStatus:     httpStatus,
		Status:         overallStatus,
		StartTime:      root.StartTime,
		EndTime:        root.EndTime,
		DurationMs:     root.DurationMs,
		SpanCount:      len(spans),
		TruncatedSpans: truncatedSpans,
		Spans:          spans,
	}
}

func sortTraceSpans(spans []TraceSpan, rootSpanID string) {
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].SpanID == rootSpanID {
			return true
		}
		if spans[j].SpanID == rootSpanID {
			return false
		}
		if !spans[i].StartTime.Equal(spans[j].StartTime) {
			return spans[i].StartTime.Before(spans[j].StartTime)
		}
		return spans[i].SpanID < spans[j].SpanID
	})
}

func cloneTraceRecord(in TraceRecord, includeSpans bool) TraceRecord {
	out := in
	if !includeSpans {
		out.Spans = nil
		return out
	}
	if len(in.Spans) > 0 {
		out.Spans = make([]TraceSpan, len(in.Spans))
		for i, sp := range in.Spans {
			copied := sp
			if len(sp.Attrs) > 0 {
				copied.Attrs = make(map[string]string, len(sp.Attrs))
				for k, v := range sp.Attrs {
					copied.Attrs[k] = v
				}
			}
			out.Spans[i] = copied
		}
	}
	return out
}

func estimateTraceSpanBytes(sp TraceSpan) int {
	total := 160 + len(sp.SpanID) + len(sp.ParentSpanID) + len(sp.Name) + len(sp.Status) + len(sp.ErrorClass)
	for k, v := range sp.Attrs {
		total += 32 + len(k) + len(v)
	}
	return total
}

func estimateTraceRecordBytes(rec TraceRecord) int {
	total := 192 + len(rec.TraceID) + len(rec.RequestID) + len(rec.RootName) + len(rec.Method) + len(rec.Route) + len(rec.Status)
	for _, sp := range rec.Spans {
		total += estimateTraceSpanBytes(sp)
	}
	return total
}

type localRingSpanProcessor struct {
	ring *TraceRingBuffer
}

func NewLocalRingSpanProcessor(ring *TraceRingBuffer) sdktrace.SpanProcessor {
	return &localRingSpanProcessor{ring: ring}
}

func (p *localRingSpanProcessor) OnStart(_ context.Context, _ sdktrace.ReadWriteSpan) {}

func (p *localRingSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	if p != nil && p.ring != nil {
		p.ring.RecordSpan(s)
	}
}

func (p *localRingSpanProcessor) Shutdown(_ context.Context) error   { return nil }
func (p *localRingSpanProcessor) ForceFlush(_ context.Context) error { return nil }
