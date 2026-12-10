# 联网多源搜索（火山方舟 + SearXNG）、LobeChat 式两层网页抓取、Deep Search 与全量 Agent 参数调优 Spec

- Status: `APPROVED`
- Owner: red060324
- Source: 2026-12-08 ~ 2026-12-10 架构调研与参数盘点确认（火山方舟联网搜索 API + SearXNG 降级、`naive -> ark` 两层网页抓取责任链 + 搜索摘要保底、`50000/7000/2500` 自适应大网页定向摘录、`T4_DEEP_SEARCH` 多轮循环、可折叠检索轨迹、结构化网页引用及现有 4 项 Agent 参数隐患修复）
- Branch: `codex/unified-agent-evolution`
- Mode: `FULL`
- Extends unified 4-tier Assistant architecture in:
  `../20261207-unified-agent-evolution/spec.md`

## Goal

在现有统一自适应游戏助手（`T0 ~ T3`）之上，落地对标成熟开源项目（`LobeChat`、`open_deep_research`、`Claude Code WebFetch`、`Perplexity Pro`）的**全链路联网深度搜索（Deep Search）、零容器两层网页抓取、交互式网页引用能力**，并同步修复盘点出的 **4 项存量 Agent 参数配置隐患**：

1. **搜索层双驱动**：主走 **`火山方舟 Responses API web_search`（`XLH_VOLC_ARK_API_KEY`）** + 本地 **`SearXNG` 自动降级兜底**，区分快搜（`5s` / `Top 5`）与深搜（`8s` / `Top 8`）；
2. **抓取与大网页处理层（零额外爬虫容器）**：实现 LobeChat 同款 **`naive`（Go 原生 SSRF 防护 + Readability 正文清洗转 Markdown，`4s`） → `ark`（火山方舟 `web_fetch` 云端抓取，`8s`）** 两层责任链，两层均失败时平滑回退到搜索结果的 `Summary/Snippet` 保底；清洗后正文按 **`≤ 7,000` 字直通、`7,001 ~ 50,000` 字按子问题定向摘录至 `2,500` 字** 处理（零分词库、零临时切块、零 Reranker）；
3. **有界多轮 Deep Search（`T4_DEEP_SEARCH`）**：前端「深度搜索」开关显式触发（`deepSearch=true`），独立享有 `75s` 总预算、最多 `3` 轮迭代、每轮最多精读 `3` 页、单次问答总计最多精读 `6` 页且严格限定仅抓取搜索结果白名单 URL；
4. **存量 4 项 Agent 参数科学调优**：
   - **温度分离**：结构化 JSON 路由/拆题/提取节点使用 `0.0`，自然语言回答使用 `0.35`（可选 `XLH_AI_FAST_MODEL`）；
   - **快慢预算与检索超时拆分**：`LightRAG` 启动/管理超时维持 `15s`，在线聊天检索单独拆为 `6s`；普通问答（`T0~T3`）收紧为 `30s` / `4` 次模型 / `8` 次工具；
   - **异步记忆超时冲突修复**：后台串行队列父超时 `JobTimeout` 从 `15s` 调至 `25s`（`>= Summary 10s + L3 Extract 10s + 5s`），Redis 租约 `LeaseTTL` 从 `30s` 调至 `45s`；
   - **短期记忆窗口衔接优化**：`XLH_RECENT_MESSAGE_WINDOW` 从 `8` 调至 `10`（5 轮对话），`XLH_SUMMARY_THRESHOLD` 从 `12,000` 调至 `8,000` 字符；
5. **实时检索轨迹与结构化网页引用 UI**：SSE 实时推送 `event: progress` 与 `event: citations` 并持久化至 `conversation_message.metadata`，React 前端渲染**气泡顶部可折叠检索轨迹**、**正文连续重编号 `[1]..[K]` 悬停预览/安全外链角标**与**气泡底部网页来源卡片栏**。

## Decisions

1. **搜索层采用 `火山方舟 web_search + SearXNG` 双驱动（`XLH_SEARCH_PROVIDER`）**：
   - 扩展 `internal/usecase/search.go` 的 `WebSearchItem` 支持 `Summary`、`SiteName`、`PublishedAt` 字段；
   - 新增 `internal/adapter/websearch/ark.go` 对接火山方舟 `POST {XLH_VOLC_ARK_BASE_URL}/responses`（`Authorization: Bearer <XLH_VOLC_ARK_API_KEY>`，`model: <XLH_VOLC_ARK_MODEL>`，`tools: [{"type": "web_search"}]`），解析 `output[].content[].annotations`（`url_citation` 的 `title`、`url`）及对应摘要；
   - `XLH_SEARCH_PROVIDER` 支持 `ark` | `searxng` | `auto`（默认 `auto`：配置了 `XLH_VOLC_ARK_API_KEY` 时主走 `ark`，运行时遇配额耗尽/404/429/5xx/超时且配置了 `SEARXNG_BASE_URL` 时自动降级 `searxng`；显式设为 `ark` 但未配 `XLH_VOLC_ARK_API_KEY` 时启动 fail-closed 报错）。
