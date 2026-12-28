# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|10|修改 `internal/config/{config,config_test,knowledge_provider_test}.go`、`internal/knowledge/providerfactory/{factory,factory_test}.go`、`cmd/ingest-knowledge-wiki/{main,main_test}.go`、`cmd/ingest-steam/{main,main_test}.go`、`deploy/graphiti/{config.py,tests/test_graphiti_sidecar.py}`|
|E2|T2|DONE|6|更新 `deploy/graphiti/Dockerfile.ecs`、`scripts/check-deploy-needed.sh`、`.github/workflows/deploy-ecs.yml`、`deploy/{ci_workflow,observability_config,release_workflow}_test.go`|
|E3|T3|DONE|17|后端透传 `validAt`/`invalidAt`（`entity/knowledge.go`、`graphiti/client.go`、`presenter/http.go`、`entry/graph_test.go`）；前端完成 `api.ts`、`AdminTools.tsx`、`KnowledgeGraphPage.tsx`、`styles.css`、`KnowledgeAdmin.tsx`、`AdminObservabilityPage.tsx`、`AdminEvalPage.tsx` 及 7 个 Vitest 测试文件|
|E4|T4|DONE|6|新增 `TruthStore.CountDocumentsByStatus` 及 PG 实现与真库集成测试（`usecase/truth_store.go`、`repository/postgres/{store,store_test}.go`）；扩展 `platform/metrics/registry.go` 白名单；补齐 `graphiti/{client,client_test}.go` 指标上报与降级错误分类|
|E5|T5|DONE|76|移除 55 个 LightRAG/Milvus/Fence/AGE/旧 CLI 文件，更新 `Dockerfile`、`docker-compose.{ecs-2g,middleware,search}.yml`、`Makefile`、`.hooks/check-architecture.sh`、`scripts/smoke-product.sh`、`knowledge.go`、`.env.example`、`deploy/ecs-2g.env.example`、`ARCHITECTURE.md`、`README.md`、`docs/guidance/{public-deployment,local-verification}.md`、`docs/reference/evaluation-standard.md`|
|E6|T6|DONE|12|核对全部阶段 3 保留符号（`assistant/repository/lightrag`、`Source="lightrag"`、`wiki.LightRAGAdminAPI`、`--wait-lightrag`/`--lightrag-wait-timeout`、`adminobs` JSON key、`xiaolanhe_lightrag_*`、Trace `lightrag.*`、`ChatMessageList.tsx`、`ci-openai-stub.py`、`lightrag-eval-baseline.md` 零改动）并回归通过|
|E7|T7|DONE|6|获人工授权后完成 ECS 在途核查（0 条）、`/opt/xiaolanhe/backups/pre-lightrag-cleanup-20261228/` 三件套热备（保留 `t5-pre-20261228`）、`ecs-2g.env` 与 Compose 备份、第一阶段增量追加 7 个 `XLH_GRAPHITI_*` 键、squash 合并 PR #37（`26321537`）并完成 GitHub Actions Run `52257070723` 自动发布|
|E8|T8|DONE|8|ECS 维护窗口核查全库无 `age` 残留 -> `DROP DATABASE IF EXISTS lightrag WITH (FORCE)` -> 零拉取切本机 `pgvector/pgvector:pg17`（17.12）-> 重建 `falkordb`（`320m`）-> 清理 `deploy-lightrag-1`/`deploy-lightrag:latest`/`deploy-postgres:latest`/`deploy_xlh-lightrag-data`/残留 LightRAG 脚本与 `ecs-2g.env` 15 个 `XLH_LIGHTRAG_*` 旧键|
|E9|V1|PASS|22|`go test -race -count=1 ./internal/config ./internal/knowledge/providerfactory ./cmd/ingest-knowledge-wiki ./cmd/ingest-steam` 13/13 PASS（0 skipped）+ `make graphiti-static` 9/9 OK|
|E10|V2|PASS|18|`go test -v -count=1 ./deploy` 7/7 顶层测试全绿（含 `TestDeployECSInlineScriptBehavior` 12 个 URL 感知子用例、`TestCheckDeployNeededScript` 正反矩阵、`Dockerfile.ecs` LABEL 位置断言与 6 容器 1540m 预算断言）|
|E11|V3|PASS|200|`go test -race -count=1 ./internal/knowledge/...` 33/33 PASS（含 `TestV3GraphEdgeTemporalWireJSON`）+ `make web-test` 17/17 文件 167/167 PASS + `make web-build`（`tsc -b && vite build && check-entry-size.mjs` 304,802/512,000 bytes）|
|E12|V4|PASS|20|`go test -race -v -count=1 ./internal/knowledge/repository/graphiti ./internal/platform/metrics ./internal/adminobs/...` 19/19 PASS（0 skipped）+ 隔离 PG 17 `TestCountDocumentsByStatusIntegration` 1/1 PASS（0 skipped）|
|E13|V5|PASS|14|`make pr-check BASE_REF=origin/master`（72 Go 包、32 workflow、9 graphiti、167 web、hooks/architecture/spec-drift）+ `make ci BASE_REF=origin/master`（72 Go race 包、eval 78/78、postgres-static、web-build）+ `make docker-build`（`xiaolanhe:local`）+ `make middleware-config` + 6 个缺键 compose config 负例 + 2 个 architecture 回流负例 + `bash -n scripts/smoke-product.sh` + 隔离 PG 17+AGE（`14cfe917:deploy/postgres` 真建 `smoke_graph` -> `DROP DATABASE lightrag WITH (FORCE)` -> `pgvector/pgvector:pg17` 无 `age` 重启 0 报错且 `vector`/业务数据完好）|
|E14|V6|PASS|168|`make eval` 78/78（fixture 8/8 + replay 70/70）+ `go test -race -count=1 ./internal/assistant/... ./internal/admineval/... ./internal/adminobs/... ./internal/knowledge/wiki/... ./cmd/ingest-steam` 88 项竞态通过 + 隔离 PG 17 实跑 `admineval/repository/postgres` 2 项集成测试（3/3，0 skipped）+ `git diff 14cfe917... -- docs/reference/lightrag-eval-baseline.md` 为空|
|E15|V7|PASS|8|热备三件套 `pg_restore -l`/`BGSAVE`（LASTSAVE `1798429968->1798446523`）/`tar -tzf` 与 `sha256sum -c` 全过；GitHub Actions Run `52257070723` 3/3 Job 绿灯（5m32s）；ECS `deploy-graphiti-1` 标签 `xlh.graphiti.source_sha256=e80221d2...` 精确匹配、清理 `deploy/._graphiti`、`9622/health`、`8088/healthz` 与 `8088/readyz` 全 200|
|E16|V8|PASS|12|零百炼费用只读验收全过：`lightrag` 库数 `0`、`shared_preload_libraries=""`、`pg_trgm,plpgsql,vector` 完好；26 款/74 篇/461 章 `docs_md5=5753b19ccaa6cabf7ee766eaa1da7801` 与 `episodes_md5=2b1e7d4299244d915a3a46fa3ed86990` 及 FalkorDB 28 图/5,062 节点/12,772 边前后逐字节一致；`falkordb` `mem_limit=335544320`（`113MiB/320MiB`）`restarts=0`；`ecs-2g.env` 剩余 `XLH_LIGHTRAG_*=0` 且 `compose config --quiet` 通过；`/healthz`/`/readyz`/公网 `bluebox.redverse.top` 全 200；`/api/games?limit=50` 返回 45 款；侧车 `/v1/graph/labels?game_code=elden-ring`（190）与 `/v1/graph/snapshot?include_historical=true`（20 节点 33 边 5 类实体 22 条 `valid_at`）正常；`kirastream-*` 与 `redverse-gateway` `restarts=0`；Swap 降 374 MiB（1080->706 MiB）、磁盘释放 1.2 GB（27G->28G 可用）|

