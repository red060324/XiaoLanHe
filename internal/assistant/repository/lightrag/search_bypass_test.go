package lightrag

import (
	"context"
	"testing"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type spyKnowledgeSearcher struct {
	lastInput knowledgeentity.SearchInput
	degraded  bool
}

func (s *spyKnowledgeSearcher) Search(_ context.Context, in knowledgeentity.SearchInput) (knowledgeentity.SearchResult, error) {
	s.lastInput = in
	return knowledgeentity.SearchResult{
		Query:    in.Query,
		Provider: "graphiti",
		Mode:     in.Mode,
		Degraded: s.degraded,
		Items:    []knowledgeentity.Evidence{{EvidenceID: "gr-1", Kind: "chunk", Text: "guide", SourceKey: "xlh-g-demo-01.txt"}},
	}, nil
}

func TestSearchAdapterPropagatesBypassAndDegraded(t *testing.T) {
	spy := &spyKnowledgeSearcher{degraded: true}
	adapter := NewSearchAdapter(spy)

	// Without bypass context -> BypassCache=false, Degraded=true propagated.
	items, degraded, err := adapter.SearchEvidenceWithMeta(context.Background(), "boss", "demo", "CN", "mix", 5)
	if err != nil || len(items) != 1 || !degraded || spy.lastInput.BypassCache {
		t.Fatalf("without bypass: len=%d degraded=%v bypass=%v err=%v", len(items), degraded, spy.lastInput.BypassCache, err)
	}

	// With legacy.WithCacheBypass -> BypassCache=true propagated.
	spy.degraded = false
	ctx := legacy.WithCacheBypass(context.Background())
	items, degraded, err = adapter.SearchEvidenceWithMeta(ctx, "boss", "demo", "CN", "mix", 5)
	if err != nil || len(items) != 1 || degraded || !spy.lastInput.BypassCache {
		t.Fatalf("with bypass: len=%d degraded=%v bypass=%v err=%v", len(items), degraded, spy.lastInput.BypassCache, err)
	}
}