2. **抓取层采用 `naive -> ark` 两层责任链 + 搜索摘要保底 + 自适应大页摘录**：
   - `XLH_CRAWLER_IMPLS` 默认 `"naive,ark"`（仅在 `deepSearch=true` 且 `XLH_WEB_FETCH_ENABLED=true` 时对本轮搜索结果白名单 URL 触发）：
     - 第一棒 `naive`（超时 `4s`）：Go 原生 `DialContext` 私网 IP 阻断 + HTML 结构化 Readability 正文抽取与 Markdown 转换（保留标题、列表、表格与代码块，剥离 `script/style/nav/header/footer/aside`）；提取后有效字符 `>= 250` 且不含反爬 JS 空壳提示即直接返回；
     - 第二棒 `ark`（超时 `8s`）：当 `naive` 失败、403 或提取出 `< 250` 字空壳且配置了 `XLH_VOLC_ARK_API_KEY` 时，自动调用方舟 `POST /responses`（`tools: [{"type": "web_fetch"}]`）拉取云端提取正文；
     - 保底策略：若两棒均失败，不中断请求、不丢弃搜索线索，自动退回该条搜索结果自带的 `Summary/Snippet` 并在 `progress` 事件标记 `status="degraded"`；
   - **大网页三阈值处理（对标 `LobeChat` 与 `open_deep_research`）**：
     - 单页原始上限 `XLH_WEB_FETCH_RAW_MAX_CHARS = 50000`；
     - `≤ XLH_WEB_FETCH_PASSTHROUGH_CHARS`（默认 `7000` 字）直接完整直通，0 额外模型调用；
     - `7,001 ~ 50,000` 字并发调用轻量模型按当前子问题做**只读事实/表格定向摘录**至 `XLH_WEB_FETCH_EXTRACT_TARGET_CHARS`（默认 `2500` 字），若摘录调用超时则按 `7000` 字自然段边界安全截断。
3. **有界多轮 Deep Search 循环（`T4_DEEP_SEARCH`）**：
   - 请求体传入 `"deepSearch": true`（默认 `false` 保持 `T0~T3` 秒回链路，完全不触发网页抓取）；
   - 开启后使用独立预算（`Timeout=75s`、`MaxRounds=3`、`PerRoundFetch=3`、`MaxFetchedPages=6`、`MaxModelCalls=12`、`MaxToolCalls=20`）：`Decompose（2~4 子问题 + <=8 维度）` → `并行多源搜索（站内三路 + 外网 Top 8）` → `未读高价值公网 URL 并发两层抓取与大页提纯` → `缺口评估（提前覆盖完即停，否则追问进入下一轮）` → `流式合成`。
4. **全仓 Agent 参数有据调优**：
   - 详见 [contracts/search-and-webfetch.md](contracts/search-and-webfetch.md) 参数总表：温度分离（`0.0` vs `0.35`）、在线 `LightRAG` 检索超时 `6s` 与快搜超时 `5s` 拆分、普通问答预算 `30s/4/8`、后台异步记忆父超时 `25s` + 租约 `45s`、短期记忆窗口 `10` 条 + 压缩阈值 `8000` 字。
5. **可折叠检索轨迹（SSE `event: progress`）与方案二结构化网页引用（SSE `event: citations`）**：
   - 详见 [contracts/chat-sse-and-citations.md](contracts/chat-sse-and-citations.md)：流式无阻塞状态机在线将合法 `[ev_X]` 按首次出现顺序重编号为 `[1]..[K]`、剥离伪造编号；流尾推送 `event: citations` 并落库 `conversation_message.metadata`；前端渲染折叠轨迹面板、`[1]` 悬停预览角标与底部网页来源卡片栏。

## Scope

### In scope

- 火山方舟 `web_search` 搜索适配器、`SearXNG` 自动降级路由器与快/深搜差异化参数支持。
- `internal/adapter/webfetch`：公网 URL 白名单与 DNS/Dial SSRF 防护器、纯 Go 零外部依赖 `naive` Readability+Markdown 提取器、火山方舟 `web_fetch` 第二棒提取器及超长页定向摘录器。
- 存量 4 项 Agent 参数调优（温度分离、在线检索超时拆分、异步记忆超时修复、短期窗口与摘要阈值调优）及 `.env.example` / `ARCHITECTURE.md` / `deploy/docker-compose.search.yml` 更新。
- `UnifiedAssistant` 新增 `T4_DEEP_SEARCH` 有界多轮执行器、实时 `ProgressReporter`、在线流式 `[ev_X] -> [1]..[K]` 重编号器、SSE `progress`/`citations` 协议扩展与 MySQL `metadata` JSON 持久化。
- React 前端「深度搜索」开关、可折叠检索轨迹组件、正文 `[1]` 悬停预览角标与底部来源卡片栏。
- 完整单元/SSRF/竞态/前端 Vitest 测试及 `cmd/eval-assistant` Deep Search 回放评测扩展。