## 变更与验证

### 1. 本地单元、静态与集成验证汇总（`PRE_MERGE` 全部 PASS）
- **配置、工厂、CLI 与侧车（`V1`）**：Go 13/13 PASS（0 skipped），Python `make graphiti-static` 9/9 OK。
- **CI/CD 侧车同步与自动回滚契约（`V2`）**：`go test -v -count=1 ./deploy` 7/7 顶层测试（含 12 个 URL 感知子用例）全绿。
- **前端全量分游戏与历史关系图谱（`V3`）**：Go `./internal/knowledge/...` 33/33 PASS；Vitest 17/17 文件 167/167 PASS；`make web-build` 0 错误（`304,802 / 512,000 bytes`）。
- **Graphiti 指标闭环与真实 PG 17 集成（`V4`）**：Go 竞态单测 19/19 PASS + 隔离 PG 17 `TestCountDocumentsByStatusIntegration` 1/1 PASS（0 skipped）。
- **仓库清理、全仓门禁、镜像构建与隔离 PG 17+AGE 切库演练（`V5`）**：`make pr-check BASE_REF=origin/master`（72 Go 包、32 workflow、9 graphiti、167 web）、`make ci BASE_REF=origin/master`（72 Go `-race` 包、78/78 `eval`、`postgres-static`、`web-build`）、`make docker-build`（`xiaolanhe:local`）、6 个缺键 compose config 负例、2 个 architecture 回流负例及隔离 PG 17+AGE 真实建图删库换镜像演练全部 PASS。
- **阶段 3 兼容守护（`V6`）**：`make eval` 78/78 PASS；88 项无外部依赖竞态测试 + 隔离 PG 17 上 `admineval/repository/postgres` 3/3（0 skipped）全绿；`docs/reference/lightrag-eval-baseline.md` 零改动。

