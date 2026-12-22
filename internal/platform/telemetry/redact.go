package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"go.opentelemetry.io/otel/trace"
)

const (
	MaxLogMessageRunes = 256
	MaxLogAttrRunes    = 256
	MaxLogErrorRunes   = 160
	MaxLogAttrs        = 16
	maxSanitizeDepth   = 8
	redactedValue      = "[REDACTED]"
)

var (
	bearerPattern     = regexp.MustCompile(`(?i)\bbearer\s+[^\s,;\"']+`)
	urlUserInfoRegex  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^\s/@]*):([^\s/@]+)@`)
	querySecretRegex  = regexp.MustCompile(`(?i)([?&](?:api_key|apikey|token|access_token|password|passwd|secret|key|signature)=)[^&\s\"']+`)
	apiKeyPrefixRegex = regexp.MustCompile(`\b(?:sk|tvly)-[A-Za-z0-9_-]{8,}\b`)
	kvSecretRegex     = regexp.MustCompile(`(?i)\b(password|passwd|api_key|apikey|authorization|cookie|set-cookie|secret)\s*([:=])\s*(?:"[^"]*"|'[^']*'|[^\s,;\"']+)`)
)

// safeDiagnosticKeys are explicitly exempted from sensitive-key masking so
// bounded operational diagnostics remain visible without weakening value redaction.
var safeDiagnosticKeys = map[string]bool{
	"prompt_version":    true,
	"prompt_tokens":     true,
	"completion_tokens": true,
	"total_tokens":      true,
	"cached_tokens":     true,
	"reasoning_tokens":  true,
	"content_length":    true,
}

var sensitiveKeyTokens = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"api_key",
	"apikey",
	"authorization",
	"cookie",
	"set_cookie",
	"set-cookie",
	"credential",
	"prompt",
	"user_message",
	"message_content",
	"answer",
	"content_text",
	"raw_body",
	"comment",
	"bio",
	"email",
	"phone",
	"dsn",
	"database_url",
	"redis_url",
	"private_key",
}

var exactSensitiveKeys = map[string]bool{
	"content": true,
	"body":    true,
}

func isSensitiveKey(fullKey, leafKey string) bool {
	leaf := strings.ToLower(strings.TrimSpace(leafKey))
	full := strings.ToLower(strings.TrimSpace(fullKey))
	if safeDiagnosticKeys[leaf] || safeDiagnosticKeys[full] {
		return false
	}
	if exactSensitiveKeys[leaf] || exactSensitiveKeys[full] {
		return true
	}
	for _, token := range sensitiveKeyTokens {
		if strings.Contains(leaf, token) || strings.Contains(full, token) {
			return true
		}
	}
	return false
}

