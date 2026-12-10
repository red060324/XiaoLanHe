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
