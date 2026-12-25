package graphiti

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGroupIDForGame(t *testing.T) {
	if got := GroupIDForGame("slay-the-spire"); got != "slay_the_spire" {
		t.Fatalf("got %q want slay_the_spire", got)
	}
	if got := GroupIDForGame("APEX-LEGENDS"); got != "apex_legends" {
		t.Fatalf("got %q want apex_legends", got)
	}
	if got := GroupIDForGame(""); got != "global" {
		t.Fatalf("got %q want global", got)
	}
}

func TestSplitMarkdownEpisodes(t *testing.T) {
	t.Run("multi-heading wiki preserves heading breadcrumbs and respects maxRunes", func(t *testing.T) {
		body := strings.Join([]string{
			"# 《杀戮尖塔》静默猎手",
			"## 技能卡牌",
			"### 罕见",
			strings.Repeat("催化剂（Catalyst）使目标的中毒层数翻倍。", 25),
			"### 稀有",
			strings.Repeat("爆发（Burst）使下一张技能牌的效果翻倍。", 25),
			"## 构筑策略",
			strings.Repeat("周密计划（Well-Laid Plans）保留爆发与催化剂组合。", 30),
		}, "\n\n")
		chunks := SplitMarkdownEpisodes("静默猎手攻略", body, 200, 500)
		if len(chunks) < 3 {
			t.Fatalf("expected >= 3 chunks, got %d", len(chunks))
		}
		for i, ch := range chunks {
			if ch.SeqIndex != i {
				t.Fatalf("seq mismatch at %d: got %d", i, ch.SeqIndex)
			}
			if ch.HeadingPath == "" {
				t.Fatalf("chunk %d missing heading path", i)
			}
			// Allow breadcrumb prefix overhead while keeping body bounded.
			if utf8.RuneCountInString(ch.Content) > 650 {
				t.Fatalf("chunk %d unexpectedly oversized: %d runes", i, utf8.RuneCountInString(ch.Content))
			}
			if len(ch.SearchTokens) == 0 {
				t.Fatalf("chunk %d missing search tokens", i)
			}
		}
	})

	t.Run("short document yields single non-empty episode", func(t *testing.T) {
		chunks := SplitMarkdownEpisodes("短补丁", "有毒烟雾从 2 层中毒提升至 3 层中毒。", 600, 1200)
		if len(chunks) != 1 {
			t.Fatalf("expected 1 chunk, got %d", len(chunks))
		}
		if !strings.Contains(chunks[0].Content, "有毒烟雾") {
			t.Fatalf("unexpected chunk content: %s", chunks[0].Content)
		}
	})
}

func TestExtractSearchTokensCovers2CharChineseAndEnglish(t *testing.T) {
	text := "黑神话悟空劈棍与骨钉战斗，静默猎手通过中毒叠加催化剂，赛博朋克2077的Sandevistan与Cyberdeck互斥。"
	tokens := ExtractSearchTokens(text, 256)
	for _, mustContain := range []string{"中毒", "劈棍", "骨钉", "催化剂", "静默猎", "sandevistan", "cyberdeck", "2077"} {
		if !slices.Contains(tokens, mustContain) {
			t.Fatalf("expected token %q in %v", mustContain, tokens)
		}
	}
}

func TestParseEnvelopeAndHistoricalKeywords(t *testing.T) {
	env := "XiaoLanHe-Knowledge-v1\nTitle: 2.4 补丁\nSource-Type: patch_note\nGame-Code: slay-the-spire\nRegion-Code: CN\nPatch-Version: 2.4\nPatch-Time: 2026-12-26T00:00:00Z\n\n有毒烟雾调整为3层中毒"
	parsed := ParseEnvelope(env)
	if parsed.Title != "2.4 补丁" || parsed.SourceType != "patch_note" || parsed.GameCode != "slay-the-spire" || parsed.PatchVersion != "2.4" {
		t.Fatalf("unexpected parsed envelope: %+v", parsed)
	}
	if parsed.PatchTime == nil || parsed.PatchTime.Format("2006-01-02") != "2026-12-26" {
		t.Fatalf("unexpected patch time: %+v", parsed.PatchTime)
	}
	if !IsHistoricalQuery("有毒烟雾改版之前是多少层中毒") || !IsHistoricalQuery("What was Catalyst before nerf?") {
		t.Fatal("expected historical queries to match")
	}
	if IsHistoricalQuery("杀戮尖塔静默猎手有毒烟雾几层中毒") {
		t.Fatal("active query must not trigger historical mode")
	}
}
