# 设计与边界

## 架构合规与依赖方向

本变更严格遵守仓库 Clean Architecture 依赖方向（`Entry -> Presenter -> UseCase -> Entity -> Repository -> External System`），不新增跨模块水平目录，不引入数据库迁移，不修改公开 HTTP/SSE 契约、`internal/knowledge/entity`、`internal/knowledge/usecase/service.go`、助手只读工具边界或 LightRAG 适配层：

|计划变更|归属模块|对应验收|架构边界说明|
|---|---|---|---|
|`_select_pg_candidates` 替换 `_round_robin_by_source`|`deploy/graphiti/engine.py`（外部侧车）|AC1|纯侧车检索候选筛选，不改动 PG SQL 与 Go UseCase|
|`_select_prioritized_graphs` 覆盖主分支与 `not chunks` 早退分支并取消第 159 行重排|`deploy/graphiti/engine.py`（外部侧车）|AC2|仅在侧车结果组装层区分带引用图事实与无键实体，不动共享 Go `filterEvidenceByGameCode`|
|关系候选新增 `episode_uuids`（保留 `episode_uuid`）|`deploy/graphiti/engine.py`（外部侧车）|AC3|向后兼容扩展侧车私有 JSON 响应字段|
|多 UUID 批量去重回填及 `ResolveEpisodeSources` `ctx` 取消传播|`internal/knowledge/repository/graphiti/client.go`（知识仓储适配层）|AC3|侧车 DTO 与多 UUID 解析完全封装在 `repository/graphiti` 内，不泄露至 `entity`/`usecase`|
|离线反例单测、助手 `SearchAdapter` 断言与 `-race` 竞态验证|`deploy/graphiti/tests/test_graphiti_sidecar.py`、`internal/knowledge/repository/graphiti/client_test.go`|AC1 AC2 AC3 AC4|直接相关离线套件零跳过确定性验证正常、反例、降级与并发取消|
|合入自动部署 `xiaolanhe`、显式同步重建 ECS `graphiti` 侧车、20 款全量准入与 45 款单篇试点扩容|线上运维发布（`T4`/`T5` `ROLLOUT`，分步门控）|AC5|不改 `docker-compose.ecs-2g.yml` `200m` 限额、不动《矿井》存量、保留 LightRAG 回退|

- **助手只读边界**：本次不涉及 Agent 节点、工具、记忆或提示词改动，助手仍保持严格只读。

## AC1　侧车 PG 候选筛选（解决 `helldivers-2` 截断）

### 选定方案

在 `deploy/graphiti/engine.py` 中新增 `_select_pg_candidates(items, cap)` 并在 `GraphitiService.search` 中替换 `_round_robin_by_source(pg_cands_raw, 16)`（移除不再被引用的 `_round_robin_by_source`，避免死代码）：

1. **Pass 1（每文档保底 1 条）**：按输入顺序扫描 `items`，对每个不同的非空 `source_key`（空 `source_key` 以 `__nosrc_{idx}` 独立计数）记录其首次出现的下标 `idx`，直至收集满 `cap` 或扫描完毕。
2. **Pass 2（按原序补满 `cap`）**：若已选下标数 `< cap`，再次按输入顺序扫描 `items`，将未选下标依次加入直至满 `cap`。
3. **保序输出**：按**原始输入下标升序**返回 `[items[i] for i in sorted(selected_indices)]`。

### 边界分析与替代方案对比

