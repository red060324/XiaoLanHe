# 设计方案

## 1. 节点、契约与分层边界（Clean Architecture）

本次严格沿既有分层边界演进，不新增 Agent，不改变助手严格只读属性，不新增容器或数据库迁移：

- **WebSearch 层（AC1、AC4）**：
  - `internal/usecase/search.go`：
    - `WebSearchOptions` 新增 `IncludeRawContent bool`（默认 `false`），按调用场景显式决定是否请求全文 Markdown。
    - `WebSearchItem` 新增可选字段 `RawContent string`（与 `Snippet`/`Summary`/`EffectiveExcerpt()` 隔离，避免污染 `T4` `SearchWebDetailed` 工具 JSON）。
  - `internal/adapter/websearch/tavily.go`：
    - `NewTavilySearch` 零值默认 `maxResults` 由 `5` 对齐至 `8`（与 `internal/adapter/websearch/searxng.go`、`config.go` 一致）。
    - `maxTavilyResponseBytes` 由 `2 << 20` 调整为 `4 << 20`（4 MiB 硬上限，保护 192 MiB 容器内存）。
    - 仅当 `opts.IncludeRawContent == true` 时，`searchOnce` 请求体携带 `"include_raw_content": "markdown"`；若开启 `include_raw_content` 时响应超过 `4 MiB` 硬上限，自动以 `IncludeRawContent=false` 单次降级重试一次（避免误触发 `FallbackSearch` 切到 SearXNG）。
    - 解析响应 `RawContent string`（`json:"raw_content"`），执行空白规范化、反爬/JS 空壳检测（命中 Cloudflare/JS 提示且有效字符 `< 800` 或正文 `< 250` runes 时视为空，丢弃空壳不误入证据），有效正文截断至 `<= 2500` runes 存入 `WebSearchItem.RawContent`。
  - `internal/assistant/agent/eino/retrievers.go`：
    - `WebAdapter.SearchWebWithOptions`（供 `T2`/`T3` 使用）：显式传入 `IncludeRawContent: true`；构造证据时优先取 `strings.TrimSpace(item.RawContent)`（若非空），否则回落 `item.EffectiveExcerpt()`；保留 `Source: item.Source`（Tavily 为 `"tavily"`，SearXNG 为具体引擎或 `"searxng"`）。
    - `WebAdapter.SearchWebDetailed`（供 `T4` ReAct 工具使用）：保持 `IncludeRawContent: false`（线上不下载无用多 MiB `raw_content`，不增加 `192m` 堆压力），继续返回短 `item.EffectiveExcerpt()`。
  - `internal/assistant/usecase/parallel_retrieval.go` & `internal/assistant/usecase/unified.go`：
    - `RetrievalOutcome` 增加 `WebDegraded bool`；在 `ParallelRetriever` 中按 `src := strings.ToLower(strings.TrimSpace(item.Source))` 判断，仅当 `src != "" && src != "tavily" && src != "web"` 时置 `webDegraded = true`（`TavilySearch` 标 `"tavily"`，测试/默认桩标 `"web"` 均不误判，`SearXNG` 标引擎名或 `"searxng"` 准确识别）；`entity.Evidence.Source` 保持 `"web"` 不破坏重排与引用契约。
    - `mergeRetrievalOutcomes`（`unified.go`）显式传播 `merged.WebDegraded = base.WebDegraded || retry.WebDegraded`，确保 `r1-web-fallback` 与 `r2-replan` 阶段发生 SearXNG 降级时不会丢失。
