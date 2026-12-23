# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|3|已完成 `internal/usecase/search.go`（`WebSearchOptions.IncludeRawContent`、`WebSearchItem.RawContent`）、`internal/adapter/websearch/tavily.go`（按需 `include_raw_content: "markdown"`、`4 MiB` 上限与超限关闭正文单次重试、空壳过滤、`<= 2500` runes 截断）与 `internal/assistant/agent/eino/retrievers.go`（`SearchWebWithOptions` 优先消费 `RawContent`，`SearchWebDetailed` 保持关闭与短摘要隔离）及单测|
|E2|T2|DONE|8|已完成 `internal/adapter/webfetch/{tavily.go,chain.go,naive.go}`（`FetchBatch` 逐条 SSRF 校验、去重最多 2 URL、3 层规范化/去 `www.`/同站 301 重定向匹配、共享 Redis `PageCache` 同 key 与 `context.WithoutCancel` 回写、非批量 stage 逐篇回落、单篇与批量空壳过滤、`NaiveFetcher` 浏览器请求头）、`internal/assistant/usecase/{deep_search.go,parallel_retrieval.go,source_authority.go,unified.go}`（`WebDegraded` 跨 `mergeRetrievalOutcomes` 保留、方案 A 全场景 `stable`+`recent` 跳过 `naive`、前置过滤 `steamdb.info` 与 `/pl/`）及 `retrievers.go` `FetchPages` 适配与单测|
|E3|T3|DONE|2|已完成 `internal/adapter/webfetch/ssrf.go`（`ErrInsufficientContent` 类型化实现 `TelemetryErrorClass() string` 返回 `"empty_shell"`，保持 `.Error()` 与 `errors.Is` 兼容）与 `internal/platform/telemetry/telemetry.go`（`validErrorClasses` 增补 `empty_shell`，`ErrorClass` 经 `errors.As` + `sanitizeErrorClassLabel` 白名单校验，零 `telemetry -> webfetch` 依赖）及双包单测|
|E4|T4|DONE|7|已完成 `internal/assistant/agent/eino/triage_node.go`（`<query_strategy>` 全场景 `stable`+`recent` 官网优先双语规则），并将 `XLH_SEARCH_MAX_RESULTS` 默认值从 `5` 全量对齐至 `8`（`config.go`、`config_test.go`、`tavily.go`、`searxng.go`、`deploy/docker-compose.ecs-2g.yml`、`deploy/ecs-2g.env.example`、`.env.example`、`deploy/observability_config_test.go`）|
|E5|T5|DONE|2|已完成 `frontend/xiaolanhe-web/src/components/ChatMessageList.tsx`（透传 `deepSearch` 与 `hasWebSource`，严格区分 T4「正在深度思考… / 已深度思考」与 T2/T1/缺省「正在检索资料… / 已联网检索 / 已完成资料检索」及 `aria-label`，修正 `pageCount` 仅对 `read_page` `done` 步骤按 `typeof step.count === 'number' ? Math.max(0, step.count) : 1` 汇总）与 `ChatMessageList.test.tsx`|
|E6|T6|DONE|1|全部 9 个受影响 Go 包 `-race -count=1`、`make architecture`、Compose `--env-file` 静态校验、15/15 Vitest（153 tests）、`make web-build`、`make eval`、`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿；独立只读 `Code Diff Reviewer`（`4892ac2d-fc0d-479f-a26d-e373146c4685`）复核 **PASS** 并采纳其 2 项非阻塞微调|
|E7|T7|TODO|0|待用户批准合并 PR 并触发杭州 2G ECS 自动部署后执行只读线上验收|
|E8|V1|PASS|6|`go test -race -count=1 ./internal/adapter/websearch/... ./internal/assistant/agent/eino/... ./internal/usecase/...` 全绿，覆盖 `IncludeRawContent=true` 发送 `"markdown"`、`>3000 -> <=2500` runes 截断、反爬空壳与空正文回落 `Snippet`、`>4 MiB` 单次无正文重试不降级、`T4` `SearchWebDetailed` 不发送且不带 `RawContent`|
|E9|V2|PASS|12|`go test -race -count=1 ./internal/adapter/webfetch/... ./internal/assistant/usecase/... ./cmd/xiaolanhe/...` 全绿，覆盖 `>=600` 跳过二次抓取、缓存命中+miss 分流、301 同站重定向与规范化匹配+部分成功+空壳不写缓存、单条与全 SSRF 阻断 `ErrBlockedURL`（0 缓存/0 HTTP）、零有效 `empty_shell` 非缓存、非批量 stage 回落、`stable`+`recent` 方案 A 0 `naive` 调用且跳过 `steamdb.info` 与 `/pl/`、`mergeRetrievalOutcomes` 合并 `WebDegraded=true` 回落 `fastNaiveChain`、`NaiveFetcher` 浏览器请求头|
|E10|V3|PASS|4|`go test -race -count=1 ./internal/platform/telemetry/... ./internal/adapter/webfetch/...` 与 `make architecture` 全绿，覆盖白名单 `"empty_shell"`、非白名单折叠 `"internal_error"`、原始及包装 `ErrInsufficientContent` 在 `TraceRingBuffer` 保留 `error.class="empty_shell"` 且零反向依赖|
|E11|V4|PASS|4|`go test -race -count=1 ./internal/config/... ./internal/assistant/agent/eino/... ./internal/adapter/websearch/... ./deploy/...` 与 `docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet` 全绿，验证 `XLH_SEARCH_MAX_RESULTS=8` 全量对齐、5 容器及 `mem_limit` 未变与 `<query_strategy>` 官网双语规则|
|E12|V5|PASS|153|`npm --prefix frontend/xiaolanhe-web test`（15 test files / 153 tests）与 `make web-build`（`dist/assets/index-Ch4mUBUp.js` `301692/512000` bytes）全绿，覆盖 `deepSearch` `true`/`false`/`undefined` 三态、检索中/流式/完成三阶段、T1 零闪烁、T2 `raw_content` 判「已联网检索」与 `step.count` 汇总|
|E13|V6|PASS|1|`make eval`、`make pr-check BASE_REF=origin/master`（含 `fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、24 workflow tests、全量 Go/Web 单测）与 `make spec-check` 全部退出码 0（`warnings: []`）|
|E14|V7|TODO|0|待合并部署至杭州 2G ECS 后执行只读验收|