- **单游戏 `<= 8` 篇（含当前全部 20/45 款单游戏查询）**：PG `buildExactSearchSQL` 已将每文档前 2 章（`doc_rank <= 2`）排在前 `2 * D <= 16` 位，Pass 1 命中的所有下标均位于前 16 内，因此输出集合与顺序均**严格等于 `pg_cands_raw[:16]`**。`helldivers-2`（3 篇 33 章，目标章序 7 排 PG 第 11）稳留第 11 位并进入精排。
- **非预分散多文档与跨游戏 `>= 9` 篇反例**：当 `doc-a` 占前 18 条、`doc-b`/`doc-c` 位于第 19–20 位时，Pass 1 保障 `doc-b`/`doc-c` 各至少 1 条入选，并因按原始下标升序输出而排在所选列表尾部，不扰乱 `doc-a` 既有前排顺序；跨游戏检索覆盖 9 篇以上文档时，每文档先获 1 条保底，剩余名额按 PG 分数顺序补齐。
- **RRF 降级保序反例**：由于输出严格按原始下标升序，精排失败回落 `fuse_rrf_candidates` 时，PG 高分 `A2` 不会被低分 `B1`/`C1` 抢占前排排名。
- **被拒绝的替代方案**：
  - *保持现状*：无法解决 `helldivers-2` 第 11 章被推至第 19 位截断。
  - *纯切片 `pg_cands_raw[:16]`*：会遗漏非预分散调用方尾部不同文档。
  - *扩池至 `cap=20`（总精排池 `<= 40 <= 50`）*：归档 `poolReplay` 显示其与不扩池方案在 14 款可比游戏上同为 `13/14`（且 `elden-ring` 同为 `1 -> 3`），但会打破 `test_graphiti_sidecar.py` 既有的 `<= 36` 单批预算并增加精排 token 与耗时，故不采用。

## AC2　主图槽位与纯图早退分支统一优先并前置保序带来源图事实（解决 `slay-the-spire` 零图信号）

### 选定方案

在 `deploy/graphiti/engine.py` 中新增 `_is_grounded_graph(item)` 与 `_select_prioritized_graphs(graphs, cap)`，并在 `_select_balanced_results(ranked_items, limit)` 的**两个分支**统一调用：

- `_is_grounded_graph(item)` 判定规则：
  - 当 `str(item.get("source_key") or "").strip()` 非空，或 `str(item.get("episode_uuid") or "").strip()` 非空，或 `isinstance(item.get("episode_uuids"), (list, tuple))` 且其中含至少一个 `str(x).strip()` 非空元素时返回 `True`；否则返回 `False`（Graphiti 无来源 `entity` 节点返回 `False`）。
- `_select_prioritized_graphs(graphs, cap)` 逻辑：
  1. 若 `cap <= 0` 或 `not graphs`，返回 `[]`。
  2. 取 `graph_top = float(graphs[0].get("score", 0.0) or 0.0)`（`graphs` 已按精排或 RRF 降序）。
  3. 设相对门槛 `grounded_floor = graph_top * 0.35 if graph_top > 0 else 0.0`。该相对比例对齐既有 `chunk_floor` 的 `0.35` 系数，同时兼容 `qwen3-rerank`（0–1 区间）与 RRF 降级（0.010–0.016 区间）。
  4. **Pass 1**：按 `graphs` 原降序选出满足 `_is_grounded_graph(g)` 且 `score >= grounded_floor` 的图事实，最多 `cap` 条。
  5. **Pass 2**：若不足 `cap`，按 `graphs` 原降序从剩余项（包括无键实体与低于门槛项）补齐至 `cap`。
- **统一覆盖 `_select_balanced_results` 两条分支**：
  1. **0 正文纯图早退分支（`not chunks and graphs`，原 `engine.py#L123`）**：不再把纯图结果交给 `_select_diversified_chunks`，直接返回 `_select_prioritized_graphs(graphs, limit)`，确保无 PG 精确词元命中时（如英文别名/同义词查询、`limit=3/5/6`）合格带来源关系同样前置而不被高分无键实体挤出。纯正文早退分支（`chunks and not graphs`）保持既有 `_select_diversified_chunks` 不变。
  2. **正文与图共存主分支**：使用 `chosen_graphs = _select_prioritized_graphs(graphs, graph_quota)`，并**取消第 159 行对 `chosen_graphs` 纯按 `score` 的覆盖重排**，保持“合格带来源图事实在前（组内降序）、回落无键实体在后（组内降序）”的顺序，沿用既有交错模板 `("c", "g", "c", "c", "c", "g")` 输出。
     - 在 `Service.Search(gameCode=..., limit=3/4/5)`（放大 `providerIn.Limit=6/8/10`，`win=6, graph_quota=2`）下，合格带来源关系稳居第 2 位（索引 1），经 Go 回填 `SourceKey` 后通过 `filterEvidenceByGameCode` 保留在可见前 3/4/5 内。
     - 在 RRF 降级下，即使既有 `chunk_floor=0.20` 导致 `graph_quota` 膨胀且并列排序 `"ent:" < "rel:"` 将实体排在关系前，Pass 1 依然把合格带来源关系放入 `chosen_graphs[0]`（即结果索引 1）。
     - 若某款游戏（如《矿井》）第 2 位恰好选中 52 条仅指向未登记旧 UUID 的关系而被 Go 压入 `neutral`，第 6 位的第二条可登记关系仍可进入 `matched` 前五。

