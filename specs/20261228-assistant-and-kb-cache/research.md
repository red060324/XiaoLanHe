# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|我们是不是也可以加一下回复的缓存？节省一下调用模型的次数？|交互讨论第 1 轮|
|U2|可以|交互讨论第 2 轮（确认按分层精确缓存方向推进）|
|U3|聚焦缓存闭环：精确回复缓存 + Graphiti 检索缓存 + 注入拦截静态模板拒答 + 缓存命中观测指标|交互讨论第 3 轮多选确认（A1，明确不含公网 AI 防刷限流）|
|U4|纯后端透明生效（前端暂不加按钮，API 可选支持 bypassCache 供调试/后续使用）|交互讨论第 3 轮多选确认（A2，明确不含前端按钮等 UI 改动）|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|internal/usecase/chat.go#L45-L95|ChatInput 与 AssistantInput 当前均无 BypassCache 字段；AnswerStream/CitedStream/ProgressedStream/DegradationStream 定义了流式回复元数据接口契约|扩展可选 BypassCache 布尔字段不改变现有字段默认语义|
|R2|git|internal/usecase/chat.go#L214-L469|Chat.Run（#L214-L270）与 Chat.PrepareStream（#L280-L343）调用 UnifiedAssistant；persistingStream.Recv（#L431-L469）在读至 io.EOF 时通过 CitedStream/ProgressedStream/DegradationStream 持久化正文与元数据（含非空 Degraded 指针）|未涉及数据库表结构改动；缓存流与静态拒答流必须完整实现上述流接口|
|R3|git|internal/adapter/postgres/conversation.go#L70-L115|新会话首轮在保存用户消息前调用 LoadContext 时 summary_text 与历史消息均为空，返回空字符串；第 2 轮起返回非空会话摘要或最近对话|若复用同一 sessionId 连续提问，仅首轮为空上下文|
|R4|git|internal/presenter/chat.go#L20-L50|ChatRequest 仅含 sessionId、message、deepSearch 字段，经 internal/entry/http.go#L619-L638 绑定并附加可选 Principal.UserID；internal/platform/httpx/http.go#L80-L94 开启 DisallowUnknownFields()，必须显式声明可选 bypassCache 布尔字段才允许客户端传入|不改变未传 bypassCache 的现有客户端契约|
|R5|git|internal/assistant/usecase/unified.go#L172-L355|UnifiedAssistant.Generate、GenerateDiagnostic 与 Stream 当前无任何回复缓存；Layer 1 DetectDirectPromptInjection（#L316-L338）命中后仍返回 AnswerRequest 交由 answerer 消耗 1 次模型调用与 budget.TakeModel；LoadWorkingState（#L349-L353）遇错误会静默吞掉|GenerateDiagnostic 隔离 UserID=0/SessionKey=""，必须绕过所有缓存；LoadWorkingState 出错时严禁进入共享回复缓存|
|R6|git|internal/assistant/usecase/guardrails_test.go#L58-L104|现有护栏单测在 #L96 断言 answerer.lastReq.ResponseMode=="guardrail_refusal"，degradation_test.go#L166-L176 同时校验 Generate 与 Stream 拦截注入时写 degraded=false 并实现 DegradationStream，diagnostic_test.go#L133-L166 与 golden/cases.go#L36-L49 校验 Tier=T0_DIRECT、SkillID="guardrail_refusal" 及 MinChars>=10|改为零模型静态模板拒答后需同步更新 guardrails_test.go 为断言 answerer 零调用；bypassCache=true 绝不可绕过 Layer 1 注入拦截|
|R7|git|internal/assistant/entity/profile.go#L8-L26|Profile 包含全部显式偏好（FavoriteGenres、PreferredPlatforms、DefaultRegion、PreferredLanguages、MaxPriceMinor、Currency）与 AutoMemoryEnabled/Inferred；unified.go#L482 将 PreferredLanguages 直接注入 AnswerRequest（不经 EffectiveConstraints）；WorkingState（internal/assistant/entity/unified.go#L83-L90）包含 PendingDisambiguation 与 ConstraintOverrides|共享回复缓存必须严格限定全部显式偏好字段为空（含 PreferredLanguages）、未启用非空 Inferred 偏好且 LoadWorkingState 无错误且为空|
|R8|git|internal/assistant/usecase/parallel_retrieval.go#L176-L285|ParallelRetriever.Execute 在 T2_RESEARCH 查询 SourceCatalog 时携带 ViewerID: userID（经 catalog/repository/postgres/store.go#L76-L81,L258-L265 标记 game.Owned/ed.Owned，并由 constraints.go#L194-L223 拼接“当前账号状态：已拥有”与“[已购]”）；SourceCatalog 价格与 SourceForum 帖子不受 kb_version 管理；outcome.WebDegraded（#L279-L283）不写入 degradeReasons|若 T2_RESEARCH 使用了 SourceCatalog（或任何 CatalogGames/Editions 含 Owned=true）或 SourceForum，严禁写入跨用户共享回复缓存；outcome.WebDegraded=true 也严禁写入回复缓存|
|R9|git|internal/assistant/usecase/unified.go#L356-L950|T4_DEEP_SEARCH（#L356-L428）、T1_CATALOG_FACT（#L540-L567）与 T3_PLANNING（#L749-L830）依赖多区实时价、已购权益或动态规划，均不可进入共享回复缓存；T2_RESEARCH 使用 unitsPreferRecent（#L597）、MissingFacets（#L729-L731）与 messagePrefersRecent（#L936-L950）；advancedStream（#L1464-L1538）负责流式 TTFT 与 run 结束上报；adapter/eino/nodes.go#L62-L64 与 direct.go#L12-L63 在模型空输出时填充 emptyReply 兜底文案|共享回复缓存仅覆盖无上下文、中性空画像、非强时效、未降级、非空且非 emptyReply 的 T0_DIRECT 与纯知识/稳定联网 T2_RESEARCH；时效词判定须在 messagePrefersRecent 之外补充实时/价格/今年/今日/促销等关键词并纳入 unitsPreferRecent|
|R10|git|frontend/xiaolanhe-web/src/lib/api.ts#L872-L1009|Web 聊天主路径调用 POST /api/chat/stream（SSE），要求至少收到 1 条非空 event: message（#L1001 否则抛错）并消费可选 progress/citations 事件；entry/http.go#L510-L605 在 Recv 返回 io.EOF 后写出 citations 事件|Stream 路径必须支持命中缓存回放与干净 io.EOF 写穿缓存；客户端中断或流式错误绝不可写入半截断回复|
|R11|git|internal/knowledge/repository/graphiti/client.go#L336-L791|Create（#L336）与 Delete（#L574-L606）读写 PG 与侧车（Delete 逐条删侧车 episode，若中途失败 FalkorDB 已变更但 PG 行仍存在）；Search（#L609-L791）同步请求侧车 /v1/search（触发百炼 Embedding + Rerank），失败降级至 PG（#L697）、Rerank 降级（#L702-L707 respBody.RerankDegraded）与 ResolveEpisodeSources 非取消容错（#L727-L740）均返回 HTTP 200 结果|PG 兜底降级、RerankDegraded=true 及 ResolveEpisodeSources 失败结果均严禁写入成功检索缓存|
|R12|git|internal/knowledge/repository/postgres/store.go#L361-L445|MarkDocumentProcessing/FinalizeDocumentStatus（#L377-L401）频繁改写状态与 updated_at，DeleteDocument（#L435-L443）执行物理 DELETE；TruthStore 接口位于 internal/knowledge/usecase/truth_store.go#L81-L97，表索引 idx_knowledge_documents_status_updated(status, updated_at DESC) 位于 migrations/postgres/007_knowledge_graphiti_store.sql#L23-L25；离线 CLI（cmd/ingest-knowledge-wiki、cmd/ingest-steam）直写 PG 不连 Redis|不能仅用全表 (COUNT(*), MAX(updated_at))，需通过 WHERE status='PROCESSED' 集合异或指纹与本进程 Redis 单调代际组合避免删除倒退与导入抖动；可通过可选窄接口暴露版本指纹以减少测试替身破坏|
|R13|git|internal/admineval/repository/runtime/runners.go#L105-L197|管理端评测 AssistantRunner 调 GenerateDiagnostic，KnowledgeRunner.SearchKnowledge（#L159-L197）调 knowledge.Service.Search；助手下游知识检索经 assistant/repository/lightrag/search.go#L29-L58 承接 ParallelRetriever、CorrectiveReplan、DeepSearchExecutor（deep_search.go#L290-L305）与 ReActDeepSearchAgent kb_search（deep_search_react.go#L818-L843）；cmd/eval-live/main.go#L797 复用 knowledgefactory.Build|GenerateDiagnostic 与 BypassCache=true 必须经 context 向下游全部知识检索点透传 BypassCache，且 BypassCache=true 同时跳过缓存读、缓存写与共享 singleflight；离线 make eval 含 8 题 fixture + 70 题 replay（共 78 题，不连 Redis）|
|R14|git|internal/adapter/webfetch/cache.go#L1-L85|仓库已存在标准 Redis 读穿/写穿缓存（500ms 操作超时、SHA-256 键、fail-open 降级）与同步 singleflight 并发去重（internal/adapter/webfetch/chain.go#L118-L176，leader 使用 context.WithoutCancel 解耦单调用方取消，waiter 响应自身 ctx.Done()）|同步 Graphiti 检索可复用 singleflight 模式；流式回复缓存不采用整条回复阻塞式 singleflight 以避免等待者 TTFT 恶化|
|R15|git|deploy/docker-compose.ecs-2g.yml#L39-L63|线上 Redis 7.4 配置 mem_limit 96m、maxmemory 64mb、allkeys-lru 淘汰策略并开启 appendonly yes；同一实例同时承载 AuthLimiter、AsyncMemoryQueue 租约锁、L1 工作态、L2 画像、Steam 查价与网页抓取缓存|公网无频控（U3 明确排除）场景下须通过单条体积硬上限（<= 32 KiB）、保守 TTL 与可关停开关控制缓存占用，防止大体积回复挤出认证限流与租约键|
|R16|git|internal/platform/metrics/registry.go#L595-L735|指标注册表使用固定白名单词汇表与 descriptors，同步输出至 Prometheus /metrics 与 /api/admin/observability/overview（经 internal/platform/metrics/observability_p3.go#L64-L115 -> internal/adminobs/entity/observability.go#L69-L120 -> internal/adminobs/repository/runtime/adapter.go#L55-L95 -> internal/adminobs/presenter/http.go#L59-L115）；assistant/usecase/telemetry.go#L25-L32 提供 IsTelemetrySuppressed(ctx) 抑制离线回放遥测|新增缓存与静态拒答指标须遵守低基数白名单与 IsTelemetrySuppressed(ctx)；缓存命中不计入真实模型 TTFT 直方图，Graphiti 缓存命中不伪造侧车 HTTP 请求数（xiaolanhe_lightrag_requests_total）|
|R17|git|internal/knowledge/entry/http.go#L123-L208|GET /api/knowledge/search 经 knowledge/usecase/service.go#L72-L105 调用 provider.Search；同文件 #L194-L208 已有可复用的 parseOptionalBoolQuery|可在 entity.SearchInput 新增可选 BypassCache bool 并复用 parseOptionalBoolQuery 解析可选查询参数 bypassCache，非法布尔值返回 400|
|R18|git|cmd/xiaolanhe/main.go#L137-L393|主进程组合根在 #L137 初始化 redisConnection，持有 KeyPrefix、AIModel、AIFastModel、DirectPrompt、SynthesisPrompt 与 SearchEnabled，并经 internal/knowledge/providerfactory/factory.go#L26-L58 装配 Graphiti 提供方；.hooks/check-architecture.sh#L1-L89 静态阻断 usecase/entity 导入 go-redis/pgx/adapter/config|Redis 缓存适配器仅置于 repository/adapter 层并经 Clean Architecture 接口注入，禁止向 entity/usecase/presenter 泄漏 go-redis 类型|

