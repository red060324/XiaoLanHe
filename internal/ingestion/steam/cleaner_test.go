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
