# 设计与边界

## 总体方案与替代比较（AC1–AC6）

选定方案：**进程内轻量定容缓冲 + Clean Architecture `internal/adminobs` + `/admin/observability` 懒加载只读子页 + `/metrics` 与本地 OTel-LGTM 同步补齐**。

- **对比保留现状**：保持现状无法在 2G ECS 查看技术指标、脱敏日志或请求/助手链路，且保留 MySQL 指标漂移、Tavily 指标丢失与 `R10` 敏感日志/Span 泄露面。
- **对比在 2G ECS 部署 `grafana/otel-lgtm`**：5 个现有容器内存配额已占 `1,476 MiB / 2 GiB`，额外运行 `otel-lgtm`（500 MiB–1 GiB）会触发宿主 OOM。
- **对比日志/链路落库 PostgreSQL**：违背用户 `U5` 明确选择的“纯进程内定容环形缓冲、零 PG 写放大”边界，且会冲击共享 420 MiB PG 内存与 40 连接上限。
- **选定方案成本与收益**：复用了既有 `platformmetrics.Registry` 与 OTel `sdktrace.SpanProcessor` 机制，零新增容器、零数据库迁移、进程内内存通过硬字节上限封顶 `<= 4 MiB`，同时满足线上实时排障与本地/外部 OTLP 扩展双模式。

## 依赖方向与模块所有权（AC1 AC2 AC3 AC4 AC5）

```text
HTTP / SPA (/admin/observability -> /api/admin/observability/*)
  -> internal/adminobs/entry (Hertz 路由、组级前置 no-store、RequireRole(RoleAdmin)、错误码映射)
       -> internal/adminobs/presenter (HTTP 请求/响应 JSON 映射)
       -> internal/adminobs/usecase (查询校验、10s 短缓存 + singleflight 依赖健康聚合)
            -> internal/adminobs/entity (纯领域结构、筛选白名单、稳定错误哨兵)
            <- internal/adminobs/repository/runtime (桥接 metrics.Registry / LogRing / TraceRing / Redis PoolStats / 具名探针)

Global Cross-Cutting Platform (internal/platform):
  - telemetry: 最外层递归脱敏/上下文注入 slog.Handler + LogRingBuffer(300) + TraceRingBuffer(100, inflight<=128, byteCap<=4MiB) + localRingSpanProcessor + 安全分类 RecordError
  - metrics: HTTP 低基数指标(内侧路由格式校验 + <=128 唯一路由封顶) + PostgresPool 快照 + Process 运行态 + Tavily 白名单 + Snapshot() 结构体读取

Composition Root (cmd/xiaolanhe/main.go):
  - 构造 LogRingBuffer / TraceRingBuffer -> telemetry.Setup（OTLP 失败时降级保留 LocalTraceRing）+ slog.SetDefault
  - 经 internal/storage.Bundle.PoolStats() 与 AppliedMigrations(ctx) 绑定 PG 池与迁移指标（遵守 check-architecture.sh）
  - 统一构造具名探针列表（postgres / redis / lightrag，启用 FlashSale 时含 rocketmq），共享喂给 /readyz 与 internal/adminobs
```

编译期依赖严格指向核心策略：`internal/adminobs/entity` 与 `internal/adminobs/usecase` 不导入 Hertz、pgx、go-redis、OTel SDK 或 `internal/storage`；`cmd/xiaolanhe/main.go` 仅通过 `internal/storage.Bundle` 读取 PG 连接池与迁移信息。

## 核心子系统设计

### 1. 集中脱敏日志与定容环形缓冲（AC2 AC3）
- **最外层包裹顺序（解决 `R4` `multiHandler` 绕过问题）**：
  - `telemetry.NewObservabilitySlogHandler(primary, logRing, otelEnabled, serviceName)` 构成：
    `SanitizeAndEnrichHandler`（最外层） → `multiHandler(primary, ringBufferSink, optional otelslog.NewHandler)`。
  - `telemetry.NewSlogHandler(primary, otelEnabled, serviceName)` 内部委托给上述最外层脱敏链路（`logRing=nil`），确保所有调用方（含测试、stderr、`ringBufferSink` 与可选 OTLP 支路）均收到同一份脱敏结果。
