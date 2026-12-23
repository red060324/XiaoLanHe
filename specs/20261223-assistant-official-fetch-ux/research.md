# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|1、其实我想知道如果我问这种最新赛季问题，普通回答和深度思考到底有什么区别？？2、为什么显示正文受限；3、我想知道这里为啥没有搜最关键的官网？这里搜索源是怎么定的？|2026-12-23 用户附 `session_id=20` 截图提问|
|U2|1、是这个链路不？为啥抓取网站全失败？怎么解决？2、关于官网的优化，我感觉这里游戏还是优先抓官网的比较好吧？？即使是带了中文，优先应该也是官网啊，这里不只是时效性场景吧，还有其他的感觉都要解决这个问题吧？3、前端把普通 T2 的折叠栏文案与真正的「深度搜索 T4」区分开|2026-12-23 用户附 `/admin/observability` 链路瀑布图确认 3 项优化方向|
|U3|其他没问题|2026-12-23 用户确认官网优先与前端文案区分方向|
|U4|第一点，Tavily Search 开启 include_raw_content和现在的区别是什么？缺失正文时 Tavily Extract 批量 2 URL 兜底（跳过 steamdb.info 强盾）+ naive 修正 UA + empty_shell 遥测分类这个又是啥方案说的详细点|2026-12-23 用户要求详解抓取方案|
|U5|方案 A：T2 热路径摘掉 naive（直接 include_raw_content + 批量 Tavily Extract，消除 2.2s 超时），仅保留 naive 作为 SearXNG/T4 零费用兜底并修正 UA|2026-12-23 用户通过决策选项明确选定方案 A|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/prod-webfetch-20261223.md|生产瀑布图与 ECS 探活证实：T2 热路径跑 `fastNaiveChain` 连续 2 条 `deadline` 超时（杭州跨境直连 Cloudflare 站 2.11s–2.48s 且 403），单篇兜底打中 `steamdb.info` 强盾返回 `ErrInsufficientContent` 被误标为 `internal_error`，且中英混杂子查询 + `max_results=5` 导致 `ea.com` 官网未进前 5|脱敏生产证据，不涉凭据|
|R2|git|internal/adapter/websearch/tavily.go#L125-L185|`TavilySearch.searchOnce` 当前未传 `include_raw_content`，每条结果仅拿 `content` 短摘要，响应上限 `2 MiB`；开启 `include_raw_content` 在 Tavily `basic` 搜索下不额外扣 credit，可直接带回清洗后的网页 Markdown|须解析 `raw_content` 并做反爬空壳过滤与单条长度截断（`<= 2500` runes），同时放宽响应上限至 `4 MiB` 防溢出、保护 192m 容器内存|
|R3|git|internal/adapter/webfetch/tavily.go#L61-L145|`TavilyFetcher.Fetch` 发送 `urls: []string{cleanURL}` 仅支持单 URL，而 Tavily `/extract` 原生支持多 URL 批量提取；返回空结果时返回 `ErrInsufficientContent`|可扩展可选批量接口一次最多提取 2 个缺失正文 URL，与共享 Redis `PageCache` 协同（命中缓存直接复用、miss 打包一次请求并回写缓存）|
|R4|git|internal/adapter/webfetch/naive.go#L58-L70|`NaiveFetcher.Fetch` 硬编码 `User-Agent: Mozilla/5.0 (compatible; XiaoLanHeReadOnlyBot/1.0)`，易被 WAF 直接 403 误杀|方案 A 下 `naive` 移出 T2 热路径（仅作无 Tavily / SearXNG 降级及 T4 零费用备用），同步改为标准浏览器请求头|
|R5|git|internal/assistant/usecase/unified.go#L1005-L1115|`enrichTopWebEvidence` 当前总是先并发跑 `fastFetcher`（2.2s 超时），再仅在 `preferRecent && enriched == 0` 时对单篇 `targetIndices[0]` 调 `fallbackFetcher`，既浪费 2.2s 跨境超时又在 `steamdb.info` 上一发全空；同时已有 `>= 600` runes 自动跳过逻辑|方案 A 下，当 Tavily 批量兜底可用且本轮非 SearXNG 降级时，T2 对缺失正文（`< 600` runes）的候选直接跳过 `steamdb.info` 等强盾站走单次批量 2 URL `Tavily Extract`（不先跑 `naive`）；无 Tavily 或 SearXNG 降级时仍回落 `fastNaiveChain`|
|R6|git|internal/platform/telemetry/telemetry.go#L167-L228|`ErrorClass(err)` 未识别 `empty_shell`（`ErrInsufficientContent`），导致反爬空壳在 OTel span 中被归为 `internal_error`|通过低基数枚举扩展 `empty_shell`（不引入 `telemetry -> webfetch` 依赖），使链路图精确区分 `deadline` / `empty_shell` / `internal_error`|
|R7|git|internal/assistant/agent/eino/triage_node.go#L35-L45|`<query_strategy>` 缺少全场景官网优先与海外游戏双语查询指引，导致无论 `stable` 还是 `recent` 均易生成中英混杂词而错过英文官网/权威 Wiki|面向所有具体游戏（覆盖 `stable` 与 `recent`）：海外原生游戏双查询时第 1 条用英文官方名+官方/权威词，第 2 条用中文或补充维度词；国产原生游戏用中文官方名+官方公告/百科词|
|R8|git|internal/config/config.go#L221-L224|`XLH_SEARCH_MAX_RESULTS` 默认值为 `5`（`deploy/docker-compose.ecs-2g.yml#L180`、`deploy/ecs-2g.env.example#L45`、`.env.example#L56` 同为 `5`），窄候选池易被第三方搬运站占满|调整默认值为 `8`（Tavily 单次 credit 费用相同），让官网 Tier 1 与权威 Wiki 稳定进入候选池后再由重排截断至 6 条|
|R9|git|frontend/xiaolanhe-web/src/components/ChatMessageList.tsx#L184-L210|`SearchProgressPanel` 未接收 `deepSearch` 布尔属性，普通 `T2`/`T3` 与真正 `T4` 均硬编码显示「正在深度思考… / 已深度思考」与 `aria-label="深度思考过程"`|`ConversationMessage.deepSearch` 已有字段，透传给 `SearchProgressPanel` 即可严格区分普通检索与深度思考文案|

## 方案对比

- **已选定方案 A（U5）**：T2 热路径先消费 Tavily `include_raw_content`（0 额外费用与 RTT），仍缺失正文的高权威页跳过 `steamdb.info` 等强盾站直接走单次批量 2 URL `Tavily Extract`（彻底消除杭州 ECS 2.2s `naive` 跨境超时红 bar），`naive` 修正浏览器 UA 后仅保留为无 Tavily / SearXNG 降级与 T4 零费用兜底；同步补齐 `empty_shell` 遥测分类、全场景双语官网优先 + 免费 5→8 召回扩容、以及前端 T2/T4 折叠栏文案区分。
- **否决方案 B（彻底删除 `naive`）**：一旦 Tavily 额度耗尽/限流切 SearXNG 时将完全丧失本地正文抓取能力，用户已选方案 A。
- **否决在 2G ECS 部署 Playwright/Firecrawl/Crawl4AI**：常驻 Chromium 占 500MB–1.5GB 内存，超出 2G 共享 ECS 承载极限。
