# 设计与边界

## AC1 查询预算

在 `internal/knowledge/repository/lightrag` 客户端的 `Search` 载荷中显式传入 `max_entity_tokens: 6000`、`max_relation_tokens: 8000`、`max_total_tokens: 30000`，
保持 `top_k: 20`、`chunk_top_k: 12`、`include_references: true`。
- 依据（R1/R3）：`/query/data` 不调用答案生成 LLM，仅截断返回的图谱与正文 JSON；`6000/8000/30000` 对齐 LightRAG 1.5.7 默认值，不缩减 `/query/data` 图谱预算，同时为正文保留约 15,000 token，使全部 12 题稳定返回 11–12 段正文（受知识服务 `limit=5` 截断及正文优先顺序影响，正文充足时助手前 5 条全为正文，与现状多数题一致）；实测耗时 480ms、响应体 105KB（占 `maxResponseBytes=2MiB` 的 5%）。
- 替代方案：只轮转排序（kb-01 仅 0.75，R1）；`3000/3000/12000`（虽过 12 题但将图谱实体从 51 缩减至 29 且导致 kb-06/10 正文条数下降）。均不采用。
- 回退：撤销该提交即恢复旧载荷，无数据影响。

## AC2 规整规则（知识模块 Entity）

在 `internal/knowledge/entity` 新增纯函数，输入为实体名及其 `file_path`、可选归属清单，输出确定的计划：

1. **解析名称**：末尾一个半角或全角括号段为别名，其余为主名；主名为空（如 `(Alias)`）时整名为主名且别名为空。
2. **严格单游戏判定**：新增 `StrictSingleGameCode(sourceKey)`（不复用跳过非 `xlh-g-*` 分段的 `ExtractSourceGameCode`）。按 `<SEP>` 拆分后要求非空分段数 ≥ 1 且**每一段**均匹配 `^xlh-g-([a-z0-9][a-z0-9_-]{0,63})-[0-9a-f]{64}\.txt$` 并具有相同游戏 slug；空来源、混有 `xlh-legacy-*` / 无游戏标识 `xlh-<64hex>.txt` 或跨多个游戏均判为无法归属，进入待复核（I5）。
3. **产品名分流与同游戏分组**：主名为 `小蓝盒` 或 `XiaoLanHe`（忽略大小写）的实体**不参与** `(game, base)` 普通分组，统一只走第 7 步产品名归并，杜绝同一产品名实体重复进入普通合并组与产品名合并动作。其余单游戏实体按 `(game, base)` 分组，成员数 ≥ 2 才进入候选组。
4. **别名归一与兼容判定**：别名去首尾空白后检测并记录截断标志（是否以 ASCII `...` 或 Unicode `…` U+2026 结尾），随后转小写、显式移除 `...` 与 `…` 并去首尾空白和句点；仅对长度 ≥ 4 且不以 `ss`/`us`/`is` 结尾的英文串去末尾复数 `s`。若任一带括号实体的归一别名为空串（如 `(...)`、`（）`、`( )`），整组直接判不兼容；否则组内所有非空别名两两相等，或较短串是较长串的词边界前缀（后接仅限空格、`,`、`:`、`-`，排除 `+` 与 `/`），或较短串带截断标志且为较长串前缀，则为兼容组；否则为不兼容组。单别名对（裸名 + 单个带括号别名）归入兼容组，并在计划中标记 `category="compatible_single_alias"` 与风险提示供预览审阅。
5. **目标选择（U6）**：兼容组内有裸名取裸名；否则取未截断且归一别名最短者，同长按原始名字典序；全部截断时在全部成员中按同一规则选。不新建名称。
6. **清单优先匹配与部分合并幂等保护**：归属清单在自动兼容合并之前生效。清单结构校验：`version == 1`，每项含非空 `game`、去重后 `len(names) >= 2` 且共享同一 `base`，无重复 `(game, base)`；每条 `merges` 含非空 `target`、`len(sources) >= 1`、目标与源均在 `names` 内、目标不在任何源中、源之间互不重叠、无重复目标。计算部分合并后的期望留存集合 `surviving = (names \ all_sources) ∪ all_targets`。匹配规则：
   - 实际 `(game, base)` 成员集等于 `names`：若 `names` 本身属自动兼容组，**fail-closed** 报告失效（`targets_compatible_group`）并将该组移入待复核（不自动合并）；否则按清单执行 `merges`（`merges` 为空时标记 `resolved_keep_separate`，0 合并、0 待复核）。
   - 实际成员集等于 `surviving` 且 `len(merges) > 0 && len(surviving) >= 2`（如 `消耗(Exhaust)→消耗` 执行后剩余 `{消耗, 消耗(Consume)}`）：判定为**已按清单完成部分合并并保持分开**（`already_satisfied_keep_separate`，0 合并、0 待复核、不报失效），彻底阻断其退化为单别名对被误并。
   - 实际成员集满足 `surviving ⊂ members ⊂ names` 且 `len(merges) > 0`（中途重跑）：仅保留目标在 `members` 中且与 `members` 交集非空的剩余合并项，且每条剩余合并项的 `sources` 仅保留仍在 `members` 中的源实体。
   - 实际组不存在但 `len(merges) > 0 && len(surviving) == 1` 且该唯一目标作为同游戏单实体存在：标记为 `already_satisfied`（不报失效）。
   - 其余情况（成员集不匹配或组不存在）：报告失效（`member_mismatch` / `group_not_found`），若有对应实际组则将该组回退待复核。
