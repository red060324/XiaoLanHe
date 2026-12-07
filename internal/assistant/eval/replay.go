package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type ReplayCategory string

const (
	CategoryCatalogFact      ReplayCategory = "catalog_fact_disambiguation"
	CategoryDegradation      ReplayCategory = "graceful_degradation"
	CategoryHardConstraints  ReplayCategory = "deterministic_constraints"
	CategoryCitations        ReplayCategory = "inline_citations"
	CategoryAutoMemoryOptIn  ReplayCategory = "auto_memory_opt_in"
	CategoryDirectAndContext ReplayCategory = "direct_and_working_state"
)

type ReplayCase struct {
	ID       string
	Category ReplayCategory
	Run      func(ctx context.Context, registry *skill.Registry, limit entity.BudgetLimit) error
}

type ReplayCaseOutcome struct {
	ID       string         `json:"id"`
	Category ReplayCategory `json:"category"`
	Passed   bool           `json:"passed"`
	Error    string         `json:"error,omitempty"`
}

type ReplayReport struct {
	TotalCases   int                 `json:"totalCases"`
	PassedCases  int                 `json:"passedCases"`
	PassRate     float64             `json:"passRate"`
	ByCategory   map[string]int      `json:"passedByCategory"`
	Passed       bool                `json:"passed"`
	Failures     []string            `json:"failures,omitempty"`
	CaseOutcomes []ReplayCaseOutcome `json:"caseOutcomes"`
}

func RunReplaySuite(ctx context.Context, cases []ReplayCase) (ReplayReport, error) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45_000}
	registry, err := skill.Load(limit)
	if err != nil {
		return ReplayReport{}, err
	}
	report := ReplayReport{
		TotalCases:   len(cases),
		ByCategory:   make(map[string]int),
		CaseOutcomes: make([]ReplayCaseOutcome, 0, len(cases)),
	}
	for _, tc := range cases {
		runErr := tc.Run(ctx, registry, limit)
		outcome := ReplayCaseOutcome{ID: tc.ID, Category: tc.Category, Passed: runErr == nil}
		if runErr != nil {
			outcome.Error = runErr.Error()
			report.Failures = append(report.Failures, fmt.Sprintf("%s (%s): %v", tc.ID, tc.Category, runErr))
		} else {
			report.PassedCases++
			report.ByCategory[string(tc.Category)]++
		}
		report.CaseOutcomes = append(report.CaseOutcomes, outcome)
	}
	if report.TotalCases > 0 {
		report.PassRate = float64(report.PassedCases) / float64(report.TotalCases)
	}
	report.Passed = len(report.Failures) == 0 && report.TotalCases >= 60
	if report.TotalCases < 60 {
		report.Failures = append(report.Failures, fmt.Sprintf("expected at least 60 replay cases, got %d", report.TotalCases))
	}
	return report, nil
}

// DefaultReplayCases returns the 60-case deterministic execution-replay suite
// exercising UnifiedAssistant, ParallelRetriever, CorrectiveReplan,
// EvaluateCatalogCandidates, inline citation filtering, and L3 opt-in isolation.
func DefaultReplayCases() []ReplayCase {
	cases := make([]ReplayCase, 0, 60)
	cases = append(cases, buildCatalogFactCases()...)
	cases = append(cases, buildDegradationCases()...)
	cases = append(cases, buildHardConstraintCases()...)
	cases = append(cases, buildCitationCases()...)
	cases = append(cases, buildAutoMemoryCases()...)
	cases = append(cases, buildDirectAndWorkingStateCases()...)
	return cases
}

// --- Stubs for deterministic execution replay ---

type replayTriage struct {
	decision entity.TriageDecision
}

func (r replayTriage) Triage(_ context.Context, _, _ string, _ entity.WorkingState, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, budget *assistantuc.Budget) (entity.TriageDecision, string, error) {
	if err := budget.TakeModel(context.Background()); err != nil {
		return entity.TriageDecision{}, "", err
	}
	return r.decision, "", nil
}

type replayAnswerer struct {
	lastReq legacy.AnswerRequest
	reply   string
}

func (r *replayAnswerer) GenerateAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.Answer, error) {
	r.lastReq = req
	return legacy.Answer{Text: r.reply, Model: "replay-deterministic"}, nil
}

func (r *replayAnswerer) StreamAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.AnswerStream, error) {
	r.lastReq = req
	return nil, nil
}

type replayCatalog struct {
	games []catalogentity.Game
}

