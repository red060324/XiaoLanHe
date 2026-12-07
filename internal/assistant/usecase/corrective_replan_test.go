package usecase

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type stubCorrectiveReplan struct {
	calls atomic.Int32
	units []entity.QueryUnit
}

func (s *stubCorrectiveReplan) Replan(
	_ context.Context,
	_ string,
	_ []string,
	_ map[entity.QuerySource]string,
	_ map[entity.QuerySource]bool,
	_ map[entity.LightRAGMode]bool,
	_ bool,
	_ *Budget,
) ([]entity.QueryUnit, string, error) {
	s.calls.Add(1)
	return s.units, "", nil
}

type funcLightRAGRetriever struct {
	fn func(ctx context.Context, query, gameCode, regionCode, mode string, limit int) ([]legacy.Evidence, error)
}

func (f funcLightRAGRetriever) SearchEvidence(ctx context.Context, query, gameCode, regionCode, mode string, limit int) ([]legacy.Evidence, error) {
	return f.fn(ctx, query, gameCode, regionCode, mode, limit)
}

func TestUnifiedAssistantRunsSingleCorrectiveReplanOnMissingFacets(t *testing.T) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	reg, err := skill.Load(limit)
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}
	var lightragCalls atomic.Int32
	lr := funcLightRAGRetriever{
		fn: func(_ context.Context, _, _, _, _ string, _ int) ([]legacy.Evidence, error) {
			if lightragCalls.Add(1) == 1 {
				return []legacy.Evidence{{Source: "lightrag", Title: "xlh-1.txt", Content: "双人成行支持双人分屏"}}, nil
			}
			return []legacy.Evidence{{Source: "lightrag", Title: "xlh-2.txt", Content: "联机方式：好友通行证支持跨平台在线联机"}}, nil
		},
	}
	cat := &stubCatalogRetriever{}
	retriever := NewParallelRetriever(cat, lr, nil, nil, ParallelRetrievalConfig{})
	answerer := &stubAnswerer{reply: "双人成行支持好友通行证联机 [ev_2]。"}
	triage := &stubTriage{
		decision: entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierResearch,
			Intent:        "guide",
			SkillID:       "research_guide",
			SkillVersion:  "1.0.0",
			ResolvedQuery: "双人成行联机方式",
			ResponseMode:  "qa",
			Units: []entity.QueryUnit{{
				ID:             "u1",
				Text:           "双人成行",
				Sources:        []entity.QuerySource{entity.SourceLightRAG},
				LightRAGMode:   entity.LightRAGHybrid,
				Freshness:      "evergreen",
				RequiredFacets: []string{"联机方式"},
			}},
		},
	}
	replan := &stubCorrectiveReplan{
		units: []entity.QueryUnit{{
			ID:             "u_retry_1",
			Text:           "双人成行 联机方式 好友通行证",
			Sources:        []entity.QuerySource{entity.SourceLightRAG},
			LightRAGMode:   entity.LightRAGHybrid,
			Freshness:      "evergreen",
			RequiredFacets: []string{"联机方式"},
		}},
	}

	ua, err := NewUnifiedAssistant(triage, retriever, cat, answerer, reg, &stubProfileStore{}, UnifiedConfig{Limit: limit})
	if err != nil {
		t.Fatalf("new unified assistant: %v", err)
	}
	ua.WithCorrectiveReplan(replan)

	resp, err := ua.Generate(context.Background(), legacy.AssistantInput{SessionKey: "sess-replan", Message: "双人成行怎么联机？", UserID: 1})
	if err != nil {
		t.Fatalf("generate failed: %v", err)
	}
	if replan.calls.Load() != 1 {
		t.Fatalf("expected exactly 1 corrective replan call, got %d", replan.calls.Load())
	}
	if len(answerer.lastReq.Evidence) != 2 {
		t.Fatalf("expected 2 merged evidence items, got %d", len(answerer.lastReq.Evidence))
	}
	for _, note := range answerer.lastReq.Notes {
		if strings.Contains(note, "缺少可靠证据") {
			t.Fatalf("expected missing facets cleared after corrective pass, got note %q", note)
		}
	}
	if !strings.Contains(resp.Text, "[ev_2]") {
		t.Fatalf("expected answer to retain valid citation, got %q", resp.Text)
	}
}