- **递归脱敏（覆盖 `WithAttrs`/`WithGroup`/`slog.Group`/`slog.LogValuer`/`slog.Any`）**：
  - `SanitizeAndEnrichHandler` 维护当前 `groups` 前缀栈，在 **`WithAttrs(attrs)` 与 `Handle(ctx, rec)` 两处同步执行递归脱敏**；`ringBufferSink` 同样承接 `WithAttrs`/`WithGroup` 并在展平后遵守 16 属性封顶。
  - 对每个 `slog.Attr` 按完整展平路径（`group.key`）检查：
    1. 若值类型为 `slog.KindLogValuer`，先递归调用 `v.Resolve()`（最大递归深度 `8` 防环）再继续脱敏。
    2. 若值类型为 `slog.KindGroup`，压栈递归处理全部子属性（最大深度 `8`）。
    3. **安全诊断键显式豁免**：精确键名 `prompt_version`、`prompt_tokens`、`completion_tokens`、`total_tokens`、`cached_tokens`、`reasoning_tokens`、`content_length` 免受 `prompt`/`token`/`content` 片段误伤。
    4. **敏感键黑名单**（不区分大小写，匹配完整键或子片段）：`password`、`passwd`、`secret`、`token`、`api_key`、`apikey`、`authorization`、`cookie`、`set_cookie`、`set-cookie`、`credential`、`prompt`、`user_message`、`message_content`、`answer`、`content`、`content_text`、`raw_body`、`body`、`comment`、`bio`、`email`、`phone`、`dsn`、`database_url`、`redis_url`、`private_key` → 强制替换为 `slog.String(key, "[REDACTED]")`。
    5. 保留基础安全标量（`bool`、`int64`、`uint64`、`float64`、`time.Time`、`time.Duration`）；对其余 `slog.KindString` 及所有非基础标量 `slog.KindAny`（含 `error`、`fmt.Stringer`、map、struct、slice）统一转为字符串后执行值级脱敏与长度截断（同时对 `rec.Message` 执行相同值级脱敏与截断）。
  - **值级脱敏与截断**：
    - `Bearer <non-space>` → `Bearer [REDACTED]`
    - `scheme://user:pass@host`（覆盖 PG/Redis/HTTP DSN）→ `scheme://[REDACTED]@host`
    - URL 查询参数 `api_key`/`apikey`/`token`/`access_token`/`password`/`secret`/`key`/`signature` → `<k>=[REDACTED]`
    - `sk-...` / `tvly-...` 常见 API 密钥前缀 → `[REDACTED]`
    - 单属性值与 `Message` 截断至 `<= 256` runes（`"error"` 键额外截断至 `<= 160` runes），单条缓冲日志最多保留 `16` 个展平属性。
- **上下文注入**：从 `ctx` 自动提取 `httpx.RequestIDFromContext(ctx)`（若记录中尚未包含 `request_id`）及有效 `trace.SpanContextFromContext(ctx)`（`trace_id`、`span_id`）；不修改无 Span、无 `request_id` 的 `context.Background()` 记录，保持 `TestTraceContextHandlerOmitsIDsWithoutSpan` 通过。
- **源头封堵（`R10`）**：
  - `internal/entry/http.go#L370-L375`：`feedback` 接口通过 `normalizeFeedbackReason(body.Reason)`（仅允许 `inaccurate`/`missing_source`/`bad_format`/`off_topic`/`other`/`""`→`"none"`，其余归为 `"other"`）归一化后再写入 `slog.InfoContext` 与 metrics。
  - `internal/platform/telemetry/telemetry.go#L143-L149`：`RecordError(span, err)` 映射为受控低基数 `error.class`（`cancelled`/`deadline`/`invalid_input`/`not_found`/`conflict`/`unauthorized`/`forbidden`/`dependency_unavailable`/`internal_error`），仅执行 `span.SetAttributes(attribute.String("error.class", class))` 与 `span.SetStatus(codes.Error, class)`，**彻底移除 `span.RecordError(err)` 与原始 `err.Error()` 写入**。
  - `internal/adapter/steamprice/client.go#L184`：移除 `attribute.String("game.query", cleanQuery)`，不向 Span 写入用户搜索原文。
