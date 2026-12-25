# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|1|已归档并锁定 `docs/reference/lightrag-eval-baseline.md` 与 `specs/20261225-graphiti-falkordb-knowledge/evidence/lightrag-eval-baseline.md`（14,364 B，涵盖 39 轮历史批次与 `bilingual-v2` 44 题逐题指标），`diff -u` 退出码 0|
|E2|T2|DONE|5|新增 `migrations/postgres/007_knowledge_graphiti_store.sql`（无 `.down.sql`）与 `schema_test.go` 校验；新增 `internal/knowledge/usecase/truth_store.go`、`internal/knowledge/repository/postgres/{store,store_test}.go` 并在 `internal/storage/storage.go` 暴露 `KnowledgeTruth`；新增 `internal/knowledge/repository/graphiti/{chunker,chunker_test}.go`（Go 唯一切片与 2-gram/3-gram/ASCII 词元提取）|
|E3|T3|DONE|9|新增 `deploy/graphiti/{requirements.txt,Dockerfile.ecs,config.py,auth.py,schema.py,adapters.py,engine.py,app.py}` 与离线单测 `deploy/graphiti/tests/test_graphiti_sidecar.py`（`graphiti-core==1.0.1` + `falkordb==1.8.2`、Bearer 鉴权、`enable_thinking=False`、`json_schema` 2 次重试与耗尽报错、DashScope 批≤10、`qwen3-rerank` fail-open RRF、双时态边与过期 PG 章节过滤、Cypher 图谱查询）|
|E4|T4|DONE|7|新增 `internal/knowledge/repository/graphiti/{client,client_test}.go`（单次 RTT 双通道召回、受管 `SourceKey` 回填、大写状态、在途重提与在途删除 409、崩溃恢复 `RecoverStaleProcessing`、优雅关闭 `Shutdown`）；扩展 `entity/knowledge.go`、`usecase/service.go`（可选 `ScopedGraphProvider`，不改 `repository/lightrag`）、`entry/http.go`、`entry/graph_test.go` 与 `assistant/repository/lightrag/search.go`（`[historical ...]` 渲染）|
|E5|T5|DONE|8|扩展 `internal/config/config.go`（`XLH_KNOWLEDGE_PROVIDER=lightrag｜graphiti` 条件校验）与 `knowledge_provider_test.go`；新增 `internal/knowledge/providerfactory/{factory,factory_test}.go`；接入 `cmd/xiaolanhe`、`cmd/eval-live`、`cmd/ingest-knowledge-wiki`（含 `storage.Open` + 迁移 + drain）与 `cmd/ingest-steam`，保留全部 LightRAG 代码零改动|
|E6|T6|DONE|5|更新 `deploy/docker-compose.ecs-2g.yml`（移除 `xiaolanhe.depends_on.lightrag`，在 `profiles: ["graphiti"]` 下新增固定版本 `falkordb` 200m `REDIS_ARGS` RDB+AOF 与 `graphiti` 256m 及非阻断变量）、`deploy/ecs-2g.env.example`、`deploy/release_workflow_test.go`、`deploy/observability_config_test.go` 与 `Makefile`（`graphiti-static` 纳入 `pr-check`/`verify`/`ci`）|
|E7|T7|TODO|0|待 PR 合并并获人工部署批准后在杭州 2G ECS 执行 `ROLLOUT`（错峰冷切、真库 PG17 `007` 迁移验证与 28 篇全量入库）|
|E8|T8|TODO|0|待 `T7` 完成后在杭州 2G ECS 执行 `ROLLOUT`（`V17` 无条件回退资产校验、离线 70 题 + 44 题 `eval-live` + 真实双时态补丁验收与默认切流）|
|E9|T9|TODO|0|待 `ROLLOUT` 达标稳定观测期满后另开独立清理 PR 执行 `FOLLOW_UP` 移除 LightRAG/AGE|
|E10|V1|PASS|1|`diff -u docs/reference/lightrag-eval-baseline.md specs/20261225-graphiti-falkordb-knowledge/evidence/lightrag-eval-baseline.md` 退出码 0；核验 39 轮与 44 题明细、`cap-kb-01` FAIL、`cap-kb-04` PASS/Judge 3.33 与 `golden-e2e-07` deadline 完整一致|
|E11|V2|PASS|5|`make postgres-static` 全过（4 包含 `./migrations/postgres` 1/1，验证无 `.down.sql` 且 `007_knowledge_graphiti_store.sql` 排序正确）；`./internal/knowledge/repository/postgres` 2/2 与 `chunker_test.go` 2/2 覆盖唯一切片、大写状态过滤与续传/恢复语义|
|E12|V3|PASS|2|`./internal/knowledge/repository/graphiti` `TestExtractSearchTokensAndHistoricalQuery` 与 `./internal/knowledge/repository/postgres` `TestBuildExactSearchQuery` 均 PASS，覆盖 2 字中文词（`中毒`/`劈棍`/`骨钉`）、长词、英文词 `Sandevistan` 与跨游戏隔离 SQL 过滤|
|E13|V4|PASS|1|`python3 -B -m unittest discover -s deploy/graphiti/tests -v`：`test_v4_group_id_and_bitemporal_dual_channel_filtering` PASS（0 skipped），验证物理分图归一化、批量≤3/补丁单条分流、普通查询同步过滤失效边与过期 `ep_old` PG 章节及历史查询放开打标|
|E14|V5|PASS|1|`deploy/graphiti/tests`：`test_v5_auth_llm_retry_and_embedder_batching` PASS（0 skipped），验证空 Key fail-fast、401 鉴权、`enable_thinking=False` + `json_schema`、首轮 Schema 回吐重试成功与连续 3 次耗尽报错、25 条 Embedding 拆分为 10+10+5（`dimensions=1024`）|
|E15|V6|PASS|1|`deploy/graphiti/tests`：`test_v6_rerank_fail_open_and_health_fail_closed` PASS（0 skipped），验证 `qwen3-rerank` 500 fail-open 回落 RRF（`rerank_degraded=true`）及 FalkorDB 断连 `/health` 返回 503|
|E16|V7|PASS|1|`deploy/graphiti/tests`：`test_v7_graph_labels_and_snapshot_scoping` PASS（0 skipped），验证单图/跨图标签与快照查询（排除 `default_db`）、`max_nodes` 截断与默认过滤失效边|
|E17|V8|PASS|4|`go test -race -count=1 ./internal/knowledge/repository/graphiti` 6/6 PASS（零竞态），覆盖物理分图路由、单次 RTT 双通道与过期 PG 章节过滤、受管 `SourceKey` 回填防截断、Sidecar 503 降级而 `Health()` 报错，以及 `repository/graphiti -> knowledge.Service -> SearchAdapter` 端到端联调（普通 `Source=="lightrag"` + 历史 `[historical ...]`）|
|E18|V9|PASS|2|`go test -race -count=1 ./internal/knowledge/repository/graphiti` 覆盖 `Create`（含在途 `PENDING`/`PROCESSING` 重提返回既有 `TrackID` + `Replayed=true`）→ `Track` → `List` 大写筛选 → `Delete`（在途 409 `ErrConflict`、404 幂等、500 中止保留 PG 记录）、`RecoverStaleProcessing` 与 `Shutdown(ctx)` 优雅 drain，零竞态|
|E19|V10|PASS|14|`go test -race -count=1 ./internal/knowledge/entry` 14/14 PASS 且 `./internal/knowledge/usecase` 6/6 PASS，覆盖 8 个既有端点、`ScopedGraphProvider` 单图标签回退、`gameCode`/`includeHistorical` 校验（非法 400、越权 401/403、在途删除 409），且 `git diff origin/master -- internal/knowledge/repository/lightrag` 为空|
|E20|V11|PASS|9|`go test -race -count=1 ./internal/config ./internal/knowledge/providerfactory`：`./internal/config` 8/8 PASS、`./internal/knowledge/providerfactory` 1/1 PASS，覆盖 `lightrag`/`graphiti`/默认/非法值与缺失 URL/短密钥 fail-fast，且 `./internal/knowledge/repository/lightrag` 零改动通过|
|E21|V12|PASS|70|`make eval`（`cmd/eval-assistant`）70/70 全过（7 大类各 10/10，含只读护栏、Citation 与 L3 记忆）；`go test -race -count=1 ./internal/knowledge/... ./internal/assistant/... ./internal/admineval/...` 全部 23 个测试包零竞态通过|
|E22|V13|PASS|30|`go test -count=1 ./deploy/...` 30/30 PASS，覆盖 `TestECSComposeLoopbackBindingAndBudget`、无 `XLH_GRAPHITI_API_KEY` 默认 Compose 兼容、固定版本 `falkordb`（`v4.24.1`、`200m`、`REDIS_ARGS` RDB+AOF）、`graphiti`（`256m`）与 `lightrag` 完整保留|
|E23|V14|PASS|196|`make pr-check BASE_REF=origin/master` 退出码 0（`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test` 32/32、`graphiti-static` 4/4（0 skipped）、Go 全仓 `go test -count=1 ./...`、前端 `vitest` 17 文件 160/160）与全量 `-race` 全部通过|
|E24|V15|TODO|0|归属 `ROLLOUT`：待 PR 合并并批准后在杭州 2G ECS 执行真库 PG17 `007` 幂等迁移、2 字中文 GIN/级联删除与 28 篇攻略全量导入实测|
|E25|V16|TODO|0|归属 `ROLLOUT`：待 `V15` 完成后在杭州 2G ECS 执行离线 70 题、完整 44 题 `cmd/eval-live` 与真实双时态补丁验收并同口径对照 `lightrag-eval-baseline.md`|
|E26|V17|TODO|0|归属 `ROLLOUT`：待切流前在杭州 2G ECS 无条件核验 LightRAG PG 数据、卷与 Compose 回退资产完好（若不达标则执行回退计时验收）|
|E27|V18|TODO|0|归属 `FOLLOW_UP`：待 `ROLLOUT` 稳定后由独立清理 PR 执行|

