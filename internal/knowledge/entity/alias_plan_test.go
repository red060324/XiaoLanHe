package entity

import (
	"reflect"
	"strings"
	"testing"
)

func gameSrc(game string, suffix string) string {
	return "xlh-g-" + game + "-" + strings.Repeat(suffix, 64) + ".txt"
}

func TestPlanGraphAliasMerges(t *testing.T) {
	t.Run("malenia multi-alias picks shortest non-truncated", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "玛莲妮亚(Malenia, Blade of Miquella)", SourceKey: gameSrc("elden-ring", "a")},
			{Name: "玛莲妮亚(Malenia)", SourceKey: gameSrc("elden-ring", "b")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || len(plan.ReviewGroups) != 0 {
			t.Fatalf("unexpected plan: %+v", plan)
		}
		m := plan.Merges[0]
		if m.Target != "玛莲妮亚(Malenia)" || !reflect.DeepEqual(m.Sources, []string{"玛莲妮亚(Malenia, Blade of Miquella)"}) || m.Category != GraphAliasCategoryMultiAlias || m.RiskNote != "" {
			t.Fatalf("merge=%+v", m)
		}
	})

	t.Run("bare+single alias prefers bilingual canonical name and marks riskNote", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "义体(Cyberware)", SourceKey: gameSrc("cyberpunk-2077", "a")},
			{Name: "义体", SourceKey: gameSrc("cyberpunk-2077", "b")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || plan.Summary.SingleAliasGroupCount != 1 {
			t.Fatalf("plan=%+v", plan)
		}
		m := plan.Merges[0]
		if m.Target != "义体(Cyberware)" || !reflect.DeepEqual(m.Sources, []string{"义体"}) || m.Category != GraphAliasCategorySingleAlias || m.RiskNote == "" {
			t.Fatalf("merge=%+v", m)
		}
	})

	t.Run("bare+truncated alias falls back to bare name", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "义体(Cyber...)", SourceKey: gameSrc("cyberpunk-2077", "a")},
			{Name: "义体", SourceKey: gameSrc("cyberpunk-2077", "b")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || plan.Merges[0].Target != "义体" || !reflect.DeepEqual(plan.Merges[0].Sources, []string{"义体(Cyber...)"}) {
			t.Fatalf("plan=%+v", plan)
		}
	})

	t.Run("truncated ascii and unicode ellipsis merge into full name", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "共生病毒(Sym...)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "共生病毒(Symb…)", SourceKey: gameSrc("slay-the-spire", "b")},
			{Name: "共生病毒(Symbiotic Virus)", SourceKey: gameSrc("slay-the-spire", "c")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || plan.Merges[0].Target != "共生病毒(Symbiotic Virus)" {
			t.Fatalf("plan=%+v", plan)
		}
		wantSrc := []string{"共生病毒(Sym...)", "共生病毒(Symb…)"}
		if !reflect.DeepEqual(plan.Merges[0].Sources, wantSrc) {
			t.Fatalf("sources=%v want=%v", plan.Merges[0].Sources, wantSrc)
		}
	})

	t.Run("all-truncated group falls back to shortest normalized then lex", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "共生病毒(Symbiotic...)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "共生病毒(Sym...)", SourceKey: gameSrc("slay-the-spire", "b")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || plan.Merges[0].Target != "共生病毒(Sym...)" {
			t.Fatalf("plan=%+v", plan)
		}
	})

	t.Run("non-truncated non-word-boundary prefix goes to review", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "共生病毒(Sym)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "共生病毒(Symbiotic Virus)", SourceKey: gameSrc("slay-the-spire", "b")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 0 || len(plan.ReviewGroups) != 1 || plan.ReviewGroups[0].Reason != "incompatible_aliases" {
			t.Fatalf("plan=%+v", plan)
		}
	})

	t.Run("empty normalized aliases go to review and never match as prefix", func(t *testing.T) {
		for _, bad := range []string{"测试(...)", "测试（…）", "测试( )", "测试（）"} {
			recs := []GraphEntityRecord{
				{Name: bad, SourceKey: gameSrc("elden-ring", "a")},
				{Name: "测试(Alpha)", SourceKey: gameSrc("elden-ring", "b")},
				{Name: "测试(Beta)", SourceKey: gameSrc("elden-ring", "c")},
			}
			plan := PlanGraphAliasMerges(recs, nil, len(recs))
			if len(plan.Merges) != 0 || len(plan.ReviewGroups) != 1 {
				t.Fatalf("bad=%s plan=%+v", bad, plan)
			}
		}
	})

	t.Run("plus and slash are not word boundaries and go to review", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "准备就绪(Prepared)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "准备就绪(Prepared+)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "电击(Zap)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "电击(Zap/Zap+)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "愤怒(Anger)", SourceKey: gameSrc("slay-the-spire", "a")},
			{Name: "愤怒(Wrath)", SourceKey: gameSrc("slay-the-spire", "a")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 0 || len(plan.ReviewGroups) != 3 {
			t.Fatalf("plan=%+v", plan)
		}
	})

	t.Run("plural stripping respects length>=4 and ss/us/is guards", func(t *testing.T) {
		if norm, _ := NormalizeGraphAlias("Boss"); norm != "boss" {
			t.Fatalf("Boss normalized to %q", norm)
		}
		if norm, _ := NormalizeGraphAlias("Focus"); norm != "focus" {
			t.Fatalf("Focus normalized to %q", norm)
		}
		if norm, _ := NormalizeGraphAlias("Aegis"); norm != "aegis" {
			t.Fatalf("Aegis normalized to %q", norm)
		}
		if norm, _ := NormalizeGraphAlias("DPS"); norm != "dps" {
			t.Fatalf("DPS normalized to %q", norm)
		}
		if norm, _ := NormalizeGraphAlias("Orbs"); norm != "orb" {
			t.Fatalf("Orbs normalized to %q", norm)
		}
		if norm, _ := NormalizeGraphAlias("Charms"); norm != "charm" {
			t.Fatalf("Charms normalized to %q", norm)
		}
	})

	t.Run("full-width brackets and empty base name handled safely", func(t *testing.T) {
		base, alias, has := SplitGraphEntityName("护符（Charms）")
		if base != "护符" || alias != "Charms" || !has {
			t.Fatalf("full-width split=%q %q %v", base, alias, has)
		}
		base2, alias2, has2 := SplitGraphEntityName("(OnlyAlias)")
		if base2 != "(OnlyAlias)" || alias2 != "" || has2 {
			t.Fatalf("empty base split=%q %q %v", base2, alias2, has2)
		}
	})

	t.Run("cross-game, empty, unscoped, and legacy-mixed sources go to review", func(t *testing.T) {
		recs := []GraphEntityRecord{
			{Name: "中毒", SourceKey: gameSrc("baldurs-gate-3", "a") + "<SEP>" + gameSrc("slay-the-spire", "b")},
			{Name: "无来源实体", SourceKey: ""},
			{Name: "无游戏标签", SourceKey: "xlh-" + strings.Repeat("a", 64) + ".txt"},
			{Name: "混杂旧文档", SourceKey: gameSrc("elden-ring", "a") + "<SEP>xlh-legacy-9.txt"},
			{Name: "护符(Charm)", SourceKey: gameSrc("hollow-knight", "a")},
			{Name: "护符(Charms)", SourceKey: gameSrc("hollow-knight", "b")},
			{Name: "护符(Talisman)", SourceKey: gameSrc("elden-ring", "c")},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 || plan.Merges[0].Game != "hollow-knight" || plan.Merges[0].Target != "护符(Charm)" {
			t.Fatalf("merges=%+v", plan.Merges)
		}
		if len(plan.ReviewGroups) != 4 {
			t.Fatalf("expected 4 cross_game_or_unscoped review groups, got %+v", plan.ReviewGroups)
		}
		for _, rg := range plan.ReviewGroups {
			if rg.Reason != "cross_game_or_unscoped" {
				t.Fatalf("unexpected reason: %+v", rg)
			}
		}
	})

	t.Run("brand resolution coalesces into target group and rejects empty/missing/ambiguous/review targets", func(t *testing.T) {
		sts := gameSrc("slay-the-spire", "a")
		recs := []GraphEntityRecord{
			// Coalesce brand into a compatible merge group's final target
			{Name: "小蓝盒(Slay the Spire)", SourceKey: sts},
			{Name: "XiaoLanHe(Slay the Spires)", SourceKey: sts},
			{Name: "杀戮尖塔", SourceKey: sts},
			{Name: "杀戮尖塔(Slay the Spire)", SourceKey: sts},
			// Empty alias brand -> review (never matches bare entities)
			{Name: "小蓝盒", SourceKey: sts},
			// Brand matching unresolved review group -> review
			{Name: "小蓝盒(Anger)", SourceKey: sts},
			{Name: "愤怒(Anger)", SourceKey: sts},
			{Name: "愤怒(Wrath)", SourceKey: sts},
			// Brand with no match -> review
			{Name: "小蓝盒(NoSuchThing)", SourceKey: sts},
			// Brand with ambiguous matches -> review
			{Name: "小蓝盒(Twin)", SourceKey: sts},
			{Name: "甲(Twin)", SourceKey: sts},
			{Name: "乙(Twin)", SourceKey: sts},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.Merges) != 1 {
			t.Fatalf("expected 1 coalesced merge action, got %+v", plan.Merges)
		}
		m := plan.Merges[0]
		wantSources := []string{"XiaoLanHe(Slay the Spires)", "小蓝盒(Slay the Spire)", "杀戮尖塔"}
		if m.Target != "杀戮尖塔(Slay the Spire)" || !reflect.DeepEqual(m.Sources, wantSources) {
			t.Fatalf("coalesced merge=%+v want target=杀戮尖塔(Slay the Spire) sources=%v", m, wantSources)
		}
		reasons := map[string]bool{}
		for _, rg := range plan.ReviewGroups {
			reasons[rg.Reason] = true
		}
		for _, want := range []string{"brand_empty_alias", "brand_target_in_review", "brand_no_match", "brand_ambiguous_match", "incompatible_aliases"} {
			if !reasons[want] {
				t.Fatalf("missing review reason %q in %+v", want, plan.ReviewGroups)
			}
		}
	})

	t.Run("shuffled input produces identical plan digest", func(t *testing.T) {
		recsA := []GraphEntityRecord{
			{Name: "玛莲妮亚(Malenia, Blade of Miquella)", SourceKey: gameSrc("elden-ring", "a")},
			{Name: "玛莲妮亚(Malenia)", SourceKey: gameSrc("elden-ring", "b")},
			{Name: "义体", SourceKey: gameSrc("cyberpunk-2077", "c")},
			{Name: "义体(Cyberware)", SourceKey: gameSrc("cyberpunk-2077", "d")},
			{Name: "小蓝盒(Slay the Spire)", SourceKey: gameSrc("slay-the-spire", "e")},
			{Name: "杀戮尖塔(Slay the Spire)", SourceKey: gameSrc("slay-the-spire", "f")},
		}
		recsB := []GraphEntityRecord{recsA[5], recsA[2], recsA[0], recsA[4], recsA[1], recsA[3]}
		planA := PlanGraphAliasMerges(recsA, nil, 100)
		planB := PlanGraphAliasMerges(recsB, nil, 100)
		if planA.PlanDigest == "" || planA.PlanDigest != planB.PlanDigest {
			t.Fatalf("digest mismatch: %s vs %s", planA.PlanDigest, planB.PlanDigest)
		}
	})
}

