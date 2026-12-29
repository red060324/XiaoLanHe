package usecase

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

const (
	MaxReplyCachePayloadBytes = 32 * 1024
	defaultReplyCacheTTL      = 30 * time.Minute
	maxWebReplyCacheTTL       = 10 * time.Minute
	replyCacheWriteTimeout    = 500 * time.Millisecond
	cachedStreamChunkRunes    = 512
	emptyReplyFallbackText    = "您好，请再说具体一点，我好帮您。"
)

// ReplyCache is the narrow Clean Architecture cache boundary implemented by
// internal/assistant/repository/redis.
type ReplyCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// ReplyCacheConfig configures exact normalized reply caching on UnifiedAssistant.
type ReplyCacheConfig struct {
	Enabled         bool
	TTL             time.Duration
	WebTTL          time.Duration
	MaxPayloadBytes int
	Model           string
	FastModel       string
	PromptDigest    string
	WebEnabled      bool
	KBVersion       func(ctx context.Context) (string, error)
}

func (c ReplyCacheConfig) withDefaults() ReplyCacheConfig {
	if c.TTL <= 0 {
		c.TTL = defaultReplyCacheTTL
	}
	if c.WebTTL <= 0 {
		c.WebTTL = min(c.TTL, maxWebReplyCacheTTL)
	} else if c.WebTTL > c.TTL {
		c.WebTTL = c.TTL
	}
	if c.WebTTL > maxWebReplyCacheTTL {
		c.WebTTL = maxWebReplyCacheTTL
	}
	if c.MaxPayloadBytes <= 0 || c.MaxPayloadBytes > MaxReplyCachePayloadBytes {
		c.MaxPayloadBytes = MaxReplyCachePayloadBytes
	}
	return c
}

// PromptFingerprint computes a stable SHA-256 hex digest over direct and
// synthesis prompts so prompt updates invalidate exact reply cache keys.
func PromptFingerprint(directPrompt, synthesisPrompt string) string {
	sum := sha256.Sum256([]byte(directPrompt + "\x00" + synthesisPrompt))
	return hex.EncodeToString(sum[:])
}

type cachedReplyPayload struct {
	Usage     json.RawMessage   `json:"usage,omitempty"`
	V         int               `json:"v"`
	Text      string            `json:"text"`
	Model     string            `json:"model"`
	Route     string            `json:"route"`
	Tier      string            `json:"tier"`
	Citations []legacy.Citation `json:"citations,omitempty"`
}

type replyCachePlan struct {
	collector *aiusage.Collector
	key       string
	eligible  bool
	ttl       time.Duration
	route     string
	tier      string
}

// NormalizeExactCacheKeyText performs conservative 4-step exact normalization:
// 1) trim leading/trailing whitespace
// 2) collapse consecutive Unicode whitespace runs into a single ASCII space
// 3) lowercase ASCII letters A-Z only
// 4) strip trailing punctuation runes and whitespace
// It never alters Chinese characters, digits, or core stems.
func NormalizeExactCacheKeyText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	inSpace := false
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		if r >= 'A' && r <= 'Z' {
			b.WriteByte(byte(r + ('a' - 'A')))
		} else {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for len(out) > 0 {
		next := strings.TrimRightFunc(out, func(r rune) bool {
			return unicode.IsSpace(r) || isReplyTrailingPunctuation(r)
		})
		if next == out {
			break
		}
		out = next
	}
	return out
}

func isReplyTrailingPunctuation(r rune) bool {
	switch r {
	case '？', '?', '！', '!', '。', '.', '，', ',', '；', ';', '：', ':', '、':
		return true
	default:
		return false
	}
}

var replyCacheBlockKeywords = []string{
	// Relative time
	"今天", "今日", "现在", "目前", "当前", "今年", "刚出",
	"本周", "本月", "这周", "这个月", "下周", "下个月", "明天", "明日", "昨天", "昨日", "明年",
	// Pricing, discounts, freebies
	"价格", "售价", "多少钱", "史低", "打折", "折扣", "几折", "卖多少",
	"促销", "特惠", "特卖", "优惠", "夏促", "冬促", "秋促", "春促", "黑五",
	"喜加一", "会免", "限免", "免费领",
	// Live status, releases, gacha
	"发售", "什么时候出", "上线时间", "公测", "内测",
	"服务器", "维护", "炸服", "宕机", "在线人数",
	"卡池", "up池", "兑换码", "礼包码",
	// English live/time/price keywords
	"today", "now", "current", "price", "discount", "sale",
	"deal", "freebie", "release date", "server status", "maintenance", "banner", "redeem code",
}

