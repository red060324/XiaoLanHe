package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type v2FakeStore struct {
	Directory
	posts       map[int64]entity.Post
	comments    map[int64]entity.Comment
	nextComment int64
	lastReply   struct {
		rootID, replyToID, replyToUserID int64
	}
	views     map[int64]int64
	bookmarks map[int64]bool
	events    []UserEventRecord
}

func newV2FakeStore() *v2FakeStore {
	now := time.Now().UTC()
	return &v2FakeStore{
		posts: map[int64]entity.Post{
			1: {ID: 1, Author: entity.Author{ID: 10}, Game: &entity.Game{ID: 100}, Title: "黑神话攻略", Status: entity.StatusPublished, CreatedAt: now.Add(-1 * time.Hour)},
			2: {ID: 2, Author: entity.Author{ID: 11}, Game: &entity.Game{ID: 101}, Title: "法环评测", Status: entity.StatusPublished, IsFeatured: true, CreatedAt: now.Add(-2 * time.Hour)},
		},
		comments: map[int64]entity.Comment{
			10: {ID: 10, PostID: 1, Author: entity.Author{ID: 20}, Content: "主评论", Status: entity.StatusPublished},
			11: {ID: 11, PostID: 1, RootID: 10, Author: entity.Author{ID: 21}, Content: "子回复", Status: entity.StatusPublished},
		},
		nextComment: 100,
		views:       map[int64]int64{},
		bookmarks:   map[int64]bool{},
	}
}

func (f *v2FakeStore) ListPosts(_ context.Context, _ PostFilter) ([]entity.Post, error) {
	return []entity.Post{f.posts[1], f.posts[2]}, nil
}
func (f *v2FakeStore) GetPost(_ context.Context, id, _ int64, _ bool) (entity.Post, error) {
	p, ok := f.posts[id]
	if !ok {
		return entity.Post{}, ErrNotFound
	}
	return p, nil
}
func (f *v2FakeStore) CreatePost(_ context.Context, authorID int64, draft entity.PostDraft) (entity.Post, error) {
	p := entity.Post{ID: 99, Author: entity.Author{ID: authorID}, Title: draft.Title, Content: draft.Content, Status: entity.StatusPublished}
	f.posts[p.ID] = p
	return p, nil
}
func (f *v2FakeStore) UpdatePost(_ context.Context, id, _ int64, draft entity.PostDraft) (entity.Post, error) {
	p := f.posts[id]
	p.Title, p.Content = draft.Title, draft.Content
	f.posts[id] = p
	return p, nil
}
func (f *v2FakeStore) DeletePost(context.Context, int64) error { return nil }
func (f *v2FakeStore) ModeratePost(_ context.Context, id int64, status entity.Status) (entity.Post, error) {
	p := f.posts[id]
	p.Status = status
	return p, nil
}
func (f *v2FakeStore) ListComments(context.Context, CommentFilter) ([]entity.Comment, error) {
	return []entity.Comment{f.comments[10]}, nil
}
func (f *v2FakeStore) GetComment(_ context.Context, id int64, _ bool) (entity.Comment, error) {
	c, ok := f.comments[id]
	if !ok {
		return entity.Comment{}, ErrNotFound
	}
	return c, nil
}
func (f *v2FakeStore) CreateComment(_ context.Context, postID, authorID int64, content string) (entity.Comment, error) {
	f.nextComment++
	return entity.Comment{ID: f.nextComment, PostID: postID, Author: entity.Author{ID: authorID}, Content: content}, nil
}
func (f *v2FakeStore) UpdateComment(_ context.Context, id int64, content string) (entity.Comment, error) {
	c := f.comments[id]
	c.Content = content
	return c, nil
}
func (f *v2FakeStore) DeleteComment(context.Context, int64) error { return nil }
func (f *v2FakeStore) ModerateComment(_ context.Context, id int64, status entity.Status) (entity.Comment, error) {
	c := f.comments[id]
	c.Status = status
	return c, nil
}
func (f *v2FakeStore) SetReaction(context.Context, int64, int64, entity.ReactionType, bool) (entity.ReactionSummary, error) {
	return entity.ReactionSummary{}, nil
}
func (f *v2FakeStore) SetBookmark(_ context.Context, postID, _ int64, active bool) (entity.BookmarkResult, error) {
	f.bookmarks[postID] = active
	var cnt int64
	if active {
		cnt = 1
	}
	return entity.BookmarkResult{Bookmarked: active, BookmarkCount: cnt}, nil
}
func (f *v2FakeStore) SetPostFlags(_ context.Context, postID int64, flags entity.PostFlags) (entity.Post, error) {
	p := f.posts[postID]
	if flags.IsPinned != nil {
		p.IsPinned = *flags.IsPinned
	}
	if flags.IsFeatured != nil {
		p.IsFeatured = *flags.IsFeatured
	}
	f.posts[postID] = p
	return p, nil
}
func (f *v2FakeStore) IncrementView(_ context.Context, postID, _ int64) error {
	f.views[postID]++
	return nil
}
func (f *v2FakeStore) CreateReply(_ context.Context, postID, authorID, rootID, replyToCommentID, replyToUserID int64, content string) (entity.Comment, error) {
	f.nextComment++
	f.lastReply.rootID = rootID
	f.lastReply.replyToID = replyToCommentID
	f.lastReply.replyToUserID = replyToUserID
	return entity.Comment{
		ID: f.nextComment, PostID: postID, RootID: rootID, ReplyToCommentID: replyToCommentID,
		Author: entity.Author{ID: authorID}, Content: content,
	}, nil
}
func (f *v2FakeStore) ListReplies(context.Context, int64, int64, Cursor, int) ([]entity.Comment, error) {
	return []entity.Comment{f.comments[11]}, nil
}
func (f *v2FakeStore) ListUserRecentEvents(context.Context, int64, int) ([]UserEventRecord, error) {
	return f.events, nil
}
func (f *v2FakeStore) RecallSemanticPosts(context.Context, int64, []float32, PostFilter, int) ([]SemanticCandidate, error) {
	return []SemanticCandidate{{Post: f.posts[1], Similarity: 0.9}}, nil
}
func (f *v2FakeStore) RecallAffinityPosts(context.Context, int64, []int64, []string, PostFilter, int) ([]RecallCandidate, error) {
	return []RecallCandidate{{Post: f.posts[1]}}, nil
}
func (f *v2FakeStore) RecallExplorePosts(context.Context, int64, PostFilter, int) ([]RecallCandidate, error) {
	return []RecallCandidate{{Post: f.posts[2]}, {Post: f.posts[1]}}, nil
}

