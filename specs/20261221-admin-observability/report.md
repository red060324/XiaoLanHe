# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|8|实现 `internal/platform/telemetry/{redact.go,log_ring.go,trace_ring.go,telemetry.go}` 最外层递归脱敏/上下文注入、300 日志环、100 链路环（Root 预留槽/128 在途/5m TTL/`<=4MiB` 硬字节封顶）与低基数 `RecordError`；封堵 `internal/entry/http.go` 反馈 `reason` 与 `internal/adapter/steamprice/client.go` `game.query`。|
|E2|T2|DONE|9|实现 `internal/platform/metrics/observability_p3.go`（HTTP 低基数与 `<=128` 路由封顶、PG 池快照与迁移数、Go 运行态、`tavily` 白名单、`Snapshot()`）、`internal/storage/storage.go` `PoolStats`/`AppliedMigrations`、`internal/adapter/webfetch/tavily.go` 抓取埋点、`internal/entry/http.go` 共享 `normalizeHTTPRoute` 中间件；同步修正 `deploy/observability/otelcol-config.yaml`（`:8088`）、`xiaolanhe-overview.json` 与 `docker-compose.ecs-2g.yml`（5 容器与内存限额不变）并新增 `deploy/observability_config_test.go`。|
|E3|T3|DONE|8|按 Clean Architecture 新建 `internal/adminobs/{entity,usecase,presenter,entry,repository/runtime}`（具名探针 1.5s/2s 超时 + 10s 缓存 + 单飞 + 组级前置 `no-store` + 观测下游 `INFO` 噪音抑制），并在 `cmd/xiaolanhe/main.go` 完成缓冲、OTLP 失败保留本地环降级、PG 池/迁移指标与共用 `/readyz` 探针装配。|
|E4|T4|DONE|7|前端接入 `/admin/observability`（`adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx` 懒加载、`lib/api.ts` 只读客户端、`AdminObservabilityPage.{tsx,css}` 三件套与四态/`trace_id`+`request_id` 双向联动）及 Vitest 单测。|
|E5|T5|DONE|2|隔离 Homebrew PostgreSQL 17（`make postgres-live` 0 skip）+ 本地 RESP2 Redis 桩 + 本地 LightRAG 桩 + 本地确定性 OpenAI 兼容 LLM 桩 + 真实 `cmd/xiaolanhe` 二进制与 Chrome CDP 双视口（1280×800 / 模拟 375×812）实联全过。|
|E6|T6|DONE|5|`gofmt`、`make pr-check BASE_REF=origin/master`、`make verify`、`make test-race`、`make web-build`、`make spec-check` 与 `make spec-drift` 全部退出码 0。|
|E7|T7|TODO|0|待用户批准合并 PR 并触发自动部署后执行杭州 2G ECS 只读验收。|
|E8|V1|PASS|1|`go test -race -count=1 -v ./internal/platform/telemetry/...`：`TestLogAndTraceRingBuffersEnforceBoundsAndConcurrency` 通过（350→300 日志 `dropped=51`、120→100 链路 `dropped=20`、60 Span 保留 Root+47 `truncatedSpans=12`、140 在途压至 `<=128`、可控时钟 5m TTL 清理归 0、白名单/12 属性/64 runes、`<=4MiB` 硬上限、深拷贝与 `-race` 零竞态）。|
|E9|V2|PASS|3|`go test -race -count=1 ./internal/platform/telemetry/... ./internal/entry/... ./internal/adapter/steamprice/...`：`TestOutermostRedactionAndSafeRecordErrorAcrossAllSinks`（stderr + 日志环 + 内存 OTLP `len==2` 全脱敏且保留安全诊断键、原始 `SpanRecorder` 零 exception 事件）、`TestHTTPFeedbackNormalizesReasonInLog`、`TestLookupMultiRegionSpanOmitsRawGameQuery` 全过。|
|E10|V3|PASS|2|`TestSetupDisabledIsNoop` 与 `TestSetupThreeModesZeroNetworkAndNonBlocking` 通过（模式 a/b `httptest` 命中 `0`、模式 c 关闭本地端口 `<50ms` 且 `Shutdown(500msCtx)` 不阻塞）。|
|E11|V4|PASS|3|`TestRegistryHTTPPostgresRuntimeTavilyAndSnapshot`、`TestHTTPRouteNormalizationTracingExclusionAndMetricsAuth`、`TestTavilyFetcherRecordsWebFetchMetricsByOutcome` 全过（含/无 `StaticFS`、128 路由封顶、`/metrics` Bearer 401/200 `no-store`、Tavily 3 outcome、5 类排除路径及全部存量 `TestRegistry*`）。|
|E12|V5|PASS|2|`go test -count=1 ./deploy/...`（`TestObservabilityConfigsAndECS2GResourceBounds` 及全部既有 deploy 用例通过）+ `docker compose -f deploy/docker-compose.ecs-2g.yml config --quiet` 退出码 0（`:8088`、零 `mysql`/`tier`/`component`、精确 5 容器与 `420m/96m/512m/256m/192m`）。|
|E13|V6|PASS|1|`go test -race -count=1 ./internal/adminobs/usecase/...`：`TestServiceProbesCachingSingleflightTimeoutsAndFilters` 通过（默认 `1.5s/2s/10s`、单飞合并、预取消短路、单方取消不中断同伴、超时与部分失败隔离、零密钥泄露、日志/链路筛选排序）。|
|E14|V7|PASS|3|`TestAdminObsHTTPAuthValidationAndNoStore`、`TestAdminObsFullHertzMiddlewareSelfExclusionAndReadyz` 与 `make architecture` 全过（401/403/400/404/200 均带 `no-store`、零 `XLH_METRICS_TOKEN`、正例业务入环与 `WARN` 入环、常规观测读取增 0 链路/0 `INFO` 日志、`/readyz` 200/503）。|
|E15|V8|PASS|152|`npm --prefix frontend/xiaolanhe-web test`：15 文件 / 152 用例全过（含 `AdminWorkspace.test.tsx` 12 项与 `AdminObservabilityPage.test.tsx` 5 项，覆盖第 6 项导航、非观测页零请求、免责声明与 6 域指标、手动刷新无 `setInterval`、四态与 `trace_id`/`request_id` 双向跳转、取消/迟到响应丢弃与 `AdminGate` 403 复核）。|
|E16|V9|PASS|1|`make web-build` 退出码 0：主入口 `assets/index-C1XWInea.js` `302864/512000` bytes；独立懒加载分包 `AdminObservabilityPage-IxBMON2j.js`（21,816 bytes）且未在 `dist/index.html` 静态预加载。|
|E17|V10|PASS|2|隔离 PG 17 `make postgres-live`（1/1 PASS，0 skip）+ 真实 `cmd/xiaolanhe` 实联通过：`MIG_COUNT=5`、`TABLE_COUNT 32->32`（零新表）、`chatSpanCount=4`（含 `assistant.triage` 等白名单属性）、`linkedLogCount=4`、`/metrics` 含真实 `pgxpool` 与迁移数、全部金丝雀零泄露、重复观测读取零污染日志/链路环。|
|E18|V11|PASS|2|真实 Chrome CDP 对接 `V10` 实联通过：桌面 `1280×800`（三 Tab `innerWidth=1280, scrollWidth=1280`）与模拟窄屏 `375×812`（三 Tab `innerWidth=375, scrollWidth=375`，抽屉 Escape 焦点回归 `打开导航菜单`），`/` 登录 → `/admin`（P2 看板与 P1 五子页零观测请求）→ `/admin/observability` 三件套与双向联动、直达刷新与前进后退、零 console/pageerror。|
|E19|V12|PASS|3|`make pr-check BASE_REF=origin/master`（含 `workflow-test` 24/24、全仓 `go test`、152 Vitest、`spec-drift`）+ `make verify` + `make test-race`（全仓 50+ Go 包零竞态）全部退出码 0。|
|E20|V13|TODO|0|待合并部署后执行杭州 2G 共享 ECS 只读验收。|

