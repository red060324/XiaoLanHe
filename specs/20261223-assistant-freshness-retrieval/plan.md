# 设计方案

## 1. 节点与 Agent 边界（Clean Architecture）

本次严格沿既有分层边界演进，不新增 Agent，不改动 T4 `ReActDeepSearchAgent` 工具契约，不改变助手严格只读属性，也不引入任何数据库或外部容器变更：

- **Nodes（单次确定性/结构化调用）**：
  - `TriageNode`（`internal/assistant/agent/eino/triage_node.go`）：新增 `now func() time.Time`（默认 `time.Now`，通过 `WithClock` 注入）。输入模板前置 `【当前日期】%s`；`triageInstruction` 增加时效查询年份锚点约束；`fallbackTriage` 补充 `"赛季"`、`"当前版本"`、`"season"` 至 `isRecent` 关键词，当命中时效词且文本不含 4 位 `20xx` 年份时，先将基串截断至 `<= 95` 字符再追加 `" " + year`（保证 `<= 100` 字符上限且年份不被截断）。
  - `ModelNodes`（`internal/adapter/eino/nodes.go`）与 `prompts/synthesis.md`：在 `answerMessages` 中为含 `PublishedAt` 的外网证据追加 `published_at=%q`；`prompts/synthesis.md` 增加时效对比规则（优先最新已证实版本，证据滞后于 `【当前日期】` 时明确标注证据日期）。