### Non-goals

- 所有工具与联网抓取严格保持只读，不引入任何下单/改价/发帖等写操作。
- 单元测试与默认 CI 门禁零公网请求、零付费方舟额度消耗（全部基于本地 `httptest` 与确定性回放验证）。
- 不绕过目标站点的付费墙、登录态或验证码（遇反爬壳且第二棒失败时退回搜索摘要）。
- 外网网页内容严格标记 `source="web"`，绝不冒充小蓝盒站内商城 `Catalog` 权威价格。

## Current-State Evidence

### Reusable

- `migrations/mysql/005_create_conversation_message.sql`：已原生具备 `metadata JSON NOT NULL DEFAULT (JSON_OBJECT())` 列，可直接持久化 `citations`、`progress` 与 `deepSearch` 标记。
- `internal/usecase/search.go` 与 `internal/adapter/websearch/searxng.go`：已有 `WebSearchClient` 边界，可无缝扩展双驱动与参数化 `Limit`。
- `internal/assistant/usecase/{unified.go,parallel_retrieval.go,budget.go,async_memory.go}`：已具备 `EvidenceStore`、`Budget` 与异步记忆队列，适合扩展 `T4_DEEP_SEARCH` 与修复超时参数。
- `frontend/xiaolanhe-web/src/lib/api.ts`：SSE 解析器已原生按 `event:` 与 `data:` 分发事件帧。

### Migration debt to replace

- `cmd/xiaolanhe/main.go`：全局共用 `temperature=0.4` 单一模型实例，且将 `XLH_LIGHTRAG_TIMEOUT=15s` 与 `XLH_SEARCH_TIMEOUT=10s` 直接塞给在线聊天 `ParallelRetriever` 导致慢源尾延迟过高。
- `internal/assistant/usecase/async_memory.go`：`JobTimeout=15s` 小于内部串行的 `Summary(10s) + L3 Extract(10s)`，存在截断 L3 提取的隐患。
- `internal/adapter/eino/nodes.go`：`citationSuffix` 仍硬编码拼接在 Markdown 正文尾部，且 `Stream` 在检索全部完成后才开始推送 SSE 事件，缺少实时轨迹与结构化引用。

## Acceptance Criteria

- **AC1 — 火山方舟联网搜索 + SearXNG 双驱动与自动降级**：支持 `XLH_SEARCH_PROVIDER=auto|ark|searxng`；正确解析方舟 `/responses` `web_search` 引用与摘要；`ark` 显式模式缺凭证启动 fail-closed；`auto` 模式下遇故障/无额度且配了 `SEARXNG_BASE_URL` 时自动回退 `SearXNG`；支持快搜（`5s`/`5` 条）与深搜（`8s`/`8` 条）差异化参数。
- **AC2 — `naive -> ark` 两层网页抓取、SSRF 防护与自适应大页摘录**：仅允许抓取搜索结果白名单公网 URL；私网/回环/元数据 IP 与非法协议 100% 在 Go 侧阻断；静态/SSR 页由 `naive`（`<4s`，`>=250` 字）直接转干净 Markdown；空壳/JS 页自动切第二棒 `ark`；两棒均失败平稳退回搜索摘要；`≤7,000` 字原文直通，`7,001~50,000` 字按子问题定向摘录至 `~2,500` 字（超时按段落安全截断）。
- **AC3 — 有界多轮 `T4_DEEP_SEARCH` 循环**：`deepSearch=true` 触发最多 `3` 轮检索、每轮最多 `3` 页、全局最多 `6` 页正文精读，跨轮 URL 自动去重，缺口提前闭合或触达预算即收敛合成；`deepSearch=false` 保持 `T0~T3` 低延迟不触发抓取。
- **AC4 — 存量 4 项 Agent 参数调优到位**：结构化节点温度 `0.0` 与回答温度 `0.35` 分离；在线 `LightRAG` 检索超时 `6s` 与启动 `15s` 分离；异步记忆 `JobTimeout=25s` & `LeaseTTL=45s`；短期窗口 `10` 条 & 压缩阈值 `8,000` 字，所有默认值与上限校验均有单测覆盖。
- **AC5 — 实时可折叠检索轨迹（SSE `progress`）与结构化网页引用（SSE `citations`）**：流式期间实时下发 `event: progress`；正文中合法被引用的 `[ev_X]` 流式在线重编号为连续 `[1]..[K]`，伪造编号被剥离，未引用证据不进入 `citations`；落库 `conversation_message.metadata`，历史刷新完整恢复；前端「深度搜索」开关、折叠轨迹、`[1]` 悬停预览安全外链角标与底部来源卡片交互完备。
- **AC6 — 架构边界、可观测与全量门禁**：严格遵守 Clean Architecture 单向依赖；新增低基数 Prometheus 指标记录搜索源、抓取层级命中、SSRF 拦截与降级原因；`make eval` 与 `make ci` 全绿。
