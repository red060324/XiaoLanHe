# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|为 `TriageNode` 注入可测当前日期（`【当前日期】`），完善 `triageInstruction` 与 `fallbackTriage`（补齐赛季/当前版本词、不重复追加年份、守 100 字符上限），使 `q_web_fallback` 继承 `preferRecent` 并补齐单测|
|T2|PRE_MERGE|AC2|V2|扩展向后兼容的 `WebSearchOptions` 契约（`Limit==0` 亦透传），打通 `ParallelRetriever`、`WebAdapter`、`FallbackSearch`、`TavilySearch`、`SearXNG` 的 `freshness -> time_range` 透传、`< 2` 条去重放宽与第 2 轮非取消降级，并在 `trace_ring.go` 放行 `search.freshness` 补齐单测|
|T3|PRE_MERGE|AC3|V3|全链路透传 `PublishedAt` 与检索分至 `Evidence` 及 `ModelNodes.answerMessages`，实现 `RankAndCapWebEvidenceWithFreshness`（权威日期解析、综合分排序、缺失/非法中性、精准首段外语路径降权、`> 365` 天陈旧淘汰）与 `prompts/synthesis.md` 时效约束并补齐单测|
|T4|PRE_MERGE|AC4|V4|在 `cmd/xiaolanhe` 抽出可测装配函数为 `fastNaiveChain` 接入共享 Redis `PageCache`（对齐 `RawMaxChars`）并在启用 `tavily` 时装配独立 `tavily`-only `fallbackFetcher`，在 `UnifiedAssistant.enrichTopWebEvidence` 实现 `recent` + `naive` 0 命中单篇非外语 URL 有界（`4.5s`）兜底并补齐单测|
|T5|PRE_MERGE|AC5|V5|执行受影响包 `go test -race`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check` 并完成独立 Code Diff Review|
|T6|ROLLOUT|AC1 AC2 AC3 AC4|V6|用户批准合并 PR 并触发杭州 2G ECS 自动部署后，执行只读线上验收（镜像、重启/OOM、内存、`/healthz`、`/readyz`）|

顺序与依赖：`T1` 与 `T2` 可并行实施；`T3` 依赖 `T2` 的 `WebSearchItem.Score`/`PublishedAt` 透传；`T4` 依赖 `T3` 的 `preferRecent` 与外语路径判定辅助函数；`T5` 依赖 `T1`–`T4` 全部完成；`T6` 依赖用户显式批准合并 PR。后续工作（管理后台 `/admin/eval` 评测工作台）按独立规格立项。
