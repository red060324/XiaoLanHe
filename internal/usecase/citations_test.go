package usecase

import (
	"testing"
)

func TestCitationRenumbererStreamingAndSanitization(t *testing.T) {
	evidence := []Evidence{
		{ID: "ev_1", Source: "lightrag", Title: "xlh-wukong-ch4.md", Content: "紫云山击败毒敌大王与晦月魔君分别影响法宝绣花针获取顺序"},
		{ID: "ev_2", Source: "ark", Title: "黑神话第四章紫云山\r\n全支线攻略", Content: "[外网资讯，非站内售价] 击败碎玉池旁的黑手道人后，在盘丝洞底层再次击败他即可进入壁画开启紫云山。", URL: "https://www.gamersky.com/handbook/202408/1800000.shtml"},
		{ID: "ev_3", Source: "web", Title: "危险链接", Content: "危险", URL: "javascript:alert(1)"},
		{ID: "ev_4", Source: "forum", Title: "未引用帖子", Content: "不应该出现", URL: "/api/community/posts/9"},
	}

	r := NewCitationRenumberer(evidence)
	chunks := []string{
		"进入紫云山需要先击败黑手道人 [e",
		"v_2]，支持 [PS5",
		"] 手柄操作，忽略伪造 [ev_9",
		"9] 与非法协议 [ev_3]，再注意法宝顺序 [ev_",
		"1] 并复核 [ev_2]。",
	}

	var got string
	for _, c := range chunks {
		got += r.Push(c)
	}
	got += r.Flush()

	const want = "进入紫云山需要先击败黑手道人 [1]，支持 [PS5] 手柄操作，忽略伪造  与非法协议 [2]，再注意法宝顺序 [3] 并复核 [1]。"
	if got != want {
		t.Fatalf("got=%q\nwant=%q", got, want)
	}

	cits := r.Citations()
	if len(cits) != 3 {
		t.Fatalf("len(citations)=%d, want 3: %#v", len(cits), cits)
	}
	if cits[0].Index != 1 || cits[0].ID != "ev_2" || cits[0].Source != "web" || cits[0].Domain != "gamersky.com" {
		t.Fatalf("cits[0]=%#v", cits[0])
	}
	if cits[0].Snippet != "击败碎玉池旁的黑手道人后，在盘丝洞底层再次击败他即可进入壁画开启紫云山。" {
		t.Fatalf("snippet prefix not cleaned: %q", cits[0].Snippet)
	}
	if cits[1].Index != 2 || cits[1].ID != "ev_3" || cits[1].URL != "" {
		t.Fatalf("unsafe javascript URL should be stripped: %#v", cits[1])
	}
	if cits[2].Index != 3 || cits[2].ID != "ev_1" || cits[2].Source != "lightrag" {
		t.Fatalf("cits[2]=%#v", cits[2])
	}
}

func TestCitationRenumbererNumericMultiCitationsAndCodeProtection(t *testing.T) {
	evidence := []Evidence{
		{ID: "ev_1", Source: "catalog", Title: "艾尔登法环", Content: "国区标准版 298 CNY", URL: "/api/games/elden-ring"},
		{ID: "ev_2", Source: "web", Title: "艾尔登法环 Steam 多区售价", Content: "[外网权威正文，非站内售价] 国区 ¥298，港区 HK$ 399，美区 $59.99", URL: "https://store.steampowered.com/app/1245620/"},
		{ID: "ev_3", Source: "web", Title: "黄金树幽影评测", Content: "[外网资讯，非站内售价] DLC 售价 198 元", URL: "https://www.ign.com.cn/elden-ring"},
	}

	r := NewCitationRenumberer(evidence)
	chunks := []string{
		"Steam 多区现价可参考官方商店 [",
		"2]，站内与 DLC 价格见 [1, ",
		"3]（也可写 [1、2]），越界编号 [9",
		"9] 会被剥离，年份 [2026] 与链接 [1](https://example.com) 保留。\n",
		"行内代码 `items[1",
		"]` 以及代码块：\n``",
		"`json\n{\"prices\": [1, 2]}\n``",
		"`\n都不应被误判为引用。",
	}

	var got string
	for _, c := range chunks {
		got += r.Push(c)
	}
	got += r.Flush()

	const want = "Steam 多区现价可参考官方商店 [1]，站内与 DLC 价格见 [2][3]（也可写 [2][1]），越界编号  会被剥离，年份 [2026] 与链接 [1](https://example.com) 保留。\n行内代码 `items[1]` 以及代码块：\n```json\n{\"prices\": [1, 2]}\n```\n都不应被误判为引用。"
	if got != want {
		t.Fatalf("got=%q\nwant=%q", got, want)
	}

	cits := r.Citations()
	if len(cits) != 3 {
		t.Fatalf("len(citations)=%d, want 3: %#v", len(cits), cits)
	}
	if cits[0].ID != "ev_2" || cits[0].Snippet != "国区 ¥298，港区 HK$ 399，美区 $59.99" {
		t.Fatalf("expected authoritative web prefix stripped from cits[0]: %#v", cits[0])
	}
	if cits[1].ID != "ev_1" || cits[2].ID != "ev_3" || cits[2].Snippet != "DLC 售价 198 元" {
		t.Fatalf("unexpected cits[1..2]: %#v", cits)
	}
}
