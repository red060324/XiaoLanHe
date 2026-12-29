package usecase

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
)

const (
	userProfileCacheTTL = 10 * time.Minute
	seenPostsCacheTTL   = 24 * time.Hour
	viewDedupCacheTTL   = 6 * time.Hour
)

// UserProfile is the aggregated short-term interest vector + explicit game/topic affinities.
type UserProfile struct {
	Vector  []float32 `json:"vector,omitempty"`
	GameIDs []int64   `json:"gameIds,omitempty"`
	Topics  []string  `json:"topics,omitempty"`
}

// UserEventRecord is a recent engagement row joined with its post features for profile building.
type UserEventRecord struct {
	PostID    int64
	EventType entity.EventType
	CreatedAt time.Time
	GameID    int64
	Topics    []string
	Embedding []float32
}

// SemanticCandidate pairs a recalled post with its cosine similarity [0, 1]
// and whether it matched the primary search tier (title/game/slug/alias).
type SemanticCandidate struct {
	Post         entity.Post
	Similarity   float64
	PrimaryMatch bool
}

// RecallCandidate pairs a recalled post with its primary search tier flag.
type RecallCandidate struct {
	Post         entity.Post
	PrimaryMatch bool
}

// RecommendStore is an optional Store extension providing multi-channel recall queries.
type RecommendStore interface {
	ListUserRecentEvents(ctx context.Context, userID int64, limit int) ([]UserEventRecord, error)
	RecallSemanticPosts(ctx context.Context, viewerID int64, vector []float32, filter PostFilter, limit int) ([]SemanticCandidate, error)
	RecallAffinityPosts(ctx context.Context, viewerID int64, gameIDs []int64, topics []string, filter PostFilter, limit int) ([]RecallCandidate, error)
	RecallExplorePosts(ctx context.Context, viewerID int64, filter PostFilter, limit int) ([]RecallCandidate, error)
}

// RecommendCache is an optional Redis-backed cache for profiles, 24h seen sets, and 6h view dedup.
type RecommendCache interface {
	GetUserProfile(ctx context.Context, userID int64) (UserProfile, bool)
	SetUserProfile(ctx context.Context, userID int64, profile UserProfile, ttl time.Duration)
	InvalidateUserProfile(ctx context.Context, userID int64)
	GetSeenPostIDs(ctx context.Context, userID int64) map[int64]bool
	MarkSeenPostIDs(ctx context.Context, userID int64, postIDs []int64, ttl time.Duration)
	AcquireViewDedup(ctx context.Context, postID int64, viewerKey string, ttl time.Duration) bool
}

// EmbeddingEnqueuer schedules asynchronous post embedding generation off the request path.
type EmbeddingEnqueuer interface {
	Enqueue(postID int64)
}

// BuildUserProfile aggregates recent user events with exponential time decay (default 14d half-life).
func BuildUserProfile(events []UserEventRecord, now time.Time, cfg entity.RecommendConfig) UserProfile {
	if len(events) < cfg.ProfileMinEvents {
		return UserProfile{}
	}
	halfLife := cfg.ProfileHalfLifeDays
	if halfLife <= 0 {
		halfLife = 14.0
	}

	var accum []float64
	gameWeights := make(map[int64]float64)
	topicWeights := make(map[string]float64)

	for _, ev := range events {
		ageDays := now.Sub(ev.CreatedAt).Hours() / 24.0
		if ageDays < 0 {
			ageDays = 0
		}
		decay := math.Pow(2.0, -ageDays/halfLife)
		w := cfg.EventWeight(ev.EventType) * decay

		if ev.GameID > 0 {
			gameWeights[ev.GameID] += w
		}
		for _, t := range ev.Topics {
			trimmed := strings.TrimSpace(t)
			if trimmed != "" {
				topicWeights[trimmed] += w
			}
		}
		if len(ev.Embedding) > 0 {
			if len(accum) == 0 {
				accum = make([]float64, len(ev.Embedding))
			}
			if len(accum) == len(ev.Embedding) {
				for i, v := range ev.Embedding {
					accum[i] += float64(v) * w
				}
			}
		}
	}

	var vec []float32
	if len(accum) > 0 {
		raw := make([]float32, len(accum))
		for i, v := range accum {
			raw[i] = float32(v)
		}
		vec = entity.NormalizeVector(raw)
	}

	return UserProfile{
		Vector:  vec,
		GameIDs: topWeightedIDs(gameWeights, 8),
		Topics:  topWeightedStrings(topicWeights, 8),
	}
}