- **WebFetch 批量提取、强盾跳过与方案 A 热路径（AC2）**：
  - `internal/adapter/webfetch/ssrf.go`：
    - 将 `ErrInsufficientContent` 升级为类型化哨兵错误（实现 `Error() string` 返回原精确文案 `"extracted web page content insufficient or JS shell"`，并实现 `TelemetryErrorClass() string { return "empty_shell" }`），保持 `errors.Is(err, ErrInsufficientContent)` 完全向后兼容。
  - `internal/adapter/webfetch/naive.go`：
    - 将硬编码 `XiaoLanHeReadOnlyBot/1.0` UA 替换为标准现代浏览器请求头（标准 Chrome UA + `Accept` / `Accept-Language` / `Sec-Fetch-Mode: navigate` / `Upgrade-Insecure-Requests: 1`）。
    - 包内复用 `isAntiBotOrJSShell`，供 `TavilyFetcher.Fetch`（单篇）与 `TavilyFetcher.FetchBatch`（批量）统一过滤反爬空壳。
  - `internal/adapter/webfetch/tavily.go`：
    - 单篇 `Fetch` 补齐 `isAntiBotOrJSShell(title, markdown)` 校验，命中空壳记 `RecordWebFetch("tavily", "empty_shell")` 并返回 `ErrInsufficientContent`。
    - 新增 `FetchBatch(ctx context.Context, rawURLs []string) (map[string]PageContent, error)`：
      - 对每个输入 URL 独立执行 `ValidatePublicURL`（fail-closed per URL，非法 URL 记 `RecordWebFetch("tavily", "ssrf_blocked")` 并跳过，不影响同批合法 URL；若全部被阻断返回 `ErrBlockedURL` 且 0 HTTP 请求）。
      - 按 `parsed.String()` 对合法 URL 去重并硬上限截断至 `maxBatchURLs = 2`，打包为单次 `POST /extract`（`"urls": validURLs`, `"format": "markdown"`）。
      - 结果匹配采用三层确定性策略（保留原 `rawURL` 作为返回 map 的 key）：① 规范化 `scheme + lowercase host + trimmed path + query` 精确匹配；② 同规范化但去掉 `www.` 前缀匹配；③ 安全单未匹配同站回落（当 `len(validURLs) == 1 && len(payload.Results) == 1`，或剩余恰 1 个未匹配请求与 1 个未匹配结果共享同一去 `www.` 主机/注册域时，完整兼容 `ea.com/games/... -> ea.com/en-us/games/...` 等 HTTP 301 重定向）。
      - 逐条过滤 `isAntiBotOrJSShell` 与 `< minValidChars`；网络/HTTP 失败记 `RecordWebFetch("tavily", "error")`，有效命中记 `RecordWebFetch("tavily", "ok")`，零有效结果记 `RecordWebFetch("tavily", "empty_shell")` 并返回 `ErrInsufficientContent`。
  - `internal/adapter/webfetch/chain.go`：
    - 新增可选 `BatchFetcher` 内部接口（`FetchBatch(ctx, []string) (map[string]PageContent, error)`）及 `ChainFetcher.FetchBatch(ctx, rawURLs []string) (map[string]PageContent, error)`：
      - 记录单条 `assistant.web_fetch` OTel span（`fetch.provider`、`fetch.cache_hit`、`fetch.truncated` 与 `telemetry.RecordError`）。
      - 先逐 URL 执行 `ValidatePublicURL`（全被阻断直接返回 `ErrBlockedURL`，0 缓存/0 stage 调用），按 `parsed.String()`（与单篇 `ChainFetcher.Fetch` 严格同 key 以共享缓存）查共享 Redis `PageCache`，命中直接回填到结果 map（key 为调用方原 `rawURL`）；重复规范化 miss URL 去重并限制最多 `maxBatchURLs = 2` 个 miss URL 进入下游 stage。
      - 对每个配置 stage：若实现 `BatchFetcher` 则单次调用 `FetchBatch`，否则回落逐 URL 调用 `stage.fetcher.Fetch`（兼容 `stubFetcher` 等仅实现 `Fetcher` 的 stage）；注：批量 miss 已合并为最多 2 URL 的单次请求，因此跳过逐 URL `singleflight` 并在命中后立即以 `context.WithoutCancel(ctx)`（`2s` 超时）best-effort 截断至 `c.rawMaxChars` 写回共享 `PageCache`（仅写有效非空壳正文）。
      - 若最终至少 1 篇命中（缓存或实时），返回非空 map（以调用方原 `rawURL` 为 key）与 `err == nil`（部分成功不整体失败）；若全部未命中则返回最后一次错误（空壳时为 `ErrInsufficientContent` → `empty_shell`）。
  - `internal/assistant/usecase/source_authority.go` & `internal/assistant/usecase/unified.go`：
    - 新增 `isUnfetchableShieldHost(rawURL string) bool`（初期覆盖已知对非真人浏览器全 403 且无长文攻略价值的 `steamdb.info`），在 `enrichTopWebEvidence` **选取 `targetIndices` 之前**过滤掉（同时在 Tavily 批量路径下跳过首段非优先外语路径），确保 `2` 个名额全部留给可抓取的高权威页面（被跳过的 `steamdb.info` 仍保留搜索摘要和引用链接）。
    - 新增可选接口 `BatchWebPageFetcher{ FetchPages(ctx context.Context, urls []string) (map[string]WebPageDocument, error) }`（`WebPageFetchAdapter` 实现，无破坏性兼容既有 `WebPageFetcher`）。
    - 方案 A 热路径路由（`enrichTopWebEvidence(ctx, evidence, preferRecent, webDegraded, emit)`）：
      - 放开 `unified.go` 外层调用门禁，去掉 `preferRecent &&` 限制（改为 `(a.fastFetcher != nil || a.fallbackFetcher != nil) && a.config.WebEnabled`），确保方案 A 同时覆盖 `stable` 与 `recent` 全场景。
      - 函数内计算 `useTavilyBatch := a.fallbackFetcher != nil && !webDegraded`，若 `(!useTavilyBatch && a.fastFetcher == nil) || len(evidence) == 0` 直接返回（避免 `webDegraded=true` 且无 `fastFetcher` 时发出虚假 `r1-fast-read` 降级事件）。
      - 凡正文已 `>= 600` runes（如 Tavily `include_raw_content` 直接返回的有效正文）均自动跳过，不产生任何 `web_fetch` 调用；若所有候选均已有正文，直接返回不发无谓的 `read_page` 提示。
      - 对仍 `< 600` runes 的前 2 个有效高权威候选：
        - **分支 1（`useTavilyBatch == true`）**：**不跑 `fastNaiveChain`**（消除 2.2s 跨境超时红 bar），直接以 `4.5s` 总超时调用 1 次 `BatchWebPageFetcher.FetchPages`（若 `fallbackFetcher` 仅实现单篇 `WebPageFetcher`，则在同一 `4.5s` 预算下按序对 `targetIndices` 最多 2 篇调用 `FetchPage`），命中即更新正文并将进度更新为 `done`（`Count: enriched`）。
        - **分支 2（`useTavilyBatch == false`，即无 Tavily 或 `webDegraded == true`）**：回落既有的 `fastNaiveChain` 并发本地抓取（2.5s 超时，零费用兜底）。
      - 同步更新 `internal/assistant/usecase/source_authority_test.go` 中旧假设单测（`TestEnrichTopWebEvidenceRecentFallback`），验证方案 A 在 `preferRecent=false/true` 与 `webDegraded=false/true` 下的准确路由。
