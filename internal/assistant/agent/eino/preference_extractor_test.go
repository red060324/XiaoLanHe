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
			return schema.AssistantMessage(`{"addGenres":["肉鸽"],"removeGenres":["魂类"],"addPlatforms":["PC"],"removePlatforms":[],"addDisliked":["恐怖","魂类"],"removeDisliked":[]}`, nil), nil
		},
	}
	node := NewPreferenceExtractorNode(fake)
	got, err := node.Extract(context.Background(), entity.InferredPreferences{}, "", []entity.Message{{Role: "user", Content: "我喜欢PC肉鸽，不玩恐怖和魂类了"}})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got.AddGenres) != 1 || got.AddGenres[0] != "肉鸽" || len(got.RemoveGenres) != 1 || got.RemoveGenres[0] != "魂类" || len(got.AddDisliked) != 2 {
		t.Fatalf("unexpected extracted delta: %+v", got)
	}

	badFake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"addGenres":[],"unknownField":true}`, nil), nil
		},
	}
	if _, err := NewPreferenceExtractorNode(badFake).Extract(context.Background(), entity.InferredPreferences{}, "", nil); err == nil {
		t.Fatalf("expected error on unknown JSON field")
	}
}
