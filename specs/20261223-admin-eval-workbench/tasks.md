# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|编写幂等迁移 `migrations/postgres/006_admin_eval.sql`（含 `case_key VARCHAR(128)`、`case_type VARCHAR(64)`、`char_length(output_preview) <= 4000` 及 JSONB CHECK 约束）、`internal/admineval/entity` 领域模型与校验、`internal/admineval/repository/postgres` 仓储（含用例 CRUD、批次读写、启动孤儿 `running` 恢复 `RecoverStaleRuns`）并通过 `internal/storage/storage.go` 装配，补齐直接重跑 DDL 幂等与仓储集成测试|
|T2|PRE_MERGE|AC2 AC3|V2|在 `internal/assistant/usecase/telemetry.go` 增补回放上下文观测抑制；实现离线确定性评测适配（`internal/admineval/repository/runtime/offline.go`）与线上 Badcase 只读聚合/关联查询（严格 `rating='down'`、`session_key` + 精确/邻近前序 `assistant`/`user` 配对、`kind='all'` 保留全部点踩且仅抑制匹配降级行、截断脱敏、`57014` 映射）及按 `source_ref` 幂等沉淀用例服务，补齐单测与实库集成测试|
|T3|PRE_MERGE|AC4|V3|在 `internal/assistant/usecase/unified.go` 增补只读 `GenerateDiagnostic`（含 `Tier`/`SkillID`/`EvidenceCount`/`CitableEvidenceCount`/`SourceCounts`/`BudgetUsage`）；实现 `internal/admineval/repository/runtime` 真模型/知识库（`hitCount`/`kindCounts`/`uniqueSources`）/网页与偏好提取/强制 `temperature=0.0` 可选 `LLM-as-a-Judge` 适配器及 `admineval/usecase` 单活原子锁（`409 Conflict`）、`<=10`（`deepSearch<=3`）顺序批跑、单条与整批超时/取消收敛与确定性评分规则，补齐 `-race` 单测|
|T4|PRE_MERGE|AC5|V4|实现 `internal/admineval/usecase` 历史对比（同 `run_type` 校验 + `regressed`/`improved`/`unchanged`/`added`/`removed`）、`internal/admineval/presenter` DTO 映射、`internal/admineval/entry/http.go` 路由（全组 `no-store` -> `RoleAdmin` -> 写/运行 `requireStrictOrigin`，零改全局 `httpauth.RequireOrigin`）并在 `cmd/xiaolanhe/main.go` 完成装配与启动恢复，更新 `ARCHITECTURE.md` 并补齐 HTTP 安全与对比单测|
|T5|PRE_MERGE|AC6|V5|接入前端 `/admin/eval`（`adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx` `React.lazy`、`api.ts`、`AdminEvalPage.tsx`/`.css`），更新 `AdminWorkspace.test.tsx`（6 工具与路由规范化）并补齐 `AdminEvalPage.test.tsx`（4 标签、无提问禁用沉淀、409 繁忙与 SSRF/空壳反馈），验证独立懒加载 chunk 与 `<= 512000` 字节主入口预算|
|T6|PRE_MERGE|AC7|V6|执行受影响 Go 包 `-race`、PostgreSQL 实库迁移与 `admineval` 仓储集成测试（`XLH_POSTGRES_TEST_DSN`）、全量 Vitest、`make web-build`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check` 并完成独立 Code Diff Review|
|T7|ROLLOUT|AC1 AC5 AC6|V7|用户批准合并 PR 并触发杭州 2G ECS 自动部署后，执行只读线上验收（镜像、重启/OOM、内存、`/healthz`、`/readyz`、未鉴权 `/api/admin/eval/runs` 401+`no-store` 与前端懒加载 chunk 文案标记）|

顺序与依赖：`T1` 奠定迁移、领域类型与存储契约；`T2`、`T3` 可在 `T1` 完成后并行推进；`T4` 汇总 `T1`–`T3` 暴露 HTTP 与 `main.go` 装配；`T5` 在 `T4` API 契约稳定后完成前端；`T6` 依赖 `T1`–`T5` 全部完成；`T7` 依赖用户显式批准合并 PR。
