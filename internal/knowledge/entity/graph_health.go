package entity

import (
	"math"
	"sort"
	"strings"
)

type GraphEntityTypeSample struct {
	Name       string `json:"name"`
	EntityType string `json:"entityType"`
}

type GraphHealthReport struct {
	TotalEntities               int            `json:"totalEntities"`
	BilingualCount              int            `json:"bilingualCount"`
	BilingualRate               float64        `json:"bilingualRate"`
	BareEnglishCount            int            `json:"bareEnglishCount"`
	FullwidthBracketCount       int            `json:"fullwidthBracketCount"`
	DuplicateBaseGroups         int            `json:"duplicateBaseGroups"`
	CrossLangMirrorAutoGroups   int            `json:"crossLangMirrorAutoGroups"`
	CrossLangMirrorReviewGroups int            `json:"crossLangMirrorReviewGroups"`
	BrandLeakCount              int            `json:"brandLeakCount"`
	CrossGameCandidateCount     int            `json:"crossGameCandidateCount"`
	TypeSampledCount            int            `json:"typeSampledCount"`
	TypeTruncated               bool           `json:"typeTruncated"`
	UnknownTypeCount            int            `json:"unknownTypeCount"`
	UnknownTypeRate             float64        `json:"unknownTypeRate"`
	EntityTypeCounts            map[string]int `json:"entityTypeCounts"`
}

// NormalizeGraphEntityType preserves exact type semantics while mapping blank
// or "unknown" (case-insensitive) to canonical "UNKNOWN" so unknown types are
// never silently masked as another category.
func NormalizeGraphEntityType(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "unknown") {
		return "UNKNOWN"
	}
	return strings.ToLower(trimmed)
}

// EvaluateGraphHealth computes deterministic zero-LLM graph structural health
// metrics from the full label list, a computed alias plan, and entity type
// samples. All rates are zero-division safe (never NaN/Inf).
func EvaluateGraphHealth(allNames []string, plan GraphAliasPlan, typeSamples []GraphEntityTypeSample, typeTruncated bool) GraphHealthReport {
	uniqueNames := sortedDedup(allNames)
	report := GraphHealthReport{
		TotalEntities:             len(uniqueNames),
		CrossLangMirrorAutoGroups: plan.Summary.CrossLangMirrorGroupCount,
		EntityTypeCounts:          map[string]int{},
	}

	baseCounts := make(map[string]int, len(uniqueNames))
	for _, name := range uniqueNames {
		if strings.ContainsAny(name, "（）") {
			report.FullwidthBracketCount++
		}
		base, _, _ := SplitGraphEntityName(name)
		if IsBrandEntityBase(base) {
			report.BrandLeakCount++
		} else if base != "" {
			baseCounts[base]++
		}
		cl := classifyBilingualEntity(name)
		switch cl.kind {
		case bilingualKindBilingual:
			report.BilingualCount++
		case bilingualKindBareEnglish:
			report.BareEnglishCount++
		}
	}
	for _, count := range baseCounts {
		if count > 1 {
			report.DuplicateBaseGroups++
		}
	}

	for _, rg := range plan.ReviewGroups {
		if strings.HasPrefix(rg.Reason, "mirror_") {
			report.CrossLangMirrorReviewGroups++
		}
		if rg.Reason == "cross_game_or_unscoped" {
			report.CrossGameCandidateCount += len(rg.Names)
		}
	}

	// Deduplicate type samples by trimmed entity name in deterministic order.
	sampleByName := make(map[string]string, len(typeSamples))
	for _, s := range typeSamples {
		n := strings.TrimSpace(s.Name)
		if n == "" {
			continue
		}
		sampleByName[n] = NormalizeGraphEntityType(s.EntityType)
	}
	sampleNames := make([]string, 0, len(sampleByName))
	for n := range sampleByName {
		sampleNames = append(sampleNames, n)
	}
	sort.Strings(sampleNames)
	for _, n := range sampleNames {
		typ := sampleByName[n]
		report.EntityTypeCounts[typ]++
		if typ == "UNKNOWN" {
			report.UnknownTypeCount++
		}
	}
	report.TypeSampledCount = len(sampleNames)
	report.TypeTruncated = typeTruncated || (report.TypeSampledCount < report.TotalEntities)

	if report.TotalEntities > 0 {
		report.BilingualRate = math.Round((float64(report.BilingualCount)/float64(report.TotalEntities))*10000) / 10000
	}
	if report.TypeSampledCount > 0 {
		report.UnknownTypeRate = math.Round((float64(report.UnknownTypeCount)/float64(report.TypeSampledCount))*10000) / 10000
	}
	return report
}