type noopCatalog struct{}

func (noopCatalog) GameExists(context.Context, int64) (bool, error) { return true, nil }

func TestServiceV2TwoLevelRepliesBookmarksFlagsAndRecommend(t *testing.T) {
	store := newV2FakeStore()
	svc := NewService(store, noopCatalog{})
	user := auth.Principal{UserID: 30, Role: auth.RoleUser}
	admin := auth.Principal{UserID: 1, Role: auth.RoleAdmin}

	// Replying to an L2 comment (id=11, root=10, author=21) must flatten root_id=10 and set reply_to_user=21.
	reply, err := svc.CreateCommentWithReply(context.Background(), user, 1, "同意你的观点", 0, 11)
	if err != nil {
		t.Fatalf("CreateCommentWithReply err=%v", err)
	}
	if reply.RootID != 10 || store.lastReply.rootID != 10 || store.lastReply.replyToID != 11 || store.lastReply.replyToUserID != 21 {
		t.Fatalf("unexpected L2 flattening: reply=%+v last=%+v", reply, store.lastReply)
	}

	// Bookmarks require auth and toggle cleanly.
	if _, err := svc.SetBookmark(context.Background(), auth.Principal{}, 1, true); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("guest bookmark err=%v", err)
	}
	bm, err := svc.SetBookmark(context.Background(), user, 1, true)
	if err != nil || !bm.Bookmarked || bm.BookmarkCount != 1 {
		t.Fatalf("bookmark=%+v err=%v", bm, err)
	}

	// Pin/feature requires admin.
	tr := true
	if _, err := svc.SetPostFlags(context.Background(), user, 1, entity.PostFlags{IsPinned: &tr}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin flags err=%v", err)
	}
	flagged, err := svc.SetPostFlags(context.Background(), admin, 1, entity.PostFlags{IsPinned: &tr, IsFeatured: &tr})
	if err != nil || !flagged.IsPinned || !flagged.IsFeatured {
		t.Fatalf("flagged=%+v err=%v", flagged, err)
	}

	// Recommend feed works for both guest and logged-in user.
	page, err := svc.ListPosts(context.Background(), ListPostsInput{Sort: "recommend", ViewerID: 0, Limit: 10})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("recommend page=%+v err=%v", page, err)
	}
	if !page.Items[0].IsPinned {
		t.Fatalf("expected pinned post first in recommend feed, got id=%d", page.Items[0].ID)
	}
}

func TestRecommendationPaginationWhenRankingChanges(t *testing.T) {
	store := newV2FakeStore()
	service := NewService(store, noopCatalog{})
	input := ListPostsInput{Sort: "recommend", ViewerID: 30, Limit: 1}
	first, err := service.ListPosts(context.Background(), input)
	if err != nil || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal(first, err)
	}
	post := first.Items[0]
	post.CreatedAt = time.Now().Add(-365 * 24 * time.Hour)
	post.IsFeatured = false
	store.posts[post.ID] = post
	input.Cursor = first.NextCursor
	next, err := service.ListPosts(context.Background(), input)
	if err != nil || len(next.Items) != 1 || next.Items[0].ID == post.ID || next.NextCursor != "" {
		t.Fatal(next, err)
	}
	input.Cursor = "r.AA"
	if _, err = service.ListPosts(context.Background(), input); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}

type failedSemanticStore struct{ *v2FakeStore }

func (s failedSemanticStore) RecallSemanticPosts(context.Context, int64, []float32, PostFilter, int) ([]SemanticCandidate, error) {
	return nil, errors.New("vector unavailable")
}

type offlineProfile struct{ RecommendCache }

func (offlineProfile) GetUserProfile(context.Context, int64) (UserProfile, bool) {
	return UserProfile{Vector: []float32{1}}, true
}
func (offlineProfile) GetSeenPostIDs(context.Context, int64) map[int64]bool           { return nil }
func (offlineProfile) MarkSeenPostIDs(context.Context, int64, []int64, time.Duration) {}

func TestRecommendationRetainsOtherSourcesOnVectorFailure(t *testing.T) {
	svc := NewService(failedSemanticStore{newV2FakeStore()}, noopCatalog{}).WithRecommendCache(offlineProfile{})
	page, err := svc.ListPosts(context.Background(), ListPostsInput{Sort: "recommend", ViewerID: 7})
	if err != nil || len(page.Items) != 2 || page.Items[0].ID == page.Items[1].ID {
		t.Fatal(page, err)
	}
}
