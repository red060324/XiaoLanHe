# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|看图里回答为什么信息延后这么多？？？|2026-12-23 用户附截图提问（用户问 `apex最新赛季情况`，助手回复停留在 Season 26 / Season 27 且显示「高权威网页正文受限，已保留搜索摘要」）|
|U2|第三个你要查具体对应日志分析啊，不看日志怎么知道哪里出了问题？|2026-12-23 用户要求先结合线上真实日志排查根因|
|U3|合入吧，然后继续后面的|2026-12-23 用户批准 PR #22 合并后继续推进后续需求|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/prod-apex-20261223.md|生产日志 `request_id=42fb898436ab49e5a8e140655aa0ec63` 证实：走 `T2_RESEARCH`、2 次全走 Tavily（SearXNG 0 请求）、无 LightRAG 污染；Tavily 返回了波兰语 `ea.com/pl/` Season 27、Season 26、泛 SEO 站以及 2023 年 Season 17；`r1-fast-read` 全部失败|仅记录单条生产请求脱敏元数据与日志，不外泄任何环境变量或账号隐私|
|R2|git|internal/assistant/agent/eino/triage_node.go#L95-L116|普通模式 `TriageNode.Triage` 未向模型注入 `【当前日期】`（而深度搜索 `deep_search_react.go#L375-L376` 与合成节点 `nodes.go#L133` 均已注入），导致子查询退化为无年份/月份锚点的宽泛常青词|改注入当前日期需支持可注入时钟以便单测确定性验证|
|R3|git|internal/assistant/usecase/parallel_retrieval.go#L260-L285|`ParallelRetriever` 调用 `r.web.SearchWeb(tCtx, cur.unit.Text)` 时丢弃了 `QueryUnit.Freshness`（`"recent"`/`"stable"`）|`WebSearchClient` 与 `WebRetriever` 扩展选项须向后兼容既有实现与单测|
|R4|git|internal/adapter/websearch/tavily.go#L88-L93|`TavilySearch.SearchWithLimit` 仅发送 `query`、`search_depth`、`max_results`，未在 `recent` 查询下设置 Tavily 原生 `time_range`；`searxng.go#L53` 亦未传 `time_range`|`time_range: "month"` 若在冷门/更新间隔较长的游戏上命中稀疏（`< 2` 条），需在有界预算内自动放宽至 `"year"`，避免零召回|
|R5|git|internal/assistant/agent/eino/retrievers.go#L46-L72|`WebAdapter.SearchWeb` 丢弃了 `WebSearchItem.PublishedAt` 且将所有外网结果 `Score` 硬编码为 `0.5`；`internal/usecase/agent.go#L13-L17` 与 `internal/assistant/entity/agent.go#L161-L164` 的 `Evidence` 结构体亦缺少 `PublishedAt` 字段|扩展 `PublishedAt` 字段须保持 JSON/历史存储向后兼容|
|R6|git|internal/assistant/usecase/source_authority.go#L154-L245|`RankAndCapWebEvidence` 仅按域名权威档位与摘要长度重排截断（10 -> 6），不考虑 `PublishedAt` 时效，也不降权非中文/英文的外语子路径（如 `ea.com/pl/`），导致高权威旧赛季页挤掉更新报道|非时效（`stable`）查询仍以域名权威为主，仅在 `recent` 场景启用强时效加权与陈旧降权|
|R7|git|internal/adapter/eino/nodes.go#L113-L135|`ModelNodes.answerMessages` 喂给合成模型的证据行未包含 `published_at`，`prompts/synthesis.md` 亦缺少「核对 `published_at` 与 `【当前日期】`、优先最新已证实版本」的约束|须保持 `[1]..[K]` 引用重编号与站内事实零角标约束不变|
|R8|git|cmd/xiaolanhe/main.go#L372-L385|普通模式 `fastNaiveChain` 仅配置 `naive`（2.2s 超时）且未接入 Redis `PageCache`，也未允许在 `recent` 高权威站全失败时走单篇有界 `Tavily Extract` 兜底，导致 `ea.com` 等反爬/JS 站频繁落回「高权威网页正文受限」|兜底精读必须严格有界（仅限 `recent` 且 `naive` 0 篇成功时最多补抓 1 篇高权威 URL，走共享 Redis 缓存且有独立短超时，防止拖慢普通模式 TTFT 或滥用 Tavily 额度）|

## 复现、反证与方案比较

- **复现与触发链**：用户输入 `apex最新赛季情况` → `TriageNode`（无日期）生成 `Apex Legends latest season ...` → `ParallelRetriever` 丢弃 `freshness="recent"` → Tavily 无 `time_range` 搜全历史索引，召回 2023 年 Season 17 与 2025 年 Season 26/27（含 `/pl/`）→ `WebAdapter` 丢弃 `PublishedAt` → `RankAndCapWebEvidence` 仅按域名把 `ea.com/pl/` Season 27 排第 1 → `fastNaiveChain`（无缓存、无兜底）2.2s 内全抓失败 → 合成模型看不到 `published_at`，依据 5 条无日期旧摘要输出过时赛季。
- **反证与排除项**：生产日志证实同期 `deploy-searxng-1` 为 0 请求、LightRAG 为 0 查询、`degraded=false`，由此排除「SearXNG 故障」「LightRAG 脏数据污染」「模型忽视上下文」等假设；同时 ECS 时钟为 `2026-12-23`（真实外网索引是否覆盖到该日期取决于外部搜索引擎实际最新索引，但消除 2023 Season 17 / 无 `time_range` / 丢弃 `PublishedAt` / 外语 `/pl/` 抢位可确保拿到外部索引中最新、最权威的英文/中文版本，并在证据滞后于 `【当前日期】` 时如实注明发布日期）。
- **方案比较**：
  - *方案 A（最小完整修复，推荐）*：沿既有 Clean Architecture 契约打通 4 处断档（Triage 日期锚点、`WebSearchOptions{Freshness}` + Tavily/SearXNG `time_range` 含稀疏自动放宽、`PublishedAt` 全链路透传 + 时效与语种感知重排 + 合成 Prompt 时效约束、`fastNaiveChain` 接 Redis 缓存并在 `recent` 0 篇命中时最多补抓 1 篇有界 `chainFetcher` 兜底）。零新增容器、零数据库迁移、零破坏性接口变更。
  - *方案 B（把普通模式全改走 T4 ReAct 深度搜索）*：延迟与模型/工具成本激增（30–75s、多次 LLM 调用），违背普通对话快响应定位，否决。
  - *方案 C（仅改 Triage Prompt 塞年份）*：无法阻止 Tavily 全历史返回旧赛季页，也无法给重排与合成模型提供 `PublishedAt` 与高权威正文，治标不治本，否决。
