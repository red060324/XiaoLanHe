package entity

import (
	"slices"
	"testing"
)

func TestMergeEffectiveConstraintsPriority(t *testing.T) {
	explicitPrice := int64(10000)
	sessionPrice := int64(8000)
	turnPrice := int64(6000)

	profile := Profile{
		FavoriteGenres:     []string{"rpg"},
		PreferredPlatforms: []string{"pc"},
		DefaultRegion:      "GLOBAL",
		MaxPriceMinor:      &explicitPrice,
		Currency:           "CNY",
	}
	inferred := InferredPreferences{
		FavoriteGenres:     []string{"roguelike"},
		PreferredPlatforms: []string{"steam_deck"},
		DislikedTags:       []string{"horror"},
	}

	t.Run("turn overrides session and explicit profile, inferred ignored when disabled", func(t *testing.T) {
		eff := MergeEffectiveConstraints(
			ConstraintOverrides{Hard: Constraints{MaxPriceMinor: &turnPrice, Platforms: []string{"Switch"}}},
			ConstraintOverrides{Hard: Constraints{MaxPriceMinor: &sessionPrice, Region: "cn"}},
			profile,
			inferred,
			false,
		)
		if eff.MaxPriceMinor == nil || *eff.MaxPriceMinor != 6000 || eff.MaxPriceSource != ConstraintSourceTurn {
			t.Fatalf("maxPrice = %+v (%s)", eff.MaxPriceMinor, eff.MaxPriceSource)
		}
		if eff.Region != "CN" || eff.RegionSource != ConstraintSourceSession {
			t.Fatalf("region = %q (%s)", eff.Region, eff.RegionSource)
		}
		if !slices.Equal(eff.Platforms, []string{"switch"}) || eff.PlatformsSource != ConstraintSourceTurn {
			t.Fatalf("platforms = %v (%s)", eff.Platforms, eff.PlatformsSource)
		}
		if !slices.Equal(eff.SoftGenres, []string{"rpg"}) || len(eff.DislikedTags) != 0 {
			t.Fatalf("softGenres=%v disliked=%v", eff.SoftGenres, eff.DislikedTags)
		}
	})

	t.Run("inferred preferences apply only when autoMemoryEnabled is true", func(t *testing.T) {
		emptyExplicit := EmptyProfile()
		eff := MergeEffectiveConstraints(ConstraintOverrides{}, ConstraintOverrides{}, emptyExplicit, inferred, true)
		if !slices.Equal(eff.Platforms, []string{"steam_deck"}) || eff.PlatformsSource != ConstraintSourceProfileInferred {
			t.Fatalf("platforms = %v (%s)", eff.Platforms, eff.PlatformsSource)
		}
		if !slices.Equal(eff.SoftGenres, []string{"roguelike"}) || !slices.Equal(eff.DislikedTags, []string{"horror"}) {
			t.Fatalf("genres=%v disliked=%v", eff.SoftGenres, eff.DislikedTags)
		}
	})

	t.Run("cleared fields prevent stale constraints from returning", func(t *testing.T) {
		eff := MergeEffectiveConstraints(
			ConstraintOverrides{ClearedFields: []string{"max_price"}},
			ConstraintOverrides{Hard: Constraints{MaxPriceMinor: &sessionPrice}},
			profile,
			inferred,
			false,
		)
		if eff.MaxPriceMinor != nil {
			t.Fatalf("expected cleared maxPrice, got %d", *eff.MaxPriceMinor)
		}
	})
}

func TestQueryPlanRejectsUnionFacetsOverEight(t *testing.T) {
	plan := QueryPlan{
		SchemaVersion: AgentSchemaVersion,
		Units: []QueryUnit{
			{ID: "q1", Text: "unit one", Sources: []QuerySource{SourceCatalog}, Freshness: "stable", RequiredFacets: []string{"f1", "f2", "f3", "f4", "f5"}},
			{ID: "q2", Text: "unit two", Sources: []QuerySource{SourceCatalog}, Freshness: "stable", RequiredFacets: []string{"f6", "f7", "f8", "f9"}},
		},
	}
	err := plan.Validate(map[QuerySource]bool{SourceCatalog: true}, map[LightRAGMode]bool{}, false)
	if err == nil {
		t.Fatal("expected union of 9 facets to be rejected")
	}
}

func TestInlineCitationExtractAndSanitize(t *testing.T) {
	valid := map[string]Evidence{
		"ev_1": {ID: "ev_1", Title: "Catalog"},
		"ev_2": {ID: "ev_2", Title: "Guide"},
	}
	raw := "现价 58 元[ev_1]，推荐搭配护符[ev_2]，不要相信伪造引用[ev_99]和重复[ev_1]。"
	ids := ExtractCitedEvidenceIDs(raw, valid)
	if !slices.Equal(ids, []string{"ev_1", "ev_2"}) {
		t.Fatalf("ids = %v", ids)
	}
	sanitized := SanitizeUnknownCitations(raw, valid)
	if sanitized != "现价 58 元[ev_1]，推荐搭配护符[ev_2]，不要相信伪造引用和重复[ev_1]。" {
		t.Fatalf("sanitized = %q", sanitized)
	}
}