func TestGraphAliasOverrides(t *testing.T) {
	sts := gameSrc("slay-the-spire", "a")
	hk := gameSrc("hollow-knight", "b")
	bmw := gameSrc("black-myth-wukong", "c")

	t.Run("full merge, partial merge, keep separate, and post-apply idempotency", func(t *testing.T) {
		ov := &GraphAliasOverrideFile{
			Version: 1,
			Groups: []GraphAliasOverrideGroup{
				{
					Game:   "black-myth-wukong",
					Names:  []string{"劈棍", "劈棍(Smash Stance)", "劈棍(Splitting Staff)"},
					Merges: []GraphAliasMergeSpec{{Target: "劈棍", Sources: []string{"劈棍(Smash Stance)", "劈棍(Splitting Staff)"}}},
					Reason: "same stance",
				},
				{
					Game:   "slay-the-spire",
					Names:  []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{{Target: "消耗", Sources: []string{"消耗(Exhaust)"}}},
					Reason: "keep Consume separate",
				},
				{
					Game:   "slay-the-spire",
					Names:  []string{"愤怒(Anger)", "愤怒(Wrath)"},
					Merges: []GraphAliasMergeSpec{},
					Reason: "distinct",
				},
			},
		}
		before := []GraphEntityRecord{
			{Name: "劈棍", SourceKey: bmw},
			{Name: "劈棍(Smash Stance)", SourceKey: bmw},
			{Name: "劈棍(Splitting Staff)", SourceKey: bmw},
			{Name: "消耗", SourceKey: sts},
			{Name: "消耗(Consume)", SourceKey: sts},
			{Name: "消耗(Exhaust)", SourceKey: sts},
			{Name: "愤怒(Anger)", SourceKey: sts},
			{Name: "愤怒(Wrath)", SourceKey: sts},
		}
		p1 := PlanGraphAliasMerges(before, ov, len(before))
		if len(p1.InvalidOverrides) != 0 || len(p1.ReviewGroups) != 0 || len(p1.Merges) != 2 || len(p1.ResolvedGroups) != 1 {
			t.Fatalf("p1=%+v", p1)
		}
		if p1.ResolvedGroups[0].Status != GraphAliasStatusKeepSeparate {
			t.Fatalf("resolved=%+v", p1.ResolvedGroups[0])
		}

		// Simulate post-apply state: 劈棍 left as lone target, 消耗 left as {消耗, 消耗(Consume)}.
		after := []GraphEntityRecord{
			{Name: "劈棍", SourceKey: bmw},
			{Name: "消耗", SourceKey: sts},
			{Name: "消耗(Consume)", SourceKey: sts},
			{Name: "愤怒(Anger)", SourceKey: sts},
			{Name: "愤怒(Wrath)", SourceKey: sts},
		}
		p2 := PlanGraphAliasMerges(after, ov, len(after))
		if len(p2.Merges) != 0 || len(p2.ReviewGroups) != 0 || len(p2.InvalidOverrides) != 0 {
			t.Fatalf("post-apply plan must be 0 merges/0 review/0 invalid (no single-alias auto-merge!), got %+v", p2)
		}
		if len(p2.ResolvedGroups) != 3 || p2.Summary.AlreadySatisfiedCount != 2 || p2.Summary.ResolvedSeparateCount != 2 {
			t.Fatalf("p2 resolved/summary=%+v / %+v", p2.ResolvedGroups, p2.Summary)
		}
	})

	t.Run("mid-execution partial subset emits only remaining sources", func(t *testing.T) {
		ov := &GraphAliasOverrideFile{
			Version: 1,
			Groups: []GraphAliasOverrideGroup{{
				Game:   "black-myth-wukong",
				Names:  []string{"劈棍", "劈棍(Smash Stance)", "劈棍(Splitting Staff)"},
				Merges: []GraphAliasMergeSpec{{Target: "劈棍", Sources: []string{"劈棍(Smash Stance)", "劈棍(Splitting Staff)"}}},
			}},
		}
		// One source already merged, one still remaining.
		mid := []GraphEntityRecord{
			{Name: "劈棍", SourceKey: bmw},
			{Name: "劈棍(Splitting Staff)", SourceKey: bmw},
		}
		p := PlanGraphAliasMerges(mid, ov, len(mid))
		if len(p.InvalidOverrides) != 0 || len(p.Merges) != 1 || p.Merges[0].Target != "劈棍" || !reflect.DeepEqual(p.Merges[0].Sources, []string{"劈棍(Splitting Staff)"}) {
			t.Fatalf("mid-subset plan=%+v", p)
		}
	})

	t.Run("all invalid override conditions detected and fail-closed to review", func(t *testing.T) {
		baseRecs := []GraphEntityRecord{
			{Name: "消耗", SourceKey: sts},
			{Name: "消耗(Consume)", SourceKey: sts},
			{Name: "消耗(Exhaust)", SourceKey: sts},
		}
		cases := []struct {
			name   string
			recs   []GraphEntityRecord
			ov     *GraphAliasOverrideFile
			reason string
		}{
			{
				name:   "invalid version",
				recs:   baseRecs,
				ov:     &GraphAliasOverrideFile{Version: 2},
				reason: "invalid_version:2",
			},
			{
				name: "target not in names",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{{Target: "消耗(Other)", Sources: []string{"消耗(Exhaust)"}}},
				}}},
				reason: "target_not_in_names",
			},
			{
				name: "source not in names",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{{Target: "消耗", Sources: []string{"消耗(Missing)"}}},
				}}},
				reason: "source_not_in_names",
			},
			{
				name: "target in sources (self merge)",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{{Target: "消耗", Sources: []string{"消耗", "消耗(Exhaust)"}}},
				}}},
				reason: "target_in_sources",
			},
			{
				name: "overlapping sources",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{
						{Target: "消耗", Sources: []string{"消耗(Exhaust)"}},
						{Target: "消耗(Consume)", Sources: []string{"消耗(Exhaust)"}},
					},
				}}},
				reason: "overlapping_sources",
			},
			{
				name: "empty sources",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{{Target: "消耗", Sources: []string{}}},
				}}},
				reason: "empty_sources",
			},
			{
				name: "duplicate target",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"},
					Merges: []GraphAliasMergeSpec{
						{Target: "消耗", Sources: []string{"消耗(Exhaust)"}},
						{Target: "消耗", Sources: []string{"消耗(Consume)"}},
					},
				}}},
				reason: "duplicate_target",
			},
			{
				name: "duplicate group",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{
					{Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"}, Merges: []GraphAliasMergeSpec{}},
					{Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Exhaust)"}, Merges: []GraphAliasMergeSpec{}},
				}},
				reason: "duplicate_group",
			},
			{
				name: "member mismatch",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "slay-the-spire", Names: []string{"消耗", "消耗(Consume)", "消耗(Other)"}, Merges: []GraphAliasMergeSpec{},
				}}},
				reason: "member_mismatch",
			},
			{
				name: "targets compatible group fails closed to review",
				recs: []GraphEntityRecord{
					{Name: "护符(Charm)", SourceKey: hk},
					{Name: "护符(Charms)", SourceKey: hk},
				},
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "hollow-knight", Names: []string{"护符(Charm)", "护符(Charms)"}, Merges: []GraphAliasMergeSpec{},
				}}},
				reason: "targets_compatible_group",
			},
			{
				name: "group not found",
				recs: baseRecs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Game: "hollow-knight", Names: []string{"不存在(A)", "不存在(B)"}, Merges: []GraphAliasMergeSpec{},
				}}},
				reason: "group_not_found",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := PlanGraphAliasMerges(tc.recs, tc.ov, len(tc.recs))
				if len(p.Merges) != 0 {
					t.Fatalf("expected 0 merges on invalid override %s, got %+v", tc.name, p.Merges)
				}
				found := false
				for _, inv := range p.InvalidOverrides {
					if inv.Reason == tc.reason {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected invalid reason %q, got %+v", tc.reason, p.InvalidOverrides)
				}
				if tc.reason != "group_not_found" && len(p.ReviewGroups) == 0 {
					t.Fatalf("expected affected group to fail-closed to review for %s", tc.name)
				}
			})
		}
	})

	t.Run("cross_lang_mirror overrides positive, post-apply idempotency, and invalid fail-closed", func(t *testing.T) {
		apex := gameSrc("apex-legends", "d")
		recs := []GraphEntityRecord{
			{Name: "突击位(Assault)", SourceKey: apex},
			{Name: "进攻(Assault)", SourceKey: apex},
			{Name: "Assault(突击)", SourceKey: apex},
		}
		ov := &GraphAliasOverrideFile{
			Version: 1,
			Groups: []GraphAliasOverrideGroup{{
				Kind:   GraphAliasOverrideKindCrossLangMirror,
				Game:   "apex-legends",
				Names:  []string{"突击位(Assault)", "进攻(Assault)", "Assault(突击)"},
				Merges: []GraphAliasMergeSpec{{Target: "突击位(Assault)", Sources: []string{"Assault(突击)", "进攻(Assault)"}}},
				Reason: "same Apex Assault class",
			}},
		}

		// Candidate pre-filter must include all mirror override members.
		cands := GraphAliasCandidateNames([]string{"突击位(Assault)", "进攻(Assault)", "Assault(突击)", "无关实体"}, ov)
		if !reflect.DeepEqual(cands, []string{"Assault(突击)", "突击位(Assault)", "进攻(Assault)"}) {
			t.Fatalf("cands=%v", cands)
		}

		p1 := PlanGraphAliasMerges(recs, ov, len(recs))
		if len(p1.InvalidOverrides) != 0 || len(p1.ReviewGroups) != 0 || len(p1.Merges) != 1 {
			t.Fatalf("p1=%+v", p1)
		}
		if p1.Merges[0].Target != "突击位(Assault)" || !reflect.DeepEqual(p1.Merges[0].Sources, []string{"Assault(突击)", "进攻(Assault)"}) {
			t.Fatalf("merge=%+v", p1.Merges[0])
		}

		// Simulate post-apply lone surviving target -> already_satisfied idempotency.
		after := []GraphEntityRecord{{Name: "突击位(Assault)", SourceKey: apex}}
		p2 := PlanGraphAliasMerges(after, ov, len(after))
		if len(p2.Merges) != 0 || len(p2.ReviewGroups) != 0 || len(p2.InvalidOverrides) != 0 {
			t.Fatalf("post-apply mirror replan must be clean, got %+v", p2)
		}
		if len(p2.ResolvedGroups) != 1 || p2.ResolvedGroups[0].Status != GraphAliasStatusAlreadySatisfied {
			t.Fatalf("expected already_satisfied, got %+v", p2.ResolvedGroups)
		}

		// Invalid cross_lang_mirror override conditions must fail closed.
		invalidCases := []struct {
			name   string
			recs   []GraphEntityRecord
			ov     *GraphAliasOverrideFile
			reason string
		}{
			{
				name: "unknown kind",
				recs: recs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Kind: "unknown_kind", Game: "apex-legends", Names: []string{"突击位(Assault)", "进攻(Assault)"},
				}}},
				reason: "invalid_kind",
			},
			{
				name: "mixed english keys",
				recs: recs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Kind: GraphAliasOverrideKindCrossLangMirror, Game: "apex-legends",
					Names: []string{"突击位(Assault)", "控制位(Controller)"},
				}}},
				reason: "mixed_english_keys",
			},
			{
				name: "brand member rejected",
				recs: recs,
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{{
					Kind: GraphAliasOverrideKindCrossLangMirror, Game: "apex-legends",
					Names: []string{"小蓝盒(Assault)", "突击位(Assault)"},
				}}},
				reason: "brand_base_not_allowed",
			},
			{
				name: "overlapping entity across same_base and cross_lang_mirror",
				recs: []GraphEntityRecord{
					{Name: "突击位(Assault)", SourceKey: apex},
					{Name: "突击位(Attack)", SourceKey: apex},
					{Name: "进攻(Assault)", SourceKey: apex},
				},
				ov: &GraphAliasOverrideFile{Version: 1, Groups: []GraphAliasOverrideGroup{
					{
						Kind:  GraphAliasOverrideKindSameBase,
						Game:  "apex-legends",
						Names: []string{"突击位(Assault)", "突击位(Attack)"},
					},
					{
						Kind:  GraphAliasOverrideKindCrossLangMirror,
						Game:  "apex-legends",
						Names: []string{"突击位(Assault)", "进攻(Assault)"},
					},
				}},
				reason: "overlapping_override_entity",
			},
		}
		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				p := PlanGraphAliasMerges(tc.recs, tc.ov, len(tc.recs))
				if len(p.Merges) != 0 {
					t.Fatalf("expected 0 merges for %s, got %+v", tc.name, p.Merges)
				}
				found := false
				for _, inv := range p.InvalidOverrides {
					if inv.Reason == tc.reason {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected invalid reason %q, got %+v", tc.reason, p.InvalidOverrides)
				}
			})
		}
	})
}