7. **产品名归并**：主名为 `小蓝盒` 或 `XiaoLanHe`（忽略大小写）的单游戏实体，若其归一别名为空串（如裸名 `小蓝盒`），直接列待复核（`brand_empty_alias`）；否则在同游戏非产品名实体中查找归一别名完全相等者。唯一匹配时，解析该匹配实体的最终归属（若归属待复核组则本实体亦入待复核；若归属兼容合并组或清单合并组则取该组最终目标并追加到同一合并动作中，避免源目标重叠；若属清单保持分开组或独立实体则直接以该实体本身为目标）；无匹配或多匹配列待复核。
8. **确定性与摘要**：计划按游戏、目标排序，每条合并动作的源实体去重排序且不包含目标本身；预览输出含 `planDigest`、`summary`（实体总数、候选数、合并组数、源实体数、单别名组数、待复核组数、已按清单分开数、已满足数、失效清单数）、`merges`（含 `category` 与 `riskNote`）、`reviewGroups`、`resolvedGroups`、`invalidOverrides`。`planDigest` 为规范 JSON 的 SHA-256。

不使用 LLM、向量或模糊阈值，对应 R8 中“归一后精确合并”一层。

## 17 组归属清单草稿

`cmd/normalize-knowledge-graph/alias_overrides.json` 以 `go:embed` 内置，**默认不加载**，仅在显式传 `--overrides=embedded` 时启用（亦可传 `--overrides=<path>` 或 `--overrides=-` 从 stdin 读取用户审定版）。格式：

```json
{"version":1,"groups":[{"game":"black-myth-wukong","names":["劈棍","劈棍(Smash Stance)","劈棍(Splitting Staff)"],"merges":[{"target":"劈棍","sources":["劈棍(Smash Stance)","劈棍(Splitting Staff)"]}],"reason":"同一棍法的不同译名"}]}
```

依据 R10 描述与游戏资料起草（共 17 组 / 39 实体），交用户逐组审定：

|游戏|完整成员名|建议处理与说明|
|---|---|---|
|黑神话：悟空|`劈棍` / `劈棍(Smash Stance)` / `劈棍(Splitting Staff)`|合并到 `劈棍`（同一棍法不同译名）|
|博德之门 3|`战争领域牧师(War Cleric)` / `战争领域牧师(War Domain Cleric)`|合并到 `战争领域牧师(War Cleric)`（同一子职简全称）|
|博德之门 3|`护甲等级(AC)` / `护甲等级(Armour Class, AC)`|合并到 `护甲等级(AC)`（同一属性缩写与全称）|
|艾尔登法环|`普通骨灰(Ashes)` / `普通骨灰(Common Ashes)`|合并到 `普通骨灰(Ashes)`（同一分类简全称）|
|空洞骑士|`护符槽` / `护符槽(Notches)` / `护符槽(Charm Notch)`|部分合并：`护符槽(Notches)` 并入 `护符槽`；`护符槽(Charm Notch)` 为扩展道具，保持分开|
|杀戮尖塔|`消耗` / `消耗(Exhaust)` / `消耗(Consume)`|部分合并：`消耗(Exhaust)` 并入 `消耗`；`消耗(Consume)` 为故障机器人技能牌，保持分开|
|杀戮尖塔|`观者` / `观者(Watcher)` / `观者(Silent)` / `观者(Silent/Watcher Context)`|合并到 `观者`（特别提醒：线上 `观者(Silent)` 虽误标了静默猎手英文名 `Silent`，但其描述为“拥有专属遗物达摩鼓和二元性”，确为观者，交用户确认）|
|杀戮尖塔|`电击(Zap)` / `电击(Zap/Zap+)`|合并到 `电击(Zap)`（两节点均描述故障机器人基础闪电充能球生成卡，非独立升级卡条目，交用户确认）|
|杀戮尖塔|`专注(Concentrate)` / `专注(Focus)`|保持分开：静默猎手卡牌 vs 故障机器人属性|
|杀戮尖塔|`愤怒(Anger)` / `愤怒(Wrath)`|保持分开：铁甲战士攻击牌 vs 观者姿态|
|杀戮尖塔|`爆发(Burst)` / `爆发(Eruption)`|保持分开：静默猎手技能牌 vs 观者攻击牌|
|杀戮尖塔|`猛击(Pummel)` / `猛击(Wallop)`|保持分开：铁甲战士攻击牌 vs 观者攻击牌|
|杀戮尖塔|`献祭(Immolate)` / `献祭(Offering)`|保持分开：铁甲战士攻击牌 vs 铁甲战士技能牌|
|杀戮尖塔|`真言(Mantra)` / `真言(True Grit)`|保持分开：观者机制 vs 铁甲战士防御牌（后者中文名有误）|
|杀戮尖塔|`蛇之戒(Ring of the Snake)` / `蛇之戒(Ring of the Serpent)`|保持分开：起始遗物 vs Boss 升级遗物（线上描述误将两者均写成初始遗物）|
|杀戮尖塔|`准备就绪(Prepared)` / `准备就绪(Prepared+)`|保持分开：基础技能牌 vs 升级版卡牌|
|杀戮尖塔|`精算赌博(Calculated Gamble)` / `精算赌博(Calculated Gamble+)`|保持分开：基础技能牌 vs 升级版卡牌|