- **遥测低基数 `empty_shell` 分类（AC3）**：
  - `internal/platform/telemetry/telemetry.go`：`validErrorClasses` 新增 `"empty_shell": true`；`ErrorClass(err)` 优先通过 `errors.As` 检查可选接口 `interface{ TelemetryErrorClass() string }` 并经 `sanitizeErrorClassLabel` 校验（非白名单值折叠为 `"internal_error"`），同时保留文本兜底匹配 `"content insufficient"` / `"js shell"` / `"insufficient readable content"` / `"anti-bot shell"` → `"empty_shell"`，零 `telemetry -> webfetch` 依赖。
- **全场景官网优先与免费召回扩容（AC4）**：
  - `internal/assistant/agent/eino/triage_node.go`：在 `<query_strategy>` 补齐全场景（覆盖 `stable` 与 `recent`）官网优先双语规则：海外原生游戏规划 2 条子查询时第 1 条使用英文官方名 + 官方/权威词（如 `official patch notes` / `official guide` / `wiki`），第 2 条使用中文或补充维度词；国产原生游戏使用中文官方名 + 官方公告/百科词。
  - `internal/config/config.go`（`XLH_SEARCH_MAX_RESULTS` 默认 `5 → 8`）、`internal/adapter/websearch/{tavily.go,searxng.go}`（构造零值默认 `5 → 8`）、`deploy/docker-compose.ecs-2g.yml`（`${XLH_SEARCH_MAX_RESULTS:-8}`）、`deploy/ecs-2g.env.example`（`=8`）、`.env.example`（`=8`），并同步更新 `internal/config/config_test.go` 与 `deploy/observability_config_test.go` 静态对齐断言。