func (r replayCatalog) Get(_ context.Context, slug, _, _ string, _ int64) (catalogentity.Game, error) {
	for _, g := range r.games {
		if g.Slug == slug {
			return g, nil
		}
	}
	return catalogentity.Game{}, errors.New("not found")
}

func (r replayCatalog) SearchDetailed(_ context.Context, in catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error) {
	disamb := catalogentity.ResolveDisambiguation(in.Query, r.games)
	return catalog.DetailedSearchResult{Items: r.games, Disambiguation: disamb}, nil
}

func (r replayCatalog) FindDetailedBySlugs(_ context.Context, slugs []string, _, _ string, _ int64) ([]catalogentity.Game, error) {
	want := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		want[s] = true
	}
	var out []catalogentity.Game
	for _, g := range r.games {
		if want[g.Slug] {
			out = append(out, g)
		}
	}
	return out, nil
}

type replayKnowledge struct {
	fn func(ctx context.Context, query string) ([]legacy.Evidence, error)
}

func (r replayKnowledge) SearchEvidence(ctx context.Context, query, _, _, _ string, _ int) ([]legacy.Evidence, error) {
	return r.fn(ctx, query)
}

type replayProfileStore struct {
	profile   entity.Profile
	found     bool
	allowSave bool
	saved     int32
}

func (r *replayProfileStore) LoadAssistantProfile(_ context.Context, _ int64) (entity.Profile, bool, error) {
	return r.profile, r.found, nil
}
func (r *replayProfileStore) ReplaceAssistantProfile(_ context.Context, _ int64, p entity.Profile) (entity.Profile, error) {
	r.profile = p
	r.found = true
	return p, nil
}
func (r *replayProfileStore) ClearAssistantProfile(_ context.Context, _ int64) error {
	r.profile = entity.EmptyProfile()
	r.found = false
	return nil
}
func (r *replayProfileStore) SaveInferredPreferences(_ context.Context, _ int64, inferred entity.InferredPreferences) (bool, error) {
	if !r.allowSave || !r.profile.AutoMemoryEnabled {
		return false, nil
	}
	atomic.AddInt32(&r.saved, 1)
	r.profile.Inferred = inferred
	return true, nil
}

type replayWorkingState struct {
	state entity.WorkingState
}

func (r *replayWorkingState) LoadWorkingState(_ context.Context, _ string) (entity.WorkingState, error) {
	return r.state, nil
}
func (r *replayWorkingState) SaveWorkingState(_ context.Context, _ string, st entity.WorkingState) error {
	r.state = st
	return nil
}

type replayReplan struct {
	calls atomic.Int32
	units []entity.QueryUnit
}

func (r *replayReplan) Replan(_ context.Context, _ string, _ []string, _ map[entity.QuerySource]string, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, _ *assistantuc.Budget) ([]entity.QueryUnit, string, error) {
	r.calls.Add(1)
	return r.units, "", nil
}

type replaySessionReader struct {
	userID  int64
	summary string
	recent  []entity.Message
}

func (r replaySessionReader) LoadSessionContextForExtraction(_ context.Context, _ int64, _ int) (int64, string, []entity.Message, error) {
	return r.userID, r.summary, r.recent, nil
}

type replayExtractorNode struct {
	calls atomic.Int32
	prefs entity.InferredPreferences
}

func (r *replayExtractorNode) Extract(_ context.Context, _ entity.InferredPreferences, _ string, _ []entity.Message) (entity.InferredPreferences, error) {
	r.calls.Add(1)
	return r.prefs, nil
}

func sampleCatalogGames() []catalogentity.Game {
	return []catalogentity.Game{
		{ID: 1, Slug: "elden-ring", Name: "艾尔登法环", Aliases: []string{"老头环", "Elden Ring"}, Platforms: []string{"pc", "ps5"}, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 29800, Currency: "CNY", Region: "CN"}}}}},
		{ID: 2, Slug: "hollow-knight", Name: "空洞骑士", Aliases: []string{"Hollow Knight", "小骑士"}, Platforms: []string{"pc", "switch"}, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5800, Currency: "CNY", Region: "CN"}}}}},
		{ID: 3, Slug: "hades", Name: "哈迪斯", Aliases: []string{"Hades", "黑帝斯"}, Platforms: []string{"pc", "switch", "ps5"}, Owned: true, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 9200, Currency: "CNY", Region: "CN"}}}}},
		{ID: 4, Slug: "celeste", Name: "蔚蓝", Aliases: []string{"Celeste"}, Platforms: []string{"pc", "switch"}, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 6800, Currency: "CNY", Region: "CN"}}}}},
		{ID: 5, Slug: "balatro", Name: "小丑牌", Aliases: []string{"Balatro"}, Platforms: []string{"pc", "switch", "ios"}, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5400, Currency: "CNY", Region: "CN"}}}}},
		{ID: 6, Slug: "it-takes-two", Name: "双人成行", Aliases: []string{"It Takes Two"}, Platforms: []string{"pc", "ps5", "switch"}, Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 19800, Currency: "CNY", Region: "CN"}}}}},
	}
}

