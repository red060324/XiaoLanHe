package main

import (
	"reflect"
	"strings"
	"testing"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

func r6Src(game string) string {
	return "xlh-g-" + game + "-" + strings.Repeat("a", 64) + ".txt"
}

// TestEmbeddedOverrides uses an independent hardcoded fixture of the 17 R6
// review groups (39 entities) rather than reading names from the JSON file,
// verifying exact merge/partial-merge/keep-separate outcomes and post-apply
// idempotency.
func TestEmbeddedOverrides(t *testing.T) {
	ov, err := knowledgeentity.ParseGraphAliasOverrides(embeddedOverridesJSON)
	if err != nil {
		t.Fatalf("ParseGraphAliasOverrides(embedded): %v", err)
	}
	if len(ov.Groups) != 17 {
		t.Fatalf("expected 17 override groups, got %d", len(ov.Groups))
	}

	// Independent hardcoded R6 17-group / 39-entity fixture.
	fixture := []knowledgeentity.GraphEntityRecord{
		// 1. black-myth-wukong (3)
		{Name: "劈棍", SourceKey: r6Src("black-myth-wukong")},
		{Name: "劈棍(Smash Stance)", SourceKey: r6Src("black-myth-wukong")},
		{Name: "劈棍(Splitting Staff)", SourceKey: r6Src("black-myth-wukong")},
		// 2. baldurs-gate-3 (2)
		{Name: "战争领域牧师(War Cleric)", SourceKey: r6Src("baldurs-gate-3")},
		{Name: "战争领域牧师(War Domain Cleric)", SourceKey: r6Src("baldurs-gate-3")},
		// 3. baldurs-gate-3 (2)
		{Name: "护甲等级(AC)", SourceKey: r6Src("baldurs-gate-3")},
		{Name: "护甲等级(Armour Class, AC)", SourceKey: r6Src("baldurs-gate-3")},
		// 4. elden-ring (2)
		{Name: "普通骨灰(Ashes)", SourceKey: r6Src("elden-ring")},
		{Name: "普通骨灰(Common Ashes)", SourceKey: r6Src("elden-ring")},
		// 5. hollow-knight (3) - partial merge
		{Name: "护符槽", SourceKey: r6Src("hollow-knight")},
		{Name: "护符槽(Notches)", SourceKey: r6Src("hollow-knight")},
		{Name: "护符槽(Charm Notch)", SourceKey: r6Src("hollow-knight")},
		// 6. slay-the-spire (3) - partial merge
		{Name: "消耗", SourceKey: r6Src("slay-the-spire")},
		{Name: "消耗(Exhaust)", SourceKey: r6Src("slay-the-spire")},
		{Name: "消耗(Consume)", SourceKey: r6Src("slay-the-spire")},
		// 7. slay-the-spire (4)
		{Name: "观者", SourceKey: r6Src("slay-the-spire")},
		{Name: "观者(Watcher)", SourceKey: r6Src("slay-the-spire")},
		{Name: "观者(Silent)", SourceKey: r6Src("slay-the-spire")},
		{Name: "观者(Silent/Watcher Context)", SourceKey: r6Src("slay-the-spire")},
		// 8. slay-the-spire (2)
		{Name: "电击(Zap)", SourceKey: r6Src("slay-the-spire")},
		{Name: "电击(Zap/Zap+)", SourceKey: r6Src("slay-the-spire")},
		// 9..17 keep separate (18)
		{Name: "专注(Concentrate)", SourceKey: r6Src("slay-the-spire")},
		{Name: "专注(Focus)", SourceKey: r6Src("slay-the-spire")},
		{Name: "愤怒(Anger)", SourceKey: r6Src("slay-the-spire")},
		{Name: "愤怒(Wrath)", SourceKey: r6Src("slay-the-spire")},
		{Name: "爆发(Burst)", SourceKey: r6Src("slay-the-spire")},
		{Name: "爆发(Eruption)", SourceKey: r6Src("slay-the-spire")},
		{Name: "猛击(Pummel)", SourceKey: r6Src("slay-the-spire")},
		{Name: "猛击(Wallop)", SourceKey: r6Src("slay-the-spire")},
		{Name: "献祭(Immolate)", SourceKey: r6Src("slay-the-spire")},
		{Name: "献祭(Offering)", SourceKey: r6Src("slay-the-spire")},
		{Name: "真言(Mantra)", SourceKey: r6Src("slay-the-spire")},
		{Name: "真言(True Grit)", SourceKey: r6Src("slay-the-spire")},
		{Name: "蛇之戒(Ring of the Serpent)", SourceKey: r6Src("slay-the-spire")},
		{Name: "蛇之戒(Ring of the Snake)", SourceKey: r6Src("slay-the-spire")},
		{Name: "准备就绪(Prepared)", SourceKey: r6Src("slay-the-spire")},
		{Name: "准备就绪(Prepared+)", SourceKey: r6Src("slay-the-spire")},
		{Name: "精算赌博(Calculated Gamble)", SourceKey: r6Src("slay-the-spire")},
		{Name: "精算赌博(Calculated Gamble+)", SourceKey: r6Src("slay-the-spire")},
	}
	if len(fixture) != 39 {
		t.Fatalf("fixture must contain 39 entities, got %d", len(fixture))
	}

	// Without overrides, all 17 groups must go to review with 0 merges.
	plain := knowledgeentity.PlanGraphAliasMerges(fixture, nil, len(fixture))
	if len(plain.Merges) != 0 || len(plain.ReviewGroups) != 17 {
		t.Fatalf("without overrides want 0 merges / 17 review, got merges=%d review=%d", len(plain.Merges), len(plain.ReviewGroups))
	}

	// With embedded overrides, 0 invalid, 0 review, 8 merge/partial-merge, 9 keep-separate.
	plan := knowledgeentity.PlanGraphAliasMerges(fixture, ov, len(fixture))
	if len(plan.InvalidOverrides) != 0 {
		t.Fatalf("expected 0 invalid overrides, got %+v", plan.InvalidOverrides)
	}
	if len(plan.ReviewGroups) != 0 {
		t.Fatalf("expected 0 review groups, got %+v", plan.ReviewGroups)
	}
	if len(plan.Merges) != 8 {
		t.Fatalf("expected 8 merge/partial-merge actions, got %d: %+v", len(plan.Merges), plan.Merges)
	}
	if len(plan.ResolvedGroups) != 9 {
		t.Fatalf("expected 9 keep-separate groups, got %d: %+v", len(plan.ResolvedGroups), plan.ResolvedGroups)
	}

	wantMerges := map[string][]string{
		"劈棍":                 {"劈棍(Smash Stance)", "劈棍(Splitting Staff)"},
		"战争领域牧师(War Cleric)": {"战争领域牧师(War Domain Cleric)"},
		"护甲等级(AC)":           {"护甲等级(Armour Class, AC)"},
		"普通骨灰(Ashes)":        {"普通骨灰(Common Ashes)"},
		"护符槽":                {"护符槽(Notches)"},
		"消耗":                 {"消耗(Exhaust)"},
		"观者":                 {"观者(Silent)", "观者(Silent/Watcher Context)", "观者(Watcher)"},
		"电击(Zap)":            {"电击(Zap/Zap+)"},
	}
	removed := map[string]bool{}
	for _, m := range plan.Merges {
		wantSrc, ok := wantMerges[m.Target]
		if !ok || !reflect.DeepEqual(m.Sources, wantSrc) {
			t.Fatalf("unexpected merge action %+v", m)
		}
		for _, s := range m.Sources {
			removed[s] = true
		}
	}
	if removed["护符槽(Charm Notch)"] || removed["消耗(Consume)"] {
		t.Fatalf("partial-merge preserved items must not be merged: %+v", removed)
	}

	// Simulate applying all 8 merges and re-planning with the same embedded overrides:
	// must produce 0 merges, 0 review, 0 invalid (no single-alias auto-merge on surviving pairs!).
	after := make([]knowledgeentity.GraphEntityRecord, 0, len(fixture)-len(removed))
	for _, rec := range fixture {
		if !removed[rec.Name] {
			after = append(after, rec)
		}
	}
	replan := knowledgeentity.PlanGraphAliasMerges(after, ov, len(after))
	if len(replan.Merges) != 0 || len(replan.ReviewGroups) != 0 || len(replan.InvalidOverrides) != 0 {
		t.Fatalf("post-apply replan must be 0 merges / 0 review / 0 invalid, got %+v", replan)
	}
	if len(replan.ResolvedGroups) != 17 {
		t.Fatalf("expected all 17 override groups resolved/satisfied after apply, got %d", len(replan.ResolvedGroups))
	}
}