// messageBlocksReplyCache excludes recency-, pricing-, promotion-, and
// live-status-sensitive queries from the shared reply cache while preserving
// evergreen game titles such as 《赛博朋克2077》 / 《地铁2033》 / 《战地2042》
// by using a rolling near-term year window [year-1, year+2].
func messageBlocksReplyCache(message string, now time.Time) bool {
	if messagePrefersRecent(message) {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return true
	}
	for _, kw := range replyCacheBlockKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	year := now.Year()
	if year < 2020 {
		year = 2026
	}
	for y := year - 1; y <= year+2; y++ {
		if strings.Contains(lower, strconv.Itoa(y)) {
			return true
		}
	}
	return false
}

func isNeutralProfile(p entity.Profile) bool {
	if len(p.FavoriteGenres) > 0 ||
		len(p.PreferredPlatforms) > 0 ||
		strings.TrimSpace(p.DefaultRegion) != "" ||
		len(p.PreferredLanguages) > 0 ||
		p.MaxPriceMinor != nil ||
		strings.TrimSpace(p.Currency) != "" {
		return false
	}
	if p.AutoMemoryEnabled && (len(p.Inferred.FavoriteGenres) > 0 || len(p.Inferred.PreferredPlatforms) > 0 || len(p.Inferred.DislikedTags) > 0) {
		return false
	}
	return true
}

func isNeutralWorkingState(w entity.WorkingState) bool {
	if w.PendingDisambiguation != nil {
		return false
	}
	co := w.ConstraintOverrides
	if strings.TrimSpace(co.Hard.Region) != "" ||
		len(co.Hard.Platforms) > 0 ||
		co.Hard.MaxPriceMinor != nil ||
		strings.TrimSpace(co.Hard.Currency) != "" ||
		len(co.SoftGenres) > 0 ||
		len(co.ClearedFields) > 0 {
		return false
	}
	return true
}

func buildReplyCacheKey(normMessage string, cfg ReplyCacheConfig, kbVersion string) string {
	fastModel := strings.TrimSpace(cfg.FastModel)
	if fastModel == "" {
		fastModel = strings.TrimSpace(cfg.Model)
	}
	payload := strings.Join([]string{
		"v1",
		normMessage,
		strings.TrimSpace(cfg.Model),
		fastModel,
		strings.TrimSpace(cfg.PromptDigest),
		strconv.FormatBool(cfg.WebEnabled),
		strings.TrimSpace(kbVersion),
	}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func isEmptyOrFallbackReply(text string) bool {
	trimmed := strings.TrimSpace(text)
	return trimmed == "" || strings.HasPrefix(trimmed, emptyReplyFallbackText)
}

func isValidCachedRoute(route string) bool {
	return route == string(legacy.RouteDirect) || route == string(legacy.RouteEvidence)
}

func encodeReplyCachePayload(text, model, route, tier string, citations []legacy.Citation, maxBytes int, original *aiusage.Original) ([]byte, bool) {
	if isEmptyOrFallbackReply(text) || !isValidCachedRoute(route) {
		return nil, false
	}
	if maxBytes <= 0 || maxBytes > MaxReplyCachePayloadBytes {
		maxBytes = MaxReplyCachePayloadBytes
	}
	payload := cachedReplyPayload{
		V:         1,
		Text:      text,
		Model:     model,
		Route:     route,
		Tier:      tier,
		Citations: cloneCitations(citations),
	}
	if original != nil {
		payload.Usage, _ = json.Marshal(original)
		if raw, err := json.Marshal(payload); err == nil && len(raw) <= maxBytes {
			return raw, true
		}
		payload.Usage = nil
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) == 0 || len(raw) > maxBytes {
		return nil, false
	}
	return raw, true
}

func (p cachedReplyPayload) original() *aiusage.Original {
	var usage aiusage.Original
	if len(p.Usage) == 0 || len(p.Usage) > 512 || json.Unmarshal(p.Usage, &usage) != nil {
		return nil
	}
	// Our extension has one canonical encoding. A missing numeric field
	// must not silently turn into a valid zero via Go's JSON defaults.
	canonical, err := json.Marshal(usage)
	if err != nil || !bytes.Equal(p.Usage, canonical) {
		return nil
	}
	return &usage
}

func decodeReplyCachePayload(raw []byte) (cachedReplyPayload, bool) {
	var p cachedReplyPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return cachedReplyPayload{}, false
	}
	if p.V != 1 || isEmptyOrFallbackReply(p.Text) || !isValidCachedRoute(p.Route) {
		return cachedReplyPayload{}, false
	}
	p.Citations = cloneCitations(p.Citations)
	return p, true
}

func cloneCitations(in []legacy.Citation) []legacy.Citation {
	if len(in) == 0 {
		return nil
	}
	out := make([]legacy.Citation, len(in))
	copy(out, in)
	return out
}

func unitsIncludeAnySource(units []entity.QueryUnit, targets ...entity.QuerySource) bool {
	for _, u := range units {
		for _, src := range u.Sources {
			for _, want := range targets {
				if src == want {
					return true
				}
			}
		}
	}
	return false
}

func evidenceHasAnySource(items []entity.Evidence, sources ...string) bool {
	for _, ev := range items {
		evSrc := strings.ToLower(strings.TrimSpace(ev.Source))
		for _, want := range sources {
			if evSrc == want {
				return true
			}
		}
	}
	return false
}

func splitUTF8Chunks(text string, maxRunes int) []string {
	if text == "" {
		return nil
	}
	if maxRunes <= 0 {
		return []string{text}
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return []string{text}
	}
	chunks := make([]string, 0, (len(runes)+maxRunes-1)/maxRunes)
	for i := 0; i < len(runes); i += maxRunes {
		end := i + maxRunes
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[i:end]))
	}
	return chunks
}

