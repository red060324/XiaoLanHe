# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|10|修改 `internal/config/{config,config_test,knowledge_provider_test}.go`、`internal/knowledge/providerfactory/{factory,factory_test}.go`、`cmd/ingest-knowledge-wiki/{main,main_test}.go`、`cmd/ingest-steam/{main,main_test}.go`、`deploy/graphiti/{config.py,tests/test_graphiti_sidecar.py}`|
|E2|T2|DONE|6|更新 `deploy/graphiti/Dockerfile.ecs`、`scripts/check-deploy-needed.sh`、`.github/workflows/deploy-ecs.yml`、`deploy/{ci_workflow,observability_config,release_workflow}_test.go`|
|E3|T3|DONE|17|后端透传 `validAt`/`invalidAt`（`entity/knowledge.go`、`graphiti/client.go`、`presenter/http.go`、`entry/graph_test.go`）；前端完成 `api.ts`、`AdminTools.tsx`、`KnowledgeGraphPage.tsx`、`styles.css`、`KnowledgeAdmin.tsx`、`AdminObservabilityPage.tsx`、`AdminEvalPage.tsx` 及 7 个 Vitest 测试文件|
|E4|T4|DONE|6|新增 `TruthStore.CountDocumentsByStatus` 及 PG 实现与真库集成测试（`usecase/truth_store.go`、`repository/postgres/{store,store_test}.go`）；扩展 `platform/metrics/registry.go` 白名单；补齐 `graphiti/{client,client_test}.go` 指标上报与降级错误分类|
|E5|T5|DONE|76|移除 55 个 LightRAG/Milvus/Fence/AGE/旧 CLI 文件，更新 `Dockerfile`、`docker-compose.{ecs-2g,middleware,search}.yml`、`Makefile`、`.hooks/check-architecture.sh`、`scripts/smoke-product.sh`、`knowledge.go`、`.env.example`、`deploy/ecs-2g.env.example`、`ARCHITECTURE.md`、`README.md`、`docs/guidance/{public-deployment,local-verification}.md`、`docs/reference/evaluation-standard.md`|
|E6|T6|DONE|12|核对全部阶段 3 保留符号（`assistant/repository/lightrag`、`Source="lightrag"`、`wiki.LightRAGAdminAPI`、`--wait-lightrag`/`--lightrag-wait-timeout`、`adminobs` JSON key、`xiaolanhe_lightrag_*`、Trace `lightrag.*`、`ChatMessageList.tsx`、`ci-openai-stub.py`、`lightrag-eval-baseline.md` 零改动）并回归通过|
|E7|T7|TODO|0|待 PR 审核并获人工明确合并/发布授权后于杭州 ECS 执行|
|E8|T8|TODO|0|待 `T7` 26 款可读热备与 CI 自动发布通过后于维护窗口执行|
|E9|V1|PASS|22|`go test -race -count=1 ./internal/config ./internal/knowledge/providerfactory ./cmd/ingest-knowledge-wiki ./cmd/ingest-steam` 13/13 PASS（0 skipped）+ `make graphiti-static` 9/9 OK|
|E10|V2|PASS|18|`go test -v -count=1 ./deploy` 7/7 顶层测试全绿（含 `TestDeployECSInlineScriptBehavior` 12 个 URL 感知子用例、`TestCheckDeployNeededScript` 正反矩阵、`Dockerfile.ecs` LABEL 位置断言与 6 容器 1540m 预算断言）|
|E11|V3|PASS|200|`go test -race -count=1 ./internal/knowledge/...` 33/33 PASS（含 `TestV3GraphEdgeTemporalWireJSON`）+ `make web-test` 17/17 文件 167/167 PASS + `make web-build`（`tsc -b && vite build && check-entry-size.mjs` 304,802/512,000 bytes）|
|E12|V4|PASS|20|`go test -race -v -count=1 ./internal/knowledge/repository/graphiti ./internal/platform/metrics ./internal/adminobs/...` 19/19 PASS（0 skipped）+ 隔离 PG 17 `TestCountDocumentsByStatusIntegration` 1/1 PASS（0 skipped）|
|E13|V5|PASS|14|`make pr-check BASE_REF=origin/master`（72 Go 包、32 workflow、9 graphiti、167 web、hooks/architecture/spec-drift）+ `make ci BASE_REF=origin/master`（72 Go race 包、eval 78/78、postgres-static、web-build）+ `make docker-build`（`xiaolanhe:local`）+ `make middleware-config` + 6 个缺键 compose config 负例 + 2 个 architecture 回流负例 + `bash -n scripts/smoke-product.sh` + 隔离 PG 17+AGE（`14cfe917:deploy/postgres` 真建 `smoke_graph` -> `DROP DATABASE lightrag WITH (FORCE)` -> `pgvector/pgvector:pg17` 无 `age` 重启 0 报错且 `vector`/业务数据完好）|
|E14|V6|PASS|168|`make eval` 78/78（fixture 8/8 + replay 70/70）+ `go test -race -count=1 ./internal/assistant/... ./internal/admineval/... ./internal/adminobs/... ./internal/knowledge/wiki/... ./cmd/ingest-steam` 88 项竞态通过 + 隔离 PG 17 实跑 `admineval/repository/postgres` 2 项集成测试（3/3，0 skipped）+ `git diff 14cfe917... -- docs/reference/lightrag-eval-baseline.md` 为空|
|E15|V7|TODO|0|待人工合并/发布授权后执行 ECS 26 款可读热备与 CI 自动发布验证|
|E16|V8|TODO|0|待维护窗口完成删库切镜像与零百炼费用只读验收后回填|

