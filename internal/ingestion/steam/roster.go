package steam

// RosterEntry defines a curated Steam AppID to synchronize into XiaoLanHe's
// PostgreSQL game catalog and (when KnowledgeTier is true) LightRAG knowledge base.
type RosterEntry struct {
	AppID         int
	Slug          string
	ExtraAliases  []string
	KnowledgeTier bool
}

// DefaultRoster returns the curated list of 45 flagship Steam games across AAA,
// competitive multiplayer, action/soulslike, RPG, roguelike/indie, and co-op genres.
func DefaultRoster() []RosterEntry {
	return []RosterEntry{
		{AppID: 2358720, Slug: "black-myth-wukong", ExtraAliases: []string{"黑神话", "黑猴", "悟空", "wukong"}, KnowledgeTier: true},
		{AppID: 1245620, Slug: "elden-ring", ExtraAliases: []string{"老头环", "法环"}, KnowledgeTier: true},
		{AppID: 1086940, Slug: "baldurs-gate-3", ExtraAliases: []string{"博德之门3", "博德3", "bg3"}, KnowledgeTier: true},
		{AppID: 1091500, Slug: "cyberpunk-2077", ExtraAliases: []string{"2077", "赛博朋克"}, KnowledgeTier: true},
		{AppID: 1172470, Slug: "apex-legends", ExtraAliases: []string{"apex", "apex英雄"}, KnowledgeTier: true},
		{AppID: 730, Slug: "counter-strike-2", ExtraAliases: []string{"cs2", "csgo", "反恐精英2", "反恐精英"}, KnowledgeTier: true},
		{AppID: 578080, Slug: "pubg-battlegrounds", ExtraAliases: []string{"pubg", "吃鸡", "绝地求生"}, KnowledgeTier: true},
		{AppID: 2246340, Slug: "monster-hunter-wilds", ExtraAliases: []string{"怪猎荒野", "怪物猎人荒野", "mhwilds"}, KnowledgeTier: true},
		{AppID: 582010, Slug: "monster-hunter-world", ExtraAliases: []string{"怪猎世界", "怪物猎人世界", "mhw", "冰原"}, KnowledgeTier: true},
		{AppID: 1174180, Slug: "red-dead-redemption-2", ExtraAliases: []string{"大表哥2", "荒野大镖客2", "rdr2"}, KnowledgeTier: true},
		{AppID: 292030, Slug: "the-witcher-3", ExtraAliases: []string{"巫师3", "狂猎", "witcher 3"}, KnowledgeTier: true},
		{AppID: 814380, Slug: "sekiro", ExtraAliases: []string{"只狼", "影逝二度"}, KnowledgeTier: true},
		{AppID: 367520, Slug: "hollow-knight", ExtraAliases: []string{"空洞骑士", "小骑士"}, KnowledgeTier: true},
		{AppID: 1145360, Slug: "hades", ExtraAliases: []string{"哈迪斯", "黑帝斯"}, KnowledgeTier: true},
		{AppID: 1145350, Slug: "hades-2", ExtraAliases: []string{"哈迪斯2", "黑帝斯2", "hades 2"}, KnowledgeTier: true},
		{AppID: 646570, Slug: "slay-the-spire", ExtraAliases: []string{"杀戮尖塔", "尖塔"}, KnowledgeTier: true},
		{AppID: 2379780, Slug: "balatro", ExtraAliases: []string{"小丑牌"}, KnowledgeTier: true},
		{AppID: 2001120, Slug: "split-fiction", ExtraAliases: []string{"双影奇境", "双影"}, KnowledgeTier: true},
		{AppID: 1426210, Slug: "it-takes-two", ExtraAliases: []string{"双人成行"}, KnowledgeTier: false},
		{AppID: 1623730, Slug: "palworld", ExtraAliases: []string{"幻兽帕鲁", "帕鲁"}, KnowledgeTier: false},
		{AppID: 553850, Slug: "helldivers-2", ExtraAliases: []string{"绝地潜兵2", "地狱潜者2", "潜兵2"}, KnowledgeTier: false},
		{AppID: 2767030, Slug: "marvel-rivals", ExtraAliases: []string{"漫威争锋"}, KnowledgeTier: false},
		{AppID: 570, Slug: "dota-2", ExtraAliases: []string{"dota2", "刀塔2", "刀塔"}, KnowledgeTier: false},
		{AppID: 1203220, Slug: "naraka-bladepoint", ExtraAliases: []string{"永劫无间", "永劫"}, KnowledgeTier: false},
		{AppID: 413150, Slug: "stardew-valley", ExtraAliases: []string{"星露谷物语", "星露谷"}, KnowledgeTier: false},
		{AppID: 105600, Slug: "terraria", ExtraAliases: []string{"泰拉瑞亚", "泰拉"}, KnowledgeTier: false},
		{AppID: 588650, Slug: "dead-cells", ExtraAliases: []string{"死亡细胞", "重生细胞"}, KnowledgeTier: false},
		{AppID: 504230, Slug: "celeste", ExtraAliases: []string{"蔚蓝"}, KnowledgeTier: false},
		{AppID: 1794680, Slug: "vampire-survivors", ExtraAliases: []string{"吸血鬼幸存者"}, KnowledgeTier: false},
		{AppID: 1868140, Slug: "dave-the-diver", ExtraAliases: []string{"潜水员戴夫", "戴夫"}, KnowledgeTier: false},
		{AppID: 1366540, Slug: "dyson-sphere-program", ExtraAliases: []string{"戴森球计划", "戴森球", "dsp"}, KnowledgeTier: false},
		{AppID: 289070, Slug: "civilization-6", ExtraAliases: []string{"文明6", "civ6"}, KnowledgeTier: false},
		{AppID: 1687950, Slug: "persona-5-royal", ExtraAliases: []string{"女神异闻录5", "p5r"}, KnowledgeTier: false},
		{AppID: 2050650, Slug: "resident-evil-4", ExtraAliases: []string{"生化危机4", "生化4", "re4"}, KnowledgeTier: false},
		{AppID: 1593500, Slug: "god-of-war", ExtraAliases: []string{"战神", "战神4", "新战神"}, KnowledgeTier: false},
		{AppID: 2420110, Slug: "horizon-forbidden-west", ExtraAliases: []string{"西之绝境", "地平线西之绝境"}, KnowledgeTier: false},
		{AppID: 990080, Slug: "hogwarts-legacy", ExtraAliases: []string{"霍格沃茨之遗", "霍格沃茨"}, KnowledgeTier: false},
		{AppID: 1888160, Slug: "armored-core-6", ExtraAliases: []string{"装甲核心6", "ac6"}, KnowledgeTier: false},
		{AppID: 1627720, Slug: "lies-of-p", ExtraAliases: []string{"匹诺曹的谎言", "p的谎言"}, KnowledgeTier: false},
		{AppID: 601150, Slug: "devil-may-cry-5", ExtraAliases: []string{"鬼泣5", "dmc5"}, KnowledgeTier: false},
		{AppID: 1551360, Slug: "forza-horizon-5", ExtraAliases: []string{"地平线5", "极限竞速地平线5", "fh5"}, KnowledgeTier: false},
		{AppID: 227300, Slug: "euro-truck-simulator-2", ExtraAliases: []string{"欧卡2", "欧洲卡车模拟2", "ets2"}, KnowledgeTier: false},
		{AppID: 322330, Slug: "dont-starve-together", ExtraAliases: []string{"饥荒", "饥荒联机版", "dst"}, KnowledgeTier: false},
		{AppID: 457140, Slug: "oxygen-not-included", ExtraAliases: []string{"缺氧", "oni"}, KnowledgeTier: false},
		{AppID: 1260320, Slug: "party-animals", ExtraAliases: []string{"猛兽派对", "动物派对"}, KnowledgeTier: false},
	}
}