// SanitizeString masks known credential patterns, DSNs, sensitive query params,
// and truncates the result to at most maxRunes Unicode code points.
func SanitizeString(raw string, maxRunes int) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, "\r", " "), "\n", " "))
	if s == "" {
		return ""
	}
	s = bearerPattern.ReplaceAllString(s, "Bearer "+redactedValue)
	s = urlUserInfoRegex.ReplaceAllString(s, "${1}"+redactedValue+"@")
	s = querySecretRegex.ReplaceAllString(s, "${1}"+redactedValue)
	s = apiKeyPrefixRegex.ReplaceAllString(s, redactedValue)
	s = kvSecretRegex.ReplaceAllString(s, "${1}${2}"+redactedValue)
	return truncateRunes(s, maxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func isErrorAttrKey(leafKey string) bool {
	k := strings.ToLower(strings.TrimSpace(leafKey))
	return k == "error" || k == "err" || strings.HasSuffix(k, "_error") || strings.HasSuffix(k, ".error")
}

func fullAttrKey(groups []string, key string) string {
	if len(groups) == 0 {
		return key
	}
	if key == "" {
		return strings.Join(groups, ".")
	}
	return strings.Join(groups, ".") + "." + key
}

func sanitizeAttr(groups []string, a slog.Attr, depth int) slog.Attr {
	if a.Equal(slog.Attr{}) {
		return a
	}
	if depth >= maxSanitizeDepth {
		return slog.String(a.Key, "[TRUNCATED]")
	}
	val := a.Value
	if val.Kind() == slog.KindLogValuer {
		return sanitizeAttr(groups, slog.Attr{Key: a.Key, Value: val.Resolve()}, depth+1)
	}
	if val.Kind() == slog.KindGroup {
		nextGroups := groups
		if a.Key != "" {
			nextGroups = append(append([]string(nil), groups...), a.Key)
		}
		children := val.Group()
		sanitized := make([]slog.Attr, 0, len(children))
		for _, child := range children {
			sanitized = append(sanitized, sanitizeAttr(nextGroups, child, depth+1))
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(sanitized...)}
	}
	full := fullAttrKey(groups, a.Key)
	if isSensitiveKey(full, a.Key) {
		return slog.String(a.Key, redactedValue)
	}
	limit := MaxLogAttrRunes
	if isErrorAttrKey(a.Key) {
		limit = MaxLogErrorRunes
	}
	switch val.Kind() {
	case slog.KindBool, slog.KindInt64, slog.KindUint64, slog.KindFloat64, slog.KindTime, slog.KindDuration:
		return a
	case slog.KindString:
		return slog.String(a.Key, SanitizeString(val.String(), limit))
	default:
		// Includes KindAny (error, fmt.Stringer, map, struct, slice, etc.).
		return slog.String(a.Key, SanitizeString(fmt.Sprint(val.Any()), limit))
	}
}

// SanitizeAndEnrichHandler sits at the outermost slog layer so stderr,
// in-process ring buffers, and OTLP log sinks all receive identically redacted
// records enriched with request_id, trace_id, and span_id.
type SanitizeAndEnrichHandler struct {
	next   slog.Handler
	groups []string
}

func NewSanitizeAndEnrichHandler(next slog.Handler) slog.Handler {
	if next == nil {
		return nil
	}
	return &SanitizeAndEnrichHandler{next: next}
}

func (h *SanitizeAndEnrichHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *SanitizeAndEnrichHandler) Handle(ctx context.Context, rec slog.Record) error {
	out := slog.NewRecord(rec.Time, rec.Level, SanitizeString(rec.Message, MaxLogMessageRunes), rec.PC)
	hasReqID := false
	hasTraceID := false
	hasSpanID := false

	rec.Attrs(func(a slog.Attr) bool {
		clean := sanitizeAttr(h.groups, a, 0)
		switch clean.Key {
		case "request_id":
			if len(h.groups) == 0 && clean.Value.String() != "" {
				hasReqID = true
			}
		case "trace_id":
			if len(h.groups) == 0 && clean.Value.String() != "" {
				hasTraceID = true
			}
		case "span_id":
			if len(h.groups) == 0 && clean.Value.String() != "" {
				hasSpanID = true
			}
		}
		out.AddAttrs(clean)
		return true
	})

	if ctx != nil {
		if !hasReqID {
			if reqID := httpx.RequestIDFromContext(ctx); reqID != "" {
				out.AddAttrs(slog.String("request_id", SanitizeString(reqID, 64)))
			}
		}
		if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
			if !hasTraceID {
				out.AddAttrs(slog.String("trace_id", sc.TraceID().String()))
			}
			if !hasSpanID {
				out.AddAttrs(slog.String("span_id", sc.SpanID().String()))
			}
		}
	}
	return h.next.Handle(ctx, out)
}

func (h *SanitizeAndEnrichHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	sanitized := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		sanitized = append(sanitized, sanitizeAttr(h.groups, a, 0))
	}
	return &SanitizeAndEnrichHandler{
		next:   h.next.WithAttrs(sanitized),
		groups: append([]string(nil), h.groups...),
	}
}

func (h *SanitizeAndEnrichHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	nextGroups := append(append([]string(nil), h.groups...), name)
	return &SanitizeAndEnrichHandler{
		next:   h.next.WithGroup(name),
		groups: nextGroups,
	}
}
