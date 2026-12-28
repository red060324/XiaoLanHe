package runtime

import (
	"context"
	"testing"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

type spyEvalKnowledgeProvider struct {
	lastInput knowledgeentity.SearchInput
}

func (p *spyEvalKnowledgeProvider) Health(context.Context) (knowledgeentity.Health, error) {
	return knowledgeentity.Health{}, nil
}
func (p *spyEvalKnowledgeProvider) Create(context.Context, string, string) (knowledgeentity.AcceptedDocument, error) {
	return knowledgeentity.AcceptedDocument{}, nil
}
func (p *spyEvalKnowledgeProvider) Track(context.Context, string) (knowledgeentity.Track, error) {
	return knowledgeentity.Track{}, nil
}
func (p *spyEvalKnowledgeProvider) List(context.Context, knowledgeentity.ListInput) (knowledgeentity.DocumentList, error) {
	return knowledgeentity.DocumentList{}, nil
}
func (p *spyEvalKnowledgeProvider) Delete(context.Context, string) (knowledgeentity.DeleteResult, error) {
	return knowledgeentity.DeleteResult{}, nil
}
func (p *spyEvalKnowledgeProvider) Search(_ context.Context, in knowledgeentity.SearchInput) (knowledgeentity.SearchResult, error) {
	p.lastInput = in
	return knowledgeentity.SearchResult{
		Query:    in.Query,
		Provider: "graphiti",
		Mode:     in.Mode,
		Items:    []knowledgeentity.Evidence{{EvidenceID: "gr-1", Kind: "chunk", Text: "ok", SourceKey: "xlh-g-demo-01.txt"}},
	}, nil
}

func TestKnowledgeRunnerAlwaysSetsBypassCacheTrue(t *testing.T) {
	provider := &spyEvalKnowledgeProvider{}
	runner := NewKnowledgeRunner(knowledge.NewService(provider))

	out, err := runner.SearchKnowledge(context.Background(), "百眼魔君", "mix", "black-myth-wukong", "CN", 5)
	if err != nil {
		t.Fatalf("SearchKnowledge err=%v", err)
	}
	if !provider.lastInput.BypassCache {
		t.Fatal("admineval KnowledgeRunner must always set BypassCache=true")
	}
	if len(out.Items) != 1 {
		t.Fatalf("unexpected items: %+v", out.Items)
	}
}
