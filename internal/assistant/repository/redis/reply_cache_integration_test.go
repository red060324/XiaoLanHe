package redis_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistantredis "github.com/red060324/XiaoLanHe/internal/assistant/repository/redis"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type integTriage struct {
	decision entity.TriageDecision
	calls    int
}

func (t *integTriage) Triage(_ context.Context, _, _ string, _ entity.WorkingState, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, _ *assistantuc.Budget) (entity.TriageDecision, string, error) {
	t.calls++
	return t.decision, "", nil
}

type integAnswerer struct {
	calls int
	text  string
}

func (a *integAnswerer) GenerateAnswer(_ context.Context, _ legacy.AnswerRequest) (legacy.Answer, error) {
	a.calls++
	return legacy.Answer{Text: a.text, Model: "qwen3.5-plus"}, nil
}

func (a *integAnswerer) StreamAnswer(_ context.Context, _ legacy.AnswerRequest) (legacy.AnswerStream, error) {
	return nil, nil
}

type integCatalog struct{}

func (integCatalog) SearchDetailed(_ context.Context, _ catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error) {
	return catalog.DetailedSearchResult{}, nil
}
func (integCatalog) Get(_ context.Context, _, _, _ string, _ int64) (catalogentity.Game, error) {
	return catalogentity.Game{}, nil
}

type integProfileStore struct{}

func (integProfileStore) LoadAssistantProfile(_ context.Context, _ int64) (entity.Profile, bool, error) {
	return entity.EmptyProfile(), false, nil
}
func (integProfileStore) ReplaceAssistantProfile(_ context.Context, _ int64, p entity.Profile) (entity.Profile, error) {
	return p, nil
}
func (integProfileStore) ClearAssistantProfile(_ context.Context, _ int64) error { return nil }

type integKB struct{}

func (integKB) SearchEvidence(_ context.Context, _, _, _, _ string, _ int) ([]legacy.Evidence, error) {
	return []legacy.Evidence{{Source: "lightrag", Title: "xlh-g-bmw-01.txt", Content: "使用绣花针破金光"}}, nil
}

type integWeb struct{}

func (integWeb) SearchWeb(_ context.Context, _ string) ([]legacy.Evidence, error) {
	return []legacy.Evidence{{Source: "tavily", Title: "攻略", URL: "https://example.com/guide", Content: "详细攻略"}}, nil
}