- **日志环形缓冲（`LogRingBuffer`）**：
  - 默认容量 `300` 条，固定切片环 + 单调递增 `seq` + `droppedTotal` + `sync.RWMutex` + 可控时钟注入（便于单测）。
  - **自观测防噪音**：`event == "admin.observability"` 且 `level < slog.LevelWarn` 的正常 200 访问日志不写入环形缓冲；`WARN`/`ERROR` 仍正常入环以便排障。
  - 查询按最新优先返回深拷贝副本，支持筛选：`level`（`all`/`info`/`warn`/`error`，其中 `warn` 含 `WARN`+`ERROR`，`info` 含 `INFO`+`WARN`+`ERROR`）、`requestId`、`traceId`、`event`、`limit`（默认 `100`，范围 `1..300`）。

### 2. 进程内链路追踪环形缓冲与 OTel 双模兼容（AC2 AC3 AC4）
- **三种运行模式**：
  1. `Config{Enabled: false, LocalTraceRing: nil}`：维持 `noop.NewTracerProvider()`（零开销、零外网，保障 `TestSetupDisabledIsNoop` 不回归）。
  2. `Config{Enabled: false, LocalTraceRing: ring}`（2G ECS 默认态）：注册仅挂接 `localRingSpanProcessor` 的 `sdktrace.TracerProvider`，生成真实 `trace_id`/`span_id`、回写 `X-Trace-Id` 并注入日志，**对外零网络调用**。
  3. `Config{Enabled: true, LocalTraceRing: ring}`（本地 `otel-lgtm` 或外部 OTLP）：同一 `TracerProvider` 同时挂接 `localRingSpanProcessor` 与异步 OTLP/HTTP Batcher，导出失败不阻塞业务；在 `cmd/xiaolanhe/main.go` 中若 `Enabled=true` 初始化失败，自动降级执行 `Enabled=false, LocalTraceRing=ring` 以保留本地链路环而非回退 noop。
- **`localRingSpanProcessor` 与 `TraceRingBuffer` 内存与截断策略**：
  - 已完成根链路定容 `100` 条（滚动覆盖并递增 `droppedTotal`）。
  - 在途活跃链路 Map 硬上限 `128` 条，超过上限或滞留 `> 5m`（支持可控时钟注入测试）时优先淘汰最旧条目；另维护小型已完结 `traceID` 环（容量 `256`）直接丢弃因 `context.WithoutCancel`（如 `webfetch/chain.go#L156`）迟到的异步子 Span，防止重建孤儿在途条目。
  - **Root Span 槽位预留**：单条链路总上限 `48` 个 Span；在途链路最多接纳 `maxSpans - 1`（`47`）个非 Root 子 Span，**永久为最后结束的 Root Span 预留 1 个槽位**；超限子 Span 丢弃并递增 `truncatedSpans`（例：1 Root + 59 子 Span → 保留 1 Root + 47 子 Span，`truncatedSpans = 12`）。
  - **真实仓库低基数 Span 属性白名单**（单 Span `<= 12` 个，字符串值经脱敏并截断至 `<= 64` runes；明确拒绝 `game.query` 等用户输入属性）：
    - HTTP：`http.method`、`http.route`、`http.status_code`、`http.request_id`、`error.class`
    - 助手编排与合成：`assistant.tier`、`assistant.route`、`assistant.skill_id`、`assistant.response_mode`、`assistant.evidence_count`、`assistant.citations_count`、`assistant.fallback_reason`、`replan_units`、`missing_facets`
    - LightRAG：`lightrag.mode`、`lightrag.limit`、`lightrag.results`
    - DeepSearch / ReAct：`react.turn`、`react.max_iterations`、`react.turns`、`react.evidence_count`、`react.stop_reason`、`react.tool_calls`、`tool.name`、`tool.status`、`evidence.added`、`max_queries`、`sub_queries`、`followup_queries`、`target_chars`、`extracted_runes`
    - Web / Steam：`web.enabled`、`search.mode`、`search.provider`、`search.degraded`、`search.results`、`fetch.provider`、`fetch.truncated`、`fetch.cache_hit`、`steam.found`、`steam.app_id`、`steam.regions`
  - **确定性内存硬封顶**：典型运行内存 `< 1 MiB`；同时在 `LogRingBuffer`（`<= 1 MiB`）与 `TraceRingBuffer`（已完成环 + 在途表合计 `<= 3 MiB`）维护字节估算计数器，超限时优先淘汰最旧条目，确保进程内缓冲总内存**严格封顶 `<= 4 MiB`**。
