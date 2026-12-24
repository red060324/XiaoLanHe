package wiki

// PageSpec defines one curated MediaWiki gameplay/mechanics topic for a core game.
type PageSpec struct {
	GameCode string
	GameName string
	APIBase  string // e.g. https://bg3.wiki/w/api.php
	WebBase  string // e.g. https://bg3.wiki/wiki/
	Page     string // MediaWiki page title
	TitleZH  string // Canonical Chinese document title
	Glossary []string
}

// DefaultPageSpecs returns the curated 24-document gameplay, mechanics, Boss,
// class, build, and system corpus covering the 8 core games.
func DefaultPageSpecs() []PageSpec {
	wukongGlossary := []string{
		"Black Myth: Wukong -> 黑神话：悟空（Black Myth: Wukong）",
		"Destined One -> 天命人",
		"Smash Stance -> 劈棍（Smash Stance）",
		"Pillar Stance -> 立棍（Pillar Stance）",
		"Thrust Stance -> 戳棍（Thrust Stance）",
		"Immobilize -> 定身术",
		"Cloud Step -> 聚形散气",
		"Rock Solid -> 铜头铁臂",
		"A Pluck of Many -> 身外身法",
		"Vessels -> 法宝",
		"Plantain Fan -> 芭蕉扇",
		"Weaver's Needle -> 绣花针",
		"Fireproof Mantle -> 辟火罩",
		"Wind Tamer -> 定风珠",
	}
	eldenGlossary := []string{
		"Elden Ring -> 艾尔登法环（Elden Ring）",
		"Lands Between -> 交界地",
		"Malenia, Blade of Miquella -> 玛莲妮亚（Malenia）",
		"Waterfowl Dance -> 水鸟乱舞",
		"Scarlet Rot -> 猩红腐败",
		"Spirit Ashes -> 骨灰（Spirit Ashes）",
		"Mimic Tear -> 仿身泪滴",
		"Ashes of War -> 战灰",
		"Vigor/Mind/Endurance/Strength/Dexterity/Intelligence/Faith/Arcane -> 生命力/集中力/耐力/力气/灵巧/智力/信仰/感应",
	}
	bg3Glossary := []string{
		"Baldur's Gate 3 -> 博德之门3（Baldur's Gate 3）",
		"Multiclassing -> 兼职（Multiclassing）",
		"Honour Mode -> 荣誉模式（Honour Mode）",
		"Tactician -> 策略模式（Tactician）",
		"Paladin -> 圣武士（Paladin）",
		"Wizard -> 法师（Wizard）",
		"Cleric -> 牧师（Cleric）",
		"Barbarian -> 野蛮人（Barbarian）",
		"Bard -> 吟游诗人（Bard）",
		"Fighter -> 战士（Fighter）",
		"Rogue -> 游荡者（Rogue）",
		"Action -> 动作",
		"Bonus Action -> 附赠动作",
		"Concentration -> 专注",
		"Legendary Action -> 传奇动作",
	}
	cpGlossary := []string{
		"Cyberpunk 2077 -> 赛博朋克 2077（Cyberpunk 2077）",
		"Night City -> 夜之城（Night City）",
		"Cyberware -> 义体（Cyberware）",
		"Netrunner -> 黑客流派（Netrunner）",
		"Quickhack -> 快速破解（Quickhack）",
		"Sandevistan -> 斯安威斯坦（Sandevistan）",
		"Cyberdeck -> 网络接入仓（Cyberdeck）",
		"Arasaka -> 荒坂公司（Arasaka）",
		"Militech -> 军用科技（Militech）",
	}
	hkGlossary := []string{
		"Hollow Knight -> 空洞骑士（Hollow Knight）",
		"Hallownest -> 圣巢（Hallownest）",
		"Charms -> 护符（Charms）",
		"Notches -> 护符槽",
		"Overcharmed -> 过载（Overcharmed）",
		"Nail -> 骨钉（Nail）",
		"Soul -> 灵魂（Soul）",
		"Vengeful Spirit -> 复仇之魂",
		"Desolate Dive -> 荒芜俯冲",
		"Quick Slash -> 快速劈砍",
		"Unbreakable Strength -> 坚固力量",
	}
	hadesGlossary := []string{
		"Hades -> 哈迪斯（Hades）",
		"Zagreus -> 扎格列欧斯（Zagreus）",
		"Boons -> 祝福（Boons）",
		"Duo Boons -> 双重祝福（Duo Boons）",
		"Infernal Arms -> 冥府武器（Infernal Arms）",
		"Mirror of Night -> 黑夜圣镜（Mirror of Night）",
		"Pact of Punishment -> 惩罚契约（Pact of Punishment）",
		"Daedalus Hammer -> 狄德勒斯之锤",
		"Death Defiance -> 死里逃生",
	}
	stsGlossary := []string{
		"Slay the Spire -> 杀戮尖塔（Slay the Spire）",
		"Ironclad -> 铁甲战士（Ironclad）",
		"Silent -> 静默猎手（Silent）",
		"Defect -> 故障机器人（Defect）",
		"Watcher -> 观者（Watcher）",
		"Relics -> 遗物（Relics）",
		"Ascension -> 进阶模式（Ascension）",
		"Exhaust -> 消耗",
		"Poison -> 中毒",
		"Orbs -> 充能球",
		"Stances -> 姿态",
	}
	apexGlossary := []string{
		"Apex Legends -> Apex 英雄（Apex Legends）",
		"Legend -> 传奇角色（Legend）",
		"Evo Shield -> 进化护甲（Evo Shield）",
		"Ranked -> 排位赛（Ranked）",
		"Assault -> 突击位（Assault）",
		"Skirmisher -> 游击位（Skirmisher）",
		"Recon -> 侦察位（Recon）",
		"Support -> 支援位（Support）",
		"Controller -> 控制位（Controller）",
	}

	return []PageSpec{
		// 1. Black Myth: Wukong
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Staff_Stances", TitleZH: "《黑神话：悟空》三大棍法与战斗机制指南", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Spells", TitleZH: "《黑神话：悟空》法术体系（奇术、身法、毫毛、变身）指南", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Vessels", TitleZH: "《黑神话：悟空》隐藏法宝获取与 Boss 克制攻略", Glossary: wukongGlossary},

		// 2. Elden Ring
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Malenia,_Blade_of_Miquella", TitleZH: "《艾尔登法环》玛莲妮亚 Boss 招式、二阶段机制与克制攻略", Glossary: eldenGlossary},
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Ashes", TitleZH: "《艾尔登法环》骨灰召唤系统与强力骨灰指南", Glossary: eldenGlossary},
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Origins", TitleZH: "《艾尔登法环》开局职业选择、属性加点与构筑方向", Glossary: eldenGlossary},

		// 3. Baldur's Gate 3
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Classes", TitleZH: "《博德之门3》十二大职业体系、子职业与兼职攻略", Glossary: bg3Glossary},
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Gameplay_mechanics", TitleZH: "《博德之门3》DND 5E 核心回合制战斗与动作经济机制", Glossary: bg3Glossary},
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Difficulty", TitleZH: "《博德之门3》难度模式详解：策略模式与荣誉模式传奇动作", Glossary: bg3Glossary},

		// 4. Cyberpunk 2077
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Cyberware", TitleZH: "《赛博朋克 2077》义体改造系统、操作系统槽位与容量机制", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Netrunner", TitleZH: "《赛博朋克 2077》黑客流派（Netrunner）与快速破解指南", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Night_City", TitleZH: "《赛博朋克 2077》夜之城区域格局、核心势力与阵营设定", Glossary: cpGlossary},

		// 5. Hollow Knight
		{GameCode: "hollow-knight", GameName: "空洞骑士", APIBase: "https://hollowknight.fandom.com/api.php", WebBase: "https://hollowknight.fandom.com/wiki/", Page: "Charms", TitleZH: "《空洞骑士》护符系统、护符槽与过载机制指南", Glossary: hkGlossary},
		{GameCode: "hollow-knight", GameName: "空洞骑士", APIBase: "https://hollowknight.fandom.com/api.php", WebBase: "https://hollowknight.fandom.com/wiki/", Page: "Charm_Synergies", TitleZH: "《空洞骑士》经典护符联动组合与战斗流派搭配", Glossary: hkGlossary},
		{GameCode: "hollow-knight", GameName: "空洞骑士", APIBase: "https://hollowknight.fandom.com/api.php", WebBase: "https://hollowknight.fandom.com/wiki/", Page: "Combat", TitleZH: "《空洞骑士》骨钉战斗、灵魂法术与探索机制", Glossary: hkGlossary},

		// 6. Hades
		{GameCode: "hades", GameName: "哈迪斯", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Boons", TitleZH: "《哈迪斯》奥林匹斯众神祝福与双重祝福构筑机制", Glossary: hadesGlossary},
		{GameCode: "hades", GameName: "哈迪斯", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Infernal_Arms", TitleZH: "《哈迪斯》六大冥府武器形态与流派指南", Glossary: hadesGlossary},
		{GameCode: "hades", GameName: "哈迪斯", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Mirror_of_Night", TitleZH: "《哈迪斯》黑夜圣镜局外成长与死里逃生机制", Glossary: hadesGlossary},

		// 7. Slay the Spire
		{GameCode: "slay-the-spire", GameName: "杀戮尖塔", APIBase: "https://slay-the-spire.fandom.com/api.php", WebBase: "https://slay-the-spire.fandom.com/wiki/", Page: "Characters", TitleZH: "《杀戮尖塔》四大角色职业定位与核心构筑流派指南", Glossary: stsGlossary},
		{GameCode: "slay-the-spire", GameName: "杀戮尖塔", APIBase: "https://slay-the-spire.fandom.com/api.php", WebBase: "https://slay-the-spire.fandom.com/wiki/", Page: "Relics", TitleZH: "《杀戮尖塔》遗物稀有度体系与关键 Boss 遗物机制", Glossary: stsGlossary},
		{GameCode: "slay-the-spire", GameName: "杀戮尖塔", APIBase: "https://slay-the-spire.fandom.com/api.php", WebBase: "https://slay-the-spire.fandom.com/wiki/", Page: "Ascension", TitleZH: "《杀戮尖塔》进阶模式（Ascension 1-20）难度递进指南", Glossary: stsGlossary},

		// 8. Apex Legends
		{GameCode: "apex-legends", GameName: "Apex 英雄", APIBase: "https://apexlegends.wiki.gg/api.php", WebBase: "https://apexlegends.wiki.gg/wiki/", Page: "Legend", TitleZH: "《Apex 英雄》五大传奇职业定位与团队被动技能体系", Glossary: apexGlossary},
		{GameCode: "apex-legends", GameName: "Apex 英雄", APIBase: "https://apexlegends.wiki.gg/api.php", WebBase: "https://apexlegends.wiki.gg/wiki/", Page: "Armor", TitleZH: "《Apex 英雄》进化护甲（Evo Shield）升级机制与护盾管理指南", Glossary: apexGlossary},
		{GameCode: "apex-legends", GameName: "Apex 英雄", APIBase: "https://apexlegends.wiki.gg/api.php", WebBase: "https://apexlegends.wiki.gg/wiki/", Page: "Ranked", TitleZH: "《Apex 英雄》排位赛积分规则、段位体系与上分策略", Glossary: apexGlossary},
	}
}
