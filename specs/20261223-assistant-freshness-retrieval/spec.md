# AI 助手时效检索与证据保鲜修复

- Format: 2
- Status: READY
- Mode: FULL
- Risk: normal
- Branch: fix/assistant-freshness-retrieval
- Base: 6c0eca8de5c57ca63892f09a34d19b043d5654ba
- Owner: Antigravity

## 目标与边界

针对生产日志（[evidence/prod-apex-20261223.md](evidence/prod-apex-20261223.md)）证实的普通研究模式（`T2_RESEARCH`/`T3_PLANNING`）时效问答严重滞后问题（如 `apex最新赛季情况` 返回 2023 年 Season 17 与 2025 年 Season 26/27，且波兰语 `/pl/` 官方旧文排第 1、高权威正文全抓失败），打通 **Triage 日期锚点 → 搜索引擎 `time_range` → `PublishedAt` 与相关性分数透传及重排 → 合成模型时效核对 → 普通模式精读缓存与单篇有界兜底** 全链路，确保时效性游戏查询稳定优先返回最新可信的中文/英文资料。

- **做**：
  1. `TriageNode` 注入 `【当前日期】`（支持可注入时钟），并在 Prompt 与 `fallbackTriage`（补齐 `"赛季"`、`"当前版本"`、`"season"` 关键词）中约束 `freshness="recent"` 子查询带上当前年份时间锚点（已有 4 位年份时不重复追加，并预截断基串防止突破 100 字符上限）；`UnifiedAssistant` 的本地零命中 `q_web_fallback` 继承 `preferRecent`（不再对 `stable` 经典攻略硬编码 `"recent"`）。
  2. 通过向后兼容的 `WebSearchOptions` 可选扩展接口，将 `QueryUnit.Freshness` 从 `ParallelRetriever` 经 `WebAdapter`、`WebSearch`、`FallbackSearch` 透传至 `TavilySearch` 与 `SearXNG`（`opts.Limit == 0` 时同样无条件走 `WebSearchOptionsClient`）；`freshness="recent"` 时默认设置 `time_range="month"`，若首轮 HTTP 200 返回 `< 2` 条有效结果且上下文未取消/未超时，则在同一次查询内最多放宽 1 次至 `time_range="year"` 并跨轮 URL 去重合并至 `limit`；放宽调用若超时或报非取消错误，降级保留首轮 HTTP 200 结果且返回 `err=nil`（不丢弃首轮结果、不误触发 `FallbackSearch` 切换 SearXNG）；在 `TraceRingBuffer` 放行低基数 span 属性 `search.freshness`（固定枚举 `recent`、`stable`、`none`）。
  3. 全链路保留 `PublishedAt` 与归一化相关性分（`WebSearchItem` → `usecase.Evidence` / `entity.Evidence` → `WebAdapter` → `ParallelRetriever` → `UnifiedAssistant` → `ModelNodes.answerMessages`）；新增时效与语种感知重排 `RankAndCapWebEvidenceWithFreshness`（保留原 `RankAndCapWebEvidence` 向后兼容），在 `preferRecent=true` 时按综合 `rankScore` 排序（`ev.Score` 钳制在 `[0, 1]`）：以可解析 `PublishedAt` 为权威（含 `-2..90` 天小幅时区偏差视为新鲜，缺失或非法日期取中性不劣于 `> 365` 天陈旧页），精准降权独立首段非中英文语种路径（如 `/pl/`、`/de/`、`/fr/` 等，规范化大小写与 `_`→`-`，不误伤 `/play/`、`/en-us/`、`/zh-cn/`），当存在 `>= 2` 条近 180 天内优先语种非 SEO 资料时淘汰 `> 365` 天陈旧页；更新 `prompts/synthesis.md` 要求核对 `published_at` 与 `【当前日期】`、优先最新已证实版本并在证据滞后时如实标注日期。
  4. 普通模式 `fastNaiveChain` 接入共享 Redis `PageCache` 并统一 `RawMaxChars=cfg.WebFetch.RawMaxChars`（避免截断污染 `T4` 共享缓存）；仅当 `tavilyFetcher != nil` 且 `XLH_CRAWLER_IMPLS` 包含 `"tavily"` 时，装配独立的 `tavily`-only `webfetch.ChainFetcher`（共享同一 `pageCache` 与 `RawMaxChars`，不重复跑 `naive`）作为 `fallbackFetcher`；仅在 `preferRecent=true` 且 `naive` 精读 0 篇成功且上下文未取消时，从既定 `targetIndices` 中挑选第 1 篇非非优先语种 URL，以独立 `4.5s` 短超时兜底抓取 1 篇；`stable` 查询或 `naive` 已有命中时零兜底调用，兜底失败仍保持 `degraded=false`。