### 边界与替代方案对比

- **低分噪声反例**：若所有带来源关系分数均 `< 0.35 * graph_top`、仅召回实体无关系边或关系无引用，Pass 1 为空、Pass 2 回落原按分选择，不强塞低分噪声。
- **待生产实测核验项（承自 `I7`）**：由于归档未记录 `slay-the-spire` 实体与关系的实测精排分比，`0.35` 相对比例须在上线 20 款百炼回归（`V7`）中实测验证；若实测出现真相关关系分比低于 `0.35` 导致 `slay-the-spire` 仍未过，按准入闸门暂停扩容并评估调整。
- **被拒绝的替代方案**：修改共享 `usecase/service.go` `filterEvidenceByGameCode` 放行带 `attributes.group_id` 的无键实体——既不能提供可引用文档键（`SourceKey` 仍空），又会占满 `limit=5` 唯一图槽位挤出带来源关系，且影响 LightRAG 共用过滤边界，故拒绝。

## AC3　多引用 `episode_uuids` 扩展与 Go 批量回填

### 契约示例（侧车私有 `/v1/search` 响应）

```json
{
  "items": [
    {
      "kind": "relationship",
      "text": "矿井木箱掉落机制事实",
      "episode_uuid": "old-unregistered-uuid",
      "episode_uuids": ["old-unregistered-uuid", "registered-pg-uuid"],
      "source_key": "",
      "score": 0.88,
      "attributes": {"relation": "DROPS_FROM", "group_id": "stardew_valley"}
    }
  ],
  "include_historical": false,
  "rerank_degraded": false,
  "group_ids": ["stardew_valley"]
}
```

### 实现与边界

1. **侧车（`deploy/graphiti/engine.py`）**：
   - `relationship` 候选同时输出 `"episode_uuid": ep_uuids[0] if ep_uuids else ""` 与 `"episode_uuids": list(ep_uuids)`；`entity` 与 `chunk` 保持既有字段兼容。
   - 双时态过滤 `superseded_ep_meta` 已遍历全部 `ep_uuids`，逻辑保持不变。
2. **Go 客户端（`internal/knowledge/repository/graphiti/client.go`）**：
   - 响应条目结构体新增 `EpisodeUUIDs []string `json:"episode_uuids"``。
   - 私有辅助函数 `candidateEpisodeUUIDs(primary string, all []string) []string` 按“先 `primary`、再 `all`”顺序去重并去除空白。
   - 当条目 `SourceKey` 为空时，将所有待解析条目的候选 UUID 去重汇总（已有非空 `SourceKey` 的条目不加入解析列表），**仅发起一次** `c.store.ResolveEpisodeSources(ctx, uuidsToResolve)`（无额外 DB 往返、无 N+1 查询）。
   - **`ResolveEpisodeSources` 错误与取消处理**：若返回非空 `resolveErr`，先判断 `errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(resolveErr, context.Canceled) || errors.Is(resolveErr, context.DeadlineExceeded)`，命中则立即向上返回 `ctx.Err()`（若 `ctx.Err() == nil` 则返 `resolveErr`），绝不吞掉取消或超时错误伪装成零图成功响应；仅对非取消/非超时的瞬时 DB 错误降级为空 `resolvedSources`（保持 `SourceKey=""` 不伪造来源）。
   - 构造 `entity.Evidence` 时按 `candidateEpisodeUUIDs` 顺序取**首个**命中 `resolvedSources` 且 `strings.TrimSpace(src.SourceKey) != ""` 的条目：回填 `SourceKey`、将 `ReferenceID` 更新为实际命中的已登记 UUID、并在 `attrs["patch_version"]` 为空时回填 `PatchVersion`。
   - **向后兼容与兜底**：新 Go 调旧侧车（仅传 `episode_uuid`）或旧 Go 调新侧车（忽略 `episode_uuids`）均双向兼容；全部候选 UUID 均未在 PG 登记（如《矿井》52 条仅指向旧节点的关系）时保持 `SourceKey = ""`、`ReferenceID = strings.TrimSpace(it.EpisodeUUID)`，绝不伪造来源。

