package steam

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

func TestFetchGameBundleMapsCatalogAndNormalizedKnowledgeDrafts(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/appdetails", func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("l")
		name := "黑神话：悟空"
		currency := "CNY"
		final := int64(26800)
		if lang == "english" {
			name = "Black Myth: Wukong"
			currency = "USD"
			final = 5999
		}
		payload := map[string]any{
			"2358720": map[string]any{
				"success": true,
				"data": map[string]any{
					"type":                "game",
					"name":                name,
					"steam_appid":         2358720,
					"is_free":             false,
					"short_description":   "一款以中国神话为背景的动作角色扮演游戏。",
					"about_the_game":      "<h2>天命人</h2><p>你将扮演一位天命人，为了探寻昔日传说的真相，踏上一条充满危险与惊奇的西游之路。</p>",
					"supported_languages": "简体中文<strong>*</strong>, 英语<strong>*</strong>",
					"header_image":        "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/2358720/header.jpg",
					"developers":          []string{"Game Science"},
					"publishers":          []string{"Game Science"},
					"pc_requirements":     map[string]string{"minimum": "<strong>最低配置:</strong><br><ul><li>显卡: GeForce GTX 1060 6GB</li><li>内存: 16 GB RAM</li></ul>", "recommended": "<strong>推荐配置:</strong><br><ul><li>显卡: GeForce RTX 2060</li><li>内存: 16 GB RAM</li></ul>"},
					"mac_requirements":    []any{}, // verifies Steam's empty-array quirk does not fail unmarshal
					"platforms":           map[string]bool{"windows": true, "mac": false, "linux": false},
					"price_overview":      map[string]any{"currency": currency, "initial": final, "final": final},
					"genres":              []map[string]string{{"description": "动作"}, {"description": "角色扮演"}},
					"categories":          []map[string]string{{"description": "单人"}, {"description": "完全支持控制器"}},
					"release_date":        map[string]any{"coming_soon": false, "date": "2024 年 8 月 20 日"},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("/ISteamNews/GetNewsForApp/v2/", func(w http.ResponseWriter, r *http.Request) {
		longPatch := "[h2]版本 1.0.12 更新说明[/h2][list]" +
			strings.Repeat("[*]修复了部分头目战中定身术与铜头铁臂衔接时的帧率波动与碰撞判定异常问题，并优化了着色器编译流程。\n", 4) +
			"[/list]"
		payload := map[string]any{
			"appnews": map[string]any{
				"appid": 2358720,
				"newsitems": []map[string]any{
					{
						"gid":      "1001",
						"title":    "《黑神话：悟空》1.0.12 版本更新公告",
						"url":      "https://store.steampowered.com/news/app/2358720/view/1001",
						"feedname": "steam_community_announcements",
						"contents": longPatch,
						"date":     1734000000,
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(payload)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(ClientConfig{
		StoreBaseURL: srv.URL,
		APIBaseURL:   srv.URL,
	})
	bundle, err := client.FetchGameBundle(context.Background(), RosterEntry{
		AppID:         2358720,
		Slug:          "black-myth-wukong",
		ExtraAliases:  []string{"黑猴", "黑神话"},
		KnowledgeTier: true,
	}, true, 1)
	if err != nil {
		t.Fatalf("FetchGameBundle: %v", err)
	}

	if bundle.Game.Name != "黑神话：悟空" || bundle.Game.Slug != "black-myth-wukong" {
		t.Fatalf("unexpected game identity: %+v", bundle.Game)
	}
	if len(bundle.Game.Prices) != 2 || bundle.Game.Prices[0].AmountMinor != 26800 || bundle.Game.Prices[1].AmountMinor != 5999 {
		t.Fatalf("unexpected prices: %+v", bundle.Game.Prices)
	}
	foundEnglishAlias := false
	for _, alias := range bundle.Game.Aliases {
		if alias == "Black Myth: Wukong" {
			foundEnglishAlias = true
		}
	}
	if !foundEnglishAlias {
		t.Fatalf("expected English alias in %+v", bundle.Game.Aliases)
	}
	if len(bundle.Knowledge) != 2 {
		t.Fatalf("expected 2 knowledge drafts (guide + patch_notes), got %d", len(bundle.Knowledge))
	}
	for _, draft := range bundle.Knowledge {
		if _, sourceKey, envelope, err := knowledgeentity.NormalizeDraft(draft); err != nil || sourceKey == "" || !strings.HasPrefix(envelope, "XiaoLanHe-Knowledge-v1\n") {
			t.Fatalf("draft failed NormalizeDraft: err=%v draft=%+v", err, draft)
		}
	}
	if bundle.Knowledge[1].PatchVersion != "v1.0.12" {
		t.Fatalf("expected patch version v1.0.12, got %q", bundle.Knowledge[1].PatchVersion)
	}
}

func TestCleanMarkupSharedPathsRegression(t *testing.T) {
	// Path 1 & 2: ShortDescription, AboutTheGame, parseRequirements, and Path 3: fetchPatchNoteDrafts + NormalizeDraft.
	mux := http.NewServeMux()
	mux.HandleFunc("/api/appdetails", func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"457140": map[string]any{
				"success": true,
				"data": map[string]any{
					"type":                "game",
					"name":                "缺氧",
					"steam_appid":         457140,
					"is_free":             false,
					"short_description":   "按[T]查看气体分层，用[W][A][S][D]移动视角管理殖民地。",
					"about_the_game":      "<p>在地下小行星建造基地。</p><p>阅读 [code of conduct] 并按[P]暂停规划管道。</p>",
					"supported_languages": "简体中文<strong>*</strong>, 英语",
					"header_image":        "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/457140/header.jpg",
					"developers":          []string{"Klei Entertainment"},
					"publishers":          []string{"Klei Entertainment"},
					"pc_requirements":     map[string]string{"minimum": "<strong>最低配置:</strong><br><ul><li>内存: 4 GB RAM</li><li>快捷键提示: [T]</li></ul>"},
					"mac_requirements":    []any{},
					"platforms":           map[string]bool{"windows": true, "mac": true, "linux": true},
					"price_overview":      map[string]any{"currency": "CNY", "initial": 5800, "final": 5800},
					"genres":              []map[string]string{{"description": "模拟"}},
					"categories":          []map[string]string{{"description": "单人"}},
					"release_date":        map[string]any{"coming_soon": false, "date": "2019 年 7 月 30 日"},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("/ISteamNews/GetNewsForApp/v2/", func(w http.ResponseWriter, r *http.Request) {
		body := `[p]本次更新优化了复制人寻路，并修复了温度覆盖层卡顿。[/p]` +
			`[expand type=details]详细条目：` + strings.Repeat("修复了高压气库气体交换异常并提升热导计算精度，按[T]可即时核对温度分布。", 4) + `[/expand]` +
			`[img]{STEAM_CLAN_IMAGE}/457140/banner.png[/img][url="https://forums.kleientertainment.com/"]官方论坛[/url]`
		payload := map[string]any{
			"appnews": map[string]any{
				"appid": 457140,
				"newsitems": []map[string]any{{
					"gid":      "5001",
					"title":    "Update v2.4.1 Patch Notes",
					"url":      "https://store.steampowered.com/news/app/457140/view/5001",
					"feedname": "steam_community_announcements",
					"contents": body,
					"date":     1734000000,
				}},
			},
		}
		_ = json.NewEncoder(w).Encode(payload)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(ClientConfig{StoreBaseURL: srv.URL, APIBaseURL: srv.URL})
	bundle, err := client.FetchGameBundle(context.Background(), RosterEntry{AppID: 457140, Slug: "oxygen-not-included"}, true, 1)
	if err != nil {
		t.Fatalf("FetchGameBundle: %v", err)
	}
	if !strings.Contains(bundle.Game.Summary, "[T]") || !strings.Contains(bundle.Game.Summary, "[W][A][S][D]") {
		t.Fatalf("ShortDescription lost key prompts: %q", bundle.Game.Summary)
	}
	if !strings.Contains(bundle.Game.Description, "[code of conduct]") || !strings.Contains(bundle.Game.Description, "[P]") {
		t.Fatalf("AboutTheGame lost natural brackets: %q", bundle.Game.Description)
	}
	if len(bundle.Knowledge) != 2 {
		t.Fatalf("expected 2 knowledge drafts, got %d", len(bundle.Knowledge))
	}
	guide := bundle.Knowledge[0].ContentText
	if !strings.Contains(guide, "内存: 4 GB RAM") || !strings.Contains(guide, "[T]") {
		t.Fatalf("parseRequirements content broken:\n%s", guide)
	}
	patch := bundle.Knowledge[1].ContentText
	if !strings.Contains(patch, "详细条目：") || !strings.Contains(patch, "[T]") ||
		!strings.Contains(patch, "官方论坛 (https://forums.kleientertainment.com/)") ||
		strings.Contains(patch, "STEAM_CLAN_IMAGE") || strings.Contains(patch, "[expand") {
		t.Fatalf("fetchPatchNoteDrafts content broken:\n%s", patch)
	}
	for _, draft := range bundle.Knowledge {
		if _, _, _, err := knowledgeentity.NormalizeDraft(draft); err != nil {
			t.Fatalf("NormalizeDraft failed: %v", err)
		}
	}
}
