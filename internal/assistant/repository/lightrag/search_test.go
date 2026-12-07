package lightrag

import (
	"context"
	"strings"
	"testing"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type stubKnowledgeSearcher struct {
	result knowledgeentity.SearchResult
	err    error
}

func (s stubKnowledgeSearcher) Search(_ context.Context, _ knowledgeentity.SearchInput) (knowledgeentity.SearchResult, error) {
	return s.result, s.err
}

func TestSearchAdapterQuotaRerankAndPatchStatusTagging(t *testing.T) {
	searcher := stubKnowledgeSearcher{
		result: knowledgeentity.SearchResult{
			Items: []knowledgeentity.Evidence{
				{Kind: "chunk", SourceKey: "guides/a.md", Text: "chunk 1", Attributes: map[string]string{"patch_version": "1.12", "patch_status": "verified"}},
				{Kind: "chunk", SourceKey: "guides/b.md", Text: "1.10 补丁削弱了出血伤害"},
				{Kind: "chunk", SourceKey: "guides/c.md", Text: "chunk 3"},
				{Kind: "chunk", SourceKey: "guides/d.md", Text: "chunk 4"},
				{Kind: "relationship", SourceKey: "guides/rel.md", Text: "Malenia weak to frost"},
				{Kind: "entity", SourceKey: "guides/ent.md", Text: "Rivers of Blood katana"},
			},
		},
	}

	adapter := NewSearchAdapter(searcher)
	got, err := adapter.SearchEvidence(context.Background(), "elden ring build", "elden-ring", "CN", "hybrid", 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("expected 4 items, got %d", len(got))
	}
	if !strings.Contains(got[0].Content, "patch:1.12 status:verified") {
		t.Fatalf("expected verified patch tag on first item, got %q", got[0].Content)
	}
	if !strings.Contains(got[1].Content, "patch:unknown status:unverified") {
		t.Fatalf("expected unverified patch tag on second item, got %q", got[1].Content)
	}
	hasRel := false
	hasEnt := false
	for _, ev := range got {
		if strings.Contains(ev.Content, "[relationship]") {
			hasRel = true
		}
		if strings.Contains(ev.Content, "[entity]") {
			hasEnt = true
		}
	}
	if !hasRel || !hasEnt {
		t.Fatalf("expected both relationship and entity preserved under limit=4, got %+v", got)
	}
}