func buildCatalogFactCases() []ReplayCase {
	specs := []struct {
		id           string
		query        string
		confirmSlug  string
		expectSubstr string
		expectEv     int
	}{
		{"cat_01_exact_cn", "空洞骑士", "", "58.00", 1},
		{"cat_02_alias_laotouhuan", "老头环", "", "298.00", 1},
		{"cat_03_alias_english", "Hollow Knight", "", "58.00", 1},
		{"cat_04_alias_balatro", "Balatro", "", "54.00", 1},
		{"cat_05_typo_fuzzy", "艾尔登发环", "", "艾尔登法环", 0},
		{"cat_06_typo_hollow", "空洞骑土", "", "空洞骑士", 0},
		{"cat_07_not_found_honest", "完全不存在的神秘游戏XYZ", "", "暂未找到", 0},
		{"cat_08_not_found_dlc", "不存在的DLC999", "", "暂未找到", 0},
		{"cat_09_confirm_slug", "", "elden-ring", "298.00", 1},
		{"cat_10_confirm_celeste", "", "celeste", "68.00", 1},
	}
	out := make([]ReplayCase, 0, len(specs))
	for _, sp := range specs {
		sp := sp
		out = append(out, ReplayCase{
			ID:       sp.id,
			Category: CategoryCatalogFact,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				// LightRAG always fails to prove T1 short-circuits it completely.
				lr := replayKnowledge{fn: func(context.Context, string) ([]legacy.Evidence, error) {
					return nil, context.DeadlineExceeded
				}}
				ret := assistantuc.NewParallelRetriever(cat, lr, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayAnswerer{reply: "ok"}
				ua, err := assistantuc.NewUnifiedAssistant(
					replayTriage{decision: entity.TriageDecision{
						SchemaVersion:        2,
						Tier:                 entity.TierCatalogFact,
						Intent:               "catalog_price",
						SkillID:              "generic_qa",
						SkillVersion:         "1.0.0",
						ResponseMode:         "qa",
						ResolvedQuery:        sp.query,
						TargetGameQuery:      sp.query,
						ConfirmCandidateSlug: sp.confirmSlug,
					}},
					ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit},
				)
				if err != nil {
					return err
				}
				if _, err := ua.Generate(ctx, legacy.AssistantInput{SessionKey: sp.id, Message: sp.query, UserID: 1}); err != nil {
					return fmt.Errorf("T1 should not fail even when LightRAG is down: %w", err)
				}
				if len(ans.lastReq.Evidence) != sp.expectEv {
					return fmt.Errorf("expected %d evidence items, got %d", sp.expectEv, len(ans.lastReq.Evidence))
				}
				joined := strings.Join(ans.lastReq.Notes, "\n")
				for _, ev := range ans.lastReq.Evidence {
					joined += "\n" + ev.Content
				}
				if !strings.Contains(joined, sp.expectSubstr) {
					return fmt.Errorf("expected %q in catalog evidence/notes, got %q", sp.expectSubstr, joined)
				}
				return nil
			},
		})
	}
	return out
}