## 现状分析、替代方案比较与反例

### 1. 现状与瓶颈
- **已缓存能力**：Steam 多区查价（Redis 30m/6h）、网页原文抓取（Redis 15m + singleflight）、助手 L1 工作态（24h）与 L2 画像（1h）。
- **未缓存与多余模型开销**：
  1. 重复或热门首轮攻略问答在 `POST /api/chat/stream`（Web 主路径）和 `POST /api/chat/message` 上每次均完整执行 `Triage`（1 次快速模型）+ `Graphiti Search`（Embedding + Rerank）+ `Answer`（1 次主模型）。
  2. 相同关键词的公开知识检索与多轮重复子查询每次均穿透到 Graphiti 侧车触发百炼 Embedding + Rerank。
  3. Layer 1 正则已命中的明显提示注入攻击仍进入 `answerer` 消耗 1 次 LLM 调用。

### 2. 核心架构方案对比

| 维度 | 替代方案比较 | 结论 |
|---|---|---|
| 总体缓存形态 | 保留现状（无节省） vs 语义相似缓存（需额外 Embedding + 向量库内存，且一字之差极易把“百眼魔君”误命中为“晦月魔君”） vs **分层精确缓存（精确归一化回复缓存 + Graphiti 检索缓存 + Layer 1 静态模板拒答）** | **采用分层精确缓存**：零新增容器、无误命中串题、复用现有 Redis 7.4 |
| `kb_version` 跨进程失效 | **方案 A（采用，零表迁移混合版本）**：Redis 单调计数 `INCR {prefix}:kb:gen`（本进程 `FinalizeDocumentStatus(PROCESSED)` 及 `Delete`——含部分删除失败——立即递增并清进程内缓存） + PG 仅统计 `WHERE status = 'PROCESSED'`（命中 `idx_knowledge_documents_status_updated`）的 `(COUNT(*), COALESCE((EXTRACT(EPOCH FROM MAX(updated_at))*1000000)::bigint, 0), COALESCE(BIT_XOR(hashtextextended(id \|\| ':' \|\| content_sha256, 0)), 0))`（进程内缓存 10s，经可选窄接口暴露，不破坏既有 3 处 `TruthStore` 测试替身）；vs **方案 B（PG 迁移新增单调 `kb_epoch` 表/触发器）**：完全 O(1) 但需新增 1 个 SQL 迁移且涉及部署窗口 DDL | **采用方案 A**：零 DDL 变更；对本进程增删（含部分删除失败）严格单调无倒退；对离线 CLI 直写 PG 在 10s 内通过 `PROCESSED` 集合异或摘要自动失效且不受 `PENDING`/`PROCESSING`/`FAILED` 抖动影响；若 PG 版本查询临时失败则 fail-open 跳过本次缓存读写（绝不使用固定 fallback 键造成陈旧命中） |
| 并发回源策略 | 同步 `Graphiti Search` 复用 `webfetch/chain.go` 的 `context.WithoutCancel` singleflight（leader 与单调用方取消解耦，waiter 响应自身 `ctx.Done()`；`BypassCache=true` 跳过 singleflight） vs 流式回复缓存不加整条阻塞式 singleflight（避免并发等待者首字延迟 TTFT 退化为整条生成耗时） | **按链路分离**：Graphiti 同步检索启用 singleflight；回复缓存采用 cache-aside + 干净 EOF 写穿 |

