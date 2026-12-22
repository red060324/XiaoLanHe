# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC2 AC3 AC4|V1 V2 V3|在 `internal/platform/telemetry` 实现最外层递归脱敏与上下文注入 `slog.Handler`（覆盖 `WithAttrs`/`WithGroup`/`slog.Group`/`slog.LogValuer`/`slog.Any` 与安全诊断键豁免）、`LogRingBuffer(300)`、`TraceRingBuffer(100, inflight<=128, 5m TTL, Root 预留槽, <=4MiB)` + `localRingSpanProcessor`（采用真实仓库低基数 Span 属性白名单）、低基数错误分类 `RecordError` 及 noop/本地/双路 OTLP 三模兼容；同步修复 `internal/entry/http.go` 反馈原文字段日志与 `internal/adapter/steamprice/client.go` 的 `game.query` Span 属性，补齐单元测试与 `-race` 验证。|
|T2|PRE_MERGE|AC2 AC4 AC6|V4 V5|在 `internal/platform/metrics` 新增低基数 HTTP 请求指标（含内侧格式校验与 `<=128` 唯一路由封顶）、PostgreSQL `pgxpool` 连接池快照与迁移计数、Go 运行态指标、`"tavily"` 白名单及结构化 `Snapshot()`；在 `internal/storage/storage.go` 暴露 nil 安全池快照与启动期迁移数；在 `internal/adapter/webfetch/tavily.go` 补齐 `RecordWebFetch` 埋点；在 `internal/entry/http.go` 实现共享 `normalizeHTTPRoute` 的 HTTP 指标与追踪中间件（统一跳过 `/healthz`/`/readyz`/`/metrics`，追踪排除 `/api/admin/observability/*` 与静态路径）；同步修正 `deploy/observability/otelcol-config.yaml`、`xiaolanhe-overview.json`、`deploy/docker-compose.ecs-2g.yml` 可选 env 透传（零新增容器）并新增 `deploy/` Go 校验测试。|
|T3|PRE_MERGE|AC2 AC5 AC6|V6 V7|按 Clean Architecture 新建 `internal/adminobs/{entity,usecase,presenter,entry,repository/runtime}`（具名依赖探针 1.5s/2s 超时 + 10s 短缓存 + 单飞合并 + 部分失败隔离、脱敏日志与链路筛选过滤、`/api/admin/observability/*` 组级前置 `no-store` 与管理员鉴权），并在 `cmd/xiaolanhe/main.go` 完成日志/链路缓冲、OTLP 失败保留本地环降级、PG 池指标及与 `/readyz` 共用之具名探针装配。|
|T4|PRE_MERGE|AC1 AC5 AC6|V8 V9|在 `frontend/xiaolanhe-web` 新增 `/admin/observability` 路由与图标、懒加载 `AdminObservabilityPage` 三件套页面（指标与健康 6 域、脱敏日志、链路瀑布图、手动刷新、筛选/清除控制、`request_id`/`trace_id` 双向联动、冷空/筛选空/404 淘汰/5xx 重试四态、防串页、桌面/窄屏响应）及 `lib/api.ts` 只读客户端，补齐 Vitest 单元测试。|
|T5|PRE_MERGE|AC1 AC2 AC3 AC6|V10 V11|以隔离 PostgreSQL 17（`XLH_POSTGRES_TEST_DSN` 零 skip）+ Redis 7.4 + 本地 LightRAG stub + 本地确定性 OpenAI 兼容 LLM stub 拉起真实 `cmd/xiaolanhe` 二进制，执行真实接口联调与 Chrome CDP 双视口（1280×800 / 375×812）端到端测试，验证真实请求链路瀑布图、日志双向联动、金丝雀零泄露及 P1/P2 回归。|
|T6|PRE_MERGE|AC5 AC6|V12|运行全仓门禁（`make pr-check BASE_REF=origin/master`、`make verify`、`make test-race`、`make web-build`、`make spec-check`、`make spec-drift`），核对最终 diff 与追溯映射，更新 `report.md` 证据。|
|T7|ROLLOUT|AC6|V13|经用户显式审批合并 PR 并触发自动部署后，在杭州 2G 共享 ECS 执行只读线上验收（`docker inspect --format` 严禁输出 `.Config.Env`、镜像 tag、5 容器无新增、零重启/零 OOM、`xiaolanhe < 192MiB`、`postgres < 420MiB`、`/healthz`/`/readyz`/`/api/system/ping` `X-Trace-Id`、未登录 `/metrics` 非 200、`/admin/observability` SPA 回退与未登录 4 个观测接口 401）。|

## 执行顺序与依赖

- 顺序：`T1` → `T2` → `T3` → `T4` → `T5` → `T6`（全部 `PRE_MERGE` 通过后方具 PR 与合并条件），合并部署后执行 `T7`（`ROLLOUT`）。
- 后续工作（`FOLLOW_UP`）：如未来迁移至更大内存节点或接入云端托管观测平台，可直接开启 `XLH_OTEL_ENABLED=true` 并配置外置 OTLP 端点，无需改动本期核心架构。
