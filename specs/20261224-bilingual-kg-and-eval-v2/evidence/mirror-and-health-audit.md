# 线上跨语言镜像分裂与实体类型全量只读扫描

2026-12-24，杭州 ECS，LightRAG 1.5.7，workspace `xiaolanhe_v1`（PR #32 规整后 1,631 个实体）。只读读取，未写入数据。

## 1. 全量中英镜像扫描（基于 `/graph/label/list` + 候选 `/graphs`）

- 实体总数：1,631；镜像候选实体：80。
- 严格单游戏（`StrictSingleGameCode`）分组后：
  - **可安全自动归并的镜像组：30 组 / 30 个源实体**（每组含恰好 1 个 `中文(Eng)` 与 ≥1 个同规范英文键的裸英文 `Eng` 或中文一致的反写 `Eng(中文)`）：
    - `apex-legends`（17 组）：`Apex Legends → Apex英雄(Apex Legends)`、`Ballistic(弹道) → 弹道(Ballistic)`、`Bangalore → 班加罗尔(Bangalore)`、`Caustic → 腐蚀(Caustic)`、`Crypto → 密客(Crypto)`、`Fuse(熔岩) → 熔岩(Fuse)`、`Gibraltar → 直布罗陀(Gibraltar)`、`Gold Helmet → 金色头盔(Gold Helmet)`、`Lifeline → 生命线(Lifeline)`、`Mad Maggie(疯玛吉) → 疯玛吉(Mad Maggie)`、`Mirage → 幻象(Mirage)`、`Mythic Helmet → 神话头盔(Mythic Helmet)`、`Newcastle → 纽卡斯尔(Newcastle)`、`RP → 排位点数(RP)`、`Seer(先知) → 先知(Seer)`、`Valkyrie(瓦尔基里) → 瓦尔基里(Valkyrie)`、`Wraith → 恶灵(Wraith)`。
    - `cyberpunk-2077`（7 组）：`Badlands → 荒野地带(Badlands)`、`Combat Zone → 战斗区(Combat Zone)`、`Cyberdeck → 网络接入仓(Cyberdeck)`、`Netrunner → 黑客流派(Netrunner)`、`Quickhack → 快速破解(Quickhack)`、`Sandevistan → 斯安威斯坦(Sandevistan)`、`Time of the Red → 红色时代(Time of the Red)`。
    - `hollow-knight`（5 组）：`Dirtmouth → 尘土镇(Dirtmouth)`、`Divine → 迪文(Divine)`、`Neglect → 忽视(Neglect)`、`Rivalry → 竞争(Rivalry)`、`Zote → 佐特(Zote)`。
    - `slay-the-spire`（1 组）：`Juggernaut(不可阻挡) → 不可阻挡(Juggernaut)`。
  - **歧义待复核镜像组：6 组 / 18 个实体**（同一英文键对应 ≥2 个不同中文译名，均位于 `apex-legends`）：
    1. `assault`：`Assault(突击)` / `突击位(Assault)` / `进攻(Assault)`
    2. `controller`：`Controller(控制)` / `控制(Controller)` / `控制位(Controller)`
    3. `knockdown shield`：`Knockdown Shield` / `倒地护盾(Knockdown Shields)` / `击倒护盾(Knockdown Shield)`
    4. `recon`：`Recon(侦察)` / `侦察(Recon)` / `侦察位(Recon)`
    5. `skirmisher`：`Skirmisher(游击)` / `游击位(Skirmisher)` / `突击(Skirmisher)`
    6. `support`：`Support(支援)` / `支援(Support)` / `支援位(Support)`
  - **跨游戏跳过：1 个**：`催化剂(Catalyst)` 同时来自 `apex-legends` 与 `slay-the-spire`，被严格单游戏过滤安全拦下。

## 2. 典型分裂现象实证（用户截图）

- `Apex Legends`：连 12 条边（蕾帕特、催化剂、支援位、控制位、侦察位等），仅来自角色/职业指南文档。
- `Apex英雄(Apex Legends)`：连 6 条边（进化护甲、排位赛联赛、段位差修正系数、Crypto 等），来自护甲与排位文档。
- 两者因 LightRAG 精确字符串匹配各自独立，导致同一款游戏的关系割裂。

## 3. 全量 AGE 节点类型分布（1,631 节点）

- `artifact`: 410，`method`: 400，`concept`: 204，`category`: 183，`creature`: 110，`location`: 106，`person`: 97，`event`: 36，`UNKNOWN`: 24（1.47%），`organization`: 22，`data`: 21，`content`: 17，`other`: 1。

## 4. `/graphs?label=*` 截断上限探测

- `GET /graphs?label=*&max_depth=1&max_nodes=2500` 耗时 1,745ms，返回 `nodes=1000, edges=1186, is_truncated=true`。LightRAG 1.5.7 对通配符查询存在 1000 节点上限，因此图谱健康度扫描必须以 `/graph/label/list` 为全量基准。

## 5. AGE 节点类型、描述与全角括号复核（2026-12-25 只读核查）

- 在 ECS `deploy-postgres-1` 对图 `xiaolanhe_v1_chunk_entity_relation` 全量 1,631 个节点执行只读 Cypher 核查：
  - **全角括号节点数为 0**（`fullwidth_paren_nodes=0`）：现有 1,631 个节点全部使用半角 `(...)`；而仓库 `deploy/lightrag/entity_types_game.yaml` 示例使用了全角 `（...）`，后续抽取有引入全角/半角分裂的风险，必须统一为半角 `(...)`。
  - **30 组自动归并镜像全部为真实同实体（零误并）**：
    - 29/30 组 `entity_type` 完全一致（含短缩写 `RP` 均为 `data` 且描述均指“《Apex英雄》排位点数 Rank Points”；`Divine` 均为 `person` 指格林剧团 NPC；`Neglect`/`Rivalry` 均为 `event` 指空洞骑士佐特相关成就；`Netrunner` 均为 `category` 指黑客流派；`Combat Zone` 均为 `location` 指夜之城 D 区战斗区；`Time of the Red` 均为 `event` 指核战后红色时代）。
    - 仅 1/30 组存在类型差异：`slay-the-spire` 中 `不可阻挡(Juggernaut)`（`method`）与 `Juggernaut(不可阻挡)`（`artifact`），两者描述均为铁甲战士获得格挡时造成伤害的能力卡，确为同一实体，合并到中文主名 `不可阻挡(Juggernaut)` 后类型由目标节点保留。
  - **6 组待复核歧义镜像（均在 `apex-legends`）全部为同类型同概念**：
    - 5 组职业定位均为 `category`：`assault`（`突击位(Assault)` / `进攻(Assault)` / `Assault(突击)`）、`controller`（`控制位(Controller)` / `控制(Controller)` / `Controller(控制)`）、`recon`（`侦察位(Recon)` / `侦察(Recon)` / `Recon(侦察)`）、`skirmisher`（`游击位(Skirmisher)` / `突击(Skirmisher)` / `Skirmisher(游击)`）、`support`（`支援位(Support)` / `支援(Support)` / `Support(支援)`）。
    - 1 组装备均为 `artifact`：`knockdown shield`（`倒地护盾(Knockdown Shields)` / `击倒护盾(Knockdown Shield)` / `Knockdown Shield`）。
  - **跨游戏安全隔离复核**：`催化剂(Catalyst)` 同时含 `slay-the-spire`（静默猎手中毒倍增卡牌）与 `apex-legends`（防御咒术师传奇角色）来源，`StrictSingleGameCode` 正确拒绝将其与 `Catalyst(催化剂)` 自动合并。