- **不做**：不将普通模式改为 T4 ReAct 深度搜索，亦不在本期修改 T4 `ReActDeepSearchAgent` 的 `web_search` 工具参数契约；不修改 LightRAG/SearXNG 容器部署、不新增任何 2G ECS 容器或数据库迁移；不改动助手严格只读边界与 `[1]..[K]` 引用重编号机制；不在本期建设 `/admin/eval` 评测后台页面（另案立项）。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2 U3 R1 R2|`TriageNode` 注入 `【当前日期】`（支持可注入时钟），并在 `triageInstruction` 与 `fallbackTriage`（补齐赛季/当前版本词、不重复追加年份、守 100 字上限）中约束 `freshness="recent"` 查询包含当前年份锚点；`q_web_fallback` 继承 `preferRecent` 避免误限经典攻略|普通模式仍生成无年份常青词（`latest season`），搜索引擎继续召回历史高权重旧文|仅改系统提示词不传当前日期（模型无法得知当前年份）|-|
|I2|USER|U1 U2 U3 R1 R3 R4|以向后兼容的可选扩展契约将 `freshness` 透传至 `TavilySearch` 与 `SearXNG`（`Limit==0` 亦透传）；`recent` 优先使用 `time_range="month"`，命中 `< 2` 条且未取消/超时时最多放宽 1 次至 `time_range="year"` 并去重合并（放宽非取消失败时保留首轮结果，不误触 SearXNG 降级）；在 `TraceRingBuffer` 放行 `search.freshness`（`recent`/`stable`/`none`）|搜索引擎继续检索全历史索引，2023/2025 旧赛季仍混入候选|硬编码所有搜索均带 `time_range="month"`（破坏 `stable` 攻略检索与慢更新游戏召回）|-|
|I3|USER|U1 U2 U3 R1 R5 R6 R7|在 `Evidence` 与 `ModelNodes.answerMessages` 全链路保留 `PublishedAt` 与检索分；新增 `RankAndCapWebEvidenceWithFreshness` 在 `preferRecent=true` 时按综合分排序，以可解析 `PublishedAt` 为权威对近 90 天资料加权、对 `> 365` 天陈旧页及首段非中英文语种路径（如 `/pl/`）降权（缺失与非法日期取中性、不误伤 `/play/`/`/en-us/`/`/zh-cn/`）；更新 `prompts/synthesis.md` 明确核对 `published_at` 与 `【当前日期】`|重排仍把 2023/2025 旧高权威或外语页排前排，合成模型看不到发布时间继续把旧赛季当最新|仅在重排用 `PublishedAt` 而不喂给合成模型（模型仍无法分辨哪条最新或标注滞后日期）|-|
|I4|USER|U1 U2 U3 R1 R8|为普通模式 `fastNaiveChain` 接入共享 Redis `PageCache`（对齐 `RawMaxChars` 防截断污染）；仅在启用 `tavily` 抓取时挂载独立 `tavily`-only 共享缓存 `fallbackFetcher`（不重跑 `naive`），并仅在 `preferRecent=true` 且 `naive` 0 命中时从 `targetIndices` 选 1 篇非外语高权威 URL 走独立 `4.5s` 短超时兜底|`ea.com` 等强反爬官网在普通模式仍频繁退回「高权威网页正文受限」，缺失核心补丁细则|所有普通请求全部走 `Tavily Extract`（显著抬高延迟与额度消耗）|-|
|I5|EXISTING|R2 R3 R5 R6 R7 R8|保持助手严格只读、Clean Architecture 边界（provider 参数不泄漏进公共 `usecase`/`entity`）、既有 `WebSearchClient`/`WebRetriever`/`RankAndCapWebEvidence` 与 `Evidence` 兼容、T0–T4 延迟与预算硬上限、`stable` 查询权威优先排序、`[1]..[K]` 引用重编号与站内事实零角标约束不变|破坏既有单测、架构检查、`stable` 攻略体验或 2G ECS 资源与延迟边界|无更小替代（保持现状不变）|-|