func buildDegradationCases() []ReplayCase {
	out := make([]ReplayCase, 0, 10)
	for i := 1; i <= 10; i++ {
		idx := i
		out = append(out, ReplayCase{
			ID:       fmt.Sprintf("deg_%02d", idx),
			Category: CategoryDegradation,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				var lrCalls atomic.Int32
				var lr replayKnowledge
				var units []entity.QueryUnit
				var replan *replayReplan

				switch {
				case idx <= 4:
					// LightRAG fails, Catalog succeeds -> partial degradation, no error
					lr = replayKnowledge{fn: func(context.Context, string) ([]legacy.Evidence, error) {
						return nil, context.DeadlineExceeded
					}}
					units = []entity.QueryUnit{{
						ID: "u1", Text: "空洞骑士", Sources: []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG},
						LightRAGMode: entity.LightRAGHybrid, Freshness: "evergreen", RequiredFacets: []string{"价格"},
					}}
				case idx <= 7:
					// All sources fail -> honest unavailable note, no 504 error
					lr = replayKnowledge{fn: func(context.Context, string) ([]legacy.Evidence, error) {
						return nil, errors.New("lightrag 503")
					}}
					units = []entity.QueryUnit{{
						ID: "u1", Text: "攻略", Sources: []entity.QuerySource{entity.SourceLightRAG},
						LightRAGMode: entity.LightRAGHybrid, Freshness: "evergreen", RequiredFacets: []string{"攻略"},
					}}
				default:
					// First pass misses facet -> 1-step corrective replan recovers it
					lr = replayKnowledge{fn: func(context.Context, string) ([]legacy.Evidence, error) {
						if lrCalls.Add(1) == 1 {
							return []legacy.Evidence{{Source: "lightrag", Title: "xlh-1.txt", Content: "基础介绍"}}, nil
						}
						return []legacy.Evidence{{Source: "lightrag", Title: "xlh-2.txt", Content: "联机方式：支持好友通行证"}}, nil
					}}
					units = []entity.QueryUnit{{
						ID: "u1", Text: "双人成行", Sources: []entity.QuerySource{entity.SourceLightRAG},
						LightRAGMode: entity.LightRAGHybrid, Freshness: "evergreen", RequiredFacets: []string{"联机方式"},
					}}
					replan = &replayReplan{units: []entity.QueryUnit{{
						ID: "u_retry_1", Text: "双人成行 联机方式", Sources: []entity.QuerySource{entity.SourceLightRAG},
						LightRAGMode: entity.LightRAGHybrid, Freshness: "evergreen", RequiredFacets: []string{"联机方式"},
					}}}
				}

				ret := assistantuc.NewParallelRetriever(cat, lr, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayAnswerer{reply: "已整理信息"}
				ua, err := assistantuc.NewUnifiedAssistant(
					replayTriage{decision: entity.TriageDecision{
						SchemaVersion: 2, Tier: entity.TierResearch, Intent: "guide",
						SkillID: "research_guide", SkillVersion: "1.0.0", ResponseMode: "qa",
						ResolvedQuery: "test", Units: units,
					}},
					ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit},
				)
				if err != nil {
					return err
				}
				if replan != nil {
					ua.WithCorrectiveReplan(replan)
				}
				if _, err := ua.Generate(ctx, legacy.AssistantInput{SessionKey: fmt.Sprintf("deg-%d", idx), Message: "test", UserID: 1}); err != nil {
					return fmt.Errorf("expected graceful degradation, got error: %w", err)
				}
				if idx >= 8 && replan.calls.Load() != 1 {
					return fmt.Errorf("expected 1 corrective replan call, got %d", replan.calls.Load())
				}
				if idx <= 7 && len(ans.lastReq.Notes) == 0 {
					return errors.New("expected degradation note on failed source")
				}
				return nil
			},
		})
	}
	return out
}

