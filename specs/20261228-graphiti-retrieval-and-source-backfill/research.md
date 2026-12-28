# 现象与证据

## 用户原话与约束

|U|原话|出处|
|---|---|---|
|U1|先核查重启和数据完整性，再准备扩至 45 款的方案，保留 LightRAG 回退|前序确认，确立 45 款目标与保留 LightRAG 回退底线|
|U2|额为啥还要回复，你直接继续做啊|前序推进，推动完成 45 款隔离验证并定位真实阻断项|
|U3|继续下一步|本轮首条指令，要求在隔离验证后推进下一阶段|
|U4|先修检索与来源回填缺陷，再扩至 45 款上线（先出修复规格，解决绝地潜兵 2 截断、杀戮尖塔图证据被挤出前五及多引用来源回填，合入后再用百炼模型逐批扩容）|本轮确认 A1，明确先出修复规格并合入，再以百炼模型逐批扩容|
|U5|维持 200 MiB 限额先试点（160 MiB 预警停批），保持《矿井》存量原状不动|本轮确认 A2，明确 ECS 容量停批边界与不改《矿井》存量图数据|

## 基线与代码证据

基线提交为 `1f6f8232b0151920f45f4364cdf566b092b65c8e`（`origin/master`）。现有模块分类：PG 分散查询、Graphiti 物理分图隔离、Go `filterEvidenceByGameCode` 跨游戏拦截与 LightRAG 适配层均属可复用实现；侧车重复轮询、主图槽位未优先并保序保留带来源图事实、以及仅回传首引用属待修缺陷；`vampire-survivors` 本地 0.6B 精排打分排序、`golden-kb-09` 零图信号精确成因与 FalkorDB `signal 11` 触发条件属未知项，不通过硬编码特判掩盖。

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/baseline-measurements.md|45 款隔离验证新增 25 款 25/25 通过，原有 20 款 3 题未达标：`helldivers-2` PG 第 11 被轮询截断至第 19、`slay-the-spire`（`limit=5`）侧车原始 `cEcccEcEcr` 经来源过滤变为 `ccccccrEEE` 致前五零图信号、`vampire-survivors` 进精排后排第 10；旧题 `golden-kb-09`（`KBLimit=6`）观测到 `hitCount=6`、`graphSignalCount=0` 但归档无侧车原始序列；《矿井》65 条首引用失效关系中 13 条含其他已登记引用、52 条仅指向旧节点；扩至 480 章时 FalkorDB 峰值 168.77 / 200 MiB|测量使用本地替代模型且在本地容器运行，不能直接等同线上百炼模型分数或 2 GiB ECS 实测内存余量；归档未记录 `slay-the-spire` 实体与关系的精排分比，也未采集 `golden-kb-09` 侧车原始序列|
|R2|git|internal/knowledge/repository/postgres/store.go#L420-L458|PG `buildExactSearchSQL` 已通过 `ROW_NUMBER() OVER (PARTITION BY document_id ORDER BY score DESC, seq_index ASC)` 将每篇文档前 2 章（`doc_rank <= 2`）优先排序，其余章节按 `score DESC, doc_rank ASC` 排列|仅覆盖经 PG `SearchEpisodesByTokens` 进入的候选；当跨游戏检索或单游戏文档数超过 8 篇时，20 条 PG 候选中的第 9 篇及以后文档可能落在第 17 至 20 位，不能假定前 16 位必含全部文档|
|R3|git|internal/knowledge/usecase/service.go#L74-L191|指定 `GameCode` 时 `Service.Search` 先把 `limit` 放大为 `min(limit*2, 10)`，返回后再经 `filterEvidenceByGameCode` 过滤：先按原序排有匹配 `SourceKey` 或 `Game-Code` 的 `matched`，再排无来源的 `neutral`，最后按 `limit` 截断；未指定 `GameCode` 时不放大 `limit` 且跳过过滤|该过滤同时保护 LightRAG 与 Graphiti 跨游戏隔离；若前排图结果无 `SourceKey`（或 UUID 未在 PG 登记）且存在至少 `limit` 条 `matched` 正文，该图结果会被压到 `neutral` 并截出可见窗口|
|R4|git|internal/knowledge/repository/graphiti/client.go#L461-L598|Go 客户端取 `pgLimit = max(limit*2, 10)`（指定 `GameCode` 且公开 `limit=5` 经 R3 放大至 10 后实际取 20 章；未指定 `GameCode` 且 `limit=5` 时取 10 章），请求侧车 `/v1/search`；响应仅解析单个 `episode_uuid` 字段，调用 `ResolveEpisodeSources` 回填 `SourceKey` 与 `patch_version`|当前仅尝试首引用 `episode_uuid`，对多引用边无法利用后续已登记 UUID；只有 Go/PG 侧掌握登记真值，若所有引用均未在 PG 登记，仍须保持 `SourceKey` 为空而非伪造来源|
|R5|git|deploy/graphiti/engine.py#L41-L72|`_round_robin_by_source` 按 `source_key` 轮流抽取直至达到上限，不考虑前两轮之后各章节的原始相关性排序|在 PG 已经分散前 2 章后，再次持续轮询会让单篇多相关章（如 `helldivers-2` 第 7 章，PG 第 11）被其他文档低分章节挤出前 16|
|R6|git|deploy/graphiti/engine.py#L115-L185|`_select_balanced_results` 在 `win = min(limit, 6)` 窗口内按 `("c", "g", "c", "c", "c", "g")` 交错排布（`limit>=6` 配 2 个图槽位），不仅选取阶段未区分带 `episode_uuid` 的 `relationship` 与无键 `entity`，第 159 行还对 `chosen_graphs` 纯按 `score` 降序重排|若只改选取阶段而不改第 159 行重排，当无键高分实体与带来源关系同入 `chosen_graphs` 时，实体仍会被重排回第 2 位，在公开 `limit=3/4`（放大后 `limit=6/8`）时带来源关系仍被压至第 6 位并在 Go 过滤后截出|
|R7|git|deploy/graphiti/engine.py#L365-L470|侧车检索时 `edge` 通过 `_edge_episode_uuids(edge)` 已拿到完整 `ep_uuids` 列表，但响应仅写入 `ep_uuids[0]`；`entity` 节点不携带有效 `episode_uuid`；精排候选池固定为 16 章 + 14 边 + 6 节点（总计不超 36，单次 HTTP 满足 `qwen3-rerank` 50 条上限）|双时态过滤 `superseded_ep_meta` 已遍历全部 `ep_uuids`，但响应契约丢弃了 `ep_uuids[1:]`；侧车不连接 PG，只能判断引用列表是否非空，无法识别未登记旧 UUID|
|R8|git|deploy/graphiti/adapters.py#L173-L282|`AliyunReranker` 按每批 50 条调用精排且每段截断 800 字符；精排失败时 fail-open 回落 `fuse_rrf_candidates`（得分量级 `1 / (60 + rank)`，约 0.010 至 0.016）|任何新增的图结果分数门槛若使用固定绝对值（如 0.20）会在 RRF 回退路径全部失效，必须采用相对最高分比例；另注既有正文分散/合格逻辑 `engine.py#L84,L135` 仍含固定 `0.20` 门槛（属既有实现，不在本轮重写范围）|
|R9|git|deploy/graphiti/tests/test_graphiti_sidecar.py#L352-L426|现有离线测试已锁定单批精排 `<= 36`、多文档竞争覆盖及低分无关文档拦截反例|新增改动不得破坏已有 6 项离线单测约束|
|R10|git|deploy/docker-compose.ecs-2g.yml#L72-L178|线上 Compose 保留 `lightrag` 默认服务（无 `profiles`）及 `xlh-lightrag-data` 挂载，同时在 `graphiti` profile 下将 `falkordb` 限额设为 `200m`、`graphiti` 设为 `256m`（顶层命名卷声明位于同文件 `#L257-L261`）|本轮按 U5 不修改 `falkordb` 200m 限额，也不启停或清理 `lightrag` 回退资产|
|R11|git|.github/workflows/deploy-ecs.yml#L164-L202|合并到 `master` 的自动部署仅同步 Compose 并重建 `xiaolanhe` 容器，不会自动重建 `graphiti` 侧车容器|代码合入后若不显式在 ECS 同步并重建 `graphiti` 容器，侧车修复不会生效；生产发布及付费扩容均须在合入前后按审批执行|