## AC4　既有安全、兼容性与回退底线

- **不修改范围**：`internal/knowledge/usecase/service.go`（`filterEvidenceByGameCode` 保持不变）、`deploy/docker-compose.ecs-2g.yml`（`falkordb` 保持 `200m`、`lightrag` 默认服务及卷保持不变）、LightRAG 适配器与数据库、星露谷《矿井》存量 2 个旧节点与 65 条关系。
- **保留债务**：`deploy/graphiti/engine.py#L84,L135` 既有正文分散固定 `0.20` 门槛、星露谷《矿井》52 条仅旧节点关系、FalkorDB `signal 11` 根因均明确登记为本轮不触碰的既有债务，后续独立评估。
- **可观测性与脱敏**：不记录查询正文、文档内容或 API 密钥；既有 `graphiti.search.degraded_pg` 与 `graphiti.rerank.fallback` 结构化日志字段保持不变。

## AC5　两阶段上线部署、20 款全量准入与 45 款单篇试点扩容（`T4` / `T5` `ROLLOUT`）

### 第一步（`T4`）：合入自动部署 `xiaolanhe`、显式同步重建 `graphiti` 侧车与 20 款全量准入

1. **合入前记录回退锚点（防止 `deploy-ecs.yml` 清理本地旧镜像）**：
   - 因本 PR 修改了 `internal/`（命中 `scripts/check-deploy-needed.sh#L25`），PR 获用户批准合入 `master` 后即自动触发 `.github/workflows/deploy-ecs.yml` 构建并部署 `xiaolanhe`（向后兼容旧侧车），且 `deploy-ecs.yml#L204-L213` 会在部署成功后立即清理本地旧 `xiaolanhe` 镜像。
   - **因此合入审批即包含 `xiaolanhe` 上线授权**；在合入前须先经只读 SSH 记录当前线上 `xiaolanhe` 的 ACR `RepoDigest`，并在 ECS 给当前运行中的 `graphiti` 本地镜像打备份标签（例如 `xiaolanhe-graphiti:pre-20261228`），同时核对 `/opt/xiaolanhe/deploy/graphiti/{Dockerfile.ecs,requirements.txt}` 与基线一致（确保后续 `--build` 命中 `pip install` 缓存，不在 2G ECS 上重装依赖）。