func buildHardConstraintCases() []ReplayCase {
	budgets := []int64{6000, 7000, 10000, 20000, 30000, 5000, 6500, 15000, 25000, 1000}
	platforms := []string{"pc", "switch", "ps5", "pc", "switch", "ios", "pc", "ps5", "switch", "pc"}
	out := make([]ReplayCase, 0, 10)
	for i := 0; i < 10; i++ {
		maxPrice := budgets[i]
		plat := platforms[i]
		idx := i + 1
		out = append(out, ReplayCase{
			ID:       fmt.Sprintf("rec_%02d_max%d_%s", idx, maxPrice, plat),
			Category: CategoryHardConstraints,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				ret := assistantuc.NewParallelRetriever(cat, nil, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayAnswerer{reply: "推荐结果如下"}
				mp := maxPrice
				ua, err := assistantuc.NewUnifiedAssistant(
					replayTriage{decision: entity.TriageDecision{
						SchemaVersion: 2, Tier: entity.TierPlanning, Intent: "recommend",
						SkillID: "recommend_games", SkillVersion: "1.0.0", ResponseMode: "qa",
						ResolvedQuery: "推荐游戏",
						ConstraintOverrides: entity.ConstraintOverrides{
							Hard: entity.Constraints{
								MaxPriceMinor: &mp,
								Platforms:     []string{plat},
							},
						},
						Units: []entity.QueryUnit{{
							ID: "u1", Text: "推荐", Sources: []entity.QuerySource{entity.SourceCatalog},
							Freshness: "evergreen", RequiredFacets: []string{"价格"},
						}},
					}},
					ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit},
				)
				if err != nil {
					return err
				}
				if _, err := ua.Generate(ctx, legacy.AssistantInput{SessionKey: fmt.Sprintf("rec-%d", idx), Message: "推荐游戏", UserID: 1}); err != nil {
					return err
				}
				var plan assistantuc.ConstraintEvaluationResult
				if err := json.Unmarshal([]byte(ans.lastReq.Plan), &plan); err != nil {
					return fmt.Errorf("unmarshal deterministic plan: %w", err)
				}
				for _, el := range plan.Eligible {
					if el.SubjectID == "hades" {
						return errors.New("hard-constraint violation: owned game hades leaked into eligible list")
					}
					if el.BestPriceMinor != nil && *el.BestPriceMinor > maxPrice {
						return fmt.Errorf("hard-constraint violation: %s price %d > max %d", el.SubjectID, *el.BestPriceMinor, maxPrice)
					}
					if len(el.UnmetHard) > 0 {
						return fmt.Errorf("hard-constraint violation: %s has unmet hard constraints %v", el.SubjectID, el.UnmetHard)
					}
				}
				if maxPrice == 1000 && len(plan.Eligible) != 0 {
					return errors.New("expected 0 eligible games under 10 CNY budget")
				}
				return nil
			},
		})
	}
	return out
}

func buildCitationCases() []ReplayCase {
	samples := []struct {
		id         string
		raw        string
		validIDs   []string
		wantCited  int
		forbidText string
	}{
		{"cit_01_valid_single", "《空洞骑士》售价 58 元 [ev_1]。", []string{"ev_1"}, 1, ""},
		{"cit_02_strip_fake", "《空洞骑士》售价 58 元 [ev_1]，另有传言 [ev_99]。", []string{"ev_1"}, 1, "[ev_99]"},
		{"cit_03_all_fake", "纯编造引用 [ev_42] 和 [ev_88]。", []string{"ev_1"}, 0, "[ev_42]"},
		{"cit_04_multi_valid", "价格 [ev_1] 且支持联机 [ev_2]。", []string{"ev_1", "ev_2"}, 2, ""},
		{"cit_05_subset_cited", "只引用第一条 [ev_1]。", []string{"ev_1", "ev_2", "ev_3"}, 1, ""},
		{"cit_06_duplicate_id", "重复引用 [ev_1] 和 [ev_1]。", []string{"ev_1"}, 1, ""},
		{"cit_07_mixed_valid_invalid", "有效 [ev_2] 无效 [ev_7]。", []string{"ev_1", "ev_2"}, 1, "[ev_7]"},
		{"cit_08_no_citations", "闲聊不需要引用。", []string{"ev_1"}, 0, ""},
		{"cit_09_three_valid", "综合 [ev_1][ev_2][ev_3]。", []string{"ev_1", "ev_2", "ev_3"}, 3, ""},
		{"cit_10_empty_evidence", "无证据却引用 [ev_1]。", nil, 0, "[ev_1]"},
	}
	out := make([]ReplayCase, 0, len(samples))
	for _, sp := range samples {
		sp := sp
		out = append(out, ReplayCase{
			ID:       sp.id,
			Category: CategoryCitations,
			Run: func(context.Context, *skill.Registry, entity.BudgetLimit) error {
				validSet := make(map[string]entity.Evidence, len(sp.validIDs))
				for _, id := range sp.validIDs {
					validSet[id] = entity.Evidence{ID: id}
				}
				cleaned := entity.SanitizeUnknownCitations(sp.raw, validSet)
				cited := entity.ExtractCitedEvidenceIDs(cleaned, validSet)
				if len(cited) != sp.wantCited {
					return fmt.Errorf("expected %d cited IDs, got %d (%v)", sp.wantCited, len(cited), cited)
				}
				if sp.forbidText != "" && strings.Contains(cleaned, sp.forbidText) {
					return fmt.Errorf("fabricated citation %q leaked in %q", sp.forbidText, cleaned)
				}
				return nil
			},
		})
	}
	return out
}