func TestPlanGraphAliasCrossLangMirror(t *testing.T) {
	apex := gameSrc("apex-legends", "a")
	hk := gameSrc("hollow-knight", "b")

	t.Run("bare english, reversed bilingual, and exact 2-char acronym auto-merge deterministically", func(t *testing.T) {
		allNames := []string{
			"Apex Legends", "Apex英雄(Apex Legends)",
			"Ballistic(弹道)", "弹道(Ballistic)",
			"RP", "排位点数(RP)",
			"无关实体",
		}
		cands := GraphAliasCandidateNames(allNames, nil)
		if len(cands) != 6 {
			t.Fatalf("expected 6 mirror candidates (excluding 无关实体), got %v", cands)
		}

		recsA := []GraphEntityRecord{
			{Name: "Apex Legends", SourceKey: apex},
			{Name: "Apex英雄(Apex Legends)", SourceKey: apex},
			{Name: "Ballistic(弹道)", SourceKey: apex},
			{Name: "弹道(Ballistic)", SourceKey: apex},
			{Name: "RP", SourceKey: apex},
			{Name: "排位点数(RP)", SourceKey: apex},
		}
		recsB := []GraphEntityRecord{recsA[5], recsA[1], recsA[3], recsA[0], recsA[4], recsA[2]}
		pA := PlanGraphAliasMerges(recsA, nil, len(allNames))
		pB := PlanGraphAliasMerges(recsB, nil, len(allNames))

		if pA.PlanDigest != pB.PlanDigest {
			t.Fatalf("shuffled mirror input digest mismatch: %s vs %s", pA.PlanDigest, pB.PlanDigest)
		}
		if len(pA.Merges) != 3 || len(pA.ReviewGroups) != 0 || pA.Summary.CrossLangMirrorGroupCount != 3 {
			t.Fatalf("pA=%+v", pA)
		}
		want := map[string][]string{
			"Apex英雄(Apex Legends)": {"Apex Legends"},
			"弹道(Ballistic)":        {"Ballistic(弹道)"},
			"排位点数(RP)":             {"RP"},
		}
		for _, m := range pA.Merges {
			if !reflect.DeepEqual(m.Sources, want[m.Target]) || m.Category != GraphAliasCategoryCrossLangMirror {
				t.Fatalf("unexpected mirror merge %+v", m)
			}
		}
	})

	t.Run("chained same-base + mirror + brand converges to single action with disjoint Targets and Sources", func(t *testing.T) {
		recs := []GraphEntityRecord{
			// Chain 1: bare Chinese + bilingual + bare English + brand misnaming
			{Name: "Apex英雄", SourceKey: apex},
			{Name: "Apex英雄(Apex Legends)", SourceKey: apex},
			{Name: "Apex Legends", SourceKey: apex},
			{Name: "小蓝盒(Apex Legends)", SourceKey: apex},
			// Chain 2: plural same-base + bare English
			{Name: "护符(Charm)", SourceKey: hk},
			{Name: "护符(Charms)", SourceKey: hk},
			{Name: "Charms", SourceKey: hk},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(recs))
		if len(plan.ReviewGroups) != 0 || len(plan.Merges) != 2 {
			t.Fatalf("expected 2 coalesced merges and 0 review, got %+v", plan)
		}

		// Verify Targets ∩ Sources == ∅ invariant across all merges.
		targets := make(map[string]bool)
		sources := make(map[string]bool)
		for _, m := range plan.Merges {
			targets[m.Target] = true
			for _, s := range m.Sources {
				sources[s] = true
			}
		}
		for tgt := range targets {
			if sources[tgt] {
				t.Fatalf("invariant violated: target %q also appears in sources (%+v)", tgt, plan.Merges)
			}
		}

		byTarget := map[string][]string{}
		for _, m := range plan.Merges {
			byTarget[m.Target] = m.Sources
		}
		wantApex := []string{"Apex Legends", "Apex英雄", "小蓝盒(Apex Legends)"}
		if !reflect.DeepEqual(byTarget["Apex英雄(Apex Legends)"], wantApex) {
			t.Fatalf("apex chain sources=%v want=%v", byTarget["Apex英雄(Apex Legends)"], wantApex)
		}
		wantCharm := []string{"Charms", "护符(Charms)"}
		if !reflect.DeepEqual(byTarget["护符(Charm)"], wantCharm) {
			t.Fatalf("charm chain sources=%v want=%v", byTarget["护符(Charm)"], wantCharm)
		}
	})
}

