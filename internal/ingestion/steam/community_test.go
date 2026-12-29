package steam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
)

func TestFetchCommunityBundleParsesChineseReviewsNewsAndFiltersNoise(t *testing.T) {
	reviewsHTML := `
<div class="apphub_Card modalContentLink interactable" data-modal-content-url="https://steamcommunity.com/profiles/76561198012345678/recommended/2358720/">
  <div class="apphub_CardContentMain">
    <div class="title">推荐</div>
    <div class="hours">总时数 1,283.9 小时</div>
    <div class="apphub_CardTextContent">
      <div class="date_posted">发布于：2024 年 8 月 20 日</div>
      <div class="received_compensation">免费获得</div>
      国产单机动作游戏的里程碑之作！按[T]可切换视角，[W][A][S][D]移动非常顺滑。<br>美术与古建筑还原度极高，虎先锋、寅虎和二郎神的战斗演出让人热血沸腾，配乐和章节动画也非常用心，强烈推荐给动作游戏玩家。` + strings.Repeat("这段评测内容故意拉长以验证不会再被机械打上攻略心得标签。", 4) + `
    </div>
    <div class="apphub_CardContentAuthorBlock">author</div>
  </div>
</div>
<div class="apphub_Card modalContentLink interactable">
  <div class="apphub_CardContentMain">
    <div class="title">推荐</div>
    <div class="hours">总时数 3.2 小时</div>
    <div class="apphub_CardTextContent">
      <div class="date_posted">发布于：2024 年 8 月 21 日</div>
      好玩！太爽了！
    </div>
    <div class="apphub_CardContentAuthorBlock">short-noise</div>
  </div>
</div>
<div class="apphub_Card modalContentLink interactable" data-modal-content-url="http://steamcommunity.com/id/insecure/recommended/2358720/">
  <div class="apphub_CardContentMain">
    <div class="title">不推荐</div>
    <div class="hours">总时数 18.4 小时</div>
    <div class="apphub_CardTextContent">
      <div class="date_posted">发布于：12 月 5 日</div>
      战斗手感整体扎实，但空气墙设计在第三回浮屠界和第四回盘丝洞里比较破坏探索体验，[i want a refund] 只是玩笑，希望后续优化地图引导与隐藏支线提示。
    </div>
    <div class="apphub_CardContentAuthorBlock">author2</div>
  </div>
</div>`

	longParagraph1 := strings.Repeat("This patch improves combat responsiveness and fixes shader stutter across chapters. ", 30)
	longParagraph2 := strings.Repeat("Additional balance adjustments were applied to boss encounters and controller mapping. ", 40)
	newsContents := `[p]` + longParagraph1 + `[/p][p]` + longParagraph2 + `[/p][expand type=details]Important expanded notes.[/expand][img]{STEAM_CLAN_IMAGE}/2358720/a.png[/img]`

	newsJSON := `{"appnews":{"appid":2358720,"newsitems":[{"gid":"999001","title":"Patch 1.0.12 Update Notes","url":"https://store.steampowered.com/news/app/2358720/view/999001","contents":` + jsonString(newsContents) + `,"date":1734000000}]}}`

	var capturedMaxLength string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/app/2358720/reviews/"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(reviewsHTML))
		case strings.Contains(r.URL.Path, "/ISteamNews/GetNewsForApp/v2/"):
			if r.URL.Query().Get("appid") == "999999" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			capturedMaxLength = r.URL.Query().Get("maxlength")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(newsJSON))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewClient(ClientConfig{
		StoreBaseURL:     srv.URL,
		APIBaseURL:       srv.URL,
		CommunityBaseURL: srv.URL,
		Timeout:          3 * time.Second,
		MaxRetries:       1,
	})

	// Pass already-bracketed game name to verify no double 《《...》》 wrapping.
	seeds, err := client.FetchCommunityBundle(context.Background(), RosterEntry{AppID: 2358720, Slug: "black-myth-wukong"}, "《黑神话：悟空》", 2, 1)
	if err != nil {
		t.Fatalf("FetchCommunityBundle err=%v", err)
	}
	if len(seeds) != 3 {
		t.Fatalf("expected 2 cleaned reviews + 1 news = 3 seeds, got %d: %+v", len(seeds), seeds)
	}
	if capturedMaxLength != "0" {
		t.Fatalf("expected fetchRawNews maxlength=0, got %q", capturedMaxLength)
	}

	// Review 1: comma hours -> 1283.9, https permalink, deterministic profile source_ref, 4-digit year date, single topic 游戏评测.
	r1 := seeds[0]
	if r1.PlaytimeHours != "1283.9" {
		t.Fatalf("expected PlaytimeHours=1283.9, got %q", r1.PlaytimeHours)
	}
	if !strings.Contains(r1.Title, "1283.9h") || strings.Contains(r1.Title, "《《") {
		t.Fatalf("unexpected r1 title: %q", r1.Title)
	}
	if r1.ContentOrigin != string(communityentity.OriginRepost) || r1.SourceName != "Steam 玩家原评" {
		t.Fatalf("unexpected r1 attribution: %+v", r1)
	}
	if r1.SourceURL != "https://steamcommunity.com/profiles/76561198012345678/recommended/2358720/" {
		t.Fatalf("unexpected r1 SourceURL: %q", r1.SourceURL)
	}
	if r1.SourcePublishedAt != "2024-08-20" {
		t.Fatalf("expected r1 SourcePublishedAt=2024-08-20, got %q", r1.SourcePublishedAt)
	}
	if r1.SourceRef != "steam:review:2358720:profiles:76561198012345678" {
		t.Fatalf("unexpected r1 SourceRef: %q", r1.SourceRef)
	}
	if len(r1.Topics) != 1 || r1.Topics[0] != "游戏评测" {
		t.Fatalf("unexpected r1 topics (must not auto-tag 攻略心得): %+v", r1.Topics)
	}
	if !strings.Contains(r1.Content, "[T]") || !strings.Contains(r1.Content, "[W][A][S][D]") {
		t.Fatalf("r1 lost key prompts: %s", r1.Content)
	}

	// Review 2: http:// URL discarded, missing-year date empty, deterministic hash SourceRef independent of index.
	r2 := seeds[1]
	if r2.SourceURL != "" {
		t.Fatalf("insecure http SourceURL must be discarded, got %q", r2.SourceURL)
	}
	if r2.SourcePublishedAt != "" {
		t.Fatalf("missing-year review date must stay empty, got %q", r2.SourcePublishedAt)
	}
	if !strings.HasPrefix(r2.SourceRef, "steam:review:2358720:hash:") || len(strings.TrimPrefix(r2.SourceRef, "steam:review:2358720:hash:")) != 16 {
		t.Fatalf("expected stable 16-hex hash SourceRef, got %q", r2.SourceRef)
	}
	if !strings.Contains(r2.Content, "[i want a refund]") {
		t.Fatalf("r2 lost natural bracket text: %s", r2.Content)
	}
	// Verify hash SourceRef is stable when parsed in a different position.
	reordered := ParseSteamCommunityReviewsHTML(reviewsHTML, 2)
	if buildReviewSourceRef(2358720, reordered[1]) != r2.SourceRef {
		t.Fatalf("hash SourceRef not deterministic")
	}

	// News: game-side notice attribution, no 版本更新 mechanical topic, paragraph-boundary truncation (no mid-word cutoff), no placeholders.
	n1 := seeds[2]
	if !strings.HasPrefix(n1.Title, "《黑神话：悟空》游戏方公告：") || strings.Contains(n1.Title, "《《") {
		t.Fatalf("unexpected news title: %q", n1.Title)
	}
	if n1.ContentOrigin != string(communityentity.OriginOfficialNotice) || n1.SourceName != "Steam 游戏方公告" {
		t.Fatalf("unexpected news attribution: %+v", n1)
	}
	if n1.SourcePublishedAt != "2024-12-12" || n1.SourceURL != "https://store.steampowered.com/news/app/2358720/view/999001" {
		t.Fatalf("unexpected news source metadata: %+v", n1)
	}
	if len(n1.Topics) != 1 || n1.Topics[0] != "游戏资讯" {
		t.Fatalf("unexpected news topics (must not auto-tag 版本更新): %+v", n1.Topics)
	}
	if strings.Contains(n1.Content, "STEAM_CLAN_IMAGE") || strings.Contains(n1.Content, "[p]") || strings.Contains(n1.Content, "[expand") {
		t.Fatalf("news content leaked raw BBCode/placeholder: %s", n1.Content)
	}
	// Truncation must cut at paragraph boundary (end of paragraph 1, never mid-word).
	parts := strings.Split(n1.Content, "\n\n---\n")
	if len(parts) < 2 || !strings.HasSuffix(strings.TrimSpace(parts[0]), "chapters.") {
		t.Fatalf("expected paragraph-boundary truncation ending cleanly on 'chapters.', got suffix %q", tailRunes(parts[0], 40))
	}

	for _, s := range seeds {
		draft := communityentity.PostDraft{GameID: 1, Title: s.Title, Content: s.Content, Topics: s.Topics}
		if _, normErr := draft.Normalize(); normErr != nil {
			t.Fatalf("seed %q failed PostDraft.Normalize: %v", s.Title, normErr)
		}
	}

	// Verify failing app returns error cleanly without panic so batch caller can skip.
	if _, err := client.FetchCommunityBundle(context.Background(), RosterEntry{AppID: 999999, Slug: "broken"}, "Broken", 2, 1); err == nil {
		t.Fatalf("expected error for HTTP 500 game")
	}
}

func jsonString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func tailRunes(s string, n int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[len(runes)-n:])
}