## 故障调用链、替代方案比较与反例

1. **绝地潜兵 2 正文截断链**：`Service.Search(gameCode="helldivers-2", limit=5)` 放大为 `limit=10` → `graphiti.Client.Search` 从 PG 取前 20 章（PG SQL 已保证每文档前 2 章前置，其余按分数降序，目标章排第 11）→ 侧车 `_round_robin_by_source(pg_cands_raw, 16)` 强行按文档多轮均分，将目标章挤至第 19 位并截断。
   - **替代解释与反证**：曾怀疑 `limit=5` 导致 PG 只取 10 条，复核 R3/R4 确认指定 `GameCode` 时 PG 实际取 20 条且目标章确在第 11，推翻了“PG 未召回”假设；将公开 `limit` 改为 6 仍放大为 10，对前五无变化。
   - **方案比较（对比不扩池与扩池至 20）**：
     - 替代方案 A（归档 `poolReplay` 已回放的扩池方案）：保持 `_round_robin_by_source` 但将 PG 上限从 16 扩至 20（总精排池 `<= 40 <= 50`）。在 14 款可比游戏回放中双通道与方案 B 同样升至 `13/14`（`helldivers-2` 升至第 1，`elden-ring` 目标正文同为 `1 -> 3` 仍在可见前五），但会打破 R9 既有的 `<= 36` 离线单测约束并增加精排 token 与耗时。
     - 选定方案 B（保底 1 条 + 恢复原始输入顺序，上限仍 16）：先按 `source_key` 选出每文档首条（保底），再用原始输入顺序补满至 16 条，**最后按原始输入下标升序输出所选 16 条**。
   - **边界与反例**：
     - 成员集合边界：当 PG 前 20 覆盖的不同文档均已出现在前 16 位时（例如当前全部单游戏文档数均 `<= 6`，满足 `<= 8` 篇），方案 B 与纯切片 `pg_cands_raw[:16]` 的成员集合与顺序完全一致；而在跨游戏检索或单游戏文档数 `>= 9`、第 17–20 位出现新文档时，保底 1 条会将新文档拉入前 16 并替换尾部 `doc_rank=2` 项（保留多文档覆盖反例保护）。
     - RRF 降级反例：按原始下标升序输出选中集合，确保精排降级至 `fuse_rrf_candidates` 时高分 `A2` 不会被排在低分 `B1`/`C1` 之后（若直接拼接 Pass1+Pass2 会破坏 RRF 排序）。
