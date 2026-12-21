# P2 PostgreSQL 运营工作台交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|22|`internal/usecase/citations.go`、`chat.go`、`internal/assistant/usecase/unified.go`、`deep_search.go`、`internal/assistant/agent/eino/deep_search_react.go` 降级持久化全链路完成，22 组确定性单测含 `-race` 全通过|
|E2|T2|DONE|9|`migrations/postgres/005_admin_ops_indexes.sql` 与 `internal/adminops/{entity,usecase,repository/postgres}` 及 `internal/storage/storage.go` 装配完成，隔离 PG 17 实测与并发单测全通过|
|E3|T3|DONE|10|`internal/adminops/{presenter,entry}` 与 `cmd/xiaolanhe/main.go` 装配完成，Hertz HTTP 契约、隔离 PG 17 口径/四态覆盖实测及 `make architecture` 全通过|
|E4|T4|DONE|147|`frontend/xiaolanhe-web/src/lib/api.ts`、`components/AdminOpsPanel.tsx`、`AdminWorkspace.{tsx,css}`、`App.tsx` 完成；Vitest 14 文件 147 项通过、`make web-build` 通过、真实入口 Chrome 双视口回归通过|
|E5|T5|TODO|0|待用户批准 PR 合入并触发杭州 ECS 部署后执行|
|E6|V1|PASS|3|`AdminOpsPanel.test.tsx`（首页看板位于 5 工具卡片上方、子页零请求）+ 真实入口 Chrome CDP 确认 `/admin` 首页结构及直达 `/admin/graph` 零 `/api/admin/ops/overview` 请求|
|E7|V2|PASS|1|`AdminOpsPanel.test.tsx` 覆盖首屏 504 局部报错重试、下方工具卡片可点、切 `30d` 返回 503 清空旧 `7d` 数值及主动切窗 `AbortError` 静默不报错|
|E8|V3|PASS|1|隔离 PG 17 `XLH_POSTGRES_TEST_DSN=... go test -count=1 -v ./internal/adminops/repository/postgres/...` 执行 `TestAdminOpsPostgresBeijingMetricsAndCoverageIntegration`（SKIP=0），实测跨北京时间午夜切日、先建后软删/隐藏保持历史创建数而全站公开存量减少、跨日同作者去重 `uniquePostAuthors=1` 与 1/7/30 连续日期零填充|
|E9|V4|PASS|22|`go test -race -count=1 ./internal/usecase/... ./internal/assistant/...` 执行 `TestDegradationMetadataPersistenceAndNormalization`（5 项）、`TestUnifiedAssistantDegradationMatrix`（10 项）、`TestDeepSearchExecutorDegradationOutcomes`（2 项）、`TestReActDeepSearchDegradationMatrix`（6 项），全覆盖非降级 `degraded:false` 与 8 枚举降级矩阵、上游失败不落库与历史 `{}` 兼容，零竞态|
|E10|V5|PASS|1|隔离 PG 17 `TestAdminOpsPostgresBeijingMetricsAndCoverageIntegration`（SKIP=0）验证真实 `SaveMessageWithMetadata` 落库被 `metadata ? 'degraded'` 识别及全空 `no_samples`、纯历史 `uncollected`（`rate=null` 非 0）、混存 `partial`（含纯历史单日 `uncollected`/`null`）与全量 `complete` 四态闭环|
|E11|V6|PASS|3|隔离 PG 17 执行 `XLH_POSTGRES_TEST_DSN=... make postgres-live`（1 项，SKIP=0）与 `TestAdminOpsPostgresSingleConnTimeoutAndIndexPlanIntegration`（SKIP=0）：迁移 `005` 幂等成功，10,000+ 跨 120 天行 `ANALYZE` 后 4 条 `EXPLAIN (ANALYZE, BUFFERS)` 全命中 4 个新建索引（0.22–0.35ms），`MaxConns=1` 单连接 `READ ONLY REPEATABLE READ` 代理延迟冷查 12.73ms / 缓存热查 1µs，实测 PG `57014` 超时映射 `context.DeadlineExceeded` 且唯一连接释放可复用|
|E12|V7|PASS|4|`go test -race -count=1 ./internal/adminops/usecase/...` 执行 `TestServiceWindowBoundariesAndCoverageStates` 与 `TestServiceConcurrencyCacheSingleflightAndMidnightBoundary`（3 子测试）：并发单飞合并 1 次查库、预取消短路零触库、单路取消不中断同伴、缓存定容 `<=3` 返回 `Days` 副本隔离及跨 2 个北京时间午夜立即失效，零竞态|
|E13|V8|PASS|5|`go test -race -count=1 ./internal/adminops/entry/...`（4 子测试：游客 401、普通用户 403、非法 `window` 400、超时 504、依赖错 503、管理员 200 含 `Cache-Control: no-store`）+ `make architecture` 零违规|
|E14|V9|PASS|149|真实 `cmd/xiaolanhe` + 隔离 PG 17 + Redis + LightRAG 桩 + 无头 Chrome CDP 双视口回归（1280×800 `scrollWidth=1280` 与 375×812 三窗 `scrollWidth=375`、零 P3 占位、5 子页与前进后退、游戏详情 `查看图谱` 往返、窄屏抽屉 Esc 焦点回归、工具卡片命中无遮挡）+ `make pr-check BASE_REF=origin/master` + `make verify` + `make test-race` + `make web-build`（147 前端单测、24 workflow-test、全仓 Go 单测/竞态/eval 全部通过）|
|E15|V10|PASS|1|`AdminOpsPanel.test.tsx` 验证默认选中 `7d`、切换 `today`/`7d`/`30d` 渲染 5 张 KPI（含 `当前公开总数` 附注与顶部口径说明）及最新日期在前的 1/7/30 行明细表|
|E16|V11|PASS|1|`AdminOpsPanel.test.tsx` 验证 `no_samples`（无样本）、`uncollected`（未采集且无 `0.0%`）、`partial`（显式已采集分母与未采集条数及纯历史单日标未采集）与 `complete` 四态 UI 渲染|
|E17|V12|PASS|1|`AdminOpsPanel.test.tsx` 验证快速切窗迟到旧响应丢弃、`AbortError` 静默不报错，以及 `/api/admin/ops/overview` 返回 403 时经 `AdminGate` 隔离旧视图并复核 `getMe` 拦截降权用户|
|E18|V13|TODO|0|待合并发布至杭州 2G 共享 ECS 后执行只读验收|