## 变更与验证

- **基线与分支**：Base `81c06b61e1b328601be666b461644d97979adbea`，分支 `feat/admin-observability`。
- **执行过程中发现并修复的问题**：
  1. `T1` 初测暴露 `logger.WithGroup("auth")` 时 `request_id`/`trace_id`/`span_id` 落入分组键下 → 修正 `flattenIntoLogEntry` 直接提权顶层关联 ID。
  2. `T3` `-race` 暴露既有 `internal/entry/http_deep_search_test.go` `metadataCapturingStore` 跨 goroutine 读写无锁 → 为测试桩补 `sync.Mutex`，全仓 `make test-race` 零竞态。
  3. `T5` `V10` 真实全栈实联暴露 `/api/admin/observability/overview` 触发 `knowledgeService.Ready` 会向 `LogRingBuffer` 写入 4 条 `lightrag.*` `INFO` 日志 → 新增 `telemetry.WithSuppressInfoLogRing(ctx)`，在观测路由组抑制下游常规 `INFO` 入环同时保留 `WARN`/`ERROR`，复测 0 噪音通过。
- **诚实记录的验证限制与排除项**：
  - `V10` 中 PostgreSQL 17 为本地真实隔离实例，因本机未启动 Docker Daemon 且未安装本地 `redis-server`，Redis 使用本地带密码认证的 RESP2 协议桩、LightRAG 与 OpenAI 使用本地确定性 HTTP 桩（零付费调用）。
  - `V11` 窄屏 `375×812` 为真实 Chrome CDP 模拟移动视口（非物理真机）。
  - 未启动本地 `grafana/otel-lgtm` 容器、未执行本地 `make docker-build`（未改 `Dockerfile`），且未对线上生产执行管理员登录态操作（均按 `test-plan.md` 排除项说明）。