## 变更与验证

### 1. 本地单元、静态与集成验证汇总（`PRE_MERGE` 全部 PASS）
- **配置、工厂、CLI 与侧车（`V1`）**：
  - 命令：`go test -race -count=1 ./internal/config ./internal/knowledge/providerfactory ./cmd/ingest-knowledge-wiki ./cmd/ingest-steam` 与 `make graphiti-static`
  - 结果：Go 13/13 PASS（0 skipped），Python 9/9 OK；已验证零 `XLH_LIGHTRAG_*` 加载、`XLH_ENV=prod` 缺省 `https://127.0.0.1:9622` 与明文 HTTP 拒绝、`Timeout`/`QueryTimeout` 超 `OverallTimeout` 拒绝、显式 `lightrag`/未知值拒绝，以及侧车空 LLM URL/Key 与仅旧变量回退 fail-fast。
- **CI/CD 侧车同步与自动回滚契约（`V2`）**：
  - 命令：`go test -v -count=1 ./deploy`
  - 结果：7 项顶层测试（含 `TestDeployECSInlineScriptBehavior` 12 项 URL 感知子用例）全绿，覆盖 `check-deploy-needed.sh` 正反路径（含排除 `tests/`/`README.md`/`._engine.py`）、`Dockerfile.ecs` `LABEL` 位于 `COPY` 之后、标签一致跳过构建、停用容器无重建恢复、标签变更构建前打 `xlh-graphiti:rollback`、`9622/health` 失败与标签错配自动回滚并阻断 `xiaolanhe`、坏 Compose 零污染现网、清理 `._graphiti`、`/healthz`+`/readyz` 双探针与 `ecs-2g.env` `0400` 字节不变。
- **前端全量分游戏与历史关系图谱（`V3`）**：
  - 命令：`go test -race -count=1 ./internal/knowledge/...`、`make web-test`、`make web-build`
  - 结果：Go 33/33 PASS（含 `TestV3GraphEdgeTemporalWireJSON` 线级 `validAt`/`invalidAt` 及有效边 `omit invalidAt`）；Vitest 17/17 文件 167/167 PASS（含 `listAllGames` 25 款分页与游标死循环保护、`/admin/graph?game=<slug>` 深链与非法 slug 降级、`buildGraphologyGraph` 同节点对有效边优先、`resolveEdgeReducerAttrs` 保留历史琥珀色、Inspector 历史失效徽标与时间、7+1 类实体图例、空态无字面量 `「*」`、失败保留条件与重试、4 个管理页零 LightRAG 过时文案）；`make web-build` 0 错误（主入口 `304,802 / 512,000 bytes`）。
- **Graphiti 指标闭环与真实 PG 17 集成（`V4`）**：
  - 命令：`go test -race -v -count=1 ./internal/knowledge/repository/graphiti ./internal/platform/metrics ./internal/adminobs/...` 与隔离 PG 17 上 `XLH_POSTGRES_TEST_DSN=... go test -v -count=1 ./internal/knowledge/repository/postgres -run '^TestCountDocumentsByStatusIntegration$'`
  - 结果：单测 19/19 PASS（验证 `Health` 正常->失败双指标归零、`CountDocumentsByStatus` 报错韧性、`Search` 降级 PG 真实计入错误数非 `ok`、`graph_labels`/`graph_snapshot` 白名单与 `CANARY_SECRET_QUERY` 零泄漏）；真实 PG 17 集成测试 1/1 PASS（0 skipped，空表 + 26 条 4 状态全量聚合）。