### 2. 生产 ECS 发布、维护窗口切库与零百炼费用只读验收（`ROLLOUT` `T7`/`T8`/`V7`/`V8`）
- **PR 合并与 CI 自动发布（`T7` / `V7`）**：
  - PR #37（https://github.com/red060324/XiaoLanHe/pull/37 ）PR 检查 `Repository checks` 绿灯（1m51s），经人工批准后 squash 合并至 `master`（`26321537e7670769234e90ee4a29d071a2b5d11f`）。
  - GitHub Actions Run `52257070723` 一次绿灯通过（`Repository checks` 1m35s -> `Build Docker Image & Push to Aliyun ACR` 2m24s -> `Pull from VPC ACR & Restart on ECS` 1m13s），ECS 侧车 `xlh-graphiti:local` 自动构建并校验标签 `xlh.graphiti.source_sha256=e80221d2912e4df47c7c5d6283b3797d2ca2fa6a9b025ec97426024fbc24aadb`、`127.0.0.1:9622/health`、`127.0.0.1:8088/healthz` 与 `127.0.0.1:8088/readyz` 全 200，且自动清除了残留 `/opt/xiaolanhe/deploy/._graphiti`。
- **26 款热备清单（`/opt/xiaolanhe/backups/pre-lightrag-cleanup-20261228/`，既有 `t5-pre-20261228` 原样保留）**：
  - `xiaolanhe.dump`（2.2M）：`sha256:39196d1d72cd15338289747b926e18d07633e3a203c7dec3138f1404c2f7ac4e`（`pg_restore -l` 确认含 `knowledge_documents` 与 `knowledge_document_episodes`）
  - `lightrag.dump`（16M）：`sha256:625671b291b73efda5c484c1ed0d96ae98fb73966cabb7ce97092163a8011111`（124 TOC 项）
  - `falkordb-data.tar.gz`（70M）：`sha256:f1add350f888b74c17ce25234bcdaa3488d69a1b6adcde98abe482e655c0aec6`（`BGSAVE` LASTSAVE `1798429968 -> 1798446523`，`tar -tzf` 含 `dump.rdb` 与 `appendonlydir/`）
  - 配置回退锚点：`deploy/ecs-2g.env.bak.20261228-pre-migration`（`0600`）、`deploy/docker-compose.ecs-2g.yml.bak.20261228-pre-migration`、`xlh-graphiti:rollback` 与 `xiaolanhe-graphiti:pre-20261228`。
- **维护窗口切库、资源收敛与清理（`T8` / `V8`）**：
  - 全库 `pg_extension`（`xiaolanhe`、`postgres`、`template1`）、`pg_db_role_setting`（0）与 `postgresql.auto.conf`（空）均无 `age` 残留；执行 `DROP DATABASE IF EXISTS lightrag WITH (FORCE)` 后零拉取切换本机缓存的 `pgvector/pgvector:pg17`（`sha256:25a59eecd5c6c754984ff5d2517a951d08a6d26911992e8a0579ac276a42b18d`，PostgreSQL 17.12），`shared_preload_libraries=""`，日志零错误。
  - `deploy-falkordb-1` 切换至 `mem_limit=320m`（`335544320` 字节），现网内存 `113 MiB / 320 MiB (35.30%)`，`restarts=0`。
  - 数据摘要前后逐字节一致：PG `games=26`、`docs=74`（`PROCESSED=74`）、`episodes=461`、`docs_md5=5753b19ccaa6cabf7ee766eaa1da7801`、`episodes_md5=2b1e7d4299244d915a3a46fa3ed86990`；FalkorDB `28` 图、`5,062` 节点、`12,772` 边完全一致。
  - 已彻底移除 `deploy-lightrag-1`、`deploy-lightrag:latest`、`deploy-postgres:latest`、`deploy_xlh-lightrag-data`、残留 `deploy/lightrag`/`deploy/postgres`/旧脚本及 `ecs-2g.env` 中 15 个 `XLH_LIGHTRAG_*` 旧键（剩余 `0` 个），清理后 `docker compose ... config --quiet` 通过。
  - 宿主机与邻居服务健康：Swap 使用量由 `1,080 MiB` 降至 `706 MiB`（释放 `374 MiB`），根分区磁盘由 `11G` 降至 `9.8G`（`28G` 可用，释放 `1.2 GB`）；`kirastream-api`、`kirastream-postgres`、`kirastream-redis`、`redverse-gateway` 全部 `restarts=0` 且 `https://bluebox.redverse.top/{healthz,readyz}` 均返回 200。