type rankedCandidate struct {
	post         entity.Post
	similarity   float64
	affinity     float64
	hotScore     float64
	finalScore   float64
	primaryMatch bool
}

// RankAndRerank normalizes candidate scores, applies linear fusion + 24h seen downrank,
// and executes sliding-window diversity reranking (max 1 per game_id or author_id in window).
// When primary search matches are present, non-pinned candidates are strictly tiered as
// primary -> secondary and reranked independently so incidental body mentions cannot cut ahead.
func RankAndRerank(
	candidates []rankedCandidate,
	seen map[int64]bool,
	now time.Time,
	cfg entity.RecommendConfig,
) []entity.Post {
	if len(candidates) == 0 {
		return nil
	}

	minHot := math.Inf(1)
	maxHot := math.Inf(-1)
	for i := range candidates {
		h := entity.ComputeHotScore(candidates[i].post, now, cfg)
		candidates[i].hotScore = h
		if h < minHot {
			minHot = h
		}
		if h > maxHot {
			maxHot = h
		}
	}
	hotSpan := maxHot - minHot

	seenFactor := cfg.SeenDownrankFactor
	if seenFactor <= 0 || seenFactor > 1 {
		seenFactor = 0.25
	}

	var pinned []rankedCandidate
	var primary []rankedCandidate
	var secondary []rankedCandidate

	for i := range candidates {
		c := candidates[i]
		normHot := 0.5
		if hotSpan > 1e-9 {
			normHot = (c.hotScore - minHot) / hotSpan
		} else if maxHot > 0 {
			normHot = 1.0
		}
		featured := 0.0
		if c.post.IsFeatured {
			featured = 1.0
		}
		score := cfg.SemanticWeight*c.similarity +
			cfg.HotWeight*normHot +
			cfg.AffinityWeight*c.affinity +
			cfg.FeaturedWeight*featured

		if seen != nil && seen[c.post.ID] {
			score *= seenFactor
		}
		c.finalScore = score

		switch {
		case c.post.IsPinned:
			pinned = append(pinned, c)
		case c.primaryMatch:
			primary = append(primary, c)
		default:
			secondary = append(secondary, c)
		}
	}

	sortCandidates := func(list []rankedCandidate) {
		sort.SliceStable(list, func(i, j int) bool {
			if math.Abs(list[i].finalScore-list[j].finalScore) > 1e-9 {
				return list[i].finalScore > list[j].finalScore
			}
			if !list[i].post.CreatedAt.Equal(list[j].post.CreatedAt) {
				return list[i].post.CreatedAt.After(list[j].post.CreatedAt)
			}
			return list[i].post.ID > list[j].post.ID
		})
	}

	sortCandidates(pinned)
	sortCandidates(primary)
	sortCandidates(secondary)

	result := make([]entity.Post, 0, len(candidates))
	for _, p := range pinned {
		result = append(result, p.post)
	}

	window := cfg.DiversityWindow
	appendTier := func(tier []rankedCandidate) {
		if len(tier) == 0 {
			return
		}
		if window <= 1 {
			for _, r := range tier {
				result = append(result, r.post)
			}
			return
		}
		used := make([]bool, len(tier))
		emitted := make([]entity.Post, 0, len(tier))
		for step := 0; step < len(tier); step++ {
			pickedIdx := -1
			fallbackIdx := -1
			for i, cand := range tier {
				if used[i] {
					continue
				}
				if fallbackIdx == -1 {
					fallbackIdx = i
				}
				if !conflictsWithWindow(emitted, cand.post, window-1) {
					pickedIdx = i
					break
				}
			}
			if pickedIdx == -1 {
				pickedIdx = fallbackIdx
			}
			if pickedIdx == -1 {
				break
			}
			used[pickedIdx] = true
			emitted = append(emitted, tier[pickedIdx].post)
		}
		result = append(result, emitted...)
	}

	appendTier(primary)
	appendTier(secondary)
	return result
}