2. **杀戮尖塔前五零图信号链**：侧车 `_select_balanced_results` 将无键 `entity` 与带来源 `relationship` 混在同一 `graphs` 池 → 实体占满第 2、6 图槽位（`slay-the-spire` 实测侧车原始序列 `cEcccEcEcr`，首条带来源关系在第 10 位）→ Go `ResolveEpisodeSources` 无法为无键实体回填 `SourceKey` → `filterEvidenceByGameCode` 将全部带键正文前置并把无键实体压入 `neutral` → 截断至 `limit=5` 后变为 `ccccc`（零图信号）。
   - **替代解释与反证**：
     - 替代方案（修改 Go `filterEvidenceByGameCode` 放行带 `attributes.group_id` 的无键实体）：存在两项缺陷——实体仍无 `SourceKey` 无法给出文档引用，且会占掉 `limit=5` 唯一的图槽位（仍把带来源关系挤出前五），同时改动共享过滤逻辑会波及 LightRAG 隔离边界。
     - 选定方案（侧车优先选取并**保序前置**带来源图事实）：在 `_select_balanced_results` 中以相对最高图分比例门槛（`score >= 0.35 * graph_top`，当 `graph_top <= 0` 时门槛为 0）优先选取携带 `episode_uuids`/`episode_uuid`/`source_key` 的图事实填满 `graph_quota`，不足部分再按分数降序用其余图结果（如无键实体）补齐；**取消第 159 行对 `chosen_graphs` 纯按 `score` 的覆盖重排**，保持“合格带来源图事实在前、回落无键实体在后，组内按分数降序”，避免 `limit=3/4` 或 `5` 时高分无键实体再次顶掉第 2 位的带来源关系。
   - **边界与反例**：
     - 阈值依据边界：`0.35 * graph_top` 是对齐既有 `chunk_floor` 相对比例且兼容 RRF 得分量级（0.010–0.016）的经验门槛；由于归档未记录 `slay-the-spire` 实体与关系的真实精排分比，须在线上部署后针对 `slay-the-spire` 实测核验其是否生效（若出现低分反例则据实记录并评估调整，不掩盖）。
     - 低分噪声反例：若全部带来源关系分数 `< 0.35 * graph_top` 或仅召回实体无关系边，回落原按分选取，不强行塞入无关低分关系。
     - 未登记旧 UUID 边界：侧车不连 PG，只能依据引用非空判断结构性来源；对《矿井》52 条仅指向未登记旧节点的边，侧车仍可能将其视为有引用边，随后由 Go 侧 `ResolveEpisodeSources` 未命中并经 `filterEvidenceByGameCode` 压入 `neutral`（由于 `graph_quota=2`，第二图槽位若有可登记关系仍可进入可见前五）。
3. **多引用来源回填链**：`engine.py` 仅将 `ep_uuids[0]` 写入 `episode_uuid`，丢弃 `ep_uuids[1:]` → `client.go` 只按单一 UUID 查 PG → 首引用指向《矿井》未登记旧节点时直接放弃，即使其余 13 条边在同一 `episodes` 数组中已有已登记 UUID。
   - **最小改动**：侧车在保留 `episode_uuid`（向后兼容）的同时新增 `episode_uuids` 完整列表；Go 客户端在单次批量 `ResolveEpisodeSources` 中查询所有去重候选 UUID，按序采用首个命中 PG 的登记来源并同步更新 `SourceKey`、`ReferenceID` 与 `patch_version`。若全部候选均未在 PG 登记（如 52 条仅指向旧节点的关系），保持 `SourceKey` 为空，绝不伪造来源，也不修改《矿井》存量图数据。
4. **明确不纳入本轮代码硬改的未知与观察项**：
   - `golden-kb-09`（`KBLimit=6` 零图信号）：归档未采集其侧车原始序列，无法预先断定与 `slay-the-spire` 完全同因（也可能存在仅召回实体或关系分过低等解释），不为其加特化规则，部署后作为回归观察样本实测。
   - `vampire-survivors` 目标总述章已正常进入 PG 第 4 与精排第 4，未进前五属本地 0.6B 精排打分排序问题，不写单题特判，部署后用生产 `qwen3-rerank` 实测观察。
   - FalkorDB `signal 11` 触发条件尚未复现；线上 200 MiB 下真实增量余量及是否触达 160 MiB 预警停批（如触达则按 U5 冻结后续批次，不强行扩满 45 款），以 ECS 百炼试点实测为准。
