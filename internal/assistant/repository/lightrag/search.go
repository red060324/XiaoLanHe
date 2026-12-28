package lightrag

import (
	"context"
	"fmt"
	"strings"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
	"go.opentelemetry.io/otel/attribute"
)

// KnowledgeSearcher is the minimal read-only search contract consumed by SearchAdapter.
type KnowledgeSearcher interface {
	Search(ctx context.Context, input knowledgeentity.SearchInput) (knowledgeentity.SearchResult, error)
}

// SearchAdapter exposes only normalized, read-only evidence to the Agent layer.
type SearchAdapter struct{ service KnowledgeSearcher }

func NewSearchAdapter(service KnowledgeSearcher) *SearchAdapter {
	return &SearchAdapter{service: service}
}

// Ensure *knowledge.Service satisfies KnowledgeSearcher at compile time.
var _ KnowledgeSearcher = (*knowledge.Service)(nil)

func (a *SearchAdapter) SearchEvidence(ctx context.Context, query, gameCode, regionCode, mode string, limit int) (evidence []legacy.Evidence, err error) {
	evidence, _, err = a.SearchEvidenceWithMeta(ctx, query, gameCode, regionCode, mode, limit)
	return evidence, err
}

func (a *SearchAdapter) SearchEvidenceWithMeta(ctx context.Context, query, gameCode, regionCode, mode string, limit int) (evidence []legacy.Evidence, degraded bool, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.lightrag.search",
		attribute.String("lightrag.mode", mode),
		attribute.Int("lightrag.limit", limit),
	)
	defer func() {
		span.SetAttributes(attribute.Int("lightrag.results", len(evidence)))
		telemetry.RecordError(span, err)
		span.End()
	}()
	result, err := a.service.Search(ctx, knowledgeentity.SearchInput{
		Query:       query,
		Mode:        knowledgeentity.Mode(mode),
		GameCode:    gameCode,
		RegionCode:  regionCode,
		Limit:       limit,
		BypassCache: legacy.IsCacheBypassed(ctx),
	})
	if err != nil {
		return nil, false, err
	}
	ranked := rerankByKindQuota(result.Items, limit)
	evidence = make([]legacy.Evidence, 0, len(ranked))
	for _, item := range ranked {
		// Official /query/data references identify the managed file_source but do
		// not provide a dereferenceable URL. Keep the verified source key as the
		// citation label instead of fabricating an unsupported admin URL.
		evidence = append(evidence, legacy.Evidence{
			Source:  "lightrag",
			Title:   item.SourceKey,
			Content: annotateEvidenceContent(item),
		})
	}
	return evidence, result.Degraded, nil
}

// rerankByKindQuota ensures chunks, relationships, and entities each receive a
// bounded share of the returned evidence when limit is positive.
func rerankByKindQuota(items []knowledgeentity.Evidence, limit int) []knowledgeentity.Evidence {
	if limit <= 0 || len(items) <= limit {
		return items
	}
	var chunks, rels, entities, other []knowledgeentity.Evidence
	for _, item := range items {
		switch strings.ToLower(strings.TrimSpace(item.Kind)) {
		case "chunk":
			chunks = append(chunks, item)
		case "relationship":
			rels = append(rels, item)
		case "entity":
			entities = append(entities, item)
		default:
			other = append(other, item)
		}
	}
	selected := make([]knowledgeentity.Evidence, 0, limit)
	take := func(src *[]knowledgeentity.Evidence, n int) {
		if n <= 0 || len(*src) == 0 {
			return
		}
		if n > len(*src) {
			n = len(*src)
		}
		selected = append(selected, (*src)[:n]...)
		*src = (*src)[n:]
	}
	chunkQuota := (limit + 1) / 2
	relQuota := limit / 4
	if relQuota == 0 && limit >= 3 {
		relQuota = 1
	}
	entQuota := limit - chunkQuota - relQuota
	take(&chunks, chunkQuota)
	take(&rels, relQuota)
	take(&entities, entQuota)
	for _, bucket := range []*[]knowledgeentity.Evidence{&chunks, &rels, &entities, &other} {
		if len(selected) >= limit {
			break
		}
		take(bucket, limit-len(selected))
	}
	return selected
}

func annotateEvidenceContent(item knowledgeentity.Evidence) string {
	text := strings.TrimSpace(item.Text)
	var tags []string
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	if kind == "relationship" || kind == "entity" {
		tags = append(tags, kind)
	}
	if histTag := historicalTemporalTag(item); histTag != "" {
		tags = append(tags, histTag)
	}
	if patchTag := patchVerificationTag(item); patchTag != "" {
		tags = append(tags, patchTag)
	}
	if len(tags) == 0 {
		return text
	}
	return fmt.Sprintf("[%s] %s", strings.Join(tags, " | "), text)
}

func historicalTemporalTag(item knowledgeentity.Evidence) string {
	if !strings.EqualFold(strings.TrimSpace(item.Attributes["temporal_status"]), "historical") {
		return ""
	}
	parts := []string{"historical"}
	if validAt := strings.TrimSpace(item.Attributes["valid_at"]); validAt != "" {
		parts = append(parts, "valid:"+validAt)
	}
	if invalidAt := strings.TrimSpace(item.Attributes["invalid_at"]); invalidAt != "" {
		parts = append(parts, "invalid:"+invalidAt)
	}
	return strings.Join(parts, " ")
}

func patchVerificationTag(item knowledgeentity.Evidence) string {
	patchVersion := strings.TrimSpace(item.Attributes["patch_version"])
	patchStatus := strings.ToLower(strings.TrimSpace(item.Attributes["patch_status"]))
	if patchVersion != "" {
		if patchStatus == "verified" {
			return fmt.Sprintf("patch:%s status:verified", patchVersion)
		}
		return fmt.Sprintf("patch:%s status:unverified", patchVersion)
	}
	if patchStatus == "verified" || patchStatus == "unverified" {
		return fmt.Sprintf("patch:unknown status:%s", patchStatus)
	}
	lower := strings.ToLower(item.Text)
	for _, kw := range []string{"patch", "版本", "补丁", "热修", "削弱", "加强", "nerf", "buff"} {
		if strings.Contains(lower, kw) {
			return "patch:unknown status:unverified"
		}
	}
	return ""
}
