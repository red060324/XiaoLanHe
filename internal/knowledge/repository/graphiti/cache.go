package graphiti

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const (
	maxSearchCachePayloadBytes = 32 * 1024
	defaultSearchCacheTTL      = time.Hour
	maxEmptySearchCacheTTL     = 5 * time.Minute
	defaultKBVersionCacheTTL   = 10 * time.Second
)

// SearchCache is the narrow cache and monotonic generation-counter boundary
// implemented by internal/knowledge/repository/redis.
type SearchCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	GetGeneration(ctx context.Context) (string, error)
	BumpGeneration(ctx context.Context) error
}

type cachedSearchPayload struct {
	V     int               `json:"v"`
	Items []entity.Evidence `json:"items"`
}

type inflightSearch struct {
	done         chan struct{}
	result       entity.SearchResult
	queryOutcome string
	err          error
}

// NormalizeSearchCacheQuery performs conservative 4-step exact-cache normalization:
// 1) trim leading/trailing whitespace
// 2) collapse consecutive Unicode whitespace runs into a single ASCII space
// 3) lowercase ASCII letters A-Z only
// 4) strip trailing punctuation runes and spaces
// It never alters Chinese characters, digits, or core stems.
func NormalizeSearchCacheQuery(raw string) string {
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
		trimmedTail := strings.TrimRightFunc(out, func(r rune) bool {
			return unicode.IsSpace(r) || isTrailingCachePunctuation(r)
		})
		if trimmedTail == out {
			break
		}
		out = trimmedTail
	}
	return out
}

func isTrailingCachePunctuation(r rune) bool {
	switch r {
	case '？', '?', '！', '!', '。', '.', '，', ',', '；', ';', '：', ':', '、':
		return true
	default:
		return false
	}
}

func buildSearchCacheKey(kbVersion, normQuery, gameCode, regionCode, mode string, limit int, includeHistorical bool) string {
	payload := strings.Join([]string{
		"v1",
		kbVersion,
		normQuery,
		strings.ToLower(strings.TrimSpace(gameCode)),
		strings.ToUpper(strings.TrimSpace(regionCode)),
		strings.ToLower(strings.TrimSpace(mode)),
		strconv.Itoa(limit),
		strconv.FormatBool(includeHistorical),
	}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func cloneSearchResult(res entity.SearchResult, query string) entity.SearchResult {
	cloned := entity.SearchResult{
		Query:    query,
		Provider: res.Provider,
		Mode:     res.Mode,
		Degraded: res.Degraded,
		Items:    make([]entity.Evidence, len(res.Items)),
	}
	for i, item := range res.Items {
		var attrs map[string]string
		if item.Attributes != nil {
			attrs = make(map[string]string, len(item.Attributes))
			for k, v := range item.Attributes {
				attrs[k] = v
			}
		}
		cloned.Items[i] = entity.Evidence{
			EvidenceID:  item.EvidenceID,
			Kind:        item.Kind,
			Text:        item.Text,
			SourceKey:   item.SourceKey,
			ReferenceID: item.ReferenceID,
			Attributes:  attrs,
		}
	}
	return cloned
}

// CurrentKBVersion returns the hybrid cross-process knowledge version fingerprint
// "{redisGen}:{pgCount}:{pgMaxUpdatedUs}:{pgXorHex}" cached in-process for 10s
// using a lock-free I/O refresh guarded by a monotonic versionEpoch so slow
// refreshes never overwrite an intervening local invalidation.
func (c *Client) CurrentKBVersion(ctx context.Context) (string, error) {
	nowFn := c.now
	if nowFn == nil {
		nowFn = time.Now
	}
	ttl := c.versionCacheTTL
	if ttl <= 0 {
		ttl = defaultKBVersionCacheTTL
	}

	c.versionMu.Lock()
	if c.cachedVersion != "" && nowFn().Sub(c.cachedVersionAt) < ttl {
		ver := c.cachedVersion
		c.versionMu.Unlock()
		return ver, nil
	}
	startEpoch := c.versionEpoch
	c.versionMu.Unlock()

	redisGen := "0"
	if c.searchCache != nil {
		gen, err := c.searchCache.GetGeneration(ctx)
		if err != nil {
			return "", fmt.Errorf("read kb generation: %w", err)
		}
		redisGen = gen
	}

	pgFingerprint := "noprovider"
	if vp, ok := c.store.(knowledgeuc.KnowledgeVersionProvider); ok {
		fp, err := vp.KnowledgeVersion(ctx)
		if err != nil {
			return "", fmt.Errorf("read pg kb version: %w", err)
		}
		pgFingerprint = fp
	}

	combined := redisGen + ":" + pgFingerprint
	c.versionMu.Lock()
	if c.versionEpoch == startEpoch {
		c.cachedVersion = combined
		c.cachedVersionAt = nowFn()
	}
	c.versionMu.Unlock()
	return combined, nil
}

func (c *Client) invalidateKBVersion(ctx context.Context) {
	c.versionMu.Lock()
	c.versionEpoch++
	c.cachedVersion = ""
	c.cachedVersionAt = time.Time{}
	c.versionMu.Unlock()

	if c.searchCache == nil {
		return
	}
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	bumpCtx, cancel := context.WithTimeout(baseCtx, 500*time.Millisecond)
	defer cancel()
	if err := c.searchCache.BumpGeneration(bumpCtx); err != nil && !telemetry.IsTelemetrySuppressed(ctx) {
		slog.WarnContext(ctx, "graphiti kb generation bump failed",
			"event", "graphiti.cache.version_bump",
			"error_class", telemetry.ErrorClass(err),
		)
	}
}

func (c *Client) recordCacheOp(ctx context.Context, outcome string) {
	if telemetry.IsTelemetrySuppressed(ctx) {
		return
	}
	c.metricsRegistry().RecordCacheOperation("kb_search", outcome)
}

func (c *Client) effectiveEmptyCacheTTL() time.Duration {
	if c.searchCacheTTL <= 0 {
		return maxEmptySearchCacheTTL
	}
	return min(c.searchCacheTTL, maxEmptySearchCacheTTL)
}

func encodeSearchCachePayload(items []entity.Evidence) ([]byte, bool) {
	raw, err := json.Marshal(cachedSearchPayload{V: 1, Items: items})
	if err != nil || len(raw) == 0 || len(raw) > maxSearchCachePayloadBytes {
		return nil, false
	}
	return raw, true
}

func decodeSearchCachePayload(raw []byte) ([]entity.Evidence, bool) {
	var payload cachedSearchPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.V != 1 {
		return nil, false
	}
	if payload.Items == nil {
		payload.Items = []entity.Evidence{}
	}
	return payload.Items, true
}