## 变更与验证

- **基线与分支**：基线 `4c31a4750282270361899f597fc677fdd8abaca3`；分支 `feat/admin-ops-workbench`；规格摘要 `28bd29ffdb9f53e341fb6b991e9d4712ff98c6bf28ea068b0e11716dc77b834e`（已获用户确认）。
- **最终差异与 AC 映射**：
  - `AC1` / `AC2` / `AC3` / `AC5` / `AC6`（前端）：`frontend/xiaolanhe-web/src/lib/api.ts`、`components/AdminOpsPanel.tsx`、`components/AdminOpsPanel.test.tsx`、`components/AdminWorkspace.tsx`、`components/AdminWorkspace.css`、`App.tsx`
  - `AC3`（助手降级落库）：`internal/usecase/citations.go`、`internal/usecase/chat.go`、`internal/usecase/chat_degradation_test.go`、`internal/assistant/usecase/unified.go`、`internal/assistant/usecase/deep_search.go`、`internal/assistant/usecase/degradation_test.go`、`internal/assistant/agent/eino/deep_search_react.go`、`internal/assistant/agent/eino/deep_search_react_degradation_test.go`
  - `AC2` / `AC3` / `AC4` / `AC5`（运营统计模块与迁移）：`migrations/postgres/005_admin_ops_indexes.sql`、`internal/adminops/{entity/overview.go,usecase/service.go,usecase/service_test.go,presenter/http.go,entry/http.go,entry/http_test.go,repository/postgres/store.go,repository/postgres/store_test.go}`、`internal/storage/storage.go`、`cmd/xiaolanhe/main.go`
- **已执行命令与实测结果**：
  1. `go test -race -count=1 ./internal/usecase/... ./internal/assistant/...` — PASS（含 22 组新增降级确定性单测，零竞态）。
  2. `XLH_POSTGRES_TEST_DSN=postgres://xlh@127.0.0.1:55432/xiaolanhe_test?sslmode=disable make postgres-live` — PASS（`TestPostgresMigrationIntegration` 1 passed, 0 skipped）。
  3. `XLH_POSTGRES_TEST_DSN=postgres://xlh@127.0.0.1:55432/xiaolanhe_test?sslmode=disable go test -count=1 -v ./internal/adminops/repository/postgres/...` — PASS（3 passed, 0 skipped；4 条 `EXPLAIN (ANALYZE, BUFFERS)` 全部命中 4 个新建索引；10k 行 `MaxConns=1` 冷查 12.73ms / 缓存热查 1µs；真实 PG `57014` 超时与连接复用通过）。
  4. 真实 `cmd/xiaolanhe` + 隔离 PG 17 + Redis 7.4 + LightRAG 桩 + 无头 Chrome CDP 双视口（1280×800 / 375×812）回归 — PASS（桌面/窄屏零横向溢出、三窗 1/7/30 行、直达 `/admin/graph` 零看板请求、5 个 P1 子页与历史前进后退、游戏详情 `查看图谱` 往返、窄屏抽屉 Esc 焦点回归、工具卡片无遮挡全部通过）。
  5. `make pr-check BASE_REF=origin/master && make verify && make test-race` — PASS（退出码 0；全仓 `gofmt`/`vet`/`hooks`/`architecture`/`spec-drift`/`workflow-test` 24 项 / 全仓 Go 单测与 `-race` / `eval` / `postgres-static` / `lightrag-static` / Vitest 14 文件 147 项 / `web-build` 入口包 `301381/512000` 字节全部通过）。
- **明确不适用与跳过项**：
  - `rocketmq-live`、`milvus-live`、`lightrag-lifecycle` 与付费真模型冒烟：本期未改动 RocketMQ、Milvus、LightRAG 写入或模型提示词决策，按测试计划不执行。
  - `T5` / `V13`（杭州 ECS 线上只读验收）：需在用户批准 PR 合入并触发部署后执行。

## 发布与风险

- **架构与安全**：`make architecture` 通过，无跨层或旧 MySQL 依赖；`GET /api/admin/ops/overview` 受 `RequireRole(RoleAdmin)` 保护，零 PII 输出，且不新增 `/admin/*` 子路由。
- **兼容性与回退**：迁移 `005` 仅在单事务内带 `lock_timeout='5s'` 幂等新增 4 个索引，向后兼容；代码与前端看板可按单次 PR 提交整体回退。
- **剩余风险与保留债务**：
  1. 本地 10,000+ 行索引与延迟测试（12.73ms）为隔离环境代理对照，不能替代生产真实行数；须在 `V13` 上线只读验收核对杭州 2G ECS 容器内存与零重启状态。
  2. 上游中断未落库的助手失败请求仍不计入已完成问答分母，归属 P3 技术监控与链路追踪补齐。
