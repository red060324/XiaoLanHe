# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|在 `WebSearchOptions` 增加 `IncludeRawContent` 开关与 `WebSearchItem.RawContent`，在 `TavilySearch` 按需启用 `include_raw_content: "markdown"`（`4 MiB` 上限与超限无正文重试、空壳过滤、单条 `<= 2500` runes），在 `WebAdapter.SearchWebWithOptions` 开启并优先消费有效 `RawContent`、保持 `SearchWebDetailed` 关闭不膨胀并补齐单测|
|T2|PRE_MERGE|AC2|V2|实现 `TavilyFetcher.FetchBatch` 与 `ChainFetcher.FetchBatch`（最多 2 URL、逐条 SSRF 校验与全阻断隔离、共享 Redis `PageCache` 同 key + `context.WithoutCancel` 写入、非批量 stage 逐篇回落、301 同站重定向与规范化 URL 匹配、部分成功与空壳过滤、单篇 `Fetch` 空壳过滤）、`NaiveFetcher` 浏览器 UA 修正、`ParallelRetriever`/`mergeRetrievalOutcomes` 保留 `WebDegraded` 及 `enrichTopWebEvidence` 全场景方案 A 路由（跳过 `steamdb.info` 与 `/pl/`，Tavily 可用且未降级时跳过 `naive` 直走批量 2 URL 提取）并更新/补齐单测|
|T3|PRE_MERGE|AC3|V3|将 `webfetch.ErrInsufficientContent` 升级为实现 `TelemetryErrorClass() string` 的类型化错误，在 `internal/platform/telemetry/telemetry.go` 增补低基数 `empty_shell` 错误分类（`errors.As` + `sanitizeErrorClassLabel`，零反向依赖）并补齐 `telemetry` 与 `webfetch` 双侧单测|
|T4|PRE_MERGE|AC4|V4|更新 `triage_node.go` `<query_strategy>` 全场景官网优先双语规划规则，将 `XLH_SEARCH_MAX_RESULTS` 默认值从 `5` 调整为 `8`（同步更新 `config.go`、`config_test.go`、`tavily.go`/`searxng.go` 默认值、`docker-compose.ecs-2g.yml`、`ecs-2g.env.example`、`.env.example` 与 `deploy/observability_config_test.go` 对齐断言）并验证静态检查|
|T5|PRE_MERGE|AC5|V5|更新 `ChatMessageList.tsx` 透传 `deepSearch` 与 `hasWebSource`，严格区分普通 `T2`/`T3`（含 `undefined`、T1 本地 vs T2 `raw_content`、流式与完成态零闪烁）与深度搜索 `T4` 折叠栏文案及 `aria-label`，修正 `pageCount` 仅对 `read_page` `done` 步骤按 `step.count > 0 ? step.count : 1` 累加并补齐 `ChatMessageList.test.tsx` 单测|
|T6|PRE_MERGE|AC6|V6|执行受影响 Go 包 `-race`、全量 Vitest、`make web-build`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check` 并完成独立 Code Diff Review|
|T7|ROLLOUT|AC1 AC2 AC3 AC4 AC5|V7|用户批准合并 PR 并触发杭州 2G ECS 自动部署后，执行只读线上验收（镜像、重启/OOM、内存、`/healthz`、`/readyz` 与前端文案标记）|

顺序与依赖：`T1`、`T3`、`T4`、`T5` 互不冲突可并行；`T2` 依赖 `T1` 的 `RawContent` 与 `T3` 的 `ErrInsufficientContent`/`empty_shell` 分类语义；`T6` 依赖 `T1`–`T5` 全部完成；`T7` 依赖用户显式批准合并 PR。后续工作（管理后台 `/admin/eval` 评测工作台）按独立规格立项。