func TestPlanGraphAliasCrossLangMirrorGuards(t *testing.T) {
	apex := gameSrc("apex-legends", "a")
	sts := gameSrc("slay-the-spire", "b")
	bmw := gameSrc("black-myth-wukong", "c")

	recs := []GraphEntityRecord{
		// 1. Cross-game single entity (<SEP>)
		{Name: "催化剂(Catalyst)", SourceKey: apex + "<SEP>" + sts},
		{Name: "Catalyst(催化剂)", SourceKey: apex},
		// 2. Two distinct single-game entities sharing English key -> must NEVER merge
		{Name: "迪文(Divine)", SourceKey: gameSrc("hollow-knight", "d")},
		{Name: "Divine", SourceKey: sts},
		// 3. Multi-Chinese ambiguous mirror group (Apex Assault)
		{Name: "突击位(Assault)", SourceKey: apex},
		{Name: "进攻(Assault)", SourceKey: apex},
		{Name: "Assault(突击)", SourceKey: apex},
		// 4. Reversed Chinese mismatch
		{Name: "控制位(Controller)", SourceKey: apex},
		{Name: "Controller(控制)", SourceKey: apex},
		// 5. Same-base review group blocks mirror auto-merge
		{Name: "愤怒(Anger)", SourceKey: sts},
		{Name: "愤怒(Wrath)", SourceKey: sts},
		{Name: "Anger", SourceKey: sts},
		// 6. Truncated alias blocks mirror auto-merge
		{Name: "Apex英雄(Apex...)", SourceKey: apex},
		{Name: "Apex", SourceKey: apex},
		// 7. 1-char bare English & case-mismatched 2-char bare English rejected
		{Name: "甲等(A)", SourceKey: apex},
		{Name: "A", SourceKey: apex},
		{Name: "护甲等级(AC)", SourceKey: apex},
		{Name: "ac", SourceKey: apex},
	}

	plan := PlanGraphAliasMerges(recs, nil, len(recs))
	if len(plan.Merges) != 0 {
		t.Fatalf("expected 0 merges across all guard counterexamples, got %+v", plan.Merges)
	}
	reasons := map[string]bool{}
	for _, rg := range plan.ReviewGroups {
		reasons[rg.Reason] = true
	}
	for _, want := range []string{
		"cross_game_or_unscoped",
		"mirror_ambiguous_chinese",
		"mirror_target_in_review",
		"mirror_truncated_alias",
		"mirror_short_english_key",
	} {
		if !reasons[want] {
			t.Fatalf("missing expected review reason %q in %+v", want, plan.ReviewGroups)
		}
	}

	// 8. Stage A override merging bilingual into bare Chinese blocks mirror merge into deleted node.
	ov := &GraphAliasOverrideFile{
		Version: 1,
		Groups: []GraphAliasOverrideGroup{{
			Game:   "black-myth-wukong",
			Names:  []string{"劈棍", "劈棍(Smash Stance)", "劈棍(Splitting Staff)"},
			Merges: []GraphAliasMergeSpec{{Target: "劈棍", Sources: []string{"劈棍(Smash Stance)", "劈棍(Splitting Staff)"}}},
		}},
	}
	recsWithOverride := []GraphEntityRecord{
		{Name: "劈棍", SourceKey: bmw},
		{Name: "劈棍(Smash Stance)", SourceKey: bmw},
		{Name: "劈棍(Splitting Staff)", SourceKey: bmw},
		{Name: "Smash Stance", SourceKey: bmw},
	}
	pOv := PlanGraphAliasMerges(recsWithOverride, ov, len(recsWithOverride))
	if len(pOv.Merges) != 1 || pOv.Merges[0].Target != "劈棍" {
		t.Fatalf("only override merge should run, got %+v", pOv.Merges)
	}
	foundOverriddenReview := false
	for _, rg := range pOv.ReviewGroups {
		if rg.Reason == "mirror_target_overridden_non_bilingual" {
			foundOverriddenReview = true
		}
	}
	if !foundOverriddenReview {
		t.Fatalf("expected mirror_target_overridden_non_bilingual review group, got %+v", pOv.ReviewGroups)
	}
}