## AC3 执行流程

- **Repository**（保留 `internal/knowledge/repository/lightrag/graph.go` 既有 `GraphLabels`/`Graph` 给前端图谱浏览使用，新增 4 个严格方法）：
  - `GraphEntityNames(ctx)`：`GET /graph/label/list`，拒绝 JSON `null` 与空白实体名。
  - `GraphEntitySources(ctx, name)`：`GET /graphs?label=<escaped>&max_depth=1&max_nodes=1`，使用 `url.Values` 转义，遍历 `nodes` 查找 `properties.entity_id == name` 的精确匹配项并取 `file_path`；未命中返回 `entity.ErrNotFound`（绝不盲取 `nodes[0]`）。
  - `PipelineBusy(ctx)`：`GET /documents/pipeline_status`（已核实 LightRAG 1.5.7 响应含布尔字段 `busy`、`recovery_required`、`destructive_busy`），任一必填布尔字段缺失返回 `entity.ErrContract`；任一为真则拒绝写入。
  - `MergeGraphEntities(ctx, sources, target)`：`POST /graph/entities/merge`，校验 `len(sources) >= 1`、`target != ""` 且 `target` 不在 `sources` 中；请求体 `{"entities_to_change": sources, "entity_to_change_into": target}`；在 `lightragOperation` 补充 `graph_merge`；已核实 LightRAG 1.5.7（`graph_routes.py L740-L775`、`document_routes.py L1800-L1815`）成功返回 HTTP 200 `{"status":"success","message":...,"data":{...}}`（校验 `status == "success"` 且 `data != nil`，否则 `ErrContract`），管线忙返回 HTTP 409（映射 `ErrConflict`），校验错误返回 HTTP 400（映射 `ErrInvalidInput`）。
  - 所有端点均带 `X-API-Key` 与 `LIGHTRAG-WORKSPACE` 头，并支持 context 取消。`lightrag.Config` 新增可选 `MergeTimeout`（默认与 `Timeout` 相同，CLI 默认 `--read-timeout=30s`、`--merge-timeout=120s`）：底层 `http.Client.Timeout` 与 `ResponseHeaderTimeout` 取 `max(Timeout, MergeTimeout)`，避免 30s 读超时在传输层提前截断 120s 合并；单次请求由 `context.WithTimeout` 分别施加读超时（`Timeout`）与合并超时（`MergeTimeout`，覆盖高连接实体在 `WORKERS=1`/`MAX_ASYNC=2` 下的远端 Embedding 更新耗时）。
