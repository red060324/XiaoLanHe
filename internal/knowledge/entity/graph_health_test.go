package entity

import (
	"encoding/json"
	"math"
	"testing"
)

func TestEvaluateGraphHealth(t *testing.T) {
	t.Run("computes all structural metrics accurately and flags truncation when sampled < total", func(t *testing.T) {
		apex := gameSrc("apex-legends", "a")
		sts := gameSrc("slay-the-spire", "b")
		allNames := []string{
			"Apex英雄(Apex Legends)",
			"Apex Legends",
			"突击位(Assault)",
			"进攻(Assault)",
			"Assault(突击)",
			"义体",
			"义体(Cyberware)",
			"黑客流派（Netrunner）",
			"小蓝盒(Apex Legends)",
			"催化剂(Catalyst)",
		}
		recs := []GraphEntityRecord{
			{Name: "Apex英雄(Apex Legends)", SourceKey: apex},
			{Name: "Apex Legends", SourceKey: apex},
			{Name: "突击位(Assault)", SourceKey: apex},
			{Name: "进攻(Assault)", SourceKey: apex},
			{Name: "Assault(突击)", SourceKey: apex},
			{Name: "义体", SourceKey: apex},
			{Name: "义体(Cyberware)", SourceKey: apex},
			{Name: "小蓝盒(Apex Legends)", SourceKey: apex},
			{Name: "催化剂(Catalyst)", SourceKey: apex + "<SEP>" + sts},
		}
		plan := PlanGraphAliasMerges(recs, nil, len(allNames))
		samples := []GraphEntityTypeSample{
			{Name: "Apex英雄(Apex Legends)", EntityType: "content"},
			{Name: "Apex Legends", EntityType: ""},
			{Name: "义体", EntityType: "UNKNOWN"},
			{Name: "义体(Cyberware)", EntityType: "Artifact"},
		}

		report := EvaluateGraphHealth(allNames, plan, samples, false)
		if report.TotalEntities != 10 {
			t.Fatalf("totalEntities=%d want 10", report.TotalEntities)
		}
		if report.BilingualCount != 7 {
			t.Fatalf("bilingualCount=%d want 7", report.BilingualCount)
		}
		if report.BilingualRate != 0.7 {
			t.Fatalf("bilingualRate=%v want 0.7", report.BilingualRate)
		}
		if report.BareEnglishCount != 1 {
			t.Fatalf("bareEnglishCount=%d want 1", report.BareEnglishCount)
		}
		if report.FullwidthBracketCount != 1 {
			t.Fatalf("fullwidthBracketCount=%d want 1", report.FullwidthBracketCount)
		}
		if report.DuplicateBaseGroups != 1 {
			t.Fatalf("duplicateBaseGroups=%d want 1", report.DuplicateBaseGroups)
		}
		if report.CrossLangMirrorAutoGroups != 1 {
			t.Fatalf("crossLangMirrorAutoGroups=%d want 1", report.CrossLangMirrorAutoGroups)
		}
		if report.CrossLangMirrorReviewGroups != 1 {
			t.Fatalf("crossLangMirrorReviewGroups=%d want 1", report.CrossLangMirrorReviewGroups)
		}
		if report.BrandLeakCount != 1 {
			t.Fatalf("brandLeakCount=%d want 1", report.BrandLeakCount)
		}
		if report.CrossGameCandidateCount != 1 {
			t.Fatalf("crossGameCandidateCount=%d want 1", report.CrossGameCandidateCount)
		}
		if report.TypeSampledCount != 4 || !report.TypeTruncated {
			t.Fatalf("sampled=%d truncated=%v want 4, true", report.TypeSampledCount, report.TypeTruncated)
		}
		if report.UnknownTypeCount != 2 || report.UnknownTypeRate != 0.5 {
			t.Fatalf("unknown=%d rate=%v want 2, 0.5", report.UnknownTypeCount, report.UnknownTypeRate)
		}
		if report.EntityTypeCounts["UNKNOWN"] != 2 || report.EntityTypeCounts["content"] != 1 || report.EntityTypeCounts["artifact"] != 1 {
			t.Fatalf("entityTypeCounts=%+v", report.EntityTypeCounts)
		}
	})

	t.Run("empty graph and zero samples produce zero rates without NaN and marshal cleanly", func(t *testing.T) {
		report := EvaluateGraphHealth(nil, GraphAliasPlan{}, nil, false)
		if report.TotalEntities != 0 || report.TypeSampledCount != 0 || report.TypeTruncated {
			t.Fatalf("unexpected empty report: %+v", report)
		}
		if math.IsNaN(report.BilingualRate) || math.IsNaN(report.UnknownTypeRate) {
			t.Fatalf("rates must never be NaN: %+v", report)
		}
		raw, err := json.Marshal(report)
		if err != nil || len(raw) == 0 {
			t.Fatalf("json.Marshal empty report failed: err=%v raw=%s", err, raw)
		}
	})
}