- **路由归一化与自观测/静态资源排除（`R5`）**：
  - `tracingMiddleware()` 与 `httpMetricsMiddleware()` 共享同一 `normalizeHTTPRoute(c)`（依赖已核验的 Hertz `v0.10.6` `route/engine.go#L803` 在 `ctx.Next` 前填充 `c.FullPath()`）。
  - `tracingMiddleware()` 仅对业务 `/api/*` 请求（且排除 `/api/admin/observability` 与 `/api/admin/observability/*`）创建 Span，Span Name 固定为 `method + " " + route`、`http.route` 固定为 `route`（如 `/api/games/:slug`、`/api/*unmatched`），绝不使用原始 `string(c.Path())`；`/healthz`、`/readyz`、`/metrics`、`/api/admin/observability/*` 及静态/SPA 路径均不进入链路缓冲。

### 3. `/metrics` 补齐、路由归一化与本地 OTel-LGTM 同步（AC4）
- **Hertz HTTP 指标与双层基数保护（`internal/entry/http.go` + `internal/platform/metrics`）**：
  - `httpMetricsMiddleware()` 明确跳过 `/healthz`、`/readyz`、`/metrics`，对其余全部请求记录 `xiaolanhe_http_requests_total{method,route,status_class}` 与 `xiaolanhe_http_request_duration_seconds`。
  - `normalizeHTTPRoute(c)` 规则：
    - `fullPath := c.FullPath()`，`rawPath := string(c.Path())`
    - 若 `fullPath != ""` 且 `fullPath != "/*filepath"`：使用安全路由模板（如 `/api/games/:slug`）。
    - 否则若 `rawPath == "/api"` 或 `strings.HasPrefix(rawPath, "/api/")`：归为 `"/api/*unmatched"`。
    - 否则若 `fullPath == "/*filepath"`：归为 `"/static"`；若 `fullPath == ""`：归为 `"/unmatched"`。
  - **`Registry.ObserveHTTP` 内侧防御**：除白名单校验 `method`（`GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/other`）与 `status_class`（`2xx/3xx/4xx/5xx/other`）外，对 `route` 独立校验安全格式（长度 `<= 64`、字符集 `/A-Za-z0-9_:-*`）并执行**最大唯一路由数 `<= 128` 硬封顶**（超出折叠为 `"/other"`），守住 `metrics.Registry` 的包级低基数不变量。
- **PostgreSQL 连接池与迁移指标（`R7` `R8`）**：
  - `internal/storage/storage.go` 新增 nil 安全的 `PoolStats() PostgresPoolStats`（读取 `b.pool.Stat()`）与启动期调用一次的 `AppliedMigrations(ctx) (int, error)`；`cmd/xiaolanhe/main.go` 绑定至 `platformmetrics.Default().BindPostgresPool(...)` 并在 `Migrate` 成功后调用一次 `SetPostgresMigrations(applied)`（不在 `/metrics` 抓取时查库）。
  - 导出 `xiaolanhe_postgres_pool_{max,total,acquired,idle}_connections`、`xiaolanhe_postgres_pool_empty_acquire_count_total`、`xiaolanhe_postgres_pool_empty_acquire_wait_seconds_total`、`xiaolanhe_postgres_pool_canceled_acquire_count_total`、`xiaolanhe_postgres_migrations{state="applied"}`。
  - 保留历史 `xiaolanhe_mysql_*` 方法及存量单测以免无关破坏（显式记录为保留迁移债务）。
- **Go 运行态指标与 `Snapshot()`**：
  - `/metrics` 新增 `xiaolanhe_process_goroutines`、`xiaolanhe_process_heap_alloc_bytes`、`xiaolanhe_process_uptime_seconds`。
  - `Registry.Snapshot()` 提供结构化只读快照供 `/api/admin/observability/overview` 消费（含 HTTP 总量/4xx/5xx/P95 与路由明细、助手/模型/LightRAG、PG 连接池与迁移数、Go 运行态）。
- **Tavily 指标补齐（`R7`）**：
  - `webSearchProviders` 与 `webFetchProviders` 补入 `"tavily"`；`internal/adapter/webfetch/tavily.go` 补齐 `RecordWebFetch("tavily", outcome)`（区分 `ok`/`empty_shell`/`ssrf_blocked`/`error`）。
