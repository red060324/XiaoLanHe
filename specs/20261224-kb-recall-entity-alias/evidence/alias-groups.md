# 图谱别名分组只读统计

2026-12-24，线上 LightRAG 1.5.7，workspace xiaolanhe_v1。通过 GET /graph/label/list 与 GET /graphs 只读读取，未调用合并接口。

## 全量标签扫描（1,750 个实体）

- 子串扫描 `小蓝盒` 或 `xiaolanhe`（忽略大小写）：全量 1,750 个实体中仅 1 个命中，即 `小蓝盒(Slay the Spire)`（来源仅 `slay-the-spire`，同游戏存在 `杀戮尖塔(Slay the Spire)`；正文分块不含“小蓝盒”）。
- 主名空白/标点归一化扫描（去除空格、`·`、`：`、`-`、`_` 后比较）：全量 1,750 个实体中差异数为 0（无 `赛博朋克 2077` vs `赛博朋克2077` 等主名空白分裂）。

## 分组与收紧后的兼容判定口径

- 主名：去掉名称末尾一个半角或全角括号段后的文本；括号内为别名。
- 游戏归属：按 `knowledge.go#L152` 正则 `^xlh-g-([a-z0-9][a-z0-9_-]{0,63})-[0-9a-f]{64}\.txt$` 解析 `file_path`，恰好属于一个游戏时参与该游戏分组。
- 别名归一：小写、去首尾空白与句点；记录是否以 `...` 或 `…` 结尾（截断标志）；仅对长度 ≥ 4 且不以 `ss`/`us`/`is` 结尾的英文串去末尾复数 `s`。
- 多别名两两兼容：归一后相等，或较短串是较长串的**词边界前缀**（下一字符仅限空格、`,`、`:`、`-`，不包含 `+` 与 `/`），或较短串本身带截断标志（如 `Sym...` 匹配 `Symbiotic Virus`）。`Prepared`/`Prepared+`、`Calculated Gamble`/`Calculated Gamble+` 与 `电击(Zap)`/`电击(Zap/Zap+)` 因下一字符为 `+` 或 `/` 自动进入待复核。

## 统计结果

|项|数量|
|---|---:|
|实体总数|1,750|
|同游戏、同主名且至少 2 个实体的组|121 组 / 250 个实体|
|兼容组（自动合并候选）|104 组 / 211 个实体（其中 88 组为“裸中文 + 单英文别名”，16 组为多英文别名）|
|不兼容组（进入待复核）|17 组 / 39 个实体|
|来源跨多个游戏、无法归属而跳过|7 个|

## 单别名对与多别名兼容组核查

- **88 组“裸中文 + 单英文别名”**：已逐一拉取线上描述核查（见 `probe-scripts.md`），全部 88 组均为同一实体（例如 `义体`/`义体(Cyberware)`、`铁甲战士`/`铁甲战士(Ironclad)`、`水鸟乱舞`/`水鸟乱舞(Waterfowl Dance)`）。
  - **风险边界**：单别名对依赖“同一款游戏内相同中文主名不对应两个不同概念”，若未来图谱出现 `{消耗, 消耗(Consume)}` 而缺少 `消耗(Exhaust)`，单别名规则可能误判为兼容，因此线上执行前仍须人工审阅预览清单。
- **16 组多英文别名兼容组**（全部列出）：
  - apex-legends：终结技(Finisher/Finishers)、背包(Backpack/Backpacks)
  - cyberpunk-2077：光学义体(Cyberoptic/Cyberoptics)、北区(Northside/Northside District)
  - elden-ring：仿身泪滴(Mimic Tear/Mimic Tear Ashes)、傀儡类骨灰(Puppets/Puppet Ashes)、玛莲妮亚(Malenia/Malenia, Blade of Miquella)、米凯拉(Miquella/Miquella of the Haligtree)
  - hollow-knight：护符(Charm/Charms)、灵魂图腾(Soul Totem/Soul Totems)、蘑菇巨人(Shrumal Ogre/Shrumal Ogres)
  - slay-the-spire：充能球(Orb/Orbs)、共生病毒(Sym.../Symbiotic Virus)、技能牌(技能牌/Skill Card/Skills)、攻击牌(攻击牌/Attack Card/Attacks)、能力牌(能力牌/Power Card/Powers)

## 17 个不兼容待复核组（全部）

在原 14 组基础上，收紧词边界规则（排除 `+` 与 `/`）后新增 3 组（`准备就绪`、`精算赌博`、`电击`），全部 17 组的线上描述见 `review-groups.md`：
1. black-myth-wukong：`劈棍` / `劈棍(Smash Stance)` / `劈棍(Splitting Staff)`
2. baldurs-gate-3：`战争领域牧师(War Cleric)` / `战争领域牧师(War Domain Cleric)`
3. baldurs-gate-3：`护甲等级(AC)` / `护甲等级(Armour Class, AC)`
4. elden-ring：`普通骨灰(Ashes)` / `普通骨灰(Common Ashes)`
5. hollow-knight：`护符槽` / `护符槽(Notches)` / `护符槽(Charm Notch)`
6. slay-the-spire：`消耗` / `消耗(Exhaust)` / `消耗(Consume)`
7. slay-the-spire：`观者` / `观者(Silent)` / `观者(Silent/Watcher Context)` / `观者(Watcher)`
8. slay-the-spire：`专注(Concentrate)` / `专注(Focus)`
9. slay-the-spire：`愤怒(Anger)` / `愤怒(Wrath)`
10. slay-the-spire：`爆发(Burst)` / `爆发(Eruption)`
11. slay-the-spire：`猛击(Pummel)` / `猛击(Wallop)`
12. slay-the-spire：`献祭(Immolate)` / `献祭(Offering)`
13. slay-the-spire：`真言(Mantra)` / `真言(True Grit)`
14. slay-the-spire：`蛇之戒(Ring of the Serpent)` / `蛇之戒(Ring of the Snake)`
15. slay-the-spire：`准备就绪(Prepared)` / `准备就绪(Prepared+)`
16. slay-the-spire：`精算赌博(Calculated Gamble)` / `精算赌博(Calculated Gamble+)`
17. slay-the-spire：`电击(Zap)` / `电击(Zap/Zap+)`

## 跨游戏跳过样例（7 个）

中毒（baldurs-gate-3、slay-the-spire）、中毒(Poison)（elden-ring、slay-the-spire）、冠军(Champion)、易伤、混沌(Chaos)、盗贼(Thief)、自定义模式(Custom Mode)。另有 15 个主名在多个游戏中各自独立成组（如护符、遗物、护甲），均按游戏隔离。