## 变更与验证

- 基线：`8e911634309ad3108ca72c8619778116b5988d0e`（分支 `feat/assistant-official-fetch-ux`）
- 批准摘要：`50b5fed570debc0c82138b130e565d1aa4f496ddc98b4c7e28b6f8ab2cbea343`
- 验证命令与结果：
  1. `go test -race -count=1 ./internal/usecase/... ./internal/adapter/websearch/... ./internal/adapter/webfetch/... ./internal/platform/telemetry/... ./internal/assistant/agent/eino/... ./internal/assistant/usecase/... ./internal/config/... ./cmd/xiaolanhe/... ./deploy/...` — PASS（0 race）
  2. `docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet` — PASS
  3. `npm --prefix frontend/xiaolanhe-web test && make web-build` — PASS（15 files / 153 tests；入口包 `301692/512000` bytes）
  4. `make eval && make pr-check BASE_REF=origin/master && make spec-check CHANGE=20261223-assistant-official-fetch-ux` — PASS（`warnings: []`）
- 明确排除项：本期零 PostgreSQL Schema 变更，未运行 `make postgres-live`；全部自动化测试基于本地 `httptest` 与假模型桩，零真实付费外部 API 调用。

## 发布与风险

- 架构与安全：`make architecture` 通过，零 `telemetry -> webfetch` 反向依赖，零 provider/Eino/Hertz/pgx 类型泄漏进 `usecase`/`entity`，助手保持严格只读，每条 URL 强制 fail-closed SSRF 校验，5 容器与 `mem_limit` 未变；独立只读 `Code Diff Reviewer`（`4892ac2d-fc0d-479f-a26d-e373146c4685`）结论 **PASS**。
- 回退措施：合并 PR 触发自动构建部署；如线上发现异常可直接回滚前序镜像版本零损恢复；上线后将执行 `T7`/`V7` 只读验收。
