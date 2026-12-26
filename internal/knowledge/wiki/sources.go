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

// DefaultPageSpecs returns the curated 64-document gameplay, mechanics, Boss,
// class, build, and system corpus covering 20 core catalog games (8 initial
// games + 4 gap-fill guides + 12 Batch-2 expansion games).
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
		"Weaver's Needle -> 绣花针（Weaver's Needle）",
		"Fireproof Mantle -> 辟火罩",
		"Wind Tamer -> 定风珠",
		"Purple Cloud Mountain -> 隐·紫云山（Purple Cloud Mountain）",
		"The Duskveil -> 晦月魔君（The Duskveil）",
		"Hundred-Eyed Daoist Master -> 百眼魔君（Hundred-Eyed Daoist Master）",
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
	sekiroGlossary := []string{
		"Sekiro: Shadows Die Twice -> 只狼：影逝二度（Sekiro: Shadows Die Twice）",
		"Prosthetic Tools -> 义手忍具（Prosthetic Tools）",
		"Posture -> 躯干值（Posture）",
		"Deflect -> 弹反/招架（Deflect）",
		"Mikiri Counter -> 识破（Mikiri Counter）",
		"Isshin Ashina -> 苇名一心（Isshin Ashina）",
	}
	stardewGlossary := []string{
		"Stardew Valley -> 星露谷物语（Stardew Valley）",
		"Crops -> 农作物（Crops）",
		"Skills -> 技能（Skills）",
		"The Mines -> 矿井（The Mines）",
		"Community Center -> 社区中心（Community Center）",
	}
	balatroGlossary := []string{
		"Balatro -> 小丑牌（Balatro）",
		"Jokers -> 小丑牌（Jokers）",
		"Poker Hands -> 牌型（Poker Hands）",
		"Blinds -> 盲注（Blinds）",
		"Ante -> 底注（Ante）",
		"Chips -> 筹码（Chips）",
		"Mult -> 倍率（Mult）",
	}
	hades2Glossary := []string{
		"Hades II -> 哈迪斯 II（Hades II）",
		"Melinoë -> 墨利诺厄（Melinoë）",
		"Nocturnal Arms -> 暗夜武器（Nocturnal Arms）",
		"Boons -> 众神祝福（Boons）",
		"Magick -> 法力值（Magick）",
		"Omega Moves -> 欧米伽招式（Omega Moves）",
	}
	palworldGlossary := []string{
		"Palworld -> 幻兽帕鲁（Palworld）",
		"Pals -> 帕鲁（Pals）",
		"Elements -> 属性克制（Elements）",
		"Breeding -> 配种孵化（Breeding）",
		"Passive Skills -> 被动词条（Passive Skills）",
	}
	helldivers2Glossary := []string{
		"Helldivers 2 -> 绝地潜兵2（Helldivers 2）",
		"Stratagems -> 战略配备（Stratagems）",
		"Armor -> 护甲系统（Armor）",
		"Armor Penetration -> 护甲穿透（Armor Penetration）",
		"Terminids -> 终结族（Terminids）",
		"Automatons -> 机器人（Automatons）",
	}
	dota2Glossary := []string{
		"Dota 2 -> Dota 2",
		"Strength/Agility/Intelligence/Universal -> 力量/敏捷/智力/全才（Attributes）",
		"Carry -> 核心/一号位（Carry）",
		"Support -> 辅助（Support）",
		"BKB / Black King Bar -> 黑皇杖（Black King Bar）",
	}
	terrariaGlossary := []string{
		"Terraria -> 泰拉瑞亚（Terraria）",
		"Hardmode -> 困难模式/肉后（Hardmode）",
		"Wall of Flesh -> 血肉墙（Wall of Flesh）",
		"Moon Lord -> 月亮领主（Moon Lord）",
		"Accessories -> 配饰（Accessories）",
	}
	deadCellsGlossary := []string{
		"Dead Cells -> 死亡细胞（Dead Cells）",
		"Brutality -> 暴虐（Brutality）",
		"Tactics -> 战术（Tactics）",
		"Survival -> 生存（Survival）",
		"Boss Stem Cells -> Boss 起源细胞（Boss Stem Cells）",
		"Mutations -> 变异（Mutations）",
	}
	dstGlossary := []string{
		"Don't Starve Together -> 饥荒联机版（Don't Starve Together）",
		"Crock Pot -> 烹饪锅（Crock Pot）",
		"Sanity -> 理智值（Sanity）",
		"Boss Monsters -> 巨兽/Boss（Boss Monsters）",
	}
	oniGlossary := []string{
		"Oxygen Not Included -> 缺氧（Oxygen Not Included）",
		"Duplicant -> 复制人（Duplicant）",
		"Oxygen -> 制氧与气体循环（Oxygen）",
		"Thermal Conductivity -> 导热与控温机制（Thermal Conductivity）",
	}
	vsGlossary := []string{
		"Vampire Survivors -> 吸血鬼幸存者（Vampire Survivors）",
		"Weapon Evolution -> 武器进化/超武合成（Evolution）",
		"Arcanas -> 秘法牌（Arcanas）",
	}

	return []PageSpec{
		// 1. Black Myth: Wukong (+2 Chapter 4 Boss & Vessel gap-fill specs)
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Staff_Stances", TitleZH: "《黑神话：悟空》三大棍法与战斗机制指南", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Spells", TitleZH: "《黑神话：悟空》法术体系（奇术、身法、毫毛、变身）指南", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://blackmythwukong.fandom.com/api.php", WebBase: "https://blackmythwukong.fandom.com/wiki/", Page: "Vessels", TitleZH: "《黑神话：悟空》隐藏法宝获取与 Boss 克制攻略", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://wiki.biligame.com/wukong/api.php", WebBase: "https://wiki.biligame.com/wukong/", Page: "晦月魔君", TitleZH: "《黑神话：悟空》第四回隐·紫云山与晦月魔君 Boss 攻略", Glossary: wukongGlossary},
		{GameCode: "black-myth-wukong", GameName: "黑神话：悟空", APIBase: "https://wiki.biligame.com/wukong/api.php", WebBase: "https://wiki.biligame.com/wukong/", Page: "绣花针", TitleZH: "《黑神话：悟空》法宝绣花针获取方式与克制百眼魔君金光领域机制", Glossary: wukongGlossary},

		// 2. Elden Ring
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Malenia,_Blade_of_Miquella", TitleZH: "《艾尔登法环》玛莲妮亚 Boss 招式、二阶段机制与克制攻略", Glossary: eldenGlossary},
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Ashes", TitleZH: "《艾尔登法环》骨灰召唤系统与强力骨灰指南", Glossary: eldenGlossary},
		{GameCode: "elden-ring", GameName: "艾尔登法环", APIBase: "https://eldenring.wiki.gg/api.php", WebBase: "https://eldenring.wiki.gg/wiki/", Page: "Origins", TitleZH: "《艾尔登法环》开局职业选择、属性加点与构筑方向", Glossary: eldenGlossary},

		// 3. Baldur's Gate 3
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Classes", TitleZH: "《博德之门3》十二大职业体系、子职业与兼职攻略", Glossary: bg3Glossary},
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Gameplay_mechanics", TitleZH: "《博德之门3》DND 5E 核心回合制战斗与动作经济机制", Glossary: bg3Glossary},
		{GameCode: "baldurs-gate-3", GameName: "博德之门3", APIBase: "https://bg3.wiki/w/api.php", WebBase: "https://bg3.wiki/wiki/", Page: "Difficulty", TitleZH: "《博德之门3》难度模式详解：策略模式与荣誉模式传奇动作", Glossary: bg3Glossary},

		// 4. Cyberpunk 2077 (+2 OS slot & attribute/perk gap-fill specs)
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Cyberware", TitleZH: "《赛博朋克 2077》义体改造系统、操作系统槽位与容量机制", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Netrunner", TitleZH: "《赛博朋克 2077》黑客流派（Netrunner）与快速破解指南", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://cyberpunk.fandom.com/api.php", WebBase: "https://cyberpunk.fandom.com/wiki/", Page: "Night_City", TitleZH: "《赛博朋克 2077》夜之城区域格局、核心势力与阵营设定", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://wiki.biligame.com/cyberpunk2077/api.php", WebBase: "https://wiki.biligame.com/cyberpunk2077/", Page: "义体", TitleZH: "《赛博朋克 2077》义体槽位分类与操作系统（网络接入仓/斯安威斯坦/狂暴）互斥指南", Glossary: cpGlossary},
		{GameCode: "cyberpunk-2077", GameName: "赛博朋克 2077", APIBase: "https://wiki.biligame.com/cyberpunk2077/api.php", WebBase: "https://wiki.biligame.com/cyberpunk2077/", Page: "属性、专长", TitleZH: "《赛博朋克 2077》五大属性专长树与黑客义体流派构筑指南", Glossary: cpGlossary},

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

		// 9. Sekiro: Shadows Die Twice
		{GameCode: "sekiro", GameName: "只狼：影逝二度", APIBase: "https://wiki.biligame.com/sekiro/api.php", WebBase: "https://wiki.biligame.com/sekiro/", Page: "可安装的忍具", TitleZH: "《只狼：影逝二度》义手忍具获取、升级派生与实战用法指南", Glossary: sekiroGlossary},
		{GameCode: "sekiro", GameName: "只狼：影逝二度", APIBase: "https://wiki.biligame.com/sekiro/api.php", WebBase: "https://wiki.biligame.com/sekiro/", Page: "苇名一心", TitleZH: "《只狼：影逝二度》苇名一心与剑圣一心 Boss 阶段招式与打法攻略", Glossary: sekiroGlossary},
		{GameCode: "sekiro", GameName: "只狼：影逝二度", APIBase: "https://wiki.biligame.com/sekiro/api.php", WebBase: "https://wiki.biligame.com/sekiro/", Page: "BOSS", TitleZH: "《只狼：影逝二度》全流程主线与隐藏 Boss 机制总览", Glossary: sekiroGlossary},

		// 10. Stardew Valley
		{GameCode: "stardew-valley", GameName: "星露谷物语", APIBase: "https://wiki.biligame.com/stardewvalley/api.php", WebBase: "https://wiki.biligame.com/stardewvalley/", Page: "农作物", TitleZH: "《星露谷物语》四季农作物生长周期、收益与温室种植指南", Glossary: stardewGlossary},
		{GameCode: "stardew-valley", GameName: "星露谷物语", APIBase: "https://wiki.biligame.com/stardewvalley/api.php", WebBase: "https://wiki.biligame.com/stardewvalley/", Page: "技能", TitleZH: "《星露谷物语》五大生活技能升级路线与 5/10 级专精选择指南", Glossary: stardewGlossary},
		{GameCode: "stardew-valley", GameName: "星露谷物语", APIBase: "https://wiki.biligame.com/stardewvalley/api.php", WebBase: "https://wiki.biligame.com/stardewvalley/", Page: "矿井", TitleZH: "《星露谷物语》矿井层数分布、矿物掉落与下矿战斗策略", Glossary: stardewGlossary},

		// 11. Balatro
		{GameCode: "balatro", GameName: "小丑牌", APIBase: "https://balatrowiki.org/api.php", WebBase: "https://balatrowiki.org/w/", Page: "Jokers", TitleZH: "《小丑牌》小丑牌稀有度、版本修饰与倍率触发顺序指南", Glossary: balatroGlossary},
		{GameCode: "balatro", GameName: "小丑牌", APIBase: "https://balatrowiki.org/api.php", WebBase: "https://balatrowiki.org/w/", Page: "Poker_Hands", TitleZH: "《小丑牌》十二种基础与隐藏牌型基础分、星球牌成长详解", Glossary: balatroGlossary},
		{GameCode: "balatro", GameName: "小丑牌", APIBase: "https://balatrowiki.org/api.php", WebBase: "https://balatrowiki.org/w/", Page: "Blinds_and_Antes", TitleZH: "《小丑牌》底注成长曲线与 Boss 盲注克制机制指南", Glossary: balatroGlossary},

		// 12. Hades II
		{GameCode: "hades-2", GameName: "哈迪斯 II", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Hades_2:Nocturnal_Arms", TitleZH: "《哈迪斯 II》六大暗夜武器形态与欧米伽招式流派指南", Glossary: hades2Glossary},
		{GameCode: "hades-2", GameName: "哈迪斯 II", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Hades_2:Boons", TitleZH: "《哈迪斯 II》众神祝福、元素注入与双重祝福构筑体系", Glossary: hades2Glossary},
		{GameCode: "hades-2", GameName: "哈迪斯 II", APIBase: "https://hades.wiki.gg/api.php", WebBase: "https://hades.wiki.gg/wiki/", Page: "Hades_2:Magick", TitleZH: "《哈迪斯 II》法力值回复机制、欧米伽技能与法阵联动指南", Glossary: hades2Glossary},

		// 13. Palworld
		{GameCode: "palworld", GameName: "幻兽帕鲁", APIBase: "https://palworld.wiki.gg/api.php", WebBase: "https://palworld.wiki.gg/wiki/", Page: "Pals", TitleZH: "《幻兽帕鲁》帕鲁伙伴技能、工作适应性与据点分工指南", Glossary: palworldGlossary},
		{GameCode: "palworld", GameName: "幻兽帕鲁", APIBase: "https://palworld.wiki.gg/api.php", WebBase: "https://palworld.wiki.gg/wiki/", Page: "Elements", TitleZH: "《幻兽帕鲁》九大属性克制倍率与异常状态机制指南", Glossary: palworldGlossary},
		{GameCode: "palworld", GameName: "幻兽帕鲁", APIBase: "https://palworld.wiki.gg/api.php", WebBase: "https://palworld.wiki.gg/wiki/", Page: "Breeding", TitleZH: "《幻兽帕鲁》配种力计算规则、词条遗传与顶级帕鲁孵化指南", Glossary: palworldGlossary},

		// 14. Helldivers 2
		{GameCode: "helldivers-2", GameName: "绝地潜兵2", APIBase: "https://helldivers.wiki.gg/api.php", WebBase: "https://helldivers.wiki.gg/wiki/", Page: "Stratagems", TitleZH: "《绝地潜兵2》战略配备分类、轨道/飞鹰呼叫与配装指南", Glossary: helldivers2Glossary},
		{GameCode: "helldivers-2", GameName: "绝地潜兵2", APIBase: "https://helldivers.wiki.gg/api.php", WebBase: "https://helldivers.wiki.gg/wiki/", Page: "Armor", TitleZH: "《绝地潜兵2》轻中重护甲数值、被动词条与生存收益指南", Glossary: helldivers2Glossary},
		{GameCode: "helldivers-2", GameName: "绝地潜兵2", APIBase: "https://helldivers.wiki.gg/api.php", WebBase: "https://helldivers.wiki.gg/wiki/", Page: "Damage", TitleZH: "《绝地潜兵2》护甲穿透等级、耐久部位与伤害结算公式详解", Glossary: helldivers2Glossary},

		// 15. Dota 2
		{GameCode: "dota-2", GameName: "Dota 2", APIBase: "https://liquipedia.net/dota2/api.php", WebBase: "https://liquipedia.net/dota2/", Page: "Attributes", TitleZH: "《Dota 2》力量敏捷智力与全才四大属性成长公式详解", Glossary: dota2Glossary},
		{GameCode: "dota-2", GameName: "Dota 2", APIBase: "https://liquipedia.net/dota2/api.php", WebBase: "https://liquipedia.net/dota2/", Page: "Mechanics", TitleZH: "《Dota 2》核心战斗机制：护甲魔抗、驱散、技能免疫与视野规则", Glossary: dota2Glossary},
		{GameCode: "dota-2", GameName: "Dota 2", APIBase: "https://liquipedia.net/dota2/api.php", WebBase: "https://liquipedia.net/dota2/", Page: "Hero_Roles", TitleZH: "《Dota 2》一至五号位分工定位、分路节奏与团战职责指南", Glossary: dota2Glossary},

		// 16. Terraria
		{GameCode: "terraria", GameName: "泰拉瑞亚", APIBase: "https://terraria.wiki.gg/api.php", WebBase: "https://terraria.wiki.gg/wiki/", Page: "Bosses", TitleZH: "《泰拉瑞亚》全流程肉前与肉后 Boss 召唤条件与攻略顺序", Glossary: terrariaGlossary},
		{GameCode: "terraria", GameName: "泰拉瑞亚", APIBase: "https://terraria.wiki.gg/api.php", WebBase: "https://terraria.wiki.gg/wiki/", Page: "Hardmode", TitleZH: "《泰拉瑞亚》困难模式（肉后）开启机制、新三矿与腐化蔓延防控", Glossary: terrariaGlossary},
		{GameCode: "terraria", GameName: "泰拉瑞亚", APIBase: "https://terraria.wiki.gg/api.php", WebBase: "https://terraria.wiki.gg/wiki/", Page: "Accessories", TitleZH: "《泰拉瑞亚》四大职业核心配饰合成树、词缀重铸与搭配指南", Glossary: terrariaGlossary},

		// 17. Dead Cells
		{GameCode: "dead-cells", GameName: "死亡细胞", APIBase: "https://deadcells.wiki.gg/api.php", WebBase: "https://deadcells.wiki.gg/wiki/", Page: "Stats", TitleZH: "《死亡细胞》暴虐战术生存三色卷轴加点与指数伤害收益机制", Glossary: deadCellsGlossary},
		{GameCode: "dead-cells", GameName: "死亡细胞", APIBase: "https://deadcells.wiki.gg/api.php", WebBase: "https://deadcells.wiki.gg/wiki/", Page: "Boss_Stem_Cells", TitleZH: "《死亡细胞》0 至 5 细胞难度变化、疫病机制与通关解锁指南", Glossary: deadCellsGlossary},
		{GameCode: "dead-cells", GameName: "死亡细胞", APIBase: "https://deadcells.wiki.gg/api.php", WebBase: "https://deadcells.wiki.gg/wiki/", Page: "Mutations", TitleZH: "《死亡细胞》三色与无色变异效果、重置规则与核心流派搭配", Glossary: deadCellsGlossary},

		// 18. Don't Starve Together
		{GameCode: "dont-starve-together", GameName: "饥荒联机版", APIBase: "https://dontstarve.wiki.gg/api.php", WebBase: "https://dontstarve.wiki.gg/wiki/", Page: "Characters", TitleZH: "《饥荒联机版》全角色专属特性、技能树与联机团队分工指南", Glossary: dstGlossary},
		{GameCode: "dont-starve-together", GameName: "饥荒联机版", APIBase: "https://dontstarve.wiki.gg/api.php", WebBase: "https://dontstarve.wiki.gg/wiki/", Page: "Crock_Pot", TitleZH: "《饥荒联机版》烹饪锅食材度计算规则与高性价比回血回脑食谱", Glossary: dstGlossary},
		{GameCode: "dont-starve-together", GameName: "饥荒联机版", APIBase: "https://dontstarve.wiki.gg/api.php", WebBase: "https://dontstarve.wiki.gg/wiki/", Page: "Monster", TitleZH: "《饥荒联机版》四季巨兽与核心 Boss 刷新规律、走位与击杀攻略", Glossary: dstGlossary},

		// 19. Oxygen Not Included
		{GameCode: "oxygen-not-included", GameName: "缺氧", APIBase: "https://oxygennotincluded.wiki.gg/api.php", WebBase: "https://oxygennotincluded.wiki.gg/wiki/", Page: "Duplicant", TitleZH: "《缺氧》复制人属性兴趣、士气压力控制与初期选人策略", Glossary: oniGlossary},
		{GameCode: "oxygen-not-included", GameName: "缺氧", APIBase: "https://oxygennotincluded.wiki.gg/api.php", WebBase: "https://oxygennotincluded.wiki.gg/wiki/", Page: "Oxygen", TitleZH: "《缺氧》前期藻类制氧到中后期高压电解制氧与二氧化碳处理指南", Glossary: oniGlossary},
		{GameCode: "oxygen-not-included", GameName: "缺氧", APIBase: "https://oxygennotincluded.wiki.gg/api.php", WebBase: "https://oxygennotincluded.wiki.gg/wiki/", Page: "Thermal_Conductivity", TitleZH: "《缺氧》热导率比热容隔热砖与蒸汽机控温散热原理指南", Glossary: oniGlossary},

		// 20. Vampire Survivors
		{GameCode: "vampire-survivors", GameName: "吸血鬼幸存者", APIBase: "https://vampire.survivors.wiki/api.php", WebBase: "https://vampire.survivors.wiki/w/", Page: "Weapons", TitleZH: "《吸血鬼幸存者》核心武器特性、穿透范围与伤害成长指南", Glossary: vsGlossary},
		{GameCode: "vampire-survivors", GameName: "吸血鬼幸存者", APIBase: "https://vampire.survivors.wiki/api.php", WebBase: "https://vampire.survivors.wiki/w/", Page: "Evolution", TitleZH: "《吸血鬼幸存者》全超武进化合成公式、被动道具对应与宝箱触发条件", Glossary: vsGlossary},
		{GameCode: "vampire-survivors", GameName: "吸血鬼幸存者", APIBase: "https://vampire.survivors.wiki/api.php", WebBase: "https://vampire.survivors.wiki/w/", Page: "Arcanas", TitleZH: "《吸血鬼幸存者》秘法牌（Arcanas）效果联动与后期无尽刷金构筑", Glossary: vsGlossary},
	}
}
