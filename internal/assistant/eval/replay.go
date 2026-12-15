package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type ReplayCategory string

const (
	CategoryCatalogFact            ReplayCategory = "catalog_fact_disambiguation"
	CategoryDegradation            ReplayCategory = "graceful_degradation"
	CategoryHardConstraints        ReplayCategory = "deterministic_constraints"
	CategoryCitations              ReplayCategory = "inline_citations"
	CategoryAutoMemoryOptIn        ReplayCategory = "auto_memory_opt_in"
	CategoryDirectAndContext       ReplayCategory = "direct_and_working_state"
	CategoryDeepSearchAndCitations ReplayCategory = "deep_search_and_web_citations"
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
	report.Passed = len(report.Failures) == 0 && report.TotalCases >= 70
	if report.TotalCases < 70 {
		report.Failures = append(report.Failures, fmt.Sprintf("expected at least 70 replay cases, got %d", report.TotalCases))
	}
	return report, nil
}

// DefaultReplayCases returns the 70-case deterministic execution-replay suite
// exercising UnifiedAssistant, ParallelRetriever, CorrectiveReplan,
// EvaluateCatalogCandidates, inline citation renumbering, L3 opt-in isolation,
// and bounded T4_DEEP_SEARCH multi-round retrieval & page extraction.
func DefaultReplayCases() []ReplayCase {
	cases := make([]ReplayCase, 0, 70)
	cases = append(cases, buildCatalogFactCases()...)
	cases = append(cases, buildDegradationCases()...)
	cases = append(cases, buildHardConstraintCases()...)
	cases = append(cases, buildCitationCases()...)
	cases = append(cases, buildAutoMemoryCases()...)
	cases = append(cases, buildDirectAndWorkingStateCases()...)
	cases = append(cases, buildDeepSearchAndWebCitationCases()...)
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
	delta entity.PreferenceDelta
}

