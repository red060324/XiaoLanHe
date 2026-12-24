package entity

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeDraft(t *testing.T) {
	draft := DocumentDraft{SourceType: " guide ", Title: " Build Guide ", SourceURL: "https://example.com/guide", GameCode: "Black-Myth-Wukong", RegionCode: "CN", PatchVersion: "1.0", ContentText: " body "}
	normalized, firstKey, envelope, err := NormalizeDraft(draft)
	if err != nil {
		t.Fatal(err)
	}
	_, secondKey, _, err := NormalizeDraft(draft)
	if err != nil || firstKey != secondKey || !IsManagedSource(firstKey) {
		t.Fatalf("keys=%q/%q err=%v", firstKey, secondKey, err)
	}
	if !strings.HasPrefix(firstKey, "xlh-g-black-myth-wukong-") {
		t.Fatalf("expected game-scoped key, got %q", firstKey)
	}
	if ExtractSourceGameCode(firstKey) != "black-myth-wukong" {
		t.Fatalf("ExtractSourceGameCode(%q) = %q", firstKey, ExtractSourceGameCode(firstKey))
	}
	if normalized.GameCode != "black-myth-wukong" || normalized.ContentText != "body" || !strings.Contains(envelope, "XiaoLanHe-Knowledge-v1\nTitle: Build Guide") || !strings.HasSuffix(envelope, "\n\nbody") {
		t.Fatalf("normalized=%+v envelope=%q", normalized, envelope)
	}
	if strings.Contains(envelope, "Source-URL:") || strings.Contains(envelope, "https://example.com/guide") {
		t.Fatalf("envelope must not embed Source-URL to prevent URL graph entities: %q", envelope)
	}
	// Different SourceURL must still produce a different deterministic hash.
	otherURL := draft
	otherURL.SourceURL = "https://example.com/guide-v2"
	_, otherURLKey, _, err := NormalizeDraft(otherURL)
	if err != nil || otherURLKey == firstKey {
		t.Fatalf("different SourceURL must produce different hash: first=%q other=%q err=%v", firstKey, otherURLKey, err)
	}
	// Empty GameCode preserves legacy xlh-<64hex>.txt format.
	noGame := draft
	noGame.GameCode = ""
	_, noGameKey, _, err := NormalizeDraft(noGame)
	if err != nil || !strings.HasPrefix(noGameKey, "xlh-") || strings.HasPrefix(noGameKey, "xlh-g-") || !IsManagedSource(noGameKey) {
		t.Fatalf("unexpected game-less key: %q err=%v", noGameKey, err)
	}
	draft.ContentText = "changed"
	_, changedKey, _, _ := NormalizeDraft(draft)
	if changedKey == firstKey {
		t.Fatal("content must contribute to deterministic source key")
	}
}

func TestNormalizeDraftRejectsUnsafeMetadata(t *testing.T) {
	valid := DocumentDraft{SourceType: "guide", Title: "title", ContentText: "body"}
	for name, mutate := range map[string]func(*DocumentDraft){
		"header injection":  func(d *DocumentDraft) { d.Title = "title\nInjected: yes" },
		"unsafe URL":        func(d *DocumentDraft) { d.SourceURL = "javascript:alert(1)" },
		"blank content":     func(d *DocumentDraft) { d.ContentText = "   " },
		"path game code":    func(d *DocumentDraft) { d.GameCode = "../evil" },
		"slash game code":   func(d *DocumentDraft) { d.GameCode = "a/b" },
		"space game code":   func(d *DocumentDraft) { d.GameCode = "elden ring" },
		"chinese game code": func(d *DocumentDraft) { d.GameCode = "黑神话" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := valid
			mutate(&candidate)
			if _, _, _, err := NormalizeDraft(candidate); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestManagedSourceAndMultiDocExtraction(t *testing.T) {
	valid := "xlh-" + strings.Repeat("a", 64) + ".txt"
	validGame := "xlh-g-elden-ring-" + strings.Repeat("b", 64) + ".txt"
	validGame2 := "xlh-g-elden-ring-" + strings.Repeat("c", 64) + ".txt"
	otherGame := "xlh-g-cyberpunk-2077-" + strings.Repeat("d", 64) + ".txt"
	if !IsManagedSource(valid) || !IsManagedSource(validGame) || !IsManagedSource("xlh-legacy-42.txt") {
		t.Fatal("expected managed sources")
	}
	for _, value := range []string{
		"../" + valid,
		"../" + validGame,
		"other.txt",
		"xlh-legacy-0.txt",
		"xlh-" + strings.Repeat("A", 64) + ".txt",
		"xlh-g-Elden-Ring-" + strings.Repeat("a", 64) + ".txt",
		"xlh-g--" + strings.Repeat("a", 64) + ".txt",
	} {
		if IsManagedSource(value) {
			t.Fatalf("managed=%q", value)
		}
	}
	if got := ExtractSourceGameCode(validGame + "<SEP>" + validGame2); got != "elden-ring" {
		t.Fatalf("same-game <SEP> ExtractSourceGameCode = %q, want elden-ring", got)
	}
	if got := ExtractSourceGameCode(validGame + "<SEP>" + otherGame); got != "" {
		t.Fatalf("cross-game <SEP> ExtractSourceGameCode = %q, want empty", got)
	}
	if !SourceKeyConflictsGame(validGame+"<SEP>"+otherGame, "elden-ring") {
		t.Fatal("expected SourceKeyConflictsGame=true on cross-game <SEP>")
	}
	title, srcType, gc := ParseEnvelopeMetadata("XiaoLanHe-Knowledge-v1\nTitle: 艾尔登法环 Boss 指南\nSource-Type: wiki_guide\nGame-Code: elden-ring\n")
	if title != "艾尔登法环 Boss 指南" || srcType != "wiki_guide" || gc != "elden-ring" {
		t.Fatalf("ParseEnvelopeMetadata got (%q, %q, %q)", title, srcType, gc)
	}
}