func conflictsWithWindow(emitted []entity.Post, cand entity.Post, lookback int) bool {
	if lookback <= 0 || len(emitted) == 0 {
		return false
	}
	start := len(emitted) - lookback
	if start < 0 {
		start = 0
	}
	for i := start; i < len(emitted); i++ {
		prev := emitted[i]
		if cand.Author.ID > 0 && prev.Author.ID == cand.Author.ID {
			return true
		}
		if cand.Game != nil && prev.Game != nil && cand.Game.ID > 0 && prev.Game.ID == cand.Game.ID {
			return true
		}
	}
	return false
}

func (s *Service) recommendPosts(ctx context.Context, in ListPostsInput, limit int, topic, query string) (PostPage, error) {
	filter := PostFilter{ChannelKey: in.ChannelKey, FeaturedOnly: in.FeaturedOnly, Topic: topic, Query: query}
	rs, ok := s.store.(RecommendStore)
	if !ok {
		// Graceful fallback to latest feed when store does not support recall.
		return s.listStandardPosts(ctx, in, entity.SortLatest, limit, topic, query)
	}

	sent, offset, err := decodeRecommendationCursor(in.Cursor)
	if err != nil {
		return PostPage{}, ErrInvalidInput
	}
	now := time.Now().UTC()
	cfg := s.recommendCfg
	chLimit := cfg.ChannelCandidateLimit
	if chLimit <= 0 {
		chLimit = 40
	}

	var profile UserProfile
	if in.ViewerID > 0 {
		if s.cache != nil {
			if cached, hit := s.cache.GetUserProfile(ctx, in.ViewerID); hit {
				profile = cached
			}
		}
		if len(profile.Vector) == 0 && len(profile.GameIDs) == 0 && len(profile.Topics) == 0 {
			events, evErr := rs.ListUserRecentEvents(ctx, in.ViewerID, cfg.ProfileMaxEvents)
			if evErr == nil && len(events) >= cfg.ProfileMinEvents {
				profile = BuildUserProfile(events, now, cfg)
				if s.cache != nil {
					s.cache.SetUserProfile(ctx, in.ViewerID, profile, userProfileCacheTTL)
				}
			}
		}
	}

	gameSet := make(map[int64]bool, len(profile.GameIDs))
	for _, g := range profile.GameIDs {
		gameSet[g] = true
	}
	topicSet := make(map[string]bool, len(profile.Topics))
	for _, t := range profile.Topics {
		topicSet[strings.ToLower(t)] = true
	}

	candidateMap := make(map[int64]*rankedCandidate, chLimit*3)
	upsert := func(post entity.Post, sim float64, primaryMatch bool) {
		c, exists := candidateMap[post.ID]
		if !exists {
			aff := computeAffinity(post, gameSet, topicSet)
			c = &rankedCandidate{post: post, similarity: sim, affinity: aff, primaryMatch: primaryMatch}
			candidateMap[post.ID] = c
			return
		}
		if sim > c.similarity {
			c.similarity = sim
		}
		if primaryMatch {
			c.primaryMatch = true
		}
	}

	// Channel 1: Semantic vector recall
	if len(profile.Vector) > 0 {
		if semItems, semErr := rs.RecallSemanticPosts(ctx, in.ViewerID, profile.Vector, filter, chLimit); semErr == nil {
			for _, item := range semItems {
				upsert(item.Post, item.Similarity, item.PrimaryMatch)
			}
		}
	}

	// Channel 2: Explicit game + topic affinity recall
	if in.ViewerID > 0 || len(profile.GameIDs) > 0 || len(profile.Topics) > 0 {
		if affItems, affErr := rs.RecallAffinityPosts(ctx, in.ViewerID, profile.GameIDs, profile.Topics, filter, chLimit); affErr == nil {
			for _, item := range affItems {
				upsert(item.Post, 0, item.PrimaryMatch)
			}
		}
	}

	// Channel 3: Global hot + featured explore recall (always runs for diversity & cold-start)
	exploreItems, expErr := rs.RecallExplorePosts(ctx, in.ViewerID, filter, chLimit)
	if expErr != nil && len(candidateMap) == 0 {
		return PostPage{}, expErr
	}
	for _, item := range exploreItems {
		upsert(item.Post, 0, item.PrimaryMatch)
	}

	candidates := make([]rankedCandidate, 0, len(candidateMap))
	for _, c := range candidateMap {
		if !sent[c.post.ID] {
			candidates = append(candidates, *c)
		}
	}

	var seen map[int64]bool
	if in.ViewerID > 0 && s.cache != nil {
		seen = s.cache.GetSeenPostIDs(ctx, in.ViewerID)
	}

	ranked := RankAndRerank(candidates, seen, now, cfg)
	if offset >= len(ranked) {
		return PostPage{Items: []entity.Post{}}, nil
	}
	end := offset + limit
	nextCursor := ""
	if end < len(ranked) {
		for _, post := range ranked[:end] {
			sent[post.ID] = true
		}
		nextCursor = encodeRecommendationCursor(sent)
	} else {
		end = len(ranked)
	}
	pageItems := ranked[offset:end]

	if in.ViewerID > 0 && s.cache != nil && len(pageItems) > 0 {
		ids := make([]int64, len(pageItems))
		for i, p := range pageItems {
			ids[i] = p.ID
		}
		s.cache.MarkSeenPostIDs(ctx, in.ViewerID, ids, seenPostsCacheTTL)
	}

	return PostPage{Items: pageItems, NextCursor: nextCursor}, nil
}