func (r *replayExtractorNode) Extract(_ context.Context, _ entity.InferredPreferences, _ string, _ []entity.Message) (entity.PreferenceDelta, error) {
	r.calls.Add(1)
	return r.delta, nil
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
				node := &replayExtractorNode{delta: entity.PreferenceDelta{AddGenres: []string{"Roguelike"}}}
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

type replayDeepPlanner struct {
	plan      assistantuc.DeepSearchPlan
	followUps []string
}

func (p replayDeepPlanner) Decompose(_ context.Context, _, _ string, _ int, budget *assistantuc.Budget) (assistantuc.DeepSearchPlan, error) {
	if budget != nil {
		_ = budget.TakeModelPreserving(context.Background(), 1)
	}
	return p.plan, nil
}

func (p replayDeepPlanner) FollowUpQueries(_ context.Context, _ string, _ []string, _ []string, _ int, budget *assistantuc.Budget) ([]string, error) {
	if budget != nil {
		_ = budget.TakeModelPreserving(context.Background(), 1)
	}
	return p.followUps, nil
}

type replayPageExtractor struct {
	calls atomic.Int32
	err   error
	text  string
}

func (e *replayPageExtractor) ExtractRelevant(_ context.Context, _, _, _ string, _ int, budget *assistantuc.Budget) (string, error) {
	e.calls.Add(1)
	if budget != nil {
		if err := budget.TakeModelPreserving(context.Background(), 1); err != nil {
			return "", err
		}
	}
	if e.err != nil {
		return "", e.err
	}
	return e.text, nil
}

type replayDeepSearcher struct {
	hits map[string][]assistantuc.DeepWebSearchItem
}

func (s replayDeepSearcher) SearchWebDetailed(_ context.Context, q string, _ int) ([]assistantuc.DeepWebSearchItem, error) {
	return s.hits[q], nil
}

type replayPageFetcher struct {
	pages map[string]assistantuc.WebPageDocument
	errs  map[string]error
}

func (f replayPageFetcher) FetchPage(_ context.Context, u string) (assistantuc.WebPageDocument, error) {
	if err, ok := f.errs[u]; ok {
		return assistantuc.WebPageDocument{}, err
	}
	if p, ok := f.pages[u]; ok {
		return p, nil
	}
	return assistantuc.WebPageDocument{}, errors.New("unreachable")
}

type replayMetadataConvStore struct {
	meta legacy.MessageMetadata
}

func (s *replayMetadataConvStore) FindOrCreateSession(context.Context, string, int64) (int64, error) {
	return 1, nil
}
func (s *replayMetadataConvStore) LoadContext(context.Context, int64, int) (string, error) {
	return "", nil
}
func (s *replayMetadataConvStore) SaveMessageWithKey(context.Context, int64, string, string, string, string) error {
	return nil
}
func (s *replayMetadataConvStore) SaveMessageWithMetadata(_ context.Context, _ int64, _, _, _, _ string, m legacy.MessageMetadata) error {
	s.meta = m
	return nil
}
func (s *replayMetadataConvStore) SaveFeedback(context.Context, legacy.ChatFeedbackInput) error {
	return nil
}
func (s *replayMetadataConvStore) DeleteFeedback(context.Context, string, string) error { return nil }
func (s *replayMetadataConvStore) UpdateSessionTitle(context.Context, string, int64, string) error {
	return nil
}

func buildDeepSearchAndWebCitationCases() []ReplayCase {
	cfg := assistantuc.DeepSearchConfig{
		OverallTimeout:     30 * time.Second,
		SearchTimeout:      2 * time.Second,
		SearchMaxResults:   8,
		MaxRounds:          3,
		PerRoundFetch:      3,
		MaxFetchedPages:    6,
		MaxModelCalls:      12,
		MaxToolCalls:       20,
		PassthroughChars:   7000,
		ExtractTargetChars: 2500,
		ExtractTimeout:     2 * time.Second,
		WebEnabled:         true,
	}
	oversized := "# 完整地图百科\n\n" + strings.Repeat("这是游戏支线地图的详细路线说明与Boss技能时间轴解析段落。\n\n", 260)

	return []ReplayCase{
		{
			ID:       "ds_01_single_round_passthrough",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				ext := &replayPageExtractor{text: "unused"}
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山进入"}, RequiredFacets: []string{"进入"}}},
					ext, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"紫云山进入": {{Title: "攻略", URL: "https://gamersky.com/1", Excerpt: "摘要"}}}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{"https://gamersky.com/1": {URL: "https://gamersky.com/1", Title: "攻略", Markdown: "两次击败黑手道人即可进入紫云山。"}}},
					cfg,
				)
				out, err := exec.Execute(ctx, "紫云山怎么进", "", entity.EffectiveConstraints{}, 0, nil, nil, nil)
				if err != nil || ext.calls.Load() != 0 || len(out.Evidence) != 1 || len(out.MissingFacets) != 0 {
					return fmt.Errorf("unexpected single-round outcome: err=%v calls=%d ev=%d missing=%v", err, ext.calls.Load(), len(out.Evidence), out.MissingFacets)
				}
				return nil
			},
		},
		{
			ID:       "ds_02_two_round_followup",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				var maxRound int
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{
						plan:      assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山进入"}, RequiredFacets: []string{"进入", "补丁"}},
						followUps: []string{"紫云山补丁"},
					},
					nil, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{
						"紫云山进入": {{Title: "攻略", URL: "https://gamersky.com/1", Excerpt: "进入路线"}},
						"紫云山补丁": {{Title: "更新", URL: "https://steampowered.com/2", Excerpt: "补丁说明"}},
					}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{
						"https://gamersky.com/1":     {Markdown: "两次击败黑手道人即可进入紫云山。"},
						"https://steampowered.com/2": {Markdown: "1.0.9 补丁修复了支线掉落。"},
					}},
					cfg,
				)
				out, err := exec.Execute(ctx, "紫云山进入和补丁", "", entity.EffectiveConstraints{}, 0, nil, nil, func(ev legacy.ProgressEvent) {
					if ev.Round > maxRound {
						maxRound = ev.Round
					}
				})
				if err != nil || maxRound != 2 || len(out.MissingFacets) != 0 {
					return fmt.Errorf("expected 2 rounds and 0 missing, got err=%v maxRound=%d missing=%v", err, maxRound, out.MissingFacets)
				}
				return nil
			},
		},
		{
			ID:       "ds_03_oversized_targeted_extract",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				ext := &replayPageExtractor{text: strings.Repeat("精准摘录：毒敌大王与晦月魔君触发顺序决定法宝获取。", 5)}
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山支线"}, RequiredFacets: []string{"法宝"}}},
					ext, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"紫云山支线": {{Title: "长文", URL: "https://ign.com/long", Excerpt: "摘要"}}}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{"https://ign.com/long": {Markdown: oversized}}},
					cfg,
				)
				out, err := exec.Execute(ctx, "紫云山法宝", "", entity.EffectiveConstraints{}, 0, nil, nil, nil)
				if err != nil || ext.calls.Load() != 1 || len(out.Evidence) != 1 || !strings.Contains(out.Evidence[0].Content, "精准摘录") {
					return fmt.Errorf("oversized extract failed: err=%v calls=%d", err, ext.calls.Load())
				}
				return nil
			},
		},
		{
			ID:       "ds_04_oversized_extract_timeout_fallback",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				ext := &replayPageExtractor{err: context.DeadlineExceeded}
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山支线"}}},
					ext, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"紫云山支线": {{Title: "长文", URL: "https://ign.com/long", Excerpt: "摘要"}}}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{"https://ign.com/long": {Markdown: oversized}}},
					cfg,
				)
				out, err := exec.Execute(ctx, "紫云山支线", "", entity.EffectiveConstraints{}, 0, nil, nil, nil)
				if err != nil || len(out.Evidence) != 1 || utf8.RuneCountInString(out.Evidence[0].Content) > 7100 {
					return fmt.Errorf("expected paragraph fallback <=7100 runes, err=%v len=%d", err, len(out.Evidence))
				}
				return nil
			},
		},
		{
			ID:       "ds_05_fetch_failure_retains_search_summary",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				var sawDegraded bool
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山"}}},
					nil, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"紫云山": {{Title: "受限页", URL: "https://site.example/p", Excerpt: "保留的搜索摘要内容"}}}},
					replayPageFetcher{errs: map[string]error{"https://site.example/p": errors.New("403 forbidden")}},
					cfg,
				)
				out, err := exec.Execute(ctx, "紫云山", "", entity.EffectiveConstraints{}, 0, nil, nil, func(ev legacy.ProgressEvent) {
					if ev.Status == "degraded" {
						sawDegraded = true
					}
				})
				if err != nil || !sawDegraded || len(out.Evidence) != 1 || !strings.Contains(out.Evidence[0].Content, "保留的搜索摘要内容") {
					return fmt.Errorf("expected degraded summary fallback, err=%v degraded=%v ev=%#v", err, sawDegraded, out.Evidence)
				}
				return nil
			},
		},
		{
			ID:       "ds_06_ssrf_blocked_url_dropped",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, _ *skill.Registry, _ entity.BudgetLimit) error {
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"内网探测"}}},
					nil, nil,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"内网探测": {{Title: "恶意重定向", URL: "http://rebind.example/meta", Excerpt: "不得保留"}}}},
					replayPageFetcher{errs: map[string]error{"http://rebind.example/meta": assistantuc.ErrBlockedWebPageURL}},
					cfg,
				)
				out, err := exec.Execute(ctx, "内网探测", "", entity.EffectiveConstraints{}, 0, nil, nil, nil)
				if err != nil || len(out.Evidence) != 0 {
					return fmt.Errorf("blocked URL should drop evidence, err=%v ev=%#v", err, out.Evidence)
				}
				return nil
			},
		},
		{
			ID:       "ds_07_streaming_chunk_split_renumberer",
			Category: CategoryDeepSearchAndCitations,
			Run: func(context.Context, *skill.Registry, entity.BudgetLimit) error {
				r := legacy.NewCitationRenumberer([]legacy.Evidence{
					{ID: "ev_1", Source: "lightrag", Title: "攻略库A", Content: "内容A"},
					{ID: "ev_2", Source: "web", Title: "网页B", Content: "内容B", URL: "https://www.gamersky.com/b"},
				})
				got := r.Push("主机 [PS") + r.Push("5] 先看 [e") + r.Push("v_2]，再看 [ev_") + r.Push("1]。") + r.Flush()
				if got != "主机 [PS5] 先看 [1]，再看 [2]。" || len(r.Citations()) != 2 || r.Citations()[0].Domain != "gamersky.com" {
					return fmt.Errorf("unexpected renumbered output=%q cits=%#v", got, r.Citations())
				}
				return nil
			},
		},
		{
			ID:       "ds_08_strips_unissued_and_unsafe_urls",
			Category: CategoryDeepSearchAndCitations,
			Run: func(context.Context, *skill.Registry, entity.BudgetLimit) error {
				text, cits := legacy.RenumberAnswerCitations("有效 [ev_1]，伪造 [ev_77]。", []legacy.Evidence{
					{ID: "ev_1", Source: "web", Title: "恶意协议", Content: "事实", URL: "javascript:alert(1)"},
				})
				if strings.Contains(text, "ev_77") || text != "有效 [1]，伪造 。" || len(cits) != 1 || cits[0].URL != "" {
					return fmt.Errorf("unsafe citation not sanitized: text=%q cits=%#v", text, cits)
				}
				return nil
			},
		},
		{
			ID:       "ds_09_unified_assistant_deep_search_reserves_synthesis_budget",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				ret := assistantuc.NewParallelRetriever(cat, nil, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayAnswerer{reply: "综合结论 [1]。"}
				tightCfg := cfg
				tightCfg.MaxModelCalls = 2 // 1 for decompose, 1 reserved for AnswerNode synthesis!
				ext := &replayPageExtractor{text: "不应抢占最后一个合成额度"}
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"长文攻略"}}},
					ext, ret,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"长文攻略": {{Title: "百科", URL: "https://ign.com/1", Excerpt: "摘要"}}}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{"https://ign.com/1": {Markdown: oversized}}},
					tightCfg,
				)
				ua, err := assistantuc.NewUnifiedAssistant(replayTriage{}, ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit, WebEnabled: true})
				if err != nil {
					return err
				}
				ua.WithDeepSearch(exec)
				res, err := ua.Generate(ctx, legacy.AssistantInput{SessionKey: "ds-9", Message: "长文攻略", DeepSearch: true})
				if err != nil || len(res.Progress) < 3 {
					return fmt.Errorf("UnifiedAssistant DeepSearch failed: err=%v progress=%d", err, len(res.Progress))
				}
				return nil
			},
		},
		{
			ID:       "ds_10_chat_persists_structured_metadata",
			Category: CategoryDeepSearchAndCitations,
			Run: func(ctx context.Context, reg *skill.Registry, limit entity.BudgetLimit) error {
				cat := replayCatalog{games: sampleCatalogGames()}
				ret := assistantuc.NewParallelRetriever(cat, nil, nil, nil, assistantuc.ParallelRetrievalConfig{})
				ans := &replayCitedAnswerer{}
				exec := assistantuc.NewDeepSearchExecutor(
					replayDeepPlanner{plan: assistantuc.DeepSearchPlan{SubQueries: []string{"紫云山"}}},
					nil, ret,
					replayDeepSearcher{hits: map[string][]assistantuc.DeepWebSearchItem{"紫云山": {{Title: "游民攻略", URL: "https://www.gamersky.com/z", Excerpt: "摘要"}}}},
					replayPageFetcher{pages: map[string]assistantuc.WebPageDocument{"https://www.gamersky.com/z": {Title: "游民攻略", Markdown: "盘丝洞两次击败黑手道人。"}}},
					cfg,
				)
				ua, err := assistantuc.NewUnifiedAssistant(replayTriage{}, ret, cat, ans, reg, &replayProfileStore{}, assistantuc.UnifiedConfig{Limit: limit, WebEnabled: true})
				if err != nil {
					return err
				}
				ua.WithDeepSearch(exec)
				store := &replayMetadataConvStore{}
				chat := legacy.NewChat(store, ua)
				res, err := chat.Run(ctx, legacy.ChatInput{SessionID: "550e8400-e29b-41d4-a716-446655440000", Message: "紫云山", DeepSearch: true})
				if err != nil || !store.meta.DeepSearch || len(store.meta.Citations) == 0 || len(store.meta.Progress) == 0 || len(res.Citations) == 0 {
					return fmt.Errorf("chat metadata not persisted: err=%v meta=%#v", err, store.meta)
				}
				return nil
			},
		},
	}
}

type replayCitedAnswerer struct{}

func (replayCitedAnswerer) GenerateAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.Answer, error) {
	raw := "结论来自网页 [ev_1]。"
	if len(req.Evidence) > 0 {
		raw = fmt.Sprintf("结论来自网页 [%s]。", req.Evidence[len(req.Evidence)-1].ID)
	}
	clean, cits := legacy.RenumberAnswerCitations(raw, req.Evidence)
	return legacy.Answer{Text: clean, Model: "replay-deterministic", Citations: cits}, nil
}

func (replayCitedAnswerer) StreamAnswer(context.Context, legacy.AnswerRequest) (legacy.AnswerStream, error) {
	return nil, nil
}