func TestReplyCacheWithUnifiedAssistantIntegration(t *testing.T) {
	redisURL := strings.TrimSpace(os.Getenv("XLH_TEST_REDIS_URL"))
	if redisURL == "" {
		t.Skip("XLH_TEST_REDIS_URL not set")
	}
	opts, err := redisclient.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("ParseURL: %v", err)
	}
	cli := redisclient.NewClient(opts)
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis ping: %v", err)
	}

	prefix := "xlh_reply_integ_" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		iter := cli.Scan(context.Background(), 0, prefix+":*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = cli.Del(context.Background(), iter.Val()).Err()
		}
	})

	replyCache := assistantredis.NewReplyCache(cli, prefix)
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	reg, err := skill.Load(limit)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Pure KB T2_RESEARCH -> writes {prefix}:assistant:reply:v1:* with ~30m TTL and hits on 2nd call with 0 model calls.
	kbTriage := &integTriage{decision: entity.TriageDecision{
		SchemaVersion: 2, Tier: entity.TierResearch, SkillID: "research_guide", SkillVersion: "1.0.0", ResponseMode: "qa",
		ResolvedQuery: "百眼魔君", Units: []entity.QueryUnit{{ID: "q1", Text: "百眼魔君", Sources: []entity.QuerySource{entity.SourceLightRAG}, Freshness: "stable"}},
	}}
	kbAns := &integAnswerer{text: "使用绣花针可以破除百眼魔君金光。"}
	kbRetriever := assistantuc.NewParallelRetriever(integCatalog{}, integKB{}, nil, nil, assistantuc.ParallelRetrievalConfig{})
	asstKB, err := assistantuc.NewUnifiedAssistant(kbTriage, kbRetriever, integCatalog{}, kbAns, reg, integProfileStore{}, assistantuc.UnifiedConfig{Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	asstKB.WithReplyCache(replyCache, assistantuc.ReplyCacheConfig{
		Enabled:      true,
		TTL:          30 * time.Minute,
		Model:        "qwen3.5-plus",
		FastModel:    "qwen3.5-flash",
		PromptDigest: assistantuc.PromptFingerprint("d", "s"),
		WebEnabled:   true,
		KBVersion:    func(context.Context) (string, error) { return "0:1:1:0000000000000001", nil },
	})

	ans1, err := asstKB.Generate(ctx, legacy.AssistantInput{Message: "黑神话悟空百眼魔君怎么打？"})
	if err != nil || kbAns.calls != 1 {
		t.Fatalf("cold KB generate: calls=%d err=%v", kbAns.calls, err)
	}
	ans2, err := asstKB.Generate(ctx, legacy.AssistantInput{Message: "  黑神话悟空百眼魔君怎么打  "})
	if err != nil || kbAns.calls != 1 || ans2.Text != ans1.Text {
		t.Fatalf("hot KB reply cache hit failed: calls=%d ans2=%+v err=%v", kbAns.calls, ans2, err)
	}

	keys, err := cli.Keys(ctx, prefix+":assistant:reply:v1:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatalf("expected 1 Redis reply cache key with prefix %s:assistant:reply:v1:*, got %v err=%v", prefix, keys, err)
	}
	kbTTL, err := cli.TTL(ctx, keys[0]).Result()
	if err != nil || kbTTL <= 29*time.Minute || kbTTL > 30*time.Minute {
		t.Fatalf("expected pure-KB reply TTL ~30m, got %v (err=%v)", kbTTL, err)
	}

	// 2. Stable web T2_RESEARCH -> writes distinct Redis key with TTL capped <= 10m!
	webTriage := &integTriage{decision: entity.TriageDecision{
		SchemaVersion: 2, Tier: entity.TierResearch, SkillID: "research_guide", SkillVersion: "1.0.0", ResponseMode: "qa",
		ResolvedQuery: "魂类入门", Units: []entity.QueryUnit{{ID: "q1", Text: "魂类入门", Sources: []entity.QuerySource{entity.SourceWeb}, Freshness: "stable"}},
	}}
	webAns := &integAnswerer{text: "魂类游戏注重精力管理与闪避时机。"}
	webRetriever := assistantuc.NewParallelRetriever(integCatalog{}, integKB{}, nil, integWeb{}, assistantuc.ParallelRetrievalConfig{WebEnabled: true})
	asstWeb, err := assistantuc.NewUnifiedAssistant(webTriage, webRetriever, integCatalog{}, webAns, reg, integProfileStore{}, assistantuc.UnifiedConfig{Limit: limit, WebEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	asstWeb.WithReplyCache(replyCache, assistantuc.ReplyCacheConfig{
		Enabled:      true,
		TTL:          30 * time.Minute,
		Model:        "qwen3.5-plus",
		FastModel:    "qwen3.5-flash",
		PromptDigest: assistantuc.PromptFingerprint("d", "s"),
		WebEnabled:   true,
		KBVersion:    func(context.Context) (string, error) { return "0:1:1:0000000000000001", nil },
	})
	if _, err := asstWeb.Generate(ctx, legacy.AssistantInput{Message: "魂类游戏新手入门指南"}); err != nil {
		t.Fatalf("web generate err=%v", err)
	}
	allKeys, err := cli.Keys(ctx, prefix+":assistant:reply:v1:*").Result()
	if err != nil || len(allKeys) != 2 {
		t.Fatalf("expected 2 reply keys total, got %v err=%v", allKeys, err)
	}
	var webKey string
	for _, k := range allKeys {
		if k != keys[0] {
			webKey = k
		}
	}
	webTTL, err := cli.TTL(ctx, webKey).Result()
	if err != nil || webTTL <= 9*time.Minute || webTTL > 10*time.Minute {
		t.Fatalf("expected stable-web reply TTL <=10m (~10m), got %v (err=%v)", webTTL, err)
	}
}
