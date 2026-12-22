package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	DefaultLogRingCapacity = 300
	DefaultLogRingMaxBytes = 1 << 20 // 1 MiB hard cap
	DefaultLogQueryLimit   = 100
)

type LogEntry struct {
	Seq       uint64
	Timestamp time.Time
	Level     string
	Message   string
	Event     string
	RequestID string
	TraceID   string
	SpanID    string
	Attrs     map[string]string
}

type LogFilter struct {
	Level     string // all, info, warn, error
	RequestID string
	TraceID   string
	Event     string
	Limit     int
}

type LogSnapshot struct {
	Items          []LogEntry
	TotalBuffered  int
	Capacity       int
	DroppedTotal   uint64
	EstimatedBytes int
}

type storedLogEntry struct {
	entry LogEntry
	bytes int
}

type LogRingBuffer struct {
	mu             sync.RWMutex
	capacity       int
	maxBytes       int
	items          []storedLogEntry
	seq            uint64
	droppedTotal   uint64
	estimatedBytes int
	now            func() time.Time
}

func NewLogRingBuffer(capacity int) *LogRingBuffer {
	if capacity <= 0 {
		capacity = DefaultLogRingCapacity
	}
	return &LogRingBuffer{
		capacity: capacity,
		maxBytes: DefaultLogRingMaxBytes,
		items:    make([]storedLogEntry, 0, min(capacity, 64)),
		now:      time.Now,
	}
}

func (b *LogRingBuffer) SetMaxBytes(maxBytes int) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if maxBytes > 0 {
		b.maxBytes = maxBytes
	}
}

func (b *LogRingBuffer) Push(entry LogEntry) {
	if b == nil {
		return
	}
	// Self-observation noise suppression: routine 200 INFO/DEBUG observability
	// access logs are excluded so refreshing /admin/observability never flushes
	// real operational logs, while WARN/ERROR failures remain visible.
	if entry.Event == "admin.observability" && (entry.Level == "INFO" || entry.Level == "DEBUG") {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if entry.Timestamp.IsZero() {
		entry.Timestamp = b.now().UTC()
	} else {
		entry.Timestamp = entry.Timestamp.UTC()
	}
	entry.Message = truncateRunes(entry.Message, MaxLogMessageRunes)
	entry.Event = truncateRunes(entry.Event, 64)
	entry.RequestID = truncateRunes(entry.RequestID, 64)
	entry.TraceID = truncateRunes(entry.TraceID, 64)
	entry.SpanID = truncateRunes(entry.SpanID, 32)
	entry.Attrs = cloneAndBoundAttrs(entry.Attrs)

	b.seq++
	entry.Seq = b.seq
	size := estimateLogEntryBytes(entry)

	for len(b.items) >= b.capacity || (b.maxBytes > 0 && len(b.items) > 0 && b.estimatedBytes+size > b.maxBytes) {
		b.estimatedBytes -= b.items[0].bytes
		b.items[0] = storedLogEntry{}
		b.items = b.items[1:]
		b.droppedTotal++
	}
	b.items = append(b.items, storedLogEntry{entry: entry, bytes: size})
	b.estimatedBytes += size
}

func (b *LogRingBuffer) Query(filter LogFilter) LogSnapshot {
	if b == nil {
		return LogSnapshot{}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = DefaultLogQueryLimit
	}
	if limit > b.capacity {
		limit = b.capacity
	}
	minLevel := parseLevelThreshold(filter.Level)
	reqID := strings.TrimSpace(filter.RequestID)
	traceID := strings.ToLower(strings.TrimSpace(filter.TraceID))
	event := strings.TrimSpace(filter.Event)

	b.mu.RLock()
	defer b.mu.RUnlock()

	result := make([]LogEntry, 0, min(limit, len(b.items)))
	for i := len(b.items) - 1; i >= 0 && len(result) < limit; i-- {
		item := b.items[i].entry
		if levelRank(item.Level) < minLevel {
			continue
		}
		if reqID != "" && item.RequestID != reqID {
			continue
		}
		if traceID != "" && strings.ToLower(item.TraceID) != traceID {
			continue
		}
		if event != "" && item.Event != event && !strings.HasPrefix(item.Event, event+".") {
			continue
		}
		result = append(result, cloneLogEntry(item))
	}

	return LogSnapshot{
		Items:          result,
		TotalBuffered:  len(b.items),
		Capacity:       b.capacity,
		DroppedTotal:   b.droppedTotal,
		EstimatedBytes: b.estimatedBytes,
	}
}

func (b *LogRingBuffer) Stats() (buffered, capacity int, dropped uint64, estimatedBytes int) {
	if b == nil {
		return 0, 0, 0, 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.items), b.capacity, b.droppedTotal, b.estimatedBytes
}

func cloneAndBoundAttrs(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, min(len(in), MaxLogAttrs))
	for k, v := range in {
		if len(out) >= MaxLogAttrs {
			break
		}
		limit := MaxLogAttrRunes
		if isErrorAttrKey(k) {
			limit = MaxLogErrorRunes
		}
		out[truncateRunes(k, 64)] = truncateRunes(v, limit)
	}
	return out
}