### 3. 实施与发布中的失败与重试记录（诚实披露）
1. `internal/knowledge/repository/postgres/store_test.go` 首次编译报 `undefined: postgresmigrations.FS` -> 改为 `postgresmigrations.Files` 通过。
2. `internal/knowledge/repository/graphiti/client_test.go` 首次 `make fmt-check` 需格式化 -> `gofmt -w` 后通过。
3. 隔离 PG 17+AGE 演练首次裸 `psql < 00*.sql` 因 `SET LOCAL`/`LOCK TABLE` 缺事务块失败 -> 改用 `TestPostgresMigrationIntegration` 执行 `001`–`007` 通过。
4. 首次 `make docker-build` 拉取 `node:22-alpine` 遇 CDN 瞬时 EOF -> 重试通过。
5. ECS 备份脚本首跑时误引用 `knowledge_document_episodes.content_sha256` -> 修正为 `md5(COALESCE(content,''))` 后通过；ECS 只读校验脚本首次遇 Python 3.6 f-string 与侧车路径 `/v1/graph/snapshot` 差异 -> 修正后全绿。

### 4. 未执行与诚实边界说明
- **零百炼费用约束（`U4`）**：全过程严格未调用 `/api/knowledge/search`、`/api/chat/*` 或付费 44 题 `eval-live`，百炼新增费用为 `0`。
- **管理员认证 HTTP 端点边界**：为遵循不伪造/绕过认证状态的安全原则，未在生产 PG 伪造 `user_session` 登录态；已直接验证 `/api/admin/observability/overview` 与 `/api/knowledge/graph` 未登录返回 `401` fail-closed、`GET /readyz` 返回 `200`（触发进程内 `graphiti.Client.Health` + `CountDocumentsByStatus` + 指标刷新），并通过带合法 `XLH_GRAPHITI_API_KEY` 的 Graphiti 侧车只读接口验证 `/v1/graph/labels?game_code=elden-ring`（190 个标签）与 `/v1/graph/snapshot?include_historical=true`（20 节点、33 边、5 类实体、22 条 `valid_at`）；生产浏览器端 `/admin/observability` 与 `/admin/graph` 页面可由管理员本人登录后直接复核。
- **外部中间件集成测试**：未运行依赖外部实时 Redis/RocketMQ 集群的 `make integration-live`（`redis-live`/`rocketmq-live`）；PostgreSQL 集成测试已于隔离 PG 17 上 0 跳过实跑通过。
- **前端 jsdom 环境边界**：Vitest 运行于 jsdom，未执行无头浏览器真机点测；窄屏防溢出与 Sigma 双边渲染由静态 CSS + 导出纯函数单测 + Vitest 模拟渲染覆盖。

## 发布与风险

- 当前状态：阶段 1 + 阶段 2 全部 `PRE_MERGE`（`T1`–`T6`/`V1`–`V6`）与 `ROLLOUT`（`T7`–`T8`/`V7`–`V8`）已完成，规格状态更新为 `COMPLETE` 并生成 `.spec-receipt.json`。
- 回退锚点保留：`/opt/xiaolanhe/backups/pre-lightrag-cleanup-20261228/`、`/opt/xiaolanhe/backups/t5-pre-20261228/`、`deploy/ecs-2g.env.bak.20261228-pre-migration`、`deploy/docker-compose.ecs-2g.yml.bak.20261228-pre-migration`、`xlh-graphiti:rollback` 与 `xiaolanhe-graphiti:pre-20261228` 均原样保留在 ECS 上。
- 后续待规划独立规格（`I10`，不属于本规格交付）：26 -> 45 款知识库增量扩容，以及阶段 3 跨模块内部符号 `lightrag` -> `knowledge` 全面重命名。
