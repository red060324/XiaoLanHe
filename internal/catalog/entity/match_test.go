package entity

import "testing"

func TestResolveDisambiguation(t *testing.T) {
	games := []Game{
		{ID: 1, Slug: "hollow-knight", Name: "空洞骑士", Aliases: []string{"空洞", "Hollow Knight"}},
		{ID: 2, Slug: "black-myth-wukong", Name: "黑神话：悟空", Aliases: []string{"黑猴", "黑神话悟空"}},
		{ID: 3, Slug: "elden-ring", Name: "艾尔登法环", Aliases: []string{"老头环"}},
		{ID: 4, Slug: "resident-evil-2", Name: "生化危机2 重制版", Aliases: []string{"生化2"}},
		{ID: 5, Slug: "resident-evil-4", Name: "生化危机4 重制版", Aliases: []string{"生化4"}},
	}

	t.Run("exact name match ignores brackets", func(t *testing.T) {
		res := ResolveDisambiguation("《空洞骑士》", games)
		if res.Status != DisambiguationExact || res.Exact == nil || res.Exact.Slug != "hollow-knight" {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("exact alias match resolves black myth", func(t *testing.T) {
		res := ResolveDisambiguation("黑猴", games)
		if res.Status != DisambiguationExact || res.Exact == nil || res.Exact.Slug != "black-myth-wukong" {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("typo triggers single candidate confirmation", func(t *testing.T) {
		res := ResolveDisambiguation("空洞骑土", games)
		if res.Status != DisambiguationConfirmSingle || len(res.Candidates) != 1 || res.Candidates[0].Game.Slug != "hollow-knight" {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("ambiguous sequel query lists multiple candidates", func(t *testing.T) {
		res := ResolveDisambiguation("生化危机重制版", games)
		if res.Status != DisambiguationChooseMultiple || len(res.Candidates) != 2 {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("unknown fictional game returns none", func(t *testing.T) {
		res := ResolveDisambiguation("青璃方舟评测样本K73", games)
		if res.Status != DisambiguationNone || len(res.Candidates) != 0 {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("very short query returns none", func(t *testing.T) {
		res := ResolveDisambiguation("黑", games)
		if res.Status != DisambiguationNone {
			t.Fatalf("res = %+v", res)
		}
	})
}
