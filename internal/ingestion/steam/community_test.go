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
<div class="apphub_Card modalContentLink interactable">
  <div class="apphub_CardContentMain">
    <div class="title">推荐</div>
    <div class="hours">总时数 58.7 小时</div>
    <div class="apphub_CardTextContent">
      <div class="date_posted">发布于：2024 年 8 月 20 日</div>
      <div class="received_compensation">免费获得</div>
      国产单机动作游戏的里程碑之作！<br>美术与古建筑还原度极高，虎先锋、寅虎和二郎神的战斗演出让人热血沸腾，配乐和章节动画也非常用心，强烈推荐给动作游戏玩家。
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
<div class="apphub_Card modalContentLink interactable">
  <div class="apphub_CardContentMain">
    <div class="title">不推荐</div>
    <div class="hours">总时数 18.4 小时</div>
    <div class="apphub_CardTextContent">
      <div class="date_posted">发布于：2024 年 9 月 2 日</div>
      战斗手感整体扎实，但空气墙设计在第三回浮屠界和第四回盘丝洞里比较破坏探索体验，如果能在后续版本优化地图引导与隐藏支线提示，体验会提升一大截。
    </div>
    <div class="apphub_CardContentAuthorBlock">author2</div>
  </div>
</div>`

	newsJSON := `{"appnews":{"appid":2358720,"newsitems":[{"gid":"999001","title":"Patch 1.0.12 Update Notes","url":"https://store.steampowered.com/news/app/2358720/view/999001","contents":"[h2]Bug Fixes &amp; Boss Challenge[/h2]\n[*]Added Challenge mode and new map feature for Destined Ones.\n[*]Fixed several crash issues and improved combat responsiveness across all chapters.","date":1734000000}]}}`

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

	seeds, err := client.FetchCommunityBundle(context.Background(), RosterEntry{AppID: 2358720, Slug: "black-myth-wukong"}, "黑神话：悟空", 2, 1)
	if err != nil {
		t.Fatalf("FetchCommunityBundle err=%v", err)
	}
	if len(seeds) != 3 {
		t.Fatalf("expected 2 cleaned reviews + 1 news = 3 seeds, got %d: %+v", len(seeds), seeds)
	}
	for _, s := range seeds {
		draft := communityentity.PostDraft{GameID: 1, Title: s.Title, Content: s.Content, Topics: s.Topics}
		if _, normErr := draft.Normalize(); normErr != nil {
			t.Fatalf("seed %q failed PostDraft.Normalize: %v", s.Title, normErr)
		}
		if s.SourceKind == "review" && !strings.Contains(s.Content, "来源：Steam 社区精选玩家评测") {
			t.Fatalf("review seed missing attribution footer: %s", s.Content)
		}
		if s.SourceKind == "news" {
			if !strings.HasPrefix(s.Title, "《黑神话：悟空》官方公告：") {
				t.Fatalf("news seed missing Chinese title prefix: %q", s.Title)
			}
			if !strings.Contains(s.Content, "来源：Steam 官方公告") {
				t.Fatalf("news seed missing attribution footer: %s", s.Content)
			}
		}
	}

	// Verify failing app returns error cleanly without panic so batch caller can skip.
	if _, err := client.FetchCommunityBundle(context.Background(), RosterEntry{AppID: 999999, Slug: "broken"}, "Broken", 2, 1); err == nil {
		t.Fatalf("expected error for HTTP 500 game")
	}
}
