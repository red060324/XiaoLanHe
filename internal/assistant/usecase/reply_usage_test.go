package usecase

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	adapter "github.com/red060324/XiaoLanHe/internal/adapter/eino"
	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	pm "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type usageModel struct{ broken, missing bool }

func (m *usageModel) message() *schema.Message {
	msg := &schema.Message{Content: "test reply"}
	if !m.missing {
		msg.ResponseMeta = &schema.ResponseMeta{Usage: &schema.TokenUsage{PromptTokens: 90, CompletionTokens: 10, TotalTokens: 100}}
	}
	return msg
}
func (m *usageModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return m.message(), nil
}
func (m *usageModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) { return m, nil }
func (m *usageModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	r, w := schema.Pipe[*schema.Message](2)
	w.Send(m.message(), nil)
	if m.broken {
		w.Send(nil, errors.New("upstream read error"))
	}
	w.Close()
	return r, nil
}

type measuredTriage struct {
	model    model.BaseChatModel
	research bool
}

func (m *measuredTriage) Triage(ctx context.Context, _, _ string, _ entity.WorkingState, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, b *Budget) (entity.TriageDecision, string, error) {
	if err := b.TakeModel(ctx); err != nil {
		return entity.TriageDecision{}, "", err
	}
	_, err := m.model.Generate(ctx, nil)
	d := entity.TriageDecision{SchemaVersion: 2, Tier: entity.TierDirect, SkillID: "generic_qa", SkillVersion: "1.0.0", ResponseMode: "direct", ResolvedQuery: "你好"}
	if m.research {
		d.Tier = entity.TierResearch
		d.SkillID = "research_guide"
		d.ResponseMode = "qa"
		d.ResolvedQuery = "百眼魔君怎么打"
		d.Units = []entity.QueryUnit{{ID: "q1", Text: "百眼魔君", Sources: []entity.QuerySource{entity.SourceLightRAG}, Freshness: "stable"}}
	}
	return d, "", err
}