- **本地 OTel-LGTM 与 ECS Compose 同步（`R9`）**：
  - `deploy/observability/otelcol-config.yaml` 抓取目标修正为 `host.docker.internal:8088`。
  - `deploy/observability/grafana/dashboards/xiaolanhe-overview.json`：Panel 1 改 `route`（无 `tier`）、Panel 4 改 `stage`（无 `component`）、Panel 6 改 `xiaolanhe_postgres_pool_*`、Panel 8 改 `xiaolanhe_http_requests_total` + `xiaolanhe_lightrag_requests_total`（零 `xiaolanhe_mysql_*`）。
  - `deploy/docker-compose.ecs-2g.yml` 保持 5 容器与原 `mem_limit`（`postgres:420m`、`redis:96m`、`lightrag:512m`、`searxng:256m`、`xiaolanhe:192m`），仅可选透传 `XLH_METRICS_TOKEN`、`XLH_OTEL_ENABLED`、`XLH_OTEL_EXPORTER_OTLP_ENDPOINT`（默认空/`false`）。

### 4. 只读观测 API 与防反压探针（AC5）
- 路由组 `/api/admin/observability`：**前置组级 `Cache-Control: no-store` 中间件**（位于 `httpauth.RequireRole(h.auth, auth.RoleAdmin)` 之前，保证 200/400/401/403/404 全部不可缓存）：
  - `GET /api/admin/observability/overview`
  - `GET /api/admin/observability/logs?level=all|info|warn|error&requestId=&traceId=&event=&limit=100`
  - `GET /api/admin/observability/traces?requestId=&traceId=&route=&status=all|ok|error&limit=50`
  - `GET /api/admin/observability/traces/:traceId`
- **具名依赖健康探针（与 `/readyz` 共用）**：
  - `cmd/xiaolanhe/main.go` 在 `if cfg.FlashSale.Enabled` 分支后统一构建具名探针切片（`postgres`、`redis`、`lightrag`，启用秒杀时追加 `rocketmq`），同时注册给 `/readyz`（保持既有 200/503 契约）与 `adminobs.Service`。
  - 单项探针超时 `1500ms`，整组总超时 `2s`（常量可注入测试覆盖）；结果缓存 `10s` TTL + `singleflight` 单飞合并；预检 `ctx.Err()`，组内使用 `context.WithoutCancel(ctx)` 保证单请求取消不中断同伴；单探针故障/超时仅标记该项 `status="unavailable"` + 受控 `errorClass`（`deadline`/`unavailable`），不阻断其余健康探针，且绝不透出原始 `err.Error()`。

### 5. 前端 `/admin/observability` 子页（AC1 AC5 AC6）
- `adminRoute.ts` 新增第 6 项 `observability`（「系统观测」），`AdminWorkspace.tsx` 补齐 `ICONS.observability`，`AdminTools.tsx` 通过 `React.lazy` 懒加载 `AdminObservabilityPage`。
- `api.ts` 新增 4 个只读客户端函数调用 `/api/admin/observability/*`（自动命中 `watchAdminDenials`，继承 `AdminGate` 401/403 降权复核与切号/离页中止）。
- 页面结构与交互：
  - 顶部状态条：标明「进程内实时缓冲 · 重启清空 · 已集中脱敏」、OTel 外部导出状态（仅「已开启 / 未开启」不暴露地址）、手动「刷新」按钮（零后台轮询，刷新当前激活 Tab 并保留筛选条件）。
  - Tab 按需加载（仅激活时拉取当前 Tab，避免进页三连并发）：
    1. **指标与健康（默认）**：覆盖全部 6 大观测域（HTTP、PostgreSQL 连接池与迁移、Redis 健康与连接池、LightRAG、助手/模型、Go 运行态）+ 环形缓冲占用与累计淘汰数（`droppedTotal`）；每项依赖健康卡片显示状态、延迟 ms、`checkedAt` 探测时间与受控 `errorClass`。
    2. **脱敏日志**：筛选栏支持 `level`（全部/INFO+/WARN+/ERROR）、`requestId`、`traceId`、`event` 输入 +「查询」+「清除筛选」；展示缓冲占用/淘汰数；每条日志的 `trace_id` 徽章可点击跳至 Tab 3 打开对应链路瀑布图，`request_id` 徽章可点击跳至 Tab 3 按 `requestId` 筛选并自动展开匹配链路。
    3. **链路追踪**：筛选栏支持 `status`（全部/成功/失败）、`route`、`requestId`、`traceId` 输入 +「查询」+「清除筛选」；展示缓冲占用/淘汰数；选中链路展开 Span 瀑布图（含耗时条、父子缩进、白名单属性、受控 `error.class` 与超限时的 `truncatedSpans` 提示），同时展示 `trace_id` 与 `request_id` 并提供「查看关联日志」（优先带 `traceId`，缺失时回退 `requestId`）及 `request_id` 快捷筛选日志按钮。
  - **四类状态明确区分**：
    - 冷启动空态（缓冲总数为 0）：提示「进程内缓冲暂无记录（重启会清空），业务请求到达后可点击刷新查看」。
    - 筛选无匹配空态（缓冲非空但筛选结果 0 条）：提示「当前筛选条件下无匹配记录」并提供一键「清除筛选」。
    - 链路已淘汰/未采样态（单链路查询 HTTP 404 或按 `requestId`/`traceId` 跳转无结果）：提示「该链路已从最近 100 条进程内缓冲淘汰或未纳入采样」并提供一键「返回最新链路 / 清除筛选」（不进入死循环重试）。
    - 5xx/超时/网络故障态：局部报错并允许原地「重试」，不阻塞其余管理子页；`reqSeqRef` + `AbortController` 丢弃迟到响应，主动取消不误报。
  - 响应式适配桌面 1280px 与窄屏 375px（卡片自适应网格、表格容器局部横向滚动，`scrollWidth <= innerWidth` 零页面级横向溢出）。