- **Contracts & UseCase**：
  - `internal/usecase/search.go`：
    - `WebSearchItem` 增加可选字段 `Score float64`。
    - 新增 `WebSearchOptions{Limit int, Freshness string}`（`Freshness` 规范化为 `""` / `"stable"` / `"recent"`，不暴露任何 provider 专属字段如 `time_range`）。
    - 新增可选接口 `WebSearchOptionsClient{ SearchWithOptions(ctx, query, opts) (WebSearchResult, error) }` 与 `WebSearch.RunWithOptions(ctx, query, opts)`；`RunWithOptions` **无条件**检查 `WebSearchOptionsClient`（即使 `opts.Limit == 0` 也不绕过），由下游在 `opts.Limit <= 0` 时套用默认条数上限；未实现扩展接口的旧客户端平滑回落至 `RunWithLimit` / `Search`。
  - `internal/usecase/agent.go` 与 `internal/assistant/entity/agent.go`：为 `Evidence` 增加可选字段 `PublishedAt string`；`EvidenceStore.Add` 规范化 `strings.TrimSpace(item.PublishedAt)`。
  - `internal/assistant/usecase/parallel_retrieval.go`：新增可选接口 `FreshnessWebRetriever{ SearchWebWithOptions(ctx, query, freshness string) ([]legacy.Evidence, error) }`；当 `r.web` 实现该接口时传入 `cur.unit.Freshness`（否则回落 `r.web.SearchWeb`），并透传 `item.PublishedAt` 与 `item.Score`。
  - `internal/assistant/usecase/source_authority.go`：保留 `RankAndCapWebEvidence(evidence, maxWebItems, maxPerDomain)` 签名不变，新增 `RankAndCapWebEvidenceWithFreshness(evidence, maxWebItems, maxPerDomain, preferRecent, now)`（对应 AC3）：
    - **权威日期解析 `parsePublishedAt(raw, now)`**：依次尝试 `time.RFC3339Nano`、`time.RFC3339`、`2006-01-02 15:04:05`、`2006-01-02`、`time.RFC1123Z`、`time.RFC1123`、`Mon, 02 Jan 2006 15:04:05 GMT`。计算 `ageDays = now.Sub(ts).Hours() / 24`；若 `ageDays < -7`（远超当前时钟的异常脏日期）或不可解析，一律视为缺失/中性，**绝不用标题/URL 中的年份覆盖有效 `PublishedAt`，也不因游戏标题含发行年份而惩罚缺失日期项**。
    - **精准语种路径识别 `isNonPreferredLocaleURL(rawURL)`**：解析 URL 路径并去掉首尾 `/`，仅当第 1 路径段 `segments[0]` 规范化（`strings.ToLower` + `_`→`-`）后精确命中非中英 ISO 语种码白名单（`pl`、`de`、`fr`、`es`、`pt`、`it`、`ru`、`ko`、`tr`、`nl`、`sv`、`ja` 及对应地区变体如 `pt-br`、`es-mx`、`de-de`、`fr-fr`、`pl-pl`）时返回 `true`；`/en`、`/en-us`、`/zh`、`/zh-cn`、`/zh-tw`、`/zh-hans`、`/zh-hant`、`/play`、`/platform`、`/games/pl/...` 与空路径均返回 `false`。
    - **`preferRecent == true` 综合排序**：
      - 时效分 `recencyAdjust`：`-2 <= ageDays <= 90` 为新鲜（`+0.35`）、`90 < ageDays <= 180` 为较新（`+0.15`）、缺失/非法/异常超前日期（`ageDays < -7`）及 `-7 <= ageDays < -2` 视为中性（`0.0`）、`180 < ageDays <= 365` 为偏旧（`-0.20`）、`ageDays > 365` 为明确陈旧（`-0.55`）。
      - 综合排序分 `rankScore = ev.Score + recencyAdjust - nonPreferredLocalePenalty`（其中 `ev.Score = clamp01(blendAuthorityScore(base, authScore))` 始终钳制在 `[0, 1]`；命中非优先外语路径扣 `0.35`）。
      - `preferRecent == true` 按 `rankScore` 降序（同分再按 `tier` 升序、`contentRunes` 降序、`origIdx` 升序）排序，使近 90 天英文/中文媒体可胜过 2025/2023 陈旧或 `/pl/` 官方页。
      - 统计 `freshPreferredNonSEOCount`（仅计 `tier <= AuthorityTierGeneral && !nonPreferredLocale && hasValidDate && ageDays >= -2 && ageDays <= 180`）；当 `freshPreferredNonSEOCount >= 2` 时，淘汰明确陈旧（`hasValidDate && ageDays > 365`）条目。
      - `preferRecent == false` 完全沿用原 `tier` 优先逻辑，行为零变化。
  - `internal/assistant/usecase/unified.go`：
    - `UnifiedAssistant` 新增可注入 `now func() time.Time`（默认 `time.Now`，`WithClock` 注入）与 `WithFallbackWebFetcher(fetcher WebPageFetcher)`。
    - 计算 `preferRecent := unitsPreferRecent(decision.Units)`；本地零命中兜底 `q_web_fallback` 继承 `freshness = "recent"`（当 `preferRecent`）或 `"stable"`（非 `preferRecent`），避免误限经典攻略。
    - 传递 `PublishedAt` 至 `legacy.Evidence`（覆盖主路径及 T1/T4 复用处）。
    - `enrichTopWebEvidence` 接收 `preferRecent bool`：先按原逻辑跑 `fastFetcher`（最多 2 篇，2.5s 超时）；仅当 `preferRecent && enriched == 0 && a.fallbackFetcher != nil && ctx.Err() == nil` 时，从既定 `targetIndices` 中顺序挑选第 1 篇 `!isNonPreferredLocaleURL(out[idx].URL)` 的候选，以独立 `4.5s` 超时调用 `a.fallbackFetcher.FetchPage(fbCtx, targetURL)`（单篇），命中则写入正文、更新 `enriched=1`；待全部尝试结束后再统一发出最终 `r1-fast-read` 进度事件（`done` 或 `degraded`），兜底失败不置 `degraded=true`。
