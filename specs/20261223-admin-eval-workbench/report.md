# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|4|已完成幂等迁移 `migrations/postgres/006_admin_eval.sql`（`eval_case`/`eval_run`/`eval_run_item`、`uk_eval_case_source_ref`、`case_key VARCHAR(128)`、`case_type VARCHAR(64)`、`char_length(output_preview) <= 4000` 与 JSONB 字节上限 CHECK）、`internal/admineval/entity/eval.go`、`internal/admineval/repository/postgres/store.go`（含 `RecoverStaleRuns` 与 `jsonb_typeof` 防御）及 `internal/storage/storage.go` 装配与单测/实库集成测试|
|E2|T2|DONE|5|已完成 `internal/assistant/usecase/{telemetry.go,deep_search.go,preference_extractor.go,unified.go}` 回放观测抑制；`internal/admineval/repository/runtime/runners.go` `OfflineRunner`（`WithSuppressInfoLogRing` + `WithSuppressTelemetry` 包装 Fixture + 70 题回放）与 `store.go` `QueryBadcases`/`PromoteBadcase`（PostgreSQL 只读 `RepeatableRead` + `3s` `statement_timeout`、`rating='down'`、`session_key` + `LATERAL` 精确 `message_key` 优先 / `+2s` 回退、`kind='all'` 保留全部 `feedback:<id>` 且抑制已配对降级重复、`57014` 映射 `DeadlineExceeded`、脱敏无 `user_id`、`source_ref` 幂等沉淀）|
|E3|T3|DONE|5|已完成 `internal/assistant/usecase/unified.go` 只读 `GenerateDiagnostic`（强制 `UserID=0`/`SessionKey=""`，返回 `Tier`/`SkillID`（含 `guardrail_refusal`/`research_guide`）/`EvidenceCount`/`CitableEvidenceCount`/`SourceCounts`/`BudgetUsage`）与 `diagnostic_test.go`；`internal/admineval/repository/runtime/runners.go` 四类实测适配器（`AssistantRunner`、`KnowledgeRunner`、`WebFetchRunner`+`PageExtractorAdapter`、`PreferenceRunner`）与强制 `model.WithTemperature(0)` 的 `EinoJudgeRunner`；`internal/admineval/usecase/{ports.go,service.go}` 单活原子锁（`409 Conflict`）、`<=10`（`deepSearch<=3`）顺序批跑、`120s`/`180s` 超时与取消收敛及确定性评分规则与 `-race` 单测|
|E4|T4|DONE|6|已完成 `internal/admineval/usecase/service.go` `CompareRuns`（同 `run_type` 校验 + `regressed`/`improved`/`unchanged`/`added`/`removed`）、`internal/admineval/presenter/http.go`、`internal/admineval/entry/http.go`（全组 `noStoreMiddleware` -> `RequireRole(RoleAdmin)` -> 写/运行 `requireStrictOrigin`，零改动全局 `httpauth.RequireOrigin`）、`cmd/xiaolanhe/main.go` 装配与启动孤儿恢复、`ARCHITECTURE.md` 模块登记及 HTTP 安全与对比单测|
|E5|T5|DONE|6|已完成 `frontend/xiaolanhe-web/src/lib/{adminRoute.ts,api.ts}`、`AdminWorkspace.tsx`、`AdminTools.tsx`（`React.lazy(() => import('./AdminEvalPage'))`）、`AdminEvalPage.tsx`/`.css`（离线回放、Badcase 池、按需实测与用例集、历史与对比 4 标签），更新 `AdminWorkspace.test.tsx` 并新增 `AdminEvalPage.test.tsx`|
|E6|T6|DONE|1|全部受影响 Go 包 `-race`、PostgreSQL 17 实库 `make postgres-live` 与 `admineval` 实库集成测试、16/16 Vitest（157 tests）、`make web-build`、`make architecture`、Compose 静态校验、`make eval`、`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿；独立只读 `Code Diff Reviewer`（`9c6d4b26-91e0-499e-b0ee-eec275c8cafb`）结论 **PASS**（零阻塞项），已全量采纳其 5 项非阻塞优化并二次复验全部门禁与 PG17 实库集成测试通过|
|E7|T7|TODO|0|待用户批准合并 PR 并触发杭州 2G ECS 自动部署后执行只读线上验收|
|E8|V1|PASS|4|离线 `go test -race -count=1 ./migrations/postgres/... ./internal/admineval/entity/... ./internal/admineval/repository/postgres/... ./internal/storage/...` 全绿；本地临时 PostgreSQL 17 + pgvector 实库执行 `XLH_POSTGRES_TEST_DSN=... make postgres-live`（`TestPostgresMigrationIntegration` PASS 0.27s）与 `go test -race -count=1 -v ./internal/admineval/repository/postgres/... -run 'Integration$'`（`TestAdminEvalMigrationAndStoreIntegration` PASS 0.05s），验证 006 幂等重跑、CHECK 约束、用例 CRUD、批次读写与 `RecoverStaleRuns` 仅收敛 `running`|
|E9|V2|PASS|5|离线 `go test -race -count=1 ./internal/admineval/usecase/... ./internal/admineval/repository/runtime/... ./internal/admineval/repository/postgres/...` 与 PostgreSQL 17 实库 `TestAdminEvalBadcaseAndPromoteIntegration`（PASS 0.06s）全绿；验证 `OfflineRunner` 70/70 通过且零 `xiaolanhe_assistant_*` 指标与 `LogRingBuffer` 污染、`rating='down'` 与 `LATERAL` 客户端 UUID 配对、`kind='all'` 去重、`57014` 映射 `DeadlineExceeded`、截断脱敏与按 `source_ref` 幂等沉淀|
|E10|V3|PASS|8|`go test -race -count=1 ./internal/assistant/usecase/... ./internal/admineval/usecase/... ./internal/admineval/repository/runtime/...` 全绿，覆盖 `GenerateDiagnostic` 隔离与 `CitableEvidenceCount` 引用判定、`kb_recall` `8s` 超时与 `kindCounts`/`uniqueSources`、`web_extract` SSRF 0 外联请求与 `empty_shell` + 摘录、`preference_extract` 增量、`enableJudge` 默认关闭 + `1..5` 整数校验与异常不阻断、`>10`/`deepSearch>3` 拒收、并发单活锁 `409 Conflict`、取消转 `cancelled` 与总超时转 `failed`（`batch_timeout`）|
|E11|V4|PASS|6|`go test -race -count=1 ./internal/admineval/entry/... ./internal/admineval/presenter/... ./internal/platform/httpauth/... ./cmd/xiaolanhe/...` 与 `make architecture` 全绿，覆盖全状态码 `Cache-Control: no-store`、匿名 `401`/普通用户 `403`/已鉴权缺或错 `Origin` `403` 且零副作用、全局 `httpauth.RequireOrigin` 原单测零回归、依赖错误脱敏、`/compare` 全部 5 类 diff 状态与跨 `run_type` `400`|
|E12|V5|PASS|157|`npm --prefix frontend/xiaolanhe-web test`（16 test files / 157 tests）与 `make web-build` 全绿；产物包含独立懒加载 chunk `frontend/xiaolanhe-web/dist/assets/AdminEvalPage-BgcDMXRe.js`（20,252 bytes），主入口包 `assets/index-BbYsfMGi.js` 为 `303643/512000` bytes|
|E13|V6|PASS|1|`make eval`（70/70 replay + fixture PASS）、`docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet`、`make pr-check BASE_REF=origin/master` 与 `make spec-check CHANGE=20261223-admin-eval-workbench` 全部退出码 0|
|E14|V7|TODO|0|待合并部署至杭州 2G ECS 后执行只读验收|

## 变更与验证

- 基线：`7cfa864a8c724f6ae6e139b43bb6a6580b6b1757`（分支 `feat/admin-eval-workbench`）
- 批准摘要：`458b83d22812ff839014011f01d5c39169327ba2cc034c54212301b1314fa3d8`
- 验证命令与结果：
  1. `go test -race -count=1 ./migrations/postgres/... ./internal/admineval/... ./internal/assistant/usecase/... ./internal/storage/... ./internal/platform/httpauth/... ./cmd/xiaolanhe/... ./deploy/...` — PASS（0 race）
  2. 本地临时 PostgreSQL 17 + pgvector 实例（`/opt/homebrew/opt/postgresql@17/bin`，端口 `55439`，测试后自动停库清理）：`XLH_POSTGRES_TEST_DSN=... make postgres-live` 与 `go test -race -count=1 -v ./internal/admineval/repository/postgres/... -run 'Integration$'` — PASS（3/3 实库集成测试全过；实测发现并修复了 Go typed-nil `map[string]any` 写入 `'null'::jsonb` 导致 `RecoverStaleRuns` `jsonb_set` 报 `SQLSTATE 22023` 的隐患）
  3. `npm --prefix frontend/xiaolanhe-web test && make web-build` — PASS（16 files / 157 tests；独立 chunk `AdminEvalPage-BgcDMXRe.js` 20,252 bytes；主入口 `index-BbYsfMGi.js` `303643/512000` bytes）
  4. `make architecture && docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet && make eval` — PASS
  5. `make pr-check BASE_REF=origin/master && make spec-check CHANGE=20261223-admin-eval-workbench` — PASS
- 明确排除项：全部自动化单测均基于离线桩与 `httptest`，零真实付费外部模型或外网 API 调用；生产线上真模型实测仅限部署后由管理员按需在 `/admin/eval` 手动触发。

## 发布与风险

- 架构与安全：`make architecture` 通过，模块严格遵循 Clean Architecture 依赖规则（Eino/Hertz/pgx 不进入 `entity`/`usecase`），助手保持严格只读（`UserID=0`/`SessionKey=""`），`web_extract` 强制走 `ChainFetcher` fail-closed SSRF，全组路由强制 `Cache-Control: no-store` 与管理员 RBAC + 写接口严格同源校验，5 容器与 `mem_limit` 未变；独立只读 `Code Diff Reviewer`（`9c6d4b26-91e0-499e-b0ee-eec275c8cafb`）结论 **PASS**。
- 回退措施：`006_admin_eval.sql` 仅追加 3 张独立 `eval_*` 表，零改既有业务表；如线上发现异常可直接回滚前序镜像版本零损恢复；上线后将执行 `T7`/`V7` 只读验收。