func measuredAssistant(t *testing.T, reg *pm.Registry, provider *usageModel, research bool, cache ReplyCache) *UnifiedAssistant {
	t.Helper()
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	skills, err := skill.Load(limit)
	if err != nil {
		t.Fatal(err)
	}
	triage := &measuredTriage{model: adapter.ObserveModelRole(provider, reg, aiusage.Structured), research: research}
	ans := adapter.NewModelNodes(adapter.ObserveModelRole(provider, reg, aiusage.Answer), aiusage.Model, "direct", "synthesis")
	kb := &spyDegradedKB{items: []legacy.Evidence{{Source: "lightrag", Title: "guide.txt", Content: "破除金光"}}}
	a, err := NewUnifiedAssistant(triage, NewParallelRetriever(&stubCatalogRetriever{}, kb, nil, nil, ParallelRetrievalConfig{}), &stubCatalogRetriever{}, ans, skills, &stubProfileStore{}, UnifiedConfig{Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	return a.WithMetrics(reg).WithReplyCache(cache, ReplyCacheConfig{Enabled: true, Model: aiusage.Model, KBVersion: func(context.Context) (string, error) { return "v1", nil }})
}

func readMeasuredStream(t *testing.T, a *UnifiedAssistant, in legacy.AssistantInput) string {
	t.Helper()
	st, err := a.Stream(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var out strings.Builder
	for {
		chunk, err := st.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(chunk)
	}
	return out.String()
}

func TestReplyUsageRealModelAdapter(t *testing.T) {
	for _, tc := range []struct {
		name                                           string
		broken, missing, unpriced, research, syncWrite bool
	}{
		{name: "T0 stream"},
		{name: "T0 sync", syncWrite: true},
		{name: "T2 stream", research: true},
		{name: "T2 sync", research: true, syncWrite: true},
		{name: "missing usage", missing: true},
		{name: "unknown price", unpriced: true},
		{name: "upstream error", broken: true},
		{name: "unpriced upstream error", unpriced: true, broken: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := pm.NewRegistry()
			if !tc.unpriced {
				reg.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "")
			}
			cache := newInMemoryReplyCache()
			a := measuredAssistant(t, reg, &usageModel{broken: tc.broken, missing: tc.missing}, tc.research, cache)
			in := legacy.AssistantInput{Message: "你好"}
			if tc.research {
				in.Message = "黑神话悟空百眼魔君怎么打"
			}
			generate := func() string {
				ans, err := a.Generate(context.Background(), in)
				if err != nil {
					t.Fatal(err)
				}
				return ans.Text
			}
			first, next := func() string { return readMeasuredStream(t, a, in) }, generate
			if tc.syncWrite {
				first, next = next, first
			}
			body := first()
			if tc.broken {
				if cache.setCalls != 0 || reg.Snapshot().AIUsage.Total.Failed != 1 {
					t.Fatalf("upstream failed but wrote %d cache entries", cache.setCalls)
				}
				return
			}
			if cache.setCalls != 1 || body == "" || next() != body {
				t.Fatalf("cache writes %d, response replay mismatch", cache.setCalls)
			}
			snap := reg.Snapshot()
			if snap.Assistant.ReplyCacheHit != 1 || snap.AIUsage.Total.Attempts != 2 {
				t.Fatal("expected 2 cold calls and one hit")
			}
			if tc.missing || tc.unpriced {
				if snap.AIUsage.UnpricedHits != 1 || snap.AIUsage.ReplySavings.Samples != 0 {
					t.Fatal("invalid price sample")
				}
			} else if snap.AIUsage.ReplySavings.Samples != 1 || snap.AIUsage.ReplySavings.Nano != 198000 || snap.AIUsage.Total.Priced.Nano != 198000 {
				t.Fatalf("wrong call attribution %+v", snap.AIUsage.ReplySavings)
			}
		})
	}
}

func TestReplyUsageMetadataIsOptionalAndBounded(t *testing.T) {
	c := &aiusage.Collector{}
	c.Begin(aiusage.Answer, false)
	c.Finish(aiusage.Answer, false, aiusage.Call{Success: true, Valid: true, Priced: true, Tokens: aiusage.Tokens{Input: 9, Output: 1}})
	original, write := c.ForCache()
	if !write || original == nil {
		t.Fatal("no metadata")
	}
	encode := func(n int, usage *aiusage.Original) ([]byte, bool) {
		return encodeReplyCachePayload(strings.Repeat("a", n), "m", string(legacy.RouteDirect), string(entity.TierDirect), nil, MaxReplyCachePayloadBytes, usage)
	}
	full, _ := encode(1, original)
	n := MaxReplyCachePayloadBytes - len(full) + 1
	exact, ok := encode(n, original)
	if !ok || len(exact) != MaxReplyCachePayloadBytes {
		t.Fatal("exact payload lost")
	}
	decoded, ok := decodeReplyCachePayload(exact)
	if !ok || decoded.original() == nil {
		t.Fatal("metadata lost")
	}
	over, ok := encode(n+1, original)
	expected, _ := encode(n+1, nil)
	if !ok || string(over) != string(expected) {
		t.Fatal("extension crowded out a healthy answer")
	}
	if _, ok := encode(MaxReplyCachePayloadBytes, original); ok {
		t.Fatal("oversize answer cached")
	}
	reg := pm.NewRegistry()
	reg.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "")
	reg.RecordReplyHit(decoded.original())
	for _, bad := range []string{"null", "false", "{}", `{"v":1,"price":0}`, `{"v":1,"price":20261229,"answer":{"n":1,"p":999}}`, `{"v":1,"price":20261229,"answer":{"n":1,"p":3,"c":5,"o":0}}`, "-4"} {
		decoded.Usage = []byte(bad)
		reg.RecordReplyHit(decoded.original())
	}
	got := reg.Snapshot()
	if got.Assistant.ReplyCacheHit != 8 || got.AIUsage.ReplySavings.Samples != 1 || got.AIUsage.UnpricedHits != 7 {
		t.Fatalf("untrusted metadata counted %+v", got.AIUsage.ReplySavings)
	}
}

func TestMeasuredStreamEarlyExitDoesNotPopulateReply(t *testing.T) {
	for _, reason := range []string{"parent_cancel", "downstream_close"} {
		t.Run(reason, func(t *testing.T) {
			reg := pm.NewRegistry()
			reg.ConfigureAIPricing("https://dashscope.aliyuncs.com/compatible-mode/v1", aiusage.Model, "")
			cache := newInMemoryReplyCache()
			a := measuredAssistant(t, reg, &usageModel{}, false, cache)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream, err := a.Stream(ctx, legacy.AssistantInput{Message: "你好"})
			if err != nil {
				t.Fatal(err)
			}
			if part, err := stream.Recv(); part == "" || err != nil {
				t.Fatalf("missing first frame %q: %v", part, err)
			}
			if reason == "parent_cancel" {
				cancel()
				if _, err = stream.Recv(); err == nil {
					t.Fatal("expected terminal event")
				}
			}
			stream.Close()
			stream.Close()
			s := reg.Snapshot()
			if cache.setCalls != 0 || s.AIUsage.ReplySavings.Samples != 0 || s.Assistant.ReplyCacheHit != 0 {
				t.Fatal("incomplete response counted")
			}
		})
	}
}