### 3. 流式回复缓存生命周期与防污染规则
1. **Web 主路径覆盖（`POST /api/chat/stream` 与 `POST /api/chat/message` 共享同一精确回复缓存）**：
   - `Stream` 命中缓存时返回静态回放流，必须实现 `AnswerStream` + `Route() string` + `CitedStream` + `ProgressedStream` + `DegradationStream`（返回非空 `&false, nil`），按合理分段发出非空 `event: message` 文本块并携带已缓存 `Citations`，兼容 `persistingStream.Recv`（`chat.go#L431-L469`）、`http.go#L510-L605` 与前端 `api.ts#L1001` 契约。
   - `Stream` 未命中但判定可缓存时，包装底层流在读取期间使用有界缓冲（上限 `<= 32 KiB`）累计正文；**仅当**收到干净 `io.EOF`、未超上限、正文非空且不等于 `emptyReply`（`“您好，请再说具体一点，我好帮您。”`）时，在 `io.EOF` 分支使用 `context.WithoutCancel` + 500ms 超时将完整正文、`Model`、`Route`、`Tier` 与 `Flush()` 后的 `Citations()` 异步/短超时写入 Redis（失败 fail-open）；任意读错、超时、客户端断开触发 `Close()` 或超体积上限均**绝不写入缓存**。
