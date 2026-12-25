# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|核验并锁定 `docs/reference/lightrag-eval-baseline.md` 与 `evidence/lightrag-eval-baseline.md` 一致性及全部 39 轮/44 题基线数据|
|T2|PRE_MERGE|AC5 AC3|V2 V3|新增单文件前向 PG 迁移 `migrations/postgres/007_knowledge_graphiti_store.sql`（无 `.down.sql`），实现 `internal/knowledge/repository/postgres` 真值仓并由 `internal/storage.Bundle` 暴露 `KnowledgeTruthStore` 窄接口；实现 Go 唯一 Markdown 语义切片器与 2-gram/词元数组 GIN 精确词检索及单测|
|T3|PRE_MERGE|AC2 AC3 AC5 AC6|V4 V5 V6 V7|实现 `deploy/graphiti/` FastAPI Sidecar（`graphiti-core 1.0.1` + `FalkorDriver`、游戏领域 Schema、双语抽取指令、`enable_thinking=False`、`json_schema` 含 2 次重试与耗尽报错、`DashScopeEmbedder` 批≤10、`qwen3-rerank` 及 fail-open RRF、`Bearer` 鉴权、物理分图与批量≤3/补丁单条分流、双时态过滤、`remove_episode`、Cypher 图谱查询）及零跳过离线 Python 单元测试|
|T4|PRE_MERGE|AC2 AC3 AC5|V8 V9 V10|实现 `internal/knowledge/repository/graphiti` 复合适配器（单次 RTT 双通道召回、受管 `SourceKey` 回填、异步入库/断点续传/启动恢复 `RecoverStaleProcessing`/优雅关闭 `Shutdown`/级联删除、降级观测），通过可选 `ScopedGraphProvider` 在 `entry/http.go` 暴露向后兼容的 `gameCode`/`includeHistorical`（不改 `repository/lightrag`），并在 `assistant/repository/lightrag/search.go` 补齐 `[historical ...]` 渲染|
|T5|PRE_MERGE|AC4 AC7|V11 V12|在配置层按活跃 provider 条件校验 `XLH_KNOWLEDGE_PROVIDER=lightrag｜graphiti` 与密钥，通过 `internal/knowledge/providerfactory` 接入 `cmd/xiaolanhe`、`cmd/eval-live`、`cmd/ingest-knowledge-wiki`（`graphiti` 模式打开 `internal/storage` + 迁移 + drain）、`cmd/ingest-steam` 及 `ParallelRetrievalConfig` 超时接线，保留全部 LightRAG 代码不删，补齐切换、`-race` 与 `repository/graphiti -> SearchAdapter` 联调测试|
|T6|PRE_MERGE|AC6 AC7|V13 V14|更新 `deploy/docker-compose.ecs-2g.yml`（移除 `xiaolanhe.depends_on.lightrag`、新增 `graphiti` profile 下的固定 tag `falkordb` 200m `REDIS_ARGS` RDB+AOF 与 `graphiti` 256m、非阻断默认环境变量）、`deploy/ecs-2g.env.example`、`deploy/release_workflow_test.go` 与 `Makefile`（将 `deploy/graphiti/tests` 纳入 `pr-check`）；运行全仓 `make pr-check`、`go test -race` 与离线 70 题验证|
|T7|ROLLOUT|AC6 AC8|V15|合并 PR 并在 2G ECS 按错峰冷切流程停 `lightrag`、拉起 `falkordb` + `graphiti`，真库验证 PG17 `007` 迁移幂等与 2 字中文 GIN/级联删除，执行 28 篇攻略全量重建入库，记录总耗时、RSS（含 RDB/AOF CoW）峰值与零 OOM/零重启证据|
|T8|ROLLOUT|AC2 AC3 AC4 AC8|V16 V17|在 2G ECS 无条件核验 LightRAG 回退就绪状态（`V17`），运行离线 70 题、完整 44 题 `cmd/eval-live` 与真实双时态补丁验证（`V16`），逐项达标后切换线上 `XLH_KNOWLEDGE_PROVIDER=graphiti` 并验收 `/healthz` & `/readyz`；若任一红线不达标立即执行回退并记录恢复耗时|
|T9|FOLLOW_UP|AC4|V18|在 `ROLLOUT` 稳定观测期满且用户另行批准后，开独立清理 PR 移除 LightRAG 适配器、`deploy/lightrag/*`、`cmd/import-knowledge`、`cmd/normalize-knowledge-graph` 及 PG `lightrag` 库与 Apache AGE 扩展|

## 执行顺序与依赖

1. `PRE_MERGE` 顺序：`T1` → `T2` 与 `T3` 并行 → `T4`（依赖 `T2`/`T3`）→ `T5`（依赖 `T4`）→ `T6`（依赖 `T2`–`T5`，跑全仓 `pr-check` 与 `-race` 门禁）。
2. `ROLLOUT` 门禁：`T7` 与 `T8` 必须在 PR 合并及人工批准部署后在杭州 2G ECS 执行；`V17` 为无条件回退就绪前置校验，任一 `V15`/`V16` 红线不达标必须执行回退预案切回 `XLH_KNOWLEDGE_PROVIDER=lightrag`。
3. `FOLLOW_UP` 触发条件：仅当 `T7`/`T8` 全部 `PASS` 且线上稳定运行后，由独立新规格与 PR 执行 `T9` 清理，本规格不提前删除任何 LightRAG/AGE 资产。
