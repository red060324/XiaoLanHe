package entity

import (
	"strings"
	"testing"
)

func TestPostDraftNormalize(t *testing.T) {
	t.Run("trims valid content", func(t *testing.T) {
		draft, err := (PostDraft{GameID: 2, Title: " 标题 ", Content: " 内容 "}).Normalize()
		if err != nil || draft.Title != "标题" || draft.Content != "内容" {
			t.Fatalf("draft=%+v err=%v", draft, err)
		}
	})

	t.Run("accepts unicode boundary", func(t *testing.T) {
		if _, err := (PostDraft{Title: strings.Repeat("界", 160), Content: "内容"}).Normalize(); err != nil {
			t.Fatal(err)
		}
	})

	for name, draft := range map[string]PostDraft{
		"negative game": {GameID: -1, Title: "标题", Content: "内容"},
		"blank title":   {Title: " \n ", Content: "内容"},
		"long title":    {Title: strings.Repeat("界", 161), Content: "内容"},
		"blank content": {Title: "标题", Content: " \n "},
		"long content":  {Title: "标题", Content: strings.Repeat("界", 10001)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := draft.Normalize(); err != ErrInvalid {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestNormalizeComment(t *testing.T) {
	content, err := NormalizeComment(" 评论 ")
	if err != nil || content != "评论" {
		t.Fatalf("content=%q err=%v", content, err)
	}
	if _, err := NormalizeComment(strings.Repeat("界", 3000)); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{" \n ", strings.Repeat("界", 3001)} {
		if _, err := NormalizeComment(value); err != ErrInvalid {
			t.Fatalf("value length=%d err=%v", len(value), err)
		}
	}
}

func TestParseReaction(t *testing.T) {
	for input, want := range map[string]ReactionType{
		" LIKE ": ReactionLike, "helpful": ReactionHelpful, "Funny": ReactionFunny,
	} {
		got, err := ParseReaction(input)
		if err != nil || got != want {
			t.Fatalf("input=%q got=%q err=%v", input, got, err)
		}
	}
	if _, err := ParseReaction("love"); err != ErrInvalid {
		t.Fatalf("err=%v", err)
	}
}

func TestParseModerationStatus(t *testing.T) {
	for input, want := range map[string]Status{" PUBLISHED ": StatusPublished, "Hidden": StatusHidden} {
		got, err := ParseModerationStatus(input)
		if err != nil || got != want {
			t.Fatalf("input=%q got=%q err=%v", input, got, err)
		}
	}
	for _, input := range []string{"deleted", "draft", ""} {
		if _, err := ParseModerationStatus(input); err != ErrInvalid {
			t.Fatalf("input=%q err=%v", input, err)
		}
	}
}

func TestPostAttributionAndAdminPostUpdateNormalize(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	t.Run("original accepts empty or blank optional date and rejects source fields", func(t *testing.T) {
		attr, err := (PostAttribution{ContentOrigin: "", SourcePublishedAt: strPtr("   ")}).Normalize()
		if err != nil || attr.ContentOrigin != OriginOriginal || attr.SourcePublishedAt != nil {
			t.Fatalf("attr=%+v err=%v", attr, err)
		}
		for name, bad := range map[string]PostAttribution{
			"source name on original": {ContentOrigin: OriginOriginal, SourceName: "Steam"},
			"source url on original":  {ContentOrigin: OriginOriginal, SourceURL: "https://steamcommunity.com/app/1"},
			"source date on original": {ContentOrigin: OriginOriginal, SourcePublishedAt: strPtr("2024-08-20")},
			"unknown origin":          {ContentOrigin: "scraped", SourceName: "Steam"},
		} {
			if _, err := bad.Normalize(); err != ErrInvalid {
				t.Fatalf("%s: expected ErrInvalid, got %v", name, err)
			}
		}
	})

	t.Run("repost and official_notice require sourceName and strict https sourceUrl", func(t *testing.T) {
		validNoOpt, err := (PostAttribution{
			ContentOrigin: OriginRepost,
			SourceName:    " Steam 玩家原评 ",
		}).Normalize()
		if err != nil || validNoOpt.SourceName != "Steam 玩家原评" || validNoOpt.SourceURL != "" || validNoOpt.SourcePublishedAt != nil {
			t.Fatalf("validNoOpt=%+v err=%v", validNoOpt, err)
		}
		validFull, err := (PostAttribution{
			ContentOrigin:     OriginOfficialNotice,
			SourceName:        "Steam 游戏方公告",
			SourceURL:         "https://steamcommunity.com/games/457140/announcements/detail/1",
			SourcePublishedAt: strPtr("2026-12-09"),
		}).Normalize()
		if err != nil || validFull.SourcePublishedAt == nil || *validFull.SourcePublishedAt != "2026-12-09" {
			t.Fatalf("validFull=%+v err=%v", validFull, err)
		}
		for name, bad := range map[string]PostAttribution{
			"blank sourceName":     {ContentOrigin: OriginRepost, SourceName: "   "},
			"long sourceName":      {ContentOrigin: OriginRepost, SourceName: strings.Repeat("源", MaxSourceNameLength+1)},
			"control sourceName":   {ContentOrigin: OriginRepost, SourceName: "Steam\x00"},
			"http sourceUrl":       {ContentOrigin: OriginRepost, SourceName: "Steam", SourceURL: "http://steamcommunity.com/app/1"},
			"javascript sourceUrl": {ContentOrigin: OriginRepost, SourceName: "Steam", SourceURL: "javascript:alert(1)"},
			"userinfo sourceUrl":   {ContentOrigin: OriginRepost, SourceName: "Steam", SourceURL: "https://user:pass@steamcommunity.com/app/1"},
			"backslash sourceUrl":  {ContentOrigin: OriginRepost, SourceName: "Steam", SourceURL: `https://steamcommunity.com/\bad`},
			"too long sourceUrl":   {ContentOrigin: OriginRepost, SourceName: "Steam", SourceURL: "https://steamcommunity.com/" + strings.Repeat("a", MaxSourceURLLength)},
			"bad date format":      {ContentOrigin: OriginRepost, SourceName: "Steam", SourcePublishedAt: strPtr("2024/08/20")},
			"invalid calendar day": {ContentOrigin: OriginRepost, SourceName: "Steam", SourcePublishedAt: strPtr("2024-02-30")},
		} {
			if _, err := bad.Normalize(); err != ErrInvalid {
				t.Fatalf("%s: expected ErrInvalid, got %v", name, err)
			}
		}
	})

	t.Run("AdminPostUpdate normalizes summary, topics, attribution, and status", func(t *testing.T) {
		got, err := (AdminPostUpdate{
			Title:   "  精选标题  ",
			Summary: "第一行\n第二行",
			Topics:  []string{"#游戏评测", "游戏评测", "日常分享"},
			Attribution: PostAttribution{
				ContentOrigin: OriginRepost,
				SourceName:    "Steam 玩家原评",
			},
			Status: StatusHidden,
		}).Normalize()
		if err != nil || got.Title != "精选标题" || got.Summary != "第一行 第二行" || len(got.Topics) != 2 || got.Status != StatusHidden {
			t.Fatalf("got=%+v err=%v", got, err)
		}
		if _, err := (AdminPostUpdate{
			Title:   "标题",
			Summary: strings.Repeat("摘", MaxSummaryLength+1),
			Status:  StatusPublished,
		}).Normalize(); err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for long summary, got %v", err)
		}
		if _, err := (AdminPostUpdate{
			Title:  "标题",
			Status: StatusDeleted,
		}).Normalize(); err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for deleted status, got %v", err)
		}
	})

	t.Run("ImportPostMeta defaults status to hidden and validates sourceRef", func(t *testing.T) {
		meta, err := (ImportPostMeta{
			Attribution: PostAttribution{ContentOrigin: OriginRepost, SourceName: "Steam 玩家原评"},
			SourceRef:   " steam:review:814380:profiles:123 ",
		}).Normalize()
		if err != nil || meta.Status != StatusHidden || meta.SourceRef != "steam:review:814380:profiles:123" {
			t.Fatalf("meta=%+v err=%v", meta, err)
		}
		if _, err := (ImportPostMeta{
			SourceRef: strings.Repeat("r", MaxSourceRefLength+1),
		}).Normalize(); err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for long sourceRef, got %v", err)
		}
	})
}