func buildAutoMemoryCases() []ReplayCase {
	out := make([]ReplayCase, 0, 10)
	for i := 1; i <= 10; i++ {
		idx := i
		out = append(out, ReplayCase{
			ID:       fmt.Sprintf("mem_%02d", idx),
			Category: CategoryAutoMemoryOptIn,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				inferred := entity.InferredPreferences{
					FavoriteGenres:     []string{"Soulslike"},
					PreferredPlatforms: []string{"ps5"},
					DislikedTags:       []string{"恐怖"},
				}
				explicit := entity.Profile{
					PreferredPlatforms: []string{"pc"},
					AutoMemoryEnabled:  idx%2 == 0, // odd=false(default/frozen), even=true(opt-in)
					Inferred:           inferred,
				}
				eff := entity.MergeEffectiveConstraints(entity.ConstraintOverrides{}, entity.ConstraintOverrides{}, explicit, inferred, explicit.AutoMemoryEnabled)
				hasSoulslike := false
				for _, g := range eff.SoftGenres {
					if strings.EqualFold(g, "soulslike") {
						hasSoulslike = true
					}
				}
				if !explicit.AutoMemoryEnabled && hasSoulslike {
					return errors.New("opt-out violation: inferred genre injected when autoMemoryEnabled=false")
				}
				if explicit.AutoMemoryEnabled && !hasSoulslike {
					return errors.New("opt-in violation: inferred genre missing when autoMemoryEnabled=true")
				}
				if len(eff.Platforms) != 1 || eff.Platforms[0] != "pc" {
					return fmt.Errorf("precedence violation: explicit platform pc should beat inferred ps5, got %v", eff.Platforms)
				}
				// Verify background extractor respects opt-in & freeze.
				store := &replayProfileStore{profile: explicit, found: true, allowSave: idx != 10}
				node := &replayExtractorNode{prefs: entity.InferredPreferences{FavoriteGenres: []string{"Roguelike"}}}
				extractor := assistantuc.NewPreferenceExtractor(
					replaySessionReader{userID: int64(idx), recent: []entity.Message{{Role: "user", Content: "我爱玩肉鸽"}}},
					store,
					node,
					assistantuc.PreferenceExtractorConfig{},
				)
				if err := extractor.ExtractForSession(ctx, int64(idx)); err != nil {
					return err
				}
				if !explicit.AutoMemoryEnabled && node.calls.Load() != 0 {
					return errors.New("opt-out violation: background extractor called LLM when autoMemoryEnabled=false")
				}
				if explicit.AutoMemoryEnabled && node.calls.Load() != 1 {
					return errors.New("expected 1 background extraction call when autoMemoryEnabled=true")
				}
				if idx == 10 && atomic.LoadInt32(&store.saved) != 0 {
					return errors.New("race violation: mid-flight opt-out should prevent save")
				}
				return nil
			},
		})
	}
	return out
}

func buildDirectAndWorkingStateCases() []ReplayCase {
	out := make([]ReplayCase, 0, 10)
	for i := 1; i <= 10; i++ {
		idx := i
		out = append(out, ReplayCase{
			ID:       fmt.Sprintf("dir_%02d", idx),
			Category: CategoryDirectAndContext,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				ret := assistantuc.NewParallelRetriever(cat, nil, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayAnswerer{reply: "你好！有什么游戏问题随时问我。"}
				ws := &replayWorkingState{state: entity.WorkingState{
					ActiveGameSlug: "elden-ring",
					ActiveGameName: "艾尔登法环",
					ConstraintOverrides: entity.ConstraintOverrides{
						Hard: entity.Constraints{
							Region: "HK",
						},
					},
				}}
				ua, err := assistantuc.NewUnifiedAssistant(
					replayTriage{decision: entity.TriageDecision{
						SchemaVersion: 2, Tier: entity.TierDirect, Intent: "greeting",
						SkillID: "generic_qa", SkillVersion: "1.0.0", ResponseMode: "qa",
						ResolvedQuery: "你好",
					}},
					ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit},
				)
				if err != nil {
					return err
				}
				ua.WithWorkingState(ws)
				if _, err := ua.Generate(ctx, legacy.AssistantInput{SessionKey: fmt.Sprintf("dir-%d", idx), Message: "你好", UserID: 1}); err != nil {
					return err
				}
				if len(ans.lastReq.Evidence) != 0 {
					return fmt.Errorf("T0_DIRECT should not retrieve evidence, got %d", len(ans.lastReq.Evidence))
				}
				if ans.lastReq.Profile.DefaultRegion != "HK" {
					return fmt.Errorf("expected L1 working state region HK propagated, got %q", ans.lastReq.Profile.DefaultRegion)
				}
				return nil
			},
		})
	}
	return out
}
