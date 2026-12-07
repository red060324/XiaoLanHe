package eino

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
)

func TestPreferenceExtractorNodeStrictJSON(t *testing.T) {
	fake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"favoriteGenres":["肉鸽"],"preferredPlatforms":["PC"],"dislikedTags":["恐怖"]}`, nil), nil
		},
	}
	node := NewPreferenceExtractorNode(fake)
	got, err := node.Extract(context.Background(), entity.InferredPreferences{}, "", []entity.Message{{Role: "user", Content: "我喜欢PC肉鸽，不玩恐怖"}})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got.FavoriteGenres) != 1 || got.FavoriteGenres[0] != "肉鸽" || len(got.DislikedTags) != 1 {
		t.Fatalf("unexpected extracted prefs: %+v", got)
	}

	badFake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"favoriteGenres":[],"unknownField":true}`, nil), nil
		},
	}
	if _, err := NewPreferenceExtractorNode(badFake).Extract(context.Background(), entity.InferredPreferences{}, "", nil); err == nil {
		t.Fatalf("expected error on unknown JSON field")
	}
}