2. **显式同步重建 `graphiti` 侧车（`R11`）**：
   - 等待 `deploy-ecs.yml` 部署 `xiaolanhe` 健康后，在 `/opt/xiaolanhe` 同步已合入提交的 `deploy/graphiti/engine.py`（核对 SHA-256），仅执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml --profile graphiti up -d --build --no-deps graphiti`。
   - **绝不**启动 `lightrag`、**绝不**重建或调大 `falkordb`（维持 `200m`）。核验 `xiaolanhe` 运行镜像摘要与合入提交一致、侧车内 `engine.py` SHA-256 一致、公网 `/healthz` `/readyz` 与侧车 `/health` 均为 HTTP 200，且 20 款 68 篇 455 章、《矿井》存量与 LightRAG 资产零变更。
3. **生产百炼模型全量 20 款回归准入（硬闸门，`V7`）**：
   - 使用生产 `qwen3.8-flash` / `qwen3.7-text-embedding-flash` / `qwen3-rerank` 执行只读回归：
     - **全部 20 款既有游戏逐款探针**（复用归档 `488c793:checks-45.json` 原库 20 题）：除单列非阻断观察的 `vampire-survivors` 外，其余 **19 款**（含 `helldivers-2`、`slay-the-spire` 及此前未在 18 题内的 `balatro`、`dead-cells`、`dont-starve-together`、`dota-2`、`hades-2`、`oxygen-not-included`、`palworld`、`sekiro`、`terraria` 等全部 17 款既有达标游戏）均须在前五命中目标正文且含可追溯本游戏图证据，0 跨游戏泄露，且同时核验 HTTP `provider == "graphiti"` 与侧车 `rerank_degraded == false`（及同期 `xiaolanhe` 0 条 `graphiti.rerank.fallback` / `graphiti.search.degraded_pg` 日志）。
     - **《矿井》多引用非首项回填实证**：只读对照 FalkorDB 与 PG 定位至少 1 条 13 条多引用边与至少 1 条 52 条仅旧节点边，直调侧车 `/v1/search` 确认多引用边返回旧 `episode_uuid` 且 `episode_uuids` 含已登记次项，再经 `GET /api/knowledge/search` 确认该边回填本游戏托管 `sourceKey` 且 `referenceId` 切换为已登记次项 UUID（`!= episodes[0]`）、仅旧节点边保持 `sourceKey == ""`，并复核 2 旧节点与 65 条关系零变更。
     - **既有 18 题 `kb_recall`**：18/18 规则通过、0 跨游戏泄露、0 禁词命中。
     - **非阻断观察项**：单列记录 `golden-kb-09` 的实际 `graphSignalCount` 与 `vampire-survivors` 在生产 `qwen3-rerank` 下的名次与得分，不阻断扩容也不写特判。
   - **任一必过项失败即冻结扩容、排查或回退**。

### 第二步（`T5`）：单独确认 `I7` 扩容参数后执行留底备份与单篇试点逐批扩容

**`T5` 独立门控**：仅在 `T4` 全部必过项通过且用户**单独明确确认**以下两项 `I7` 参数后解冻，不与代码审批或 `T4` 打包默示放行：

1. **`160 MiB` 停批监测口径（ECS 实际为 cgroup v1 + 存在约 35–42 MiB Swap 换出，供用户二选一拍板）**：
   - **基线披露**：杭州 2G ECS 运行 **cgroup v1**（`memory.usage_in_bytes` 含可回收页缓存、`memory.max_usage_in_bytes` 历史峰值 `156.63 MiB`；`docker stats` 扣页缓存且不含 swap），线上 20 款基线实测 `docker stats` 为 **`114.4 MiB`**（`RSS 107.26 MiB`），但 `INFO memory used_memory` 已达 **`148.95 MiB`**（距 `160 MiB` 仅余 **`11.05 MiB`**，且已有约 35–42 MiB 换出至 swap，宿主机 swap 已用 `970 / 2,047 MiB`）。单看 `docker stats < 160 MiB` 会漏报 swap 换出，单看含页缓存的 `memory.max_usage_in_bytes >= 190 MiB` 易因 RDB/AOF 文件缓存误停批。
   - **选项 A（严格双门槛，推荐）**：每篇提交前、导入期间每 10 秒及篇末同时检查 `docker stats MemUsage < 160 MiB` **且** `INFO memory used_memory < 160 MiB`（同步记录 `memory.memsw.usage_in_bytes`、`memory.stat` `rss`/`swap`、`memory.failcnt` 增量及自动 `BGSAVE` 的 `rdb_last_cow_size`），任一采样 `>= 160 MiB` 或 `failcnt` 增长即冻结后续批次（最稳妥防 swap 抖动，但因距 `148.95 MiB` 仅余约 `11 MiB`，可能在前数篇即健康止步）。
   - **选项 B（防抖双门槛）**：每篇提交前及篇末稳态必须同时满足 `docker stats < 160 MiB` **且** `used_memory < 160 MiB`；导入期间每 10 秒采样连续 3 次任一指标 `>= 160 MiB`、或 `used_memory_peak >= 175 MiB`、或 `memory.failcnt` 增长即停批（明确告知风险：允许单篇短时 `< 30s` 瞬时冲高至 `160–175 MiB` 与 swap 压力）。
2. **首篇试点选型（建议方案，供用户确认）**：
   - 选用本地归档分支 `docs/knowledge-45-game-rollout`（提交 `488c793`）已通过离线 `verify.py` 校验的 25 篇单章中文增量包 `xlh-wiki-25.zh-CN.json` 首篇 **`dyson-sphere-program`（《戴森球计划》，1 章、374 字符）** 启动单篇试点（或由用户改选包内其他游戏）。

### 留底备份、单篇写入异常闭环与逐批推进

1. **无在途写入窗口盘空间核查与不停服留底备份（`appendonlydir/` 为权威源，禁手工 `BGSAVE`）**：
   - 只读核查根分区可用空间 `>= 2 GiB`，确认无在途导入/管理写入且 PG 无 `PENDING`/`PROCESSING` 文档；核验 FalkorDB `INFO persistence`：`aof_enabled=1`、`aof_last_write_status=ok`、`aof_last_bgrewrite_status=ok`、`rdb_last_bgsave_status=ok`、`rdb_bgsave_in_progress=0`、`aof_rewrite_in_progress=0`、`aof_pending_fsync=0`。
   - **严禁手工执行 `BGSAVE` 或 `BGREWRITEAOF`**。在 `--appendonly yes` 配置下，明确以 `appendonlydir/`（manifest + base + incr）作为权威恢复源：若 `rdb_changes_since_last_save > 0`（例如侧车重启触发索引检查导致），须排查写入来源或等待自动 `--save 900 1` 窗口完成后在静止窗口重采，严禁把滞后的 `dump.rdb` 冒充为与 AOF 等价的独立快照。
   - 定向只读 `pg_dump` 导出 `knowledge_documents`、`knowledge_document_episodes` 及 `knowledge_document_episodes_id_seq`（含单事务恢复顺序脚本），同步只读归档 `appendonlydir/` 与一致的 `dump.rdb`，校验采集前后 PG 与卷文件 SHA-256 完全一致后落盘。
2. **单写入者逐篇推进与异常/质量止损闭环**：
   - 每次启动 `cmd/ingest-knowledge-wiki` 前确认无其他后台导入任务（因启动会无条件执行 `RecoverStaleProcessing`），核对 `XLH_KNOWLEDGE_PROVIDER=graphiti`、目标 PG/侧车地址与 7 项迁移摘要。
   - 逐篇监控上述双门槛内存指标、自动 `--save 300 10` 的 `rdb_last_cow_size` / `rdb_last_bgsave_status` / `aof_last_write_status`、容器重启/OOM 与 PG-图逐章对账。
   - **单篇失败或超时闭环**：发生单篇 `FAILED`、超时（含百炼 429/5xx 或超过 `--doc-timeout`）时立即冻结后续批次，**严禁直接重跑 CLI**（防止 `RecoverStaleProcessing` 制造新孤立旧节点）；必须先确认侧车无在途写入、只读核对 PG 文档/章节状态与 FalkorDB 目标分图节点/边终态，确认零残留后再决定重试或止损。
   - **语义质量或单篇检索不合格止损**：单篇试点及后续每篇落库后核验 `RELATES_TO >= 1`、语义抽检无方向反转/乱码且对应 `checks-45.json` 探针前五双通道通过；若技术落库但质量或检索不通过，立即冻结后续批次并通过既有受控删除接口 `DELETE /api/admin/knowledge/documents/:documentId` 清理该篇并复核 PG 与 FalkorDB 该分图归零，避免错误事实滞留线上。
   - 严格区分**健康容量停批**（触发已确认 `160 MiB` 容量预警且全程零重启/零 OOM/零对账差，受控止步计为 `PASS`）与**故障阻断**（备份不符、重启/OOM、对账差、跨游戏泄露或未恢复失败，计为 `BLOCK / FAIL` 转排查或恢复）。

### 可执行回退路径

- **代码与侧车回退**：按合入前记录的旧 `xiaolanhe` ACR `RepoDigest` 重新拉起 `xiaolanhe`，并按基线 `1f6f823` 的 `deploy/graphiti/engine.py`（或本地备份镜像标签 `xiaolanhe-graphiti:pre-20261228`）重建 `graphiti` 容器，全程不触碰 PG 与 FalkorDB 数据卷。
- **同版知识数据恢复（绝不覆盖共享业务表）**：停止知识写入并保留故障现场，先在隔离库演练验证；PG 恢复必须在单事务内仅按外键依赖顺序清空 `knowledge_document_episodes` -> `knowledge_documents`，再按 `knowledge_documents` -> `knowledge_document_episodes` -> `setval('knowledge_document_episodes_id_seq', ...)` 顺序回放（严禁触碰账号、订单、社区等共享表）；FalkorDB 恢复必须先停 `graphiti` 再停 `falkordb`，清空数据卷并整体原子替换同窗备份的 `appendonlydir/`（及一致的 `dump.rdb`），随后按 `falkordb` -> `graphiti` 顺序启服对账。
- **LightRAG 应急冷切（保留不动）**：继续完整保留 LightRAG 镜像、默认 Compose 定义、卷与 PG `lightrag` 库（仅覆盖原 8 款 28 篇 127 分块），仅在 Graphiti 不可恢复且获用户明确批准时冷切。