// staticReplayStream serves both Layer 1 static template refusals and exact
// reply cache hits over POST /api/chat/stream with full AnswerStream, Route,
// CitedStream, ProgressedStream, and DegradationStream (&false, nil) contracts,
// without recording real-model TTFT.
type staticReplayStream struct {
	mu         sync.Mutex
	ctx        context.Context
	metrics    *platformmetrics.Registry
	chunks     []string
	index      int
	model      string
	route      string
	tier       string
	skillID    string
	runID      string
	started    time.Time
	citations  []legacy.Citation
	cacheHit   bool
	closed     bool
	eofReached bool
	finishOnce sync.Once
}

func newStaticReplayStream(
	ctx context.Context,
	reg *platformmetrics.Registry,
	text, model, route, tier, skillID, runID string,
	started time.Time,
	citations []legacy.Citation,
	cacheHit bool,
) *staticReplayStream {
	chunks := splitUTF8Chunks(text, cachedStreamChunkRunes)
	return &staticReplayStream{
		ctx:       ctx,
		metrics:   reg,
		chunks:    chunks,
		model:     model,
		route:     route,
		tier:      tier,
		skillID:   skillID,
		runID:     runID,
		started:   started,
		citations: cloneCitations(citations),
		cacheHit:  cacheHit,
	}
}

func (s *staticReplayStream) Model() string { return s.model }
func (s *staticReplayStream) Route() string { return s.route }

func (s *staticReplayStream) Citations() []legacy.Citation {
	return cloneCitations(s.citations)
}

func (s *staticReplayStream) Progress() []legacy.ProgressEvent {
	return nil
}

func (s *staticReplayStream) Degradation() (*bool, []string) {
	d := false
	return &d, nil
}

func (s *staticReplayStream) Recv() (string, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", context.Canceled
	}
	if s.eofReached {
		s.mu.Unlock()
		return "", io.EOF
	}
	if s.index < len(s.chunks) {
		chunk := s.chunks[s.index]
		s.index++
		s.mu.Unlock()
		return chunk, nil
	}
	s.eofReached = true
	s.mu.Unlock()
	s.finish(io.EOF)
	return "", io.EOF
}

func (s *staticReplayStream) Close() {
	s.mu.Lock()
	alreadyEOF := s.eofReached
	s.closed = true
	s.mu.Unlock()
	if !alreadyEOF {
		s.finish(context.Canceled)
	}
}

func (s *staticReplayStream) finish(err error) {
	s.finishOnce.Do(func() {
		outcome := "ok"
		stopReason := "complete"
		errorClass := "none"
		if err != nil && err != io.EOF {
			outcome, stopReason, errorClass = "error", StopReason(err), ErrorClass(err)
		}
		LogRunEventWithMetrics(
			s.ctx,
			s.metrics,
			"assistant.run",
			s.runID,
			"unified_assistant",
			"stream_answer",
			outcome,
			stopReason,
			s.started,
			entity.BudgetUsage{},
			slog.String("error_class", errorClass),
			slog.String("tier", s.tier),
			slog.String("route", s.route),
			slog.String("skill_id", s.skillID),
			slog.Bool("cache_hit", s.cacheHit),
		)
	})
}

var (
	_ legacy.AnswerStream      = (*staticReplayStream)(nil)
	_ legacy.CitedStream       = (*staticReplayStream)(nil)
	_ legacy.ProgressedStream  = (*staticReplayStream)(nil)
	_ legacy.DegradationStream = (*staticReplayStream)(nil)
)
