package usecase

import (
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
)

func TestBuildUserProfileHalfLifeDecayAndNormalization(t *testing.T) {
	cfg := entity.DefaultRecommendConfig()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	// Fewer than ProfileMinEvents returns empty cold-start profile.
	if p := BuildUserProfile([]UserEventRecord{{PostID: 1, EventType: entity.EventView, CreatedAt: now}}, now, cfg); len(p.Vector) != 0 {
		t.Fatalf("expected empty cold-start profile, got %+v", p)
	}

	events := []UserEventRecord{
		{PostID: 1, EventType: entity.EventBookmark, CreatedAt: now.Add(-1 * time.Hour), GameID: 10, Topics: []string{"攻略心得"}, Embedding: []float32{1, 0}},
		{PostID: 2, EventType: entity.EventComment, CreatedAt: now.Add(-2 * time.Hour), GameID: 10, Topics: []string{"攻略心得"}, Embedding: []float32{1, 0}},
		{PostID: 3, EventType: entity.EventView, CreatedAt: now.Add(-28 * 24 * time.Hour), GameID: 20, Topics: []string{"组队交友"}, Embedding: []float32{0, 1}},
	}
	profile := BuildUserProfile(events, now, cfg)
	if len(profile.Vector) != 2 || profile.Vector[0] <= profile.Vector[1] {
		t.Fatalf("expected recent higher-weight events to dominate vector, got %v", profile.Vector)
	}
	if len(profile.GameIDs) != 2 || profile.GameIDs[0] != 10 {
		t.Fatalf("expected game 10 ranked first, got %v", profile.GameIDs)
	}
	if len(profile.Topics) != 2 || profile.Topics[0] != "攻略心得" {
		t.Fatalf("expected 攻略心得 ranked first, got %v", profile.Topics)
	}
}

func TestRankAndRerankSeenDownrankAndSlidingWindowDiversity(t *testing.T) {
	cfg := entity.DefaultRecommendConfig()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	mkPost := func(id, authorID, gameID int64, pinned, featured bool) entity.Post {
		return entity.Post{
			ID:         id,
			Author:     entity.Author{ID: authorID},
			Game:       &entity.Game{ID: gameID},
			IsPinned:   pinned,
			IsFeatured: featured,
			CreatedAt:  now.Add(-2 * time.Hour),
		}
	}

	candidates := []rankedCandidate{
		{post: mkPost(1, 101, 1, false, false), similarity: 0.95},
		{post: mkPost(2, 102, 1, false, false), similarity: 0.92}, // same game 1 as post 1
		{post: mkPost(3, 103, 2, false, false), similarity: 0.85},
		{post: mkPost(4, 104, 3, false, false), similarity: 0.80},
		{post: mkPost(5, 105, 4, true, false), similarity: 0.10}, // pinned -> always first
		{post: mkPost(6, 106, 5, false, true), similarity: 0.99}, // seen -> downranked 0.25x
	}
	seen := map[int64]bool{6: true}

	ranked := RankAndRerank(candidates, seen, now, cfg)
	if len(ranked) != 6 {
		t.Fatalf("expected all 6 candidates preserved (seen downranked, not dropped), got %d", len(ranked))
	}
	if ranked[0].ID != 5 {
		t.Fatalf("expected pinned post 5 first, got %d", ranked[0].ID)
	}
	// After pinned post 5, post 1 (game 1) should be followed by post 3 (game 2) and post 4 (game 3),
	// deferring post 2 (game 1) outside the 3-slot diversity window!
	if ranked[1].ID != 1 || ranked[2].ID != 3 || ranked[3].ID != 4 {
		t.Fatalf("expected diversity rerank order [5,1,3,4,...], got [%d,%d,%d,%d,%d,%d]",
			ranked[0].ID, ranked[1].ID, ranked[2].ID, ranked[3].ID, ranked[4].ID, ranked[5].ID)
	}
	// Seen post 6 should be downranked to the end.
	if ranked[5].ID != 6 {
		t.Fatalf("expected seen post 6 downranked last, got %d", ranked[5].ID)
	}
}