- **前端 T2/T4 折叠栏文案区分（AC5）**：
  - `frontend/xiaolanhe-web/src/components/ChatMessageList.tsx`：
    - `SearchProgressPanel` 新增 `deepSearch: boolean`（调用处传 `Boolean(message.deepSearch)`，自动兼容 `undefined`）与 `hasWebSource: boolean`（调用处传 `citations.some((c) => c.source === 'web')`）。
    - 定义确定性联网判断 `hasWebSearch = hasWebSource || grouped.webQueries.length > 0 || steps.some((s) => s.phase === 'read_page' || s.stepId === 'r1-web-fallback' || /联网/.test(s.title))`：使纯本地 T1（`t1-catalog` 且无 `web` citation）稳定判 `false`，而 T2 `raw_content` 命中直出（无 `r1-fast-read`、无 `read_page`，但有 `web` citation）稳定判 `true`。
    - `pageCount` 仅对 `step.phase === 'read_page' && step.status === 'done'` 累加 `step.count && step.count > 0 ? step.count : 1`（排除 `degraded` 与 `count: 0`）。
    - 文案矩阵：
      - `deepSearch=true`：`aria-label="深度思考过程"`；`isRetrieving` →「正在深度思考…」；`isStreaming` →「已深度思考」；完成 → `pageCount > 0 ? "已深度思考 · 查阅 ${pageCount} 篇网页" : "已深度思考"`。
      - `deepSearch=false`（含 `undefined`）：`aria-label="资料检索过程"`；`isRetrieving` →「正在检索资料…」；`isStreaming` → `hasWebSearch ? "已联网检索" : "已完成资料检索"`（流式到完成零闪烁）；完成 → `hasWebSearch ? (pageCount > 0 ? "已联网检索 · 查阅 ${pageCount} 篇网页" : "已联网检索") : "已完成资料检索"`。

## 2. 预算、取消、安全与可观测性

- **内存与延迟**：`T4` 显式关闭 `IncludeRawContent` 不下载无用正文；`T2`/`T3` 单条 `raw_content` 截断 `<= 2500` runes、单次 Tavily 响应硬上限 `4 MiB`（超限自动无正文单次退回），在 `xiaolanhe` `192m` 内存限额内保持安全余量；方案 A 消除普通模式 2.2s 的 `naive` 跨境超时，端到端首字延迟明显下降。
- **SSRF 安全**：批量 `/extract` 与单篇抓取均逐条通过 `ValidatePublicURL` fail-closed 预校验，单条恶意/内网 URL 仅被自身阻断，不影响同批合法 URL 也不污染缓存；全阻断批次直接返回 `ErrBlockedURL` 且 0 外部调用。
- **可观测性**：`error.class` 新增受控低基数 `empty_shell`（非白名单自定义值经 `sanitizeErrorClassLabel` 折叠为 `"internal_error"`）；零新增高基数 Prometheus 标签。

## 3. AC 映射

- AC1 → `internal/usecase/search.go`、`internal/adapter/websearch/tavily.go`、`internal/assistant/agent/eino/retrievers.go`
- AC2 → `internal/adapter/webfetch/{ssrf.go,naive.go,tavily.go,chain.go}`、`internal/assistant/agent/eino/retrievers.go`、`internal/assistant/usecase/{parallel_retrieval.go,source_authority.go,unified.go}`、`cmd/xiaolanhe/main.go`
- AC3 → `internal/adapter/webfetch/ssrf.go`、`internal/platform/telemetry/telemetry.go`
- AC4 → `internal/assistant/agent/eino/triage_node.go`、`internal/config/{config.go,config_test.go}`、`internal/adapter/websearch/{tavily.go,searxng.go}`、`deploy/{docker-compose.ecs-2g.yml,ecs-2g.env.example,observability_config_test.go}`、`.env.example`
- AC5 → `frontend/xiaolanhe-web/src/components/{ChatMessageList.tsx,ChatMessageList.test.tsx}`
- AC6 → 全量 `-race`、Vitest、`make web-build`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check`