## 发布与风险

- **架构与安全**：`make architecture` 通过，`internal/adminobs` 严守 Clean Architecture，`cmd/xiaolanhe` 仅经 `internal/storage.Bundle` 读取 PG 池快照；`/api/admin/observability/*` 全量受 `RequireRole(RoleAdmin)` 与组级前置 `no-store` 保护；进程内缓冲全局估算字节硬封顶 `<= 4 MiB`，重启清空，零 PG 写入。
- **保留债务**：`internal/platform/metrics/registry.go` 保留历史 `xiaolanhe_mysql_*` 方法及存量单测以免无关破坏面；本地 `deploy/observability` 与运行态指标均已切换 PostgreSQL。
- **实现后独立 Code Diff Review 复核**：由独立只读 `Code Diff Reviewer` 子 agent 审阅全量 diff；首轮发现 1 处阻断项（`urlUserInfoRegex` 未匹配无用户名形式的 `redis://:<password>@redis:6379/0`）及 4 处非阻断边界优化（带引号内联密钥脱敏、Prometheus `/other` 路由严格 `<= 128` 封顶、环形缓冲淘汰引用清零及单 span root 免淘汰 inflight、前端按 `request_id` 跳转改用 `useRef` 消除重复请求）。全部修复并补齐值级脱敏与路由基数单测后，已重跑 `go test -race`、Vitest（15 files / 152 tests）、`make web-build`、`make pr-check BASE_REF=origin/master`、`make spec-check` 全绿。
- **发布与回退**：合并 PR 触发自动构建部署；无数据库 DDL 迁移且 ECS 编排保持 5 容器与原内存限额，如遇异常可直接回滚前序镜像版本零损恢复；上线后将执行 `T7`/`V13` 只读线上验收。
