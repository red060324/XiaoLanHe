package entity

import (
	"math"
	"testing"
	"time"
)

func TestParseSortMode(t *testing.T) {
	cases := map[string]SortMode{
		"":          SortLatest,
		"latest":    SortLatest,
		"HOT":       SortHot,
		"featured":  SortFeatured,
		"recommend": SortRecommend,
	}
	for in, want := range cases {
		got, err := ParseSortMode(in)
		if err != nil || got != want {
			t.Fatalf("ParseSortMode(%q) = (%q, %v), want %q", in, got, err, want)
		}
	}
	if _, err := ParseSortMode("invalid"); err == nil {
		t.Fatal("expected error for invalid sort mode")
	}
}

func TestComputeHotScoreEngagementAndDecay(t *testing.T) {
	cfg := DefaultRecommendConfig()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	freshLow := Post{
		CreatedAt: now.Add(-1 * time.Hour),
		Reactions: ReactionSummary{Counts: map[ReactionType]int64{ReactionLike: 2}},
	}
	freshHigh := Post{
		CreatedAt:     now.Add(-1 * time.Hour),
		CommentCount:  5,
		BookmarkCount: 3,
		ViewCount:     100,
		Reactions:     ReactionSummary{Counts: map[ReactionType]int64{ReactionLike: 2, ReactionHelpful: 4}},
	}
	staleHigh := freshHigh
	staleHigh.CreatedAt = now.Add(-48 * time.Hour)

	sFreshLow := ComputeHotScore(freshLow, now, cfg)
	sFreshHigh := ComputeHotScore(freshHigh, now, cfg)
	sStaleHigh := ComputeHotScore(staleHigh, now, cfg)

	if !(sFreshHigh > sFreshLow) {
		t.Fatalf("expected higher engagement to score higher: high=%f low=%f", sFreshHigh, sFreshLow)
	}
	if !(sFreshHigh > sStaleHigh) {
		t.Fatalf("expected fresher post to outrank stale post: fresh=%f stale=%f", sFreshHigh, sStaleHigh)
	}
}

func TestVectorNormalizationAndCosine(t *testing.T) {
	a := NormalizeVector([]float32{3, 4})
	if len(a) != 2 || math.Abs(float64(a[0])-0.6) > 1e-5 || math.Abs(float64(a[1])-0.8) > 1e-5 {
		t.Fatalf("unexpected normalized vector: %v", a)
	}
	if sim := CosineSimilarity(a, []float32{3, 4}); math.Abs(sim-1.0) > 1e-5 {
		t.Fatalf("expected identical direction cosine=1, got %f", sim)
	}
	if sim := CosineSimilarity(a, []float32{-4, 3}); sim != 0 {
		t.Fatalf("expected orthogonal cosine=0, got %f", sim)
	}
	if NormalizeVector([]float32{0, 0}) != nil {
		t.Fatal("expected nil for zero vector")
	}
}