## 变更与验证

- **基线归档（`T1`）**：完整导出 ECS 生产 PG 历史 39 轮 `eval_run` 与 `bilingual-v2` 44 题逐题数据至 [lightrag-eval-baseline.md](../../docs/reference/lightrag-eval-baseline.md) 并同步至 [evidence/lightrag-eval-baseline.md](evidence/lightrag-eval-baseline.md)，`diff -u` 零差异。
- **PG 真值仓与唯一切片器（`T2`）**：新增单文件前向迁移 `migrations/postgres/007_knowledge_graphiti_store.sql`、`internal/knowledge/usecase/truth_store.go`、`internal/knowledge/repository/postgres`（2-gram/3-gram/ASCII `search_tokens` GIN 检索 + 大写状态契约 + `RecoverStaleProcessing` + `ResolveEpisodeSources`）与 `internal/knowledge/repository/graphiti/chunker.go`，经 `internal/storage.Bundle` 注入。
- **Graphiti 1.0 + FalkorDB Sidecar（`T3`）**：新增 `deploy/graphiti/` FastAPI Sidecar（`graphiti-core==1.0.1`、`falkordb==1.8.2`、Bearer 鉴权、`enable_thinking=False`、`json_schema` 2 次重试与耗尽报错、DashScope 批≤10、`qwen3-rerank` fail-open RRF、双时态边及过期 PG 章节按 `episode_uuid` 过滤、Cypher 图谱查询）及零跳过离线单测（4/4 PASS）。
- **Go 复合适配器与兼容层（`T4`）**：新增 `internal/knowledge/repository/graphiti/client.go`（单次 RTT 双通道检索、受管 `SourceKey` 回填、在途重提与在途删除 409、崩溃恢复与 `Shutdown` drain）；通过可选 `ScopedGraphProvider` 在 `entry/http.go` 暴露 `gameCode`/`includeHistorical`（`internal/knowledge/repository/lightrag/*` 零改动），并在 `internal/assistant/repository/lightrag/search.go` 补齐 `[historical ...]` 渲染。
- **配置开关与全入口接线（`T5`）**：在 `internal/config/config.go` 与 `internal/knowledge/providerfactory` 实现 `XLH_KNOWLEDGE_PROVIDER=lightrag|graphiti` 条件校验与工厂构造，接入 `cmd/xiaolanhe`、`cmd/eval-live`、`cmd/ingest-knowledge-wiki` 与 `cmd/ingest-steam`，过渡期完整保留 LightRAG。
- **2G ECS Compose 与门禁（`T6`）**：更新 `deploy/docker-compose.ecs-2g.yml`（移除 `xiaolanhe.depends_on.lightrag`，在 `profiles: ["graphiti"]` 下加入固定版本 `falkordb` 200m `REDIS_ARGS` RDB+AOF 与 `graphiti` 256m）与 `Makefile`（`graphiti-static` 并入 `pr-check`/`verify`/`ci`）。
- **本地 `PRE_MERGE` 实测汇总**：
  - `make pr-check BASE_REF=origin/master`：全过（`workflow-test` 32/32、`graphiti-static` 4/4 0 skipped、Go 全仓测试、前端 `vitest` 17 文件 160/160）。
  - `make postgres-static`：4/4 包全过（含 `007_knowledge_graphiti_store.sql` 顺序与禁 `.down.sql` 校验）。
  - `make eval`：离线 70/70（100%）全过。
  - `go test -race -count=1 ./internal/knowledge/... ./internal/assistant/... ./internal/admineval/...`：全部 23 个含测包零数据竞争通过。