## 风险、安全、Agent 边界与回退

- **安全与权限**：所有 `/api/admin/observability/*` 均需管理员 Cookie 会话且全状态带 `no-store`；`GET /metrics` 维持独立 Bearer `XLH_METRICS_TOKEN` 且前端零接触；所有日志与 Span 经最外层递归脱敏与白名单收口。
- **Agent 边界**：不改变任何 Assistant Node/Agent 分类、工具集合、只读权限、迭代/时间/工具预算、记忆策略或提示词；仅在 `RecordError` 改为低基数 `error.class` 并移除 `steamprice` Span 中的用户查询原文。
- **ECS 资源与发布/回退**：`deploy/docker-compose.ecs-2g.yml` 零新增容器、零修改内存限额；无数据库 DDL 迁移，回退只需回滚单二进制镜像即可零损恢复。
- **保留迁移债务**：`internal/platform/metrics/registry.go` 中遗留 `xiaolanhe_mysql_*` 方法及对应单测继续保留以免引入无关破坏面，但 Grafana 面板与运行态全面切至 PostgreSQL。

## 变更追溯映射

| 计划变更 | 模块/归属 | 对应验收 |
|---|---|---|
| 最外层递归脱敏/上下文注入 `slog.Handler`、`LogRingBuffer(300)`、`TraceRingBuffer(100, inflight<=128, Root 预留, <=4MiB)`、`localRingSpanProcessor`（真实仓库属性白名单）、安全 `RecordError` | `internal/platform/telemetry` | AC2 AC3 AC4 |
| `http.go` 反馈白名单归一化日志、共享 `normalizeHTTPRoute` 的追踪与 HTTP 指标中间件、自观测/静态路径排除；`steamprice` 移除 `game.query` Span 属性 | `internal/entry`, `internal/adapter/steamprice` | AC2 AC3 AC4 AC5 |
| HTTP（内侧 `<=128` 唯一路由封顶）/ PG 池 / Go 运行态指标、`tavily` 白名单与 `Snapshot()`；`storage.Bundle` 池快照与迁移数；`webfetch/tavily` 埋点 | `internal/platform/metrics`, `internal/storage`, `internal/adapter/webfetch` | AC4 AC5 |
| 本地 `otelcol-config.yaml` 端口修正、`xiaolanhe-overview.json` 面板修复、`docker-compose.ecs-2g.yml` 可选 env 透传（零新增容器）及 `deploy/` 断言测试 | `deploy/observability`, `deploy/` | AC4 AC6 |
| 只读观测模块（`entity`/`usecase`/`presenter`/`entry`/`repository/runtime`）及 `cmd/xiaolanhe/main.go` 装配（共用具名探针与 OTLP 降级保留本地环） | `internal/adminobs`, `cmd/xiaolanhe` | AC2 AC5 AC6 |
| `/admin/observability` 路由、图标、懒加载三件套页面（含四类空/淘汰/错误态与 `request_id`/`trace_id` 双向联动）、`api.ts` 客户端与 Vitest 单测 | `frontend/xiaolanhe-web` | AC1 AC5 AC6 |
