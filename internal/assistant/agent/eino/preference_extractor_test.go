package eino

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
)

func TestPreferenceExtractorNodeStrictJSONAndCanonicalNormalization(t *testing.T) {
	fake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{
				"addGenres":["肉鸽","Roguelite","大型RPG","双人合作","Metroidvania"],
				"removeGenres":["魂类","Soulslike"],
				"addPlatforms":["PC","电脑","任天堂Switch","PS5"],
				"removePlatforms":["PlayStation 4"],
				"addDisliked":["恐怖","恐怖游戏","魂类"],
				"removeDisliked":[]
			}`, nil), nil
		},
	}
	node := NewPreferenceExtractorNode(fake)
	got, err := node.Extract(context.Background(), entity.InferredPreferences{}, "", []entity.Message{{Role: "user", Content: "我喜欢PC肉鸽和大型RPG，不玩恐怖和魂类了"}})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	wantGenres := []string{"roguelike", "rpg", "co-op", "metroidvania"}
	if !equalStrings(got.AddGenres, wantGenres) {
		t.Fatalf("AddGenres=%v, want %v", got.AddGenres, wantGenres)
	}
	if !equalStrings(got.RemoveGenres, []string{"soulslike"}) {
		t.Fatalf("RemoveGenres=%v, want [soulslike]", got.RemoveGenres)
	}
	if !equalStrings(got.AddPlatforms, []string{"pc", "switch", "ps5"}) {
		t.Fatalf("AddPlatforms=%v, want [pc switch ps5]", got.AddPlatforms)
	}
	if !equalStrings(got.RemovePlatforms, []string{"ps4"}) {
		t.Fatalf("RemovePlatforms=%v, want [ps4]", got.RemovePlatforms)
	}
	if !equalStrings(got.AddDisliked, []string{"horror", "soulslike"}) {
		t.Fatalf("AddDisliked=%v, want [horror soulslike]", got.AddDisliked)
	}

	// Enforce <= 6 items per array across all 6 arrays.
	capDelta := normalizePreferenceDelta(entity.PreferenceDelta{
		AddGenres:       []string{"a", "b", "c", "d", "e", "f", "g", "h"},
		RemoveGenres:    []string{"a", "b", "c", "d", "e", "f", "g"},
		AddPlatforms:    []string{"pc", "switch", "ps5", "ps4", "xbox", "steam_deck", "mobile"},
		RemovePlatforms: []string{"p1", "p2", "p3", "p4", "p5", "p6", "p7"},
		AddDisliked:     []string{"d1", "d2", "d3", "d4", "d5", "d6", "d7"},
		RemoveDisliked:  []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7"},
	})
	for name, list := range map[string][]string{
		"AddGenres":       capDelta.AddGenres,
		"RemoveGenres":    capDelta.RemoveGenres,
		"AddPlatforms":    capDelta.AddPlatforms,
		"RemovePlatforms": capDelta.RemovePlatforms,
		"AddDisliked":     capDelta.AddDisliked,
		"RemoveDisliked":  capDelta.RemoveDisliked,
	} {
		if len(list) != 6 {
			t.Fatalf("%s len=%d, want 6 (%v)", name, len(list), list)
		}
	}

	// Empty neutral dialog delta stays empty.
	neutralFake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"addGenres":[],"removeGenres":[],"addPlatforms":[],"removePlatforms":[],"addDisliked":[],"removeDisliked":[]}`, nil), nil
		},
	}
	neutral, err := NewPreferenceExtractorNode(neutralFake).Extract(context.Background(), entity.InferredPreferences{}, "", []entity.Message{{Role: "user", Content: "请问黑神话悟空现在多少钱？"}})
	if err != nil {
		t.Fatalf("neutral err=%v", err)
	}
	if len(neutral.AddGenres) != 0 || len(neutral.AddPlatforms) != 0 || len(neutral.AddDisliked) != 0 {
		t.Fatalf("expected empty delta on neutral dialog, got %+v", neutral)
	}

	// Strict unknown field rejection still holds.
	badFake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"addGenres":[],"unknownField":true}`, nil), nil
		},
	}
	if _, err := NewPreferenceExtractorNode(badFake).Extract(context.Background(), entity.InferredPreferences{}, "", nil); err == nil {
		t.Fatalf("expected error on unknown JSON field")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
