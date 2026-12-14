package usecase

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
)

type stubExtractionSessionReader struct {
	userID  int64
	summary string
	recent  []entity.Message
}

func (s stubExtractionSessionReader) LoadSessionContextForExtraction(_ context.Context, _ int64, _ int) (int64, string, []entity.Message, error) {
	return s.userID, s.summary, s.recent, nil
}

type stubInferredPrefStore struct {
	profile   entity.Profile
	found     bool
	allowSave bool
	saveCalls atomic.Int32
	lastSaved entity.InferredPreferences
}

func (s *stubInferredPrefStore) LoadAssistantProfile(_ context.Context, _ int64) (entity.Profile, bool, error) {
	return s.profile, s.found, nil
}

func (s *stubInferredPrefStore) SaveInferredPreferences(_ context.Context, _ int64, inferred entity.InferredPreferences) (bool, error) {
	s.saveCalls.Add(1)
	if !s.allowSave {
		return false, nil
	}
	s.lastSaved = inferred
	return true, nil
}

type stubExtractorNode struct {
	calls  atomic.Int32
	result entity.PreferenceDelta
}

func (s *stubExtractorNode) Extract(_ context.Context, _ entity.InferredPreferences, _ string, _ []entity.Message) (entity.PreferenceDelta, error) {
	s.calls.Add(1)
	return s.result, nil
}

func TestPreferenceExtractorSkipsAnonymousAndOptOutUsers(t *testing.T) {
	node := &stubExtractorNode{result: entity.PreferenceDelta{AddGenres: []string{"RPG"}}}
	store := &stubInferredPrefStore{
		found: true,
		profile: entity.Profile{
			AutoMemoryEnabled: false,
			Inferred:          entity.InferredPreferences{FavoriteGenres: []string{"Metroidvania"}},
		},
		allowSave: false,
	}

	// Case 1: Anonymous session
	anonExtractor := NewPreferenceExtractor(
		stubExtractionSessionReader{userID: 0, recent: []entity.Message{{Role: "user", Content: "我喜欢肉鸽"}}},
		store,
		node,
		PreferenceExtractorConfig{},
	)
	if err := anonExtractor.ExtractForSession(context.Background(), 10); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if node.calls.Load() != 0 || store.saveCalls.Load() != 0 {
		t.Fatalf("anonymous session must never trigger extraction or save")
	}

	// Case 2: Logged-in user with autoMemoryEnabled=false (frozen)
	optOutExtractor := NewPreferenceExtractor(
		stubExtractionSessionReader{userID: 42, recent: []entity.Message{{Role: "user", Content: "我喜欢肉鸽"}}},
		store,
		node,
		PreferenceExtractorConfig{},
	)
	if err := optOutExtractor.ExtractForSession(context.Background(), 11); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if node.calls.Load() != 0 || store.saveCalls.Load() != 0 {
		t.Fatalf("opt-out user must never trigger extraction or overwrite frozen inferred preferences")
	}
}

func TestPreferenceExtractorMergesAndRespectsMidFlightOptOutRace(t *testing.T) {
	node := &stubExtractorNode{result: entity.PreferenceDelta{
		AddGenres:       []string{"Roguelike", "RPG", "rpg"},
		AddPlatforms:    []string{"Steam Deck"},
		RemovePlatforms: []string{"Switch"},
		AddDisliked:     []string{"恐怖", "Soulslike"},
	}}
	store := &stubInferredPrefStore{
		found: true,
		profile: entity.Profile{
			AutoMemoryEnabled: true,
			Inferred: entity.InferredPreferences{
				FavoriteGenres:     []string{"Metroidvania", "Soulslike"},
				PreferredPlatforms: []string{"Switch", "PC"},
				DislikedTags:       []string{"RPG"},
			},
		},
		allowSave: true,
	}
	extractor := NewPreferenceExtractor(
		stubExtractionSessionReader{userID: 7, recent: []entity.Message{{Role: "user", Content: "我卖了 Switch 换 Steam Deck 玩肉鸽和 RPG，最近不想玩魂类和恐怖游戏了"}}},
		store,
		node,
		PreferenceExtractorConfig{},
	)
	if err := extractor.ExtractForSession(context.Background(), 12); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if node.calls.Load() != 1 || store.saveCalls.Load() != 1 {
		t.Fatalf("expected 1 extract and 1 save, got %d/%d", node.calls.Load(), store.saveCalls.Load())
	}
	// Soulslike should be evicted from FavoriteGenres via AddDisliked mutual exclusion;
	// RPG should be evicted from DislikedTags via AddGenres mutual exclusion;
	// Switch should be removed via RemovePlatforms.
	if len(store.lastSaved.FavoriteGenres) != 3 || store.lastSaved.UpdatedAt == nil {
		t.Fatalf("unexpected merged FavoriteGenres: %+v", store.lastSaved)
	}
	for _, g := range store.lastSaved.FavoriteGenres {
		if g == "Soulslike" {
			t.Fatalf("Soulslike should have been evicted from FavoriteGenres when added to DislikedTags: %+v", store.lastSaved)
		}
	}
	for _, d := range store.lastSaved.DislikedTags {
		if d == "RPG" {
			t.Fatalf("RPG should have been evicted from DislikedTags when added to FavoriteGenres: %+v", store.lastSaved)
		}
	}
	if len(store.lastSaved.PreferredPlatforms) != 2 || store.lastSaved.PreferredPlatforms[0] != "PC" || store.lastSaved.PreferredPlatforms[1] != "Steam Deck" {
		t.Fatalf("unexpected merged PreferredPlatforms: %+v", store.lastSaved.PreferredPlatforms)
	}

	// Mid-flight opt-out race: store rejects write atomically.
	store.allowSave = false
	if err := extractor.ExtractForSession(context.Background(), 13); err != nil {
		t.Fatalf("opt-out race should succeed cleanly without error, got %v", err)
	}
}