func computeAffinity(post entity.Post, gameSet map[int64]bool, topicSet map[string]bool) float64 {
	var score float64
	if post.Game != nil && gameSet[post.Game.ID] {
		score += 0.6
	} else {
		for _, ch := range post.Channels {
			kind, id, _ := entity.ParseChannel(ch.Key)
			if ch.Enabled && ch.Followed || (kind == "game" && gameSet[id]) {
				score += 0.6
				break
			}
		}
	}
	if len(topicSet) > 0 {
		for _, t := range post.Topics {
			if topicSet[strings.ToLower(strings.TrimSpace(t))] {
				score += 0.4
				break
			}
		}
	}
	if score > 1.0 {
		return 1.0
	}
	return score
}

func topWeightedIDs(weights map[int64]float64, max int) []int64 {
	type kv struct {
		k int64
		v float64
	}
	list := make([]kv, 0, len(weights))
	for k, v := range weights {
		list = append(list, kv{k: k, v: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if len(list) > max {
		list = list[:max]
	}
	out := make([]int64, len(list))
	for i, item := range list {
		out[i] = item.k
	}
	return out
}

func topWeightedStrings(weights map[string]float64, max int) []string {
	type kv struct {
		k string
		v float64
	}
	list := make([]kv, 0, len(weights))
	for k, v := range weights {
		list = append(list, kv{k: k, v: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if len(list) > max {
		list = list[:max]
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.k
	}
	return out
}

func encodeOffsetCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("off:" + strconv.Itoa(offset)))
}

func decodeOffsetCursor(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, ErrInvalidInput
	}
	text := string(decoded)
	if !strings.HasPrefix(text, "off:") {
		return 0, ErrInvalidInput
	}
	n, err := strconv.Atoi(strings.TrimPrefix(text, "off:"))
	if err != nil || n < 0 {
		return 0, ErrInvalidInput
	}
	return n, nil
}

// The seen cache changes the order immediately after a page is read.
// Carry delivered IDs instead of applying an offset to the reordered candidates.
const maxDelivered = 384

func encodeRecommendationCursor(sent map[int64]bool) string {
	if len(sent) >= maxDelivered {
		return ""
	}
	ids := make([]int64, 0, len(sent))
	for id := range sent {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	data := make([]byte, 0, len(ids)*8)
	for _, id := range ids {
		data = binary.BigEndian.AppendUint64(data, uint64(id))
	}
	return "r." + base64.RawURLEncoding.EncodeToString(data)
}
func decodeRecommendationCursor(cursor string) (map[int64]bool, int, error) {
	ids := map[int64]bool{}
	if !strings.HasPrefix(cursor, "r.") {
		offset, err := decodeOffsetCursor(cursor)
		return ids, offset, err
	}
	if len(cursor) > 2+base64.RawURLEncoding.EncodedLen(maxDelivered*8) {
		return nil, 0, ErrInvalidInput
	}
	data, err := base64.RawURLEncoding.DecodeString(cursor[2:])
	if err != nil || len(data) == 0 || len(data)%8 != 0 {
		return nil, 0, ErrInvalidInput
	}
	for len(data) > 0 {
		id := int64(binary.BigEndian.Uint64(data))
		if id <= 0 || ids[id] {
			return nil, 0, ErrInvalidInput
		}
		ids[id] = true
		data = data[8:]
	}
	return ids, 0, nil
}