- **UseCase**：`internal/knowledge/usecase` 新增别名规整服务，依赖仅含上述 4 个方法的接口（跨仓储边界的真实依赖）。`Plan` 只读，仅对候选实体（主名重复、产品名、与产品名归一别名相同、或出现在已加载归属清单 `names` 中且存在于标签列表的实体）串行调用 `GraphEntitySources`（线上未加载清单约 290 次、加载清单最多增 ≤ 39 次，跳过其余 ~1,400 个无关单实体，带可配置 `--read-delay`，默认 20ms）。`Apply` 重新计算计划，先校验 `expectPlan` 非空且一致、管线非忙、实体总数 ≤ 5000 且合并组数 ≤ 300，任一不满足返回错误且零写入；随后逐组串行合并（带 `--merge-delay`，默认 200ms），每次合并前检查 `ctx.Err()`，出错或取消立即停止并报告已完成数量与失败组。因中途停止后剩余计划摘要变化，重跑须先重新预览获取新摘要再 `--apply`。
- **入口**：`cmd/normalize-knowledge-graph`，监听 `SIGINT`/`SIGTERM`（`signal.NotifyContext`），默认 `--dry-run` 且默认不加载内置清单；支持 `--overrides=embedded` / `<path>` / `-`（stdin）；仅传 `--apply --expect-plan=<sha256>` 才写入。读取与 `ingest-knowledge-wiki` 相同的 LightRAG 环境变量。根 `Dockerfile` 增加编译与复制 `/normalize-knowledge-graph`，并在部署测试中校验。
- **观测**：每组输出结构化日志（游戏、目标、源数量、分类、耗时与结果）。

## AC4 提示词与上线同步

`deploy/lightrag/entity_types_game.yaml` 调整三处：
1. 引导语首句去掉 `for XiaoLanHe (小蓝盒)`，改为通用游戏知识图谱描述。
2. `STRICT EXCLUSIONS` 显式禁止抽取文档信封头与产品名（`XiaoLanHe-Knowledge-v1`、`XiaoLanHe`、`小蓝盒`），覆盖 R11 的信封头污染路径而无需改动既有文档信封格式。
3. `NAMING CONSISTENCY` 改为强制一致：同一实体在所有分块复用完全相同的名称，优先使用中文规范名，仅在需要消歧时附一个最短官方英文名（不加称号、复数或其他译名，不用产品名替代游戏名）；并统一示例中的空格写法（`赛博朋克2077`）。
- 上线同步：`.github/workflows/deploy-ecs.yml` 仅同步 `deploy/docker-compose.ecs-2g.yml` 并重启 `xiaolanhe`，不负责同步 YAML 或重启 `lightrag`。因此在 T6 合并部署后，由运维同步 `deploy/lightrag/entity_types_game.yaml` 到 ECS `/opt/xiaolanhe/deploy/lightrag/entity_types_game.yaml` 并重启 `deploy-lightrag-1`，核验宿主机与容器内 SHA-256 及健康状态（S10/V10）。

## AC5 交付

本地 `make pr-check BASE_REF=origin/master` 通过后推送并创建 PR，不启用自动合并。

## 风险与恢复

- **备份与还原预演（PG17 + Apache AGE）**：合并不可撤销。线上 `--apply` 前按以下顺序执行：
  1. 线上预览，将完整预览结果与 17 组清单草稿交用户逐组审定并获得执行批准。
  2. 在 ECS 建立备份目录并导出：`mkdir -p /root/xlh-alias-<日期> && docker exec deploy-postgres-1 pg_dump -U xlh -Fc lightrag > /root/xlh-alias-<日期>/lightrag.dump`，运行 `docker exec -i deploy-postgres-1 pg_restore --list < lightrag.dump | head` 核验归档非空并记录 SHA-256。
  3. **`--apply` 之前在临时库预演完整还原**：在 `deploy-postgres-1` 创建 `lightrag_restore_check` 库，执行 `docker exec -i deploy-postgres-1 pg_restore -U xlh -d lightrag_restore_check --exit-on-error < lightrag.dump`，核对 AGE 图节点/边计数及 pgvector 向量表行数与线上 `lightrag` 一致后删除临时库。若因 AGE 扩展或 `ag_catalog` OID 导致逻辑还原失败，**立即停止**，改为停 `deploy-lightrag-1` 后对 PG 数据卷做冷备再执行。
  4. 正式回滚：停 `deploy-lightrag-1`，删除并重建干净 `lightrag` 库后执行 `pg_restore -U xlh -d lightrag --exit-on-error < lightrag.dump`（若预演已切换冷备则按冷备卷恢复），重启 `deploy-lightrag-1` 并核对实体数与 `/query/data`。
- **误合并**：默认不加载清单、词边界排除 `+` 与 `/`、部分合并后留存集合幂等保护、单别名对在预览标注风险提示并经人工审阅。
- **查询变更**：显式对齐 LightRAG 默认预算 `6000/8000/30000`；若线上评测退化，回滚该提交。
- **架构**：规则在 Entity，编排在 UseCase，HTTP 细节在 Repository，入口只做参数与输出；LightRAG DTO 不进入 UseCase 契约。助手仍为只读，规整命令仅供运维执行。
