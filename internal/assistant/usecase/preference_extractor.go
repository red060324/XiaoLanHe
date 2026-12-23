package usecase

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
)

type ExtractionSessionReader interface {
	LoadSessionContextForExtraction(ctx context.Context, sessionID int64, limit int) (userID int64, summary string, recent []entity.Message, err error)
}

type InferredPreferenceStore interface {
	LoadAssistantProfile(ctx context.Context, userID int64) (entity.Profile, bool, error)
	SaveInferredPreferences(ctx context.Context, userID int64, inferred entity.InferredPreferences) (bool, error)
}

type PreferenceExtractorNode interface {
	Extract(ctx context.Context, prior entity.InferredPreferences, summary string, recent []entity.Message) (entity.PreferenceDelta, error)
}

type PreferenceExtractorConfig struct {
	Timeout      time.Duration
	RecentLimit  int
	MaxGenres    int
	MaxPlatforms int
	MaxDisliked  int
}

type PreferenceExtractor struct {
	sessions ExtractionSessionReader
	profiles InferredPreferenceStore
	node     PreferenceExtractorNode
	config   PreferenceExtractorConfig
	now      func() time.Time
}

func NewPreferenceExtractor(
	sessions ExtractionSessionReader,
	profiles InferredPreferenceStore,
	node PreferenceExtractorNode,
	cfg PreferenceExtractorConfig,
) *PreferenceExtractor {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.RecentLimit <= 0 {
		cfg.RecentLimit = 16
	}
	if cfg.MaxGenres <= 0 {
		cfg.MaxGenres = 8
	}
	if cfg.MaxPlatforms <= 0 {
		cfg.MaxPlatforms = 6
	}
	if cfg.MaxDisliked <= 0 {
		cfg.MaxDisliked = 8
	}
	return &PreferenceExtractor{
		sessions: sessions,
		profiles: profiles,
		node:     node,
		config:   cfg,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (e *PreferenceExtractor) PostHook() SessionPostHook {
	return func(ctx context.Context, sessionDBID int64) {
		_ = e.ExtractForSession(ctx, sessionDBID)
	}
}

func (e *PreferenceExtractor) ExtractForSession(ctx context.Context, sessionDBID int64) error {
	if e == nil || e.sessions == nil || e.profiles == nil || e.node == nil || sessionDBID <= 0 {
		return nil
	}
	started := time.Now()
	extractCtx, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()

	userID, summary, recent, err := e.sessions.LoadSessionContextForExtraction(extractCtx, sessionDBID, e.config.RecentLimit)
	if err != nil {
		RecordL3ExtractionContext(extractCtx, "error")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.WarnContext(extractCtx, "assistant l3 preference extraction failed", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "error", "stage", "load_session", "latency_ms", time.Since(started).Milliseconds())
		}
		return err
	}
	if userID <= 0 || len(recent) == 0 {
		RecordL3ExtractionContext(extractCtx, "skipped_anonymous")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.InfoContext(extractCtx, "assistant l3 preference extraction skipped", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "skipped_anonymous", "latency_ms", time.Since(started).Milliseconds())
		}
		return nil
	}

	profile, found, err := e.profiles.LoadAssistantProfile(extractCtx, userID)
	if err != nil {
		RecordL3ExtractionContext(extractCtx, "error")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.WarnContext(extractCtx, "assistant l3 preference extraction failed", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "error", "stage", "load_profile", "latency_ms", time.Since(started).Milliseconds())
		}
		return err
	}
	if !found || !profile.AutoMemoryEnabled {
		RecordL3ExtractionContext(extractCtx, "skipped_opt_out")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.InfoContext(extractCtx, "assistant l3 preference extraction skipped", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "skipped_opt_out", "latency_ms", time.Since(started).Milliseconds())
		}
		return nil
	}

	extracted, err := e.node.Extract(extractCtx, profile.Inferred, summary, recent)
	if err != nil {
		RecordL3ExtractionContext(extractCtx, "error")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.WarnContext(extractCtx, "assistant l3 preference extraction failed", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "error", "stage", "extract_model", "latency_ms", time.Since(started).Milliseconds())
		}
		return err
	}

	now := e.now()
	merged := mergeInferredPreferences(profile.Inferred, extracted, e.config, now)
	saved, err := e.profiles.SaveInferredPreferences(extractCtx, userID, merged)
	if err != nil {
		RecordL3ExtractionContext(extractCtx, "error")
		if !IsTelemetrySuppressed(extractCtx) {
			slog.WarnContext(extractCtx, "assistant l3 preference extraction failed", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", "error", "stage", "save", "latency_ms", time.Since(started).Milliseconds())
		}
		return err
	}
	outcome := "skipped_opt_out_race"
	if saved {
		outcome = "saved"
	}
	RecordL3ExtractionContext(extractCtx, outcome)
	if !IsTelemetrySuppressed(extractCtx) {
		slog.InfoContext(extractCtx, "assistant l3 preference extraction completed", "event", "assistant.l3_extract", "session_id", sessionDBID, "outcome", outcome, "latency_ms", time.Since(started).Milliseconds())
	}
	return nil
}

func mergeInferredPreferences(prior entity.InferredPreferences, delta entity.PreferenceDelta, cfg PreferenceExtractorConfig, now time.Time) entity.InferredPreferences {
	// Bidirectional mutual exclusion:
	// - Adding a tag to DislikedTags automatically evicts it from FavoriteGenres.
	// - Explicitly adding a genre to FavoriteGenres evicts it from DislikedTags
	//   (unless the same turn also added it to DislikedTags, where exclusion wins).
	removeFromGenres := append(append([]string(nil), delta.RemoveGenres...), delta.AddDisliked...)
	effectiveAddGenres := filterOutTags(delta.AddGenres, removeFromGenres)
	removeFromDisliked := append(append([]string(nil), delta.RemoveDisliked...), effectiveAddGenres...)

	return entity.InferredPreferences{
		FavoriteGenres:     applyTagDelta(prior.FavoriteGenres, effectiveAddGenres, removeFromGenres, cfg.MaxGenres),
		PreferredPlatforms: applyTagDelta(prior.PreferredPlatforms, delta.AddPlatforms, delta.RemovePlatforms, cfg.MaxPlatforms),
		DislikedTags:       applyTagDelta(prior.DislikedTags, delta.AddDisliked, removeFromDisliked, cfg.MaxDisliked),
		UpdatedAt:          &now,
	}
}

func tagKeySet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, raw := range items {
		if k := strings.ToLower(strings.TrimSpace(raw)); k != "" {
			set[k] = true
		}
	}
	return set
}

func filterOutTags(items, excluded []string) []string {
	if len(items) == 0 {
		return nil
	}
	blocked := tagKeySet(excluded)
	out := make([]string, 0, len(items))
	for _, raw := range items {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || blocked[strings.ToLower(trimmed)] {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func applyTagDelta(prior, additions, removals []string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	removed := tagKeySet(removals)
	seen := make(map[string]bool, len(prior)+len(additions))
	out := make([]string, 0, limit)
	appendList := func(items []string) {
		for _, raw := range items {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || len([]rune(trimmed)) > 32 {
				continue
			}
			key := strings.ToLower(trimmed)
			if removed[key] || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, trimmed)
			if len(out) >= limit {
				return
			}
		}
	}
	appendList(prior)
	if len(out) < limit {
		appendList(additions)
	}
	return out
}
