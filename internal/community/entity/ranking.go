package entity

import (
	"math"
	"strings"
	"time"
)

type SortMode string

const (
	SortLatest    SortMode = "latest"
	SortHot       SortMode = "hot"
	SortFeatured  SortMode = "featured"
	SortRecommend SortMode = "recommend"
)

func ParseSortMode(raw string) (SortMode, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return SortLatest, nil
	}
	switch SortMode(trimmed) {
	case SortLatest, SortHot, SortFeatured, SortRecommend:
		return SortMode(trimmed), nil
	default:
		return "", ErrInvalid
	}
}

type EventType string

const (
	EventView       EventType = "view"
	EventLike       EventType = "like"
	EventHelpful    EventType = "helpful"
	EventFunny      EventType = "funny"
	EventComment    EventType = "comment"
	EventBookmark   EventType = "bookmark"
	EventCreatePost EventType = "create_post"
)

// RecommendConfig centralizes all ranking, decay, recall, and rerank weights so no magic numbers
// are scattered across SQL or usecase logic.
type RecommendConfig struct {
	// Hot score engagement weights & Hacker-News-style time decay
	LikeWeight        float64
	HelpfulWeight     float64
	FunnyWeight       float64
	CommentWeight     float64
	BookmarkWeight    float64
	ViewWeight        float64
	HotAgeOffsetHours float64
	HotGravity        float64

	// User interest vector decay
	ProfileMaxEvents    int
	ProfileMinEvents    int
	ProfileHalfLifeDays float64
	EventWeights        map[EventType]float64

	// Multi-channel recall & linear fusion
	ChannelCandidateLimit int
	SemanticWeight        float64
	HotWeight             float64
	AffinityWeight        float64
	FeaturedWeight        float64
	SeenDownrankFactor    float64

	// Sliding-window diversity rerank
	DiversityWindow int
}

func DefaultRecommendConfig() RecommendConfig {
	return RecommendConfig{
		LikeWeight:        1.0,
		HelpfulWeight:     2.0,
		FunnyWeight:       1.5,
		CommentWeight:     3.0,
		BookmarkWeight:    2.5,
		ViewWeight:        0.05,
		HotAgeOffsetHours: 2.0,
		HotGravity:        1.5,

		ProfileMaxEvents:    50,
		ProfileMinEvents:    3,
		ProfileHalfLifeDays: 14.0,
		EventWeights: map[EventType]float64{
			EventCreatePost: 4.0,
			EventBookmark:   3.0,
			EventComment:    2.5,
			EventHelpful:    2.0,
			EventLike:       1.5,
			EventFunny:      1.5,
			EventView:       0.5,
		},

		ChannelCandidateLimit: 40,
		SemanticWeight:        0.45,
		HotWeight:             0.30,
		AffinityWeight:        0.15,
		FeaturedWeight:        0.10,
		SeenDownrankFactor:    0.25,

		DiversityWindow: 3,
	}
}

func (c RecommendConfig) EventWeight(eventType EventType) float64 {
	if w, ok := c.EventWeights[eventType]; ok && w > 0 {
		return w
	}
	return 1.0
}

// ComputeHotScore computes the time-decayed engagement score for a post:
// (1 + weighted_engagement) / (ageHours + offset)^gravity
func ComputeHotScore(post Post, now time.Time, cfg RecommendConfig) float64 {
	like := float64(post.Reactions.Counts[ReactionLike])
	helpful := float64(post.Reactions.Counts[ReactionHelpful])
	funny := float64(post.Reactions.Counts[ReactionFunny])
	numerator := 1.0 +
		cfg.LikeWeight*like +
		cfg.HelpfulWeight*helpful +
		cfg.FunnyWeight*funny +
		cfg.CommentWeight*float64(post.CommentCount) +
		cfg.BookmarkWeight*float64(post.BookmarkCount) +
		cfg.ViewWeight*float64(post.ViewCount)

	ageHours := now.Sub(post.CreatedAt).Hours()
	if ageHours < 0 {
		ageHours = 0
	}
	offset := cfg.HotAgeOffsetHours
	if offset <= 0 {
		offset = 2.0
	}
	gravity := cfg.HotGravity
	if gravity <= 0 {
		gravity = 1.5
	}
	return numerator / math.Pow(ageHours+offset, gravity)
}

// NormalizeVector returns an L2-normalized copy of v, or nil if v has zero norm.
func NormalizeVector(v []float32) []float32 {
	if len(v) == 0 {
		return nil
	}
	var sumSq float64
	for _, x := range v {
		sumSq += float64(x) * float64(x)
	}
	norm := math.Sqrt(sumSq)
	if norm == 0 || math.IsNaN(norm) || math.IsInf(norm, 0) {
		return nil
	}
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / norm)
	}
	return out
}

// CosineSimilarity computes cosine similarity clamped to [0, 1] for ranking fusion.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	denom := math.Sqrt(normA) * math.Sqrt(normB)
	if denom == 0 || math.IsNaN(denom) {
		return 0
	}
	sim := dot / denom
	if sim < 0 {
		return 0
	}
	if sim > 1 {
		return 1
	}
	return sim
}