- **未在本地运行的检查（明确边界）**：`V15`、`V16`、`V17`（杭州 2G ECS 真库 PG17 迁移与 2 字中文 GIN 实测、28 篇全量入库、44 题 `eval-live` 与无条件回退就绪核验）属于 `ROLLOUT` 阶段，将在 PR 合并并获用户部署批准后在 ECS 真实执行；`V18` 属于 `FOLLOW_UP`。

## 发布与风险

- **基线提交**：`746b72bacbe71dbfcfbce39dd618221ffce584c0`
- **保留债务**：过渡期保留 LightRAG 适配器（零改动）、`deploy/lightrag/*`、`cmd/import-knowledge`、`cmd/normalize-knowledge-graph` 及 PG `lightrag` 库与 Apache AGE，待 `V15`/`V16`/`V17` 实测全面达标后由独立清理 PR（`T9`）移除。
- **回退方案**：合并到 `master` 默认仅部署代码且 `XLH_KNOWLEDGE_PROVIDER` 默认维持 `lightrag`（`graphiti` profile 不自动拉起），不影响现网服务；进入 `ROLLOUT` 切换前无条件核验回退资产完好（`V17`），任一线上验收红线未达标时立即切回 `XLH_KNOWLEDGE_PROVIDER=lightrag`、停止 Graphiti/FalkorDB 容器并重启 `deploy-lightrag-1`。