- **仓库清理、全仓门禁、镜像构建与隔离 PG 17+AGE 切库演练（`V5`）**：
  - 隔离 PG 17+AGE 演练：在独立 Colima 实例（`xlh-pg-drill`，演练后已删除且未改默认 Docker context）从基线提交 `14cfe917:deploy/postgres` 源码构建 PG 17+AGE 镜像，于 `lightrag` 库执行 `CREATE EXTENSION age; SELECT create_graph('smoke_graph')` 并写入图顶点，于 `xiaolanhe` 库通过 `TestPostgresMigrationIntegration` 跑通 `001`–`007` 迁移并写入 `vector(3)` 与 `knowledge_documents` 数据；核查 `shared_preload_libraries=age`、`pg_db_role_setting=0` 后执行 `DROP DATABASE IF EXISTS lightrag WITH (FORCE)` 并切换至官方 `pgvector/pgvector:pg17`（无 `age` 参数）重启，日志零 `FATAL`/缺 `age` 报错、`shared_preload_libraries=""`、`lightrag` 库数 `0`、`pg_trgm`/`plpgsql`/`vector` 及业务/向量数据 100% 完好。
  - 负例校验：`make middleware-config` 校验 `pgvector/pgvector:pg17`；`deploy/docker-compose.ecs-2g.yml` 逐一缺失 6 个必填 `XLH_GRAPHITI_*` 均非零拒绝、全量提供时通过；`.hooks/check-architecture.sh` 分别拒绝 `internal/knowledge/repository/lightrag` 与 `internal/knowledge/importer` 回流；`bash -n scripts/smoke-product.sh` 通过。
  - 全仓门禁与构建：`make pr-check BASE_REF=origin/master`（72 Go 包、32 workflow、9 graphiti、167 web、hooks/architecture/spec-drift）、`make ci BASE_REF=origin/master`（含 72 Go `-race` 包、78/78 `eval`、`postgres-static`、`web-build`）与 `make docker-build`（`xiaolanhe:local`）均退出码 0。
- **阶段 3 兼容守护（`V6`）**：
  - `make eval` 78/78 PASS；`assistant`/`admineval`/`adminobs`/`wiki`/`ingest-steam` 88 项无外部依赖竞态测试 + 隔离 PG 17 上 `admineval/repository/postgres` 2 项集成测试（3/3，0 skipped）全绿；`docs/reference/lightrag-eval-baseline.md` 零改动。

### 2. 实施过程中的失败与重试记录（诚实披露）
1. `internal/knowledge/repository/postgres/store_test.go` 首次编译报 `undefined: postgresmigrations.FS` -> 修正为 `postgresmigrations.Files` 后通过。
2. `internal/knowledge/repository/graphiti/client_test.go` 首次 `make fmt-check` 提示格式未对齐 -> 运行 `gofmt -w` 后通过。
3. 隔离 PG 17+AGE 演练首次用裸 `psql < 00*.sql` 因 `003`/`004` 含 `SET LOCAL`/`LOCK TABLE` 需事务块失败 -> 改用仓库真实 `TestPostgresMigrationIntegration` 执行全部 `001`–`007` 迁移后通过。
4. 首次 `make docker-build` 拉取 `node:22-alpine` 遇 Docker Hub CDN 瞬时 EOF -> 重试后完整构建成功（`xiaolanhe:local`）。

### 3. 未执行与诚实边界说明
- **零百炼费用约束（`U4`）**：本轮未执行产生百炼 API 费用的全量 44 题 `eval-live`，也未对线上 ECS 发起任何写入或搜索/对话调用。
- **外部中间件集成测试**：未运行依赖外部实时 Redis/RocketMQ 集群的 `make integration-live`（`redis-live`/`rocketmq-live`）；PostgreSQL 集成测试已于隔离 PG 17 上实跑 `TestPostgresMigrationIntegration`、`TestCountDocumentsByStatusIntegration` 及 `admineval/repository/postgres`（0 skipped）。
- **前端 jsdom 环境边界**：Vitest 运行于 jsdom（无真实 WebGL2 与真实浏览器布局引擎），`styles.css` 窄屏防溢出与 Sigma WebGL 实际画布渲染交互由静态 CSS 规则 + 纯函数 `buildGraphologyGraph`/`resolveEdgeReducerAttrs` + Vitest 模拟渲染覆盖，未执行无头浏览器点测。

## 发布与风险

- 当前状态：`PRE_MERGE` 全部任务（`T1`–`T6`）与验证（`V1`–`V6`）已完成并处于 `READY`，尚未合并至 `master`，也未对生产 ECS（`121.41.28.41`）做任何变更。
- 下一步前置条件：须先推送分支、创建 PR 并待 PR Actions `verify` 绿灯，经人工审阅并明确授权后，再按 `plan.md` 与 `test-plan.md` 执行 `T7`（26 款经 `pg_restore -l`/`BGSAVE`/`tar -tf` 校验的最新热备、Compose/env 备份、第一阶段增量追加 `XLH_GRAPHITI_*`、合并 PR 触发 `deploy-ecs`）与 `T8`（维护窗口删 `lightrag` 库、零拉取切本机 `pgvector/pgvector:pg17`、调 `falkordb` 至 `320m`、清理旧 LightRAG 资产与 `ecs-2g.env` 旧键、按零百炼费用口径完成只读验收）。
- 已知残余风险：`requirements.txt` 依赖大改在 2G ECS 构建仍需选低峰窗口；`falkordb` 升至 `320m` 后须在维护窗口实测 `free -m`/`docker stats` 与邻居容器（`kirastream-*`、`redverse-gateway`）`RestartCount`，若紧张可立即回调至 `256m`/`200m`。