- **Adapters & Wiring**：
  - `internal/adapter/websearch/tavily.go`：实现 `SearchWithOptions`；填充 `WebSearchItem.Score = clamp01(r.Score)`。当 `opts.Freshness == "recent"` 时首轮发 `"time_range": "month"`；若首轮 HTTP 200 且 `len(items) < 2` 且 `ctx.Err() == nil`，在剩余 `ctx` 期限内用 `"time_range": "year"` 执行最多 1 次放宽补查，跨轮按 URL 去重合并并截断至 `limit`；若第 2 轮返回错误，仅在 `errors.Is(ctx.Err(), context.Canceled)` 时向上返回 `ctx.Err()`，其余错误/超时一律降级返回首轮 HTTP 200 结果且 `err == nil`（保护首轮结果、绝不误触 `FallbackSearch` 切换 SearXNG）。
  - `internal/adapter/websearch/searxng.go`：实现 `SearchWithOptions`，采用与 Tavily 完全一致的 `month` → `< 2` 条放宽 `year`、跨轮去重及第 2 轮非取消错误降级保留首轮结果的语义。
  - `internal/adapter/websearch/fallback.go`：实现 `SearchWithOptions`，无条件经 `WebSearchOptionsClient` 透传 `opts`（即使 `opts.Limit == 0`），并在 `assistant.web_search` span 记录规范化低基数属性 `search.freshness`（固定枚举 `"recent"`、`"stable"`、`"none"`）。
  - `internal/platform/telemetry/trace_ring.go`：在 `allowedSpanAttrs` 白名单增加 `"search.freshness": true`，确保 `/admin/observability` 链路详情可见该低基数属性。
  - `internal/assistant/agent/eino/retrievers.go`：`WebAdapter` 实现 `SearchWebWithOptions(ctx, query, freshness)`，保留 `item.PublishedAt` 与 `item.Score`（`<= 0` 时默认 `0.5`）。
  - `cmd/xiaolanhe/main.go`：抽出可测装配辅助函数 `buildAssistantWebFetchers(cfg, cache, naiveFetcher, tavilyFetcher)`：
    - `chainFetcher` 与 `fastNaiveChain` 共享同一 `pageCache`（`webfetch.NewRedisPageCache`）且统一 `RawMaxChars: cfg.WebFetch.RawMaxChars`（消除 8000 字截断污染 `T4` 缓存）；
    - 仅当 `cfg.WebFetch.Enabled && tavilyFetcher != nil` 且 `cfg.WebFetch.CrawlerImpls` 含 `"tavily"` 时，构造独立的 `tavily`-only `webfetch.NewChainFetcher`（`Impls: []string{"tavily"}`、共享 `pageCache` 与 `RawMaxChars`）挂入 `WithFallbackWebFetcher`（0ms 重跑 `naive`，整段 `4.5s` 专供缓存检查 + Tavily Extract）；否则 `fallbackFetcher` 为 `nil`。

## 2. 预算、取消、降级与可观测性

- **预算控制**：`T2_RESEARCH` 模型调用上限不变；`Tavily`/`SearXNG` 稀疏放宽仅在 `< 2` 条结果时触发最多 1 次，且受原有 `WebTimeout` 上下文约束；`recent` 精读兜底最多 1 篇、独立 `4.5s` 超时、绝不重跑 `naive`，受外层 `XLH_ASSISTANT_TOTAL_TIMEOUT=30s` 约束。
- **取消传播**：所有新增调用严格继承 `ctx`（`SearchWithOptions`、稀疏放宽、`fallbackFetcher.FetchPage`），客户端断开立即中止且 `context.Canceled` 原样返回。
- **可观测性**：`assistant.web_search` span 仅增低基数属性 `search.freshness`（`"recent"`/`"stable"`/`"none"`）并加入 `TraceRingBuffer` 白名单，绝不记录查询原文或网页正文；不新增任何高基数 Prometheus 标签。

## 3. AC 映射

- AC1 → `triage_node.go`（`WithClock`、`【当前日期】`、`triageInstruction`、`fallbackTriage`）、`unified.go`（`q_web_fallback` 继承 `preferRecent`）
- AC2 → `internal/usecase/search.go`、`tavily.go`、`searxng.go`、`fallback.go`、`trace_ring.go`、`retrievers.go`、`parallel_retrieval.go`
- AC3 → `internal/usecase/agent.go`、`internal/assistant/entity/agent.go`、`evidence.go`、`retrievers.go`、`source_authority.go`、`unified.go`、`nodes.go`、`prompts/synthesis.md`
- AC4 → `unified.go`、`cmd/xiaolanhe/main.go`
- AC5 → 全量单测、`-race`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check`
