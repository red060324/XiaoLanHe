# 验证计划

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|Go 单测（`-race`）|运行 `go test -race -count=1 ./internal/assistant/agent/eino/... -run TestTriage` 与 `go test -race -count=1 ./internal/assistant/usecase/... -run TestWebFallbackFreshness`|固定时钟 `2026-12-23` 注入 `【当前日期】`；`fallbackTriage` 命中 `最新`/`赛季`/`当前版本` 时追加 `2026`、已有 `2025`/`2026` 时不重复追加、超长输入截断至 `<= 100` 字符且保留年份；`stable` 不强塞年份且 `q_web_fallback` 继承 `preferRecent`|
|V2|PRE_MERGE|S2|Go 单测（`-race` + 本地 `httptest` 桩）|运行 `go test -race -count=1 ./internal/adapter/websearch/... ./internal/usecase/... ./internal/assistant/usecase/... ./internal/platform/telemetry/...`|覆盖 `Limit==0` 透传；Tavily 与 SearXNG 在 `recent` 下发 `time_range="month"`，`>= 2` 仅 1 次，`< 2` 放宽 1 次 `year` 并跨轮 URL 去重且不超 `limit`；第 2 轮超时/500 降级保留首轮结果且零 SearXNG 误降级；`ctx` 取消中止不发第 2 次并返回 `ctx.Err()`；`stable` 无 `time_range`；`TraceRingBuffer` 保留 `search.freshness`（`recent`/`stable`/`none`）|
|V3|PRE_MERGE|S3|Go 单测（`-race`）|运行 `go test -race -count=1 ./internal/assistant/usecase/... ./internal/adapter/eino/...`|覆盖 `PublishedAt` 全解析矩阵（RFC3339 `2026-11-20T10:00:00Z`、`2025-11-10`、`2023-05-10`、RFC1123、缺失 `""`、非法 `"not-a-date"`、远超当前时钟异常日期）；`preferRecent=true` 时近 90 天中英文资料排在 2023 旧文与 `/pl/` 之前、缺失与非法日期中性且高于 2023 旧文、`/play/` 与 `/en-us/` 与 `/zh-cn/` 不被降权；`preferRecent=false` 保持原域名权威顺序；`answerMessages` 输出 `published_at="..."` 且 `[1]..[K]` 规则不变|
|V4|PRE_MERGE|S4|Go 单测（`-race`）|运行 `go test -race -count=1 ./internal/assistant/usecase/... ./internal/adapter/webfetch/... ./cmd/xiaolanhe/...`|`recent` + `naive` 0 成功时兜底跳过 `/pl/` 仅调用 1 次 `fallbackFetcher`，命中转 `done`、失败仍保持 `degraded=false`；`naive` 已有命中或 `stable` 查询兜底调用 0 次；`cmd/xiaolanhe` 装配单测断言 `fastNaiveChain` 共享 `PageCache` 且 `RawMaxChars==cfg.WebFetch.RawMaxChars`、仅启用 `tavily` 时创建 `tavily`-only `fallbackFetcher`；`webfetch` 共享内存缓存验证无 8000 字截断污染|
|V5|PRE_MERGE|S5|本地仓库全门禁|运行 `make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check`、`make spec-drift`|离线评估套件、架构检查、全量 Go/Web 测试、规格一致性检查全部退出码 0|
|V6|ROLLOUT|S6|杭州 2G ECS 只读验证|合入部署后只读检查容器镜像 SHA、`restarts`、`oom`、`docker stats`、`/healthz`、`/readyz`|镜像与合并提交一致、`restarts=0`、`oom=false`、`xiaolanhe < 192MiB`、健康就绪探针均返回 200|

明确排除项：本期不触碰 PostgreSQL Schema 或迁移脚本，因此不运行 `make postgres-live`；不产生付费真实外部 API 调用（所有单测使用确定性 `httptest` 与假模型桩）；生产只读验证不读取 `.env`、不登录生产管理员账号。