## 验收和场景

|AC|范围|结果|
|---|---|---|
|AC1|I1 I5|`TriageNode` 通过可注入时钟向模型注入 `【当前日期】YYYY-MM-DD`，`triageInstruction` 指导 `recent` 子查询结合当前年份，`fallbackTriage` 识别 `"最新"/"补丁"/"热修"/"更新"/"今日"/"发售"/"赛季"/"当前版本"/"patch"/"latest"/"update"/"season"` 并在无 4 位年份时截断至 `<= 95` 字符后追加当前年份（已有年份不重复追加）；`q_web_fallback` 继承 `preferRecent`；`T0`/`T1` 及 `stable` 分流规则不变。|
|AC2|I2 I5|新增 `WebSearchOptions{Limit, Freshness}` 与可选 `WebSearchOptionsClient` / `FreshnessWebRetriever` 契约（`Limit == 0` 亦无条件透传，不破坏任何既有 mock）；`TavilySearch` 与 `SearXNG` 在 `Freshness=="recent"` 时发 `time_range="month"`，首轮 HTTP 200 返回 `< 2` 条且 `ctx.Err()==nil` 时最多放宽 1 次 `time_range="year"` 并跨轮按 URL 去重截断至 `limit`（总请求 `<= 2`）；若放宽调用超时或报非取消错误，降级返回首轮有效结果且 `err==nil`（不触发 `FallbackSearch` 切 SearXNG），若 `ctx` 已取消则中止并返回 `ctx.Err()`；`stable`/空值不发 `time_range`；`assistant.web_search` span 记录规范化低基数 `search.freshness`（`recent`/`stable`/`none`）且获 `TraceRingBuffer` 白名单放行。|
|AC3|I3 I5|`WebSearchItem` 保留 Tavily 归一化 `Score` 与 `PublishedAt`，经 `WebAdapter`、`ParallelRetriever`、`EvidenceStore`、`UnifiedAssistant` 完整传递至 `ModelNodes.answerMessages`（含 `published_at="..."`）；`RankAndCapWebEvidenceWithFreshness` 支持解析 RFC3339 / RFC3339Nano / `2006-01-02` / `2006-01-02 15:04:05` / RFC1123 / RFC1123Z / `Mon, 02 Jan 2006 15:04:05 GMT`，在 `preferRecent=true` 时按综合 `rankScore` 排序（`ev.Score` 钳制在 `[0, 1]`），`-2..90` 天新鲜中英文资料排在 `> 365` 天旧文与 `/pl/` 等首段非中英文语种页之前，缺失与非法 `PublishedAt` 取中性且排在 `> 365` 天陈旧页之上，`/play/`、`/en-us/`、`/zh-cn/` 不被降权；当存在 `>= 2` 条近 180 天内优先语种非 SEO 资料时淘汰 `> 365` 天旧文；`preferRecent=false` 保持既有域名权威优先；`prompts/synthesis.md` 明确核对 `published_at` 与 `【当前日期】`。|
|AC4|I4 I5|通过 `cmd/xiaolanhe` 可测装配函数为 `fastNaiveChain` 接入共享 Redis `PageCache` 并统一 `RawMaxChars=cfg.WebFetch.RawMaxChars`（不发生 8000 字截断污染 `T4` 缓存），且仅在 `tavilyFetcher != nil` 且 `XLH_CRAWLER_IMPLS` 含 `"tavily"` 时装配独立 `tavily`-only 共享缓存 `fallbackFetcher`（不重跑 `naive`）；`enrichTopWebEvidence` 在 `preferRecent=true`、`naive` 0 篇成功且 `ctx.Err()==nil` 时，从 `targetIndices` 挑选第 1 篇非非优先语种 URL 执行最多 1 次独立 `4.5s` 短超时兜底抓取，命中即更新正文与进度为 `done`，兜底失败保持 `degraded=false` 与既有「高权威网页正文受限」提示；`preferRecent=false` 或 `naive` 已有命中或未启用 `tavily` 时零兜底调用。|
|AC5|I5|Clean Architecture 检查（`make architecture`）、全量 Go `-race` 测试、`make eval`、`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿；零数据库迁移、零新增容器、零破坏性契约变更。|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|构造固定时钟 `2026-12-23` 的 `TriageNode`（分别配假模型与触发 `fallbackTriage` 的错误模型）。|输入 `apex最新赛季情况`、`apex当前赛季情况`、`apex 2026 最新补丁`、超长时效查询及普通 `艾尔登法环 怎么玩`。|发给模型的消息含 `【当前日期】2026-12-23`；`fallbackTriage` 对时效问题输出 `Freshness="recent"` 并追加 `2026`（已有 4 位年份时不重复追加，超长输入不截断年份后缀），对普通问题保持 `stable` 且 `q_web_fallback` 继承 `preferRecent`。|
|S2|AC2|本地 HTTP 桩分别模拟 Tavily 与 SearXNG，覆盖 `Limit==0` 透传、首轮命中 `>= 2` 条、首轮命中 1 条后放宽 `year` 且含重复 URL 截断 `limit`、首轮 1 条且放宽调用超时/500、放宽前 `ctx` 取消、`stable` 查询及 `TraceRingBuffer` span 检查。|通过 `FallbackSearch` -> `WebSearch` -> `ParallelRetriever` 分别执行查询。|`recent` 首轮发 `time_range="month"`，`>= 2` 仅发 1 次；`< 2` 放宽发 1 次 `year` 并跨轮去重不超 `limit`；放宽非取消失败时保留首轮结果且零 SearXNG 误降级；`ctx` 取消时不发第 2 次并返回 `ctx.Err()`；`stable` 无 `time_range`；`TraceRingBuffer` 保留 `search.freshness` 枚举值。|
|S3|AC3|准备固定时钟 `2026-12-23` 重排夹具，覆盖 RFC3339（`2026-11-20T10:00:00Z`）、`YYYY-MM-DD`（`2025-11-10`、`2023-05-10`）、RFC1123、缺失 `""`、非法 `"not-a-date"` 与超前误日期，以及 `ea.com/pl/`、`/play/`、`/en-us/`、`/zh-cn/` 路径；准备 `ModelNodes.answerMessages` 单测。|分别调用 `preferRecent=true` 与 `preferRecent=false` 重排并检查 `answerMessages` 输出。|`preferRecent=true` 下近 90 天中英文资料稳居前列，2023 旧文被压后/淘汰，`/pl/` 被降权，缺失与非法日期中性且高于 2023 旧文，`/play/`、`/en-us/`、`/zh-cn/` 不被误伤；`preferRecent=false` 保持原域名权威顺序；`answerMessages` 显式输出 `published_at="..."` 且 `[1]..[K]` 规则不变。|
|S4|AC4|构造 `UnifiedAssistant`（配失败/成功的 `fastFetcher`、`fallbackFetcher` 桩、含 `/pl/` 与英文高权威 URL 的证据）以及 `cmd/xiaolanhe` 装配函数与 `webfetch` 共享内存缓存单测。|运行 `recent` + `naive` 0 成功（命中与失败两种）、`recent` + `naive` 1 成功、`stable` + `naive` 0 成功，验证共享缓存读写与 `cmd/xiaolanhe` 装配行为。|`recent` + `naive` 0 成功时兜底跳过 `/pl/` 仅抓 1 篇英文高权威 URL，命中转 `done`、失败仍保持 `degraded=false`；`naive` 已有命中或 `stable` 时兜底 0 调用；`cmd/xiaolanhe` 装配验证 `fastNaiveChain` 共享 `PageCache` 且 `RawMaxChars==cfg.WebFetch.RawMaxChars`（无 8000 字截断污染），且仅在启用 `tavily` 时构造 `tavily`-only `fallbackFetcher`。|
|S5|AC5|完整代码修改完成。|运行目标包 `go test -race`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check`。|全部检查与单测退出码 0，无竞态、无架构越界、无规格漂移。|
|S6|AC1 AC2 AC3 AC4|PR 合入并自动部署至杭州 2G ECS。|只读核查容器镜像、内存、`/healthz`、`/readyz` 与 `docker stats`，不读取 `.env` 或修改生产数据。|镜像匹配合并 SHA、`restarts=0`、`oom=false`、`xiaolanhe < 192MiB`、健康就绪 200。|