2. **严格隐私、新鲜度与降级写穿禁令**：
   - **前置读取/写入准入**：仅限 `BypassCache == false`、非 `GenerateDiagnostic`、`DeepSearch == false`、`strings.TrimSpace(input.Context) == ""`、非强时效词（在 `messagePrefersRecent` 基础上扩展 `今天/现在/目前/今年/刚出/发售日/价格/售价/多少钱/史低/打折/促销/特惠/2027/today/now/current/price/discount/sale`）、中性空画像（`FavoriteGenres`/`PreferredPlatforms`/`DefaultRegion`/`PreferredLanguages`/`MaxPriceMinor`/`Currency` 全空且 `!(AutoMemoryEnabled && !Inferred.Empty())`）且 `LoadWorkingState` 无错误（`stateErr == nil`）且无 `PendingDisambiguation` 与 `ConstraintOverrides`。
   - **后置写穿准入**：仅限 `Tier == T0_DIRECT`（且非 `guardrail_refusal`）或 `Tier == T2_RESEARCH`；必须满足 `!degraded`、`!outcome.WebDegraded`、`!unitsPreferRecent(decision.Units)`、`len(outcome.MissingFacets) == 0`、`T2_RESEARCH` 时 `len(outcome.Evidence) > 0`、**未查询 `SourceCatalog` 且未查询 `SourceForum`**（彻底消除 `ViewerID` 已购权益泄漏与未受 `kb_version` 管理的站内价格/帖子陈旧风险）、正文非空且 `!= emptyReply`、序列化后 `<= 32 KiB`。
   - **回复缓存键指纹**：必须包含 `normMessage`、`AIModel`、`AIFastModel`、`sha256(DirectPrompt + "\x00" + SynthesisPrompt)`、`WebEnabled`（`cfg.SearchEnabled`）与当前 `kbVersion`（纯 `T0_DIRECT` 或 `T2_RESEARCH` 统一携带或在写穿后同键读取，任何配置/Prompt/知识库变化自动换键）。
   - **Graphiti 检索缓存写穿禁令**：仅缓存侧车返回 HTTP 200 且 `!respBody.RerankDegraded` 且 `ResolveEpisodeSources` 未发生错误的结果；PG 兜底降级、超时、取消、错误及超 `32 KiB` 结果严禁写入缓存。
