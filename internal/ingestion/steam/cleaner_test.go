package steam

import (
	"strings"
	"testing"
)

func TestCleanMarkupStripsHTMLAndBBCodeCleanly(t *testing.T) {
	raw := `<h1>关于这款游戏</h1><p>踏上西游之路。<br>挑战<strong>妖王</strong>与神佛！</p>` +
		`<ul><li>高速动作战斗</li><li>七十二变法术</li></ul>` +
		`[h2]更新要点[/h2][list][*]修复帧生成崩溃[*]优化显存占用[/list]` +
		`[img]https://cdn.example/banner.png[/img][url=https://store.steampowered.com]官方商店[/url]`
	cleaned := CleanMarkup(raw)
	for _, forbidden := range []string{"<h1>", "<p>", "<br>", "<li>", "[h2]", "[*]", "[img]", "banner.png"} {
		if strings.Contains(cleaned, forbidden) {
			t.Fatalf("cleaned output still contains %q:\n%s", forbidden, cleaned)
		}
	}
	for _, want := range []string{"### 关于这款游戏", "踏上西游之路。", "- 高速动作战斗", "### 更新要点", "- 修复帧生成崩溃", "官方商店 (https://store.steampowered.com)"} {
		if !strings.Contains(cleaned, want) {
			t.Fatalf("cleaned output missing %q:\n%s", want, cleaned)
		}
	}
}

func TestCleanMarkupPreservesGameKeysNaturalBracketsAndExpandContent(t *testing.T) {
	raw := strings.Join([]string{
		`[p]按[T]会高亮氧气管道，用[W][A][S][D]移动，按[I]开背包，[B]建造，[U]升级，[S]冲刺，按[P]暂停，[Ctrl+C]复制配置。[/p]`,
		`[p]玩家原话：[i want a refund]，请先阅读 [code of conduct] 与 [list of mods]，并查看 [s to sprint] 与 [game name] 说明。[/p]`,
		`[b]加粗说明[/b] 与 [i]斜体说明[/i] 与 [u]下划线[/u] 与 [s]旧数值[/s]`,
		`[expand type=details title="完整修复列表"]折叠区里的关键修复说明必须保留。[/expand]`,
		`[carousel autoadvance="true"][img]{STEAM_CLAN_IMAGE}/12345/pic.png[/img]轮播说明文字保留[/carousel]`,
		`图片占位：{STEAM_CLAN_IMAGE}/99/banner.jpg 和 {STEAM_CLAN_LOC_IMAGE}/88/loc.png 以及 {STEAM_CLAN_IMAGE}`,
		`[previewyoutube=dQw4w9WgXcQ;full][/previewyoutube][video mp4=https://cdn.example/a.mp4]视频[/video]`,
		`[url="https://store.steampowered.com/app/457140"]缺氧商店页[/url] 与 [url]'https://example.com/guide'[/url]`,
		`第一行[br/]第二行[hr][/hr][quote=Dev]开发者引用段落[/quote]`,
	}, "\n")

	cleaned := CleanMarkup(raw)

	mustKeep := []string{
		"按[T]会高亮氧气管道",
		"[W][A][S][D]",
		"按[I]开背包",
		"[B]建造",
		"[U]升级",
		"[S]冲刺",
		"按[P]暂停",
		"[Ctrl+C]",
		"[i want a refund]",
		"[code of conduct]",
		"[list of mods]",
		"[s to sprint]",
		"[game name]",
		"加粗说明 与 斜体说明 与 下划线 与 旧数值",
		"折叠区里的关键修复说明必须保留。",
		"轮播说明文字保留",
		"缺氧商店页 (https://store.steampowered.com/app/457140)",
		"https://example.com/guide",
		"第一行\n第二行",
		"\n---\n",
		"开发者引用段落",
	}
	for _, want := range mustKeep {
		if !strings.Contains(cleaned, want) {
			t.Fatalf("cleaned output missing %q:\n%s", want, cleaned)
		}
	}

	mustRemove := []string{
		"[p]", "[/p]", "[b]", "[/b]", "[i]", "[/i]", "[u]", "[/u]", "[s]", "[/s]",
		"[expand", "[/expand]", "[carousel", "[/carousel]", "[quote", "[/quote]",
		"[br/]", "[hr]", "[/hr]", "[img]", "pic.png", "banner.jpg", "loc.png",
		"STEAM_CLAN_IMAGE", "STEAM_CLAN_LOC_IMAGE", "previewyoutube", "dQw4w9WgXcQ", "a.mp4",
		`("https://`, `('https://`,
	}
	for _, forbidden := range mustRemove {
		if strings.Contains(cleaned, forbidden) {
			t.Fatalf("cleaned output still contains %q:\n%s", forbidden, cleaned)
		}
	}
}

func TestParseReleaseDateHandlesChineseAndEnglish(t *testing.T) {
	zh := ParseReleaseDate("2024 年 8 月 20 日")
	if zh == nil || zh.Format("2006-01-02") != "2024-08-20" {
		t.Fatalf("zh=%v", zh)
	}
	en := ParseReleaseDate("Aug 20, 2024")
	if en == nil || en.Format("2006-01-02") != "2024-08-20" {
		t.Fatalf("en=%v", en)
	}
	enAlt := ParseReleaseDate("25 Feb, 2022")
	if enAlt == nil || enAlt.Format("2006-01-02") != "2022-02-25" {
		t.Fatalf("enAlt=%v", enAlt)
	}
}

func TestExtractPatchVersion(t *testing.T) {
	if got := ExtractPatchVersion("Patch 1.0.12.16581 Hotfix Notes"); got != "v1.0.12.16581" {
		t.Fatalf("got=%q", got)
	}
	if got := ExtractPatchVersion("冬季特卖现已开启"); got != "" {
		t.Fatalf("expected empty patch version, got %q", got)
	}
}