func cloneLogEntry(in LogEntry) LogEntry {
	out := in
	if len(in.Attrs) > 0 {
		out.Attrs = make(map[string]string, len(in.Attrs))
		for k, v := range in.Attrs {
			out.Attrs[k] = v
		}
	}
	return out
}

func estimateLogEntryBytes(e LogEntry) int {
	total := 160 + len(e.Level) + len(e.Message) + len(e.Event) + len(e.RequestID) + len(e.TraceID) + len(e.SpanID)
	for k, v := range e.Attrs {
		total += 32 + len(k) + len(v)
	}
	return total
}

func parseLevelThreshold(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "error":
		return 3
	case "warn", "warning":
		return 2
	case "info":
		return 1
	default:
		return 0
	}
}

func levelRank(level string) int {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ERROR":
		return 3
	case "WARN":
		return 2
	case "INFO":
		return 1
	default:
		return 0
	}
}

type ringBufferSlogHandler struct {
	ring   *LogRingBuffer
	attrs  []slog.Attr
	groups []string
}

func newRingBufferSlogHandler(ring *LogRingBuffer) slog.Handler {
	if ring == nil {
		return nil
	}
	return &ringBufferSlogHandler{ring: ring}
}

func (h *ringBufferSlogHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return h != nil && h.ring != nil
}

type suppressInfoLogRingKey struct{}

// WithSuppressInfoLogRing marks a request context (e.g. /api/admin/observability/*)
// so routine INFO/DEBUG logs emitted by downstream dependency probes do not
// pollute the in-process LogRingBuffer, while WARN/ERROR failures still enter.
func WithSuppressInfoLogRing(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, suppressInfoLogRingKey{}, true)
}

func ShouldSuppressInfoLogRing(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(suppressInfoLogRingKey{}).(bool)
	return v
}

func (h *ringBufferSlogHandler) Handle(ctx context.Context, rec slog.Record) error {
	if h == nil || h.ring == nil {
		return nil
	}
	if rec.Level < slog.LevelWarn && ShouldSuppressInfoLogRing(ctx) {
		return nil
	}
	entry := LogEntry{
		Timestamp: rec.Time,
		Level:     normalizeSlogLevel(rec.Level),
		Message:   rec.Message,
		Attrs:     make(map[string]string),
	}

	addAttr := func(groups []string, a slog.Attr) {
		flattenIntoLogEntry(&entry, groups, a, 0)
	}
	for _, a := range h.attrs {
		addAttr(nil, a)
	}
	rec.Attrs(func(a slog.Attr) bool {
		addAttr(h.groups, a)
		return true
	})
	if len(entry.Attrs) == 0 {
		entry.Attrs = nil
	}
	h.ring.Push(entry)
	return nil
}

func (h *ringBufferSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	combined := append([]slog.Attr(nil), h.attrs...)
	for _, a := range attrs {
		if len(h.groups) > 0 {
			combined = append(combined, wrapWithGroups(h.groups, a))
		} else {
			combined = append(combined, a)
		}
	}
	return &ringBufferSlogHandler{
		ring:   h.ring,
		attrs:  combined,
		groups: append([]string(nil), h.groups...),
	}
}

func (h *ringBufferSlogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &ringBufferSlogHandler{
		ring:   h.ring,
		attrs:  append([]slog.Attr(nil), h.attrs...),
		groups: append(append([]string(nil), h.groups...), name),
	}
}

func wrapWithGroups(groups []string, a slog.Attr) slog.Attr {
	cur := a
	for i := len(groups) - 1; i >= 0; i-- {
		cur = slog.Group(groups[i], cur)
	}
	return cur
}

func flattenIntoLogEntry(entry *LogEntry, groups []string, a slog.Attr, depth int) {
	if a.Equal(slog.Attr{}) || depth >= maxSanitizeDepth {
		return
	}
	val := a.Value
	if val.Kind() == slog.KindLogValuer {
		flattenIntoLogEntry(entry, groups, slog.Attr{Key: a.Key, Value: val.Resolve()}, depth+1)
		return
	}
	if val.Kind() == slog.KindGroup {
		nextGroups := groups
		if a.Key != "" {
			nextGroups = append(append([]string(nil), groups...), a.Key)
		}
		for _, child := range val.Group() {
			flattenIntoLogEntry(entry, nextGroups, child, depth+1)
		}
		return
	}
	full := fullAttrKey(groups, a.Key)
	if full == "" {
		return
	}
	strVal := formatSlogValue(val)
	switch a.Key {
	case "event":
		if len(groups) == 0 {
			entry.Event = strVal
			return
		}
	case "request_id":
		if entry.RequestID == "" {
			entry.RequestID = strVal
			return
		}
	case "trace_id":
		if entry.TraceID == "" {
			entry.TraceID = strVal
			return
		}
	case "span_id":
		if entry.SpanID == "" {
			entry.SpanID = strVal
			return
		}
	}
	if len(entry.Attrs) >= MaxLogAttrs {
		return
	}
	entry.Attrs[full] = strVal
}

func formatSlogValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(v.Any())
	}
}

func normalizeSlogLevel(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARN"
	case level >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}