3. **Layer 1 静态模板拒答与可观测性口径**：
   - `DetectDirectPromptInjection` 在 `Generate`、`GenerateDiagnostic` 与 `Stream` 入口均直接短路返回静态模板拒答（`Answer`/`staticStream`），消耗 **0 次模型调用**、不读不写回复缓存、不被 `bypassCache=true` 绕过，并保持 `Tier=T0_DIRECT`、`SkillID="guardrail_refusal"`、`Route=direct`、`Degraded=&false` 非空指针契约。
   - **指标防失真与低基数约束**：所有新增缓存/静态拒答指标均遵守固定白名单枚举（严禁写入用户文本、会话 ID、用户 ID 或缓存 Key）并尊重 `IsTelemetrySuppressed(ctx)`；缓存命中与静态拒答**不写入** `xiaolanhe_assistant_ttft_seconds`（避免 1ms 命中掩盖真实模型 P95 首字延迟）；Graphiti 缓存命中不递增 `xiaolanhe_lightrag_requests_total`（保持其表示真实侧车 HTTP 请求数），而通过独立缓存指标明确区分 `hit`/`miss`/`bypass`/`error`。

### 4. 反例与防误判核查
- **反例 1（`T2_RESEARCH` 跨用户已购权益泄漏与非受管数据源脏读）**：已登录用户 A（空画像、新会话首轮）已购《艾尔登法环》标准版，提问“艾尔登法环核心玩法与版本介绍”。若 `T2_RESEARCH` 调用 `SourceCatalog`（携带 `ViewerID=A`），`FormatCatalogEvidenceContent` 会向模型注入 `当前账号状态：已拥有` / `[已购]`；或调用 `SourceForum` 抓取实时社区帖。若写入共享缓存，游客或未购用户 B 会收到“你已拥有”越权错误回复。**控制**：凡 `T2_RESEARCH` 涉及 `SourceCatalog` 或 `SourceForum`（或任何 `Owned=true`）一律禁止写共享回复缓存；同时中性画像判定覆盖 `PreferredLanguages`，且 `LoadWorkingState` 出错时禁止进入共享缓存。
- **反例 2（多轮上下文指代错答）**：第 1 轮聊《艾尔登法环》，第 2 轮问“它弱什么？”。若忽略会话上下文直接用“它弱什么”命中缓存，会返回无关游戏攻略。**控制**：仅当 `strings.TrimSpace(input.Context) == ""` 且 `LoadWorkingState` 成功且为空时才允许读写回复缓存。
- **反例 3（硬删除版本倒退、部分删除失败与离线 CLI 入库陈旧）**：`T0` 时 10 篇 `PROCESSED` 文档写入缓存键 `v0`；`T1` 新增 `D11`；`T2` 硬删除 `D11`（或删完部分侧车 episode 后中断失败）；或离线 CLI（`cmd/ingest-knowledge-wiki`）直写 PG 不连 Redis。单纯 `(COUNT(*), MAX(updated_at))` 会回退至 `v0` 或因 `PENDING`/`PROCESSING` 状态更新频繁抖动。**控制**：采用“本进程 Redis `INCR` 单调代际（含 `Delete` 部分失败兜底递增）+ PG `WHERE status='PROCESSED'` 的 `(COUNT(*), MAX(updated_at_us), BIT_XOR(hashtextextended(id||':'||content_sha256, 0)))` 10s 缓存指纹”，彻底消除删除倒退、状态抖动与跨进程陈旧。
- **反例 4（流式中断半截断污染与隐式降级污染）**：Web 用户通过 `/api/chat/stream` 提问后 1 秒关页断开，或侧车返回 `RerankDegraded=true` / `ResolveEpisodeSources` 失败 / Tavily 降级 SearXNG（`WebDegraded=true`） / 模型空输出填充 `emptyReply`。若误写缓存将导致全站持续收到半截断或低质/空回复。**控制**：`Stream` 仅在干净 `io.EOF` 且未超 32 KiB 且非空非 `emptyReply` 时写穿；上述全部隐式降级与空回复条件一律禁止写缓存。
- **反例 5（评测失真与 `bypassCache` 穿透不全或绕过护栏）**：`/admin/eval`、`eval-live` 或调试请求传 `bypassCache=true`，若仅跳过回复缓存而未透传到 `ParallelRetriever`/`CorrectiveReplan`/`DeepSearchExecutor`/`ReActDeepSearchAgent kb_search` 的知识检索或仍复用 singleflight，评测结果仍会命中缓存；反之若 `bypassCache=true` 绕过 Layer 1 注入拦截则会造成安全回退。**控制**：`BypassCache` 经 `context` 全链路透传至所有知识检索点并跳过读/写/singleflight，但绝不绕过 Layer 1 护栏。
- **反例 6（一字之差专有名词碰撞）**：规范化若过度删词或走向量相似度，会把“百眼魔君怎么打”和“晦月魔君怎么打”混为一谈。**控制**：仅做首尾空白裁剪、连续空白折叠、ASCII 小写与尾部标点去除，绝不改写汉字、数字或核心词干。
- **反例 7（共享 64 MB `allkeys-lru` Redis 挤占关键业务键）**：在公网无频控前提下，若允许缓存超大回复或无限 TTL，可能通过 `allkeys-lru` 挤出 `AuthLimiter`、`AsyncMemoryQueue` 租约锁或 L1 工作态。**控制**：单条缓存硬上限 `<= 32 KiB`，采用保守 TTL（检索 1h、纯知识/直答回复 30m、含稳定联网证据回复 10m），并提供 `XLH_ASSISTANT_REPLY_CACHE_ENABLED` / `XLH_KB_SEARCH_CACHE_ENABLED` 开关支持秒级关停回退。

### 5. 明确未知与不在本轮范围
- **不在本轮范围**：公网 AI 接口按用户/IP 频控与日配额（`U3` 排除）；前端聊天页“重新生成”按钮或缓存徽标等任何 UI 改动（`U4` 排除）；26 -> 45 款知识库扩容与阶段 3 内部 `lightrag` 符号重命名；语义向量缓存与管理端清缓存 UI/API。
- **可调运行参数（上线后通过观测指标调优）**：真实公网命中率与共享 64 MB Redis 实际内存增量需上线后经新增指标与 `INFO memory` 观察，初始采用保守 TTL 与双开关保障零改代码回退。
