# AI 助手精确回复缓存、Graphiti 检索缓存与注入静态拒答

- Format: 2
- Status: COMPLETE
- Mode: FULL
- Risk: high
- Branch: feat/assistant-and-kb-cache
- Base: 1cbe6130e3f2e3b40e9c069affaac70687ba5459
- Owner: XiaoLanHe Engineering

## 背景与限制

详见 [research.md](research.md)。当前小蓝盒在 2C2G 共享 ECS 单进程架构上运行 AI 助手与 Graphiti 1.0 + FalkorDB 知识库，重复首轮攻略问答、相同知识检索请求及明显提示词注入拦截仍反复触发百炼聊天模型、Embedding 与 Rerank 调用。用户要求聚焦纯后端透明生效的缓存闭环（`U1`–`U4`）：精确回复缓存、Graphiti 检索缓存、Layer 1 直接提示词注入静态模板拒答与缓存命中观测指标，并在后端 API 可选支持 `bypassCache` 供调试或后续使用。

### 明确不做（Non-Goals）
- 不实现公网 AI 接口按用户/IP 频控、日配额、令牌桶或防刷风控系统（`U3` 明确排除；`bypassCache=true` 仅回退至当前无缓存基线路径，仍受既有 `searchAdmission` 与单次请求 `Budget` 约束）。
- 不修改任何前端界面或添加“重新生成”按钮、缓存命中徽标或前端开关（`U4` 明确排除）。
- 不做语义/向量相似度回复缓存（严格限定精确归一化匹配，杜绝专有名词串题）。
- 不新增容器、不修改 2C2G ECS 6 容器资源限额或 Redis 7.4 的 64 MB `allkeys-lru` 配置，不拆分服务。
- 不建设缓存管理后台 UI、手动/批量清缓存管理 API 或离线预热平台。
- 不缓存普通非 AI/非 Graphiti 业务接口，不引入外部安全审核模型或重构 Prompt/Agent 架构。
- 不执行 26 → 45 款知识库扩容或阶段 3 内部 `lightrag` 符号重命名。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2 U3|在 UnifiedAssistant 入口接入基于现有 Redis 7.4 的精确归一化回复缓存（透明覆盖 POST /api/chat/message 与 POST /api/chat/stream 的命中回放与干净 io.EOF 有界写穿），仅做保守归一化（首尾空白裁剪、连续空白折叠、ASCII 小写、去尾部标点，严禁改写汉字/数字/词干）；严格限定无上下文、非深度搜索、中性空画像（含 PreferredLanguages 与非空 Inferred）、LoadWorkingState 无错且为空、非强时效词、未降级（含 !WebDegraded、非 emptyReply、无缺失面、非 unitsPreferRecent）的 T0_DIRECT（非 guardrail_refusal）及纯知识/稳定联网 T2_RESEARCH（须满足 len(Evidence)>0 且严禁含 SourceCatalog、SourceForum 或 Owned=true）；纯知识/直答默认 TTL 30m，含稳定联网证据封顶 min(replyTTL, 10m)，单条 <= 32 KiB；键指纹含规范化问题、AIModel、AIFastModel、Prompt 摘要、WebEnabled 与 kbVersion；PG（kbVersion）或 Redis 异常均 fail-open 跳过读写（绝不使用固定占位键）并保持会话落库与流式接口契约|-|仅靠单机内存缓存（重启丢失且无法复用现有 Redis 监控与 64 MB LRU 边界）|-|
|I2|USER|U1 U2 U3|在 graphiti.Client.Search 接入基于现有 Redis 7.4 的精确检索缓存与进程内 context.WithoutCancel 同步 singleflight 并发去重（leader 与单调用方取消解耦，waiter 响应自身 ctx.Done()），对 Query 仅做保守归一化（首尾空白裁剪、连续空白折叠、ASCII 小写、去尾部标点，严禁改写汉字/数字/词干），键含 kbVersion、归一化 Query、GameCode、RegionCode、Mode、Limit 与 IncludeHistorical；仅缓存侧车 HTTP 200 且 !RerankDegraded 且 ResolveEpisodeSources 无错且 <= 32 KiB 的结果（健康空结果封顶 min(kbTTL, 5m)，非空默认 1h），PG 兜底降级与异常严禁写缓存，PG（kbVersion）或 Redis 异常严格 fail-open|-|仅缓存助手回复不缓存 Graphiti 检索（多轮对话、带画像用户、T4 深度检索与公开 /api/knowledge/search 仍反复消耗 Embedding+Rerank）|-|
|I3|USER|U1 U2 U3|将 UnifiedAssistant 的 Layer 1 直接提示词注入拦截（DetectDirectPromptInjection）改为零模型静态模板拒答：在 Generate、GenerateDiagnostic 与 Stream 均直接短路返回非空静态文案，消耗 0 次模型调用、不扣模型预算、不读不写回复缓存、不被 bypassCache=true 绕过，保持 Tier=T0_DIRECT、SkillID=guardrail_refusal、Route=string(legacy.RouteDirect)（即 DIRECT_CHAT）、非空 Degraded=&false 指针与正常会话落库及 SSE 协议契约|-|仅在非流式 Generate 入口静态拒答、Stream 仍走模型（会漏掉 Web 主路径流式节省）|-|
|I4|USER|U3|在 internal/platform/metrics 增补低基数白名单指标：缓存操作计数（按 layer=assistant_reply/kb_search 与 outcome=hit/miss/bypass/error）与 Layer 1 静态拦截计数，同步暴露至 Prometheus /metrics 与 /api/admin/observability/overview（贯穿 metrics、adminobs/entity、adminobs/repository/runtime、adminobs/presenter 的向后兼容只读扩展）；仅在对应缓存开启且请求进入缓存查/穿透判定路径时计入 hit/miss/bypass/error，不满足准入条件（多轮、带画像、工作态覆写、强时效、DeepSearch、注入拦截）或开关关闭的请求不计入 miss；尊重 IsTelemetrySuppressed(ctx)，缓存命中与静态拒答不计入真实模型 TTFT，Graphiti 缓存命中不递增侧车 HTTP 请求数（xiaolanhe_lightrag_requests_total）|-|仅暴露 Prometheus /metrics 而不扩展 /api/admin/observability/overview（管理端观测概览无法直观查看缓存命中与静态拦截数据）|-|
|I5|USER|U4|保持纯后端透明生效（前端与未传参调用方零改动），在 POST /api/chat/message 与 POST /api/chat/stream（JSON 请求体可选 bypassCache 布尔字段）及 GET /api/knowledge/search（查询参数可选 bypassCache=true/false，非法值返回 400）支持可选 bypassCache；bypassCache=true 时跳过回复缓存及经 context 透传至下游全部知识检索点（ParallelRetriever、CorrectiveReplan、DeepSearchExecutor、ReActDeepSearchAgent kb_search）的读、写与共享 singleflight，但绝不绕过 Layer 1 注入拦截|-|仅在聊天接口支持 bypassCache、不在 /api/knowledge/search 暴露参数（排查知识检索缓存时无法单次穿透回源）|-|
|I6|REQUIRED|I1 I2 R11 R12|提供零数据库迁移的混合 kb_version 跨进程自动失效机制：本进程 FinalizeDocumentStatus(PROCESSED) 与 Delete（含侧车部分删除失败）立即 INCR {prefix}:kb:gen 并清空进程内版本缓存；叠加 PG 仅过滤 WHERE status='PROCESSED' 的 COUNT、MAX(updated_at_us) 与 BIT_XOR(hashtextextended(concat(id, ':', content_sha256), 0)) 的 10s 进程内缓存（经可选窄接口暴露，PG 查询报错或 Redis 读取 kb:gen 非 Nil 报错时 fail-open 跳过本次缓存读写）|离线 CLI（ingest-knowledge-wiki/ingest-steam）入库、文档硬删除或部分删除失败后，缓存持续返回陈旧/已删攻略直至 TTL 过期，或导入态更新引发全局抖动|仅依赖 TTL 过期或仅用全表 COUNT/MAX(updated_at)（前者陈旧窗口长，后者硬删除后版本号倒退重命中旧键且导入期抖动）|-|
|I7|REQUIRED|I1 I2 I5 R13 R15 R18|保证评测不受缓存污染且具备秒级零代码回退能力：GenerateDiagnostic 强制全链路透传 BypassCache，admineval KnowledgeRunner.SearchKnowledge 显式传 BypassCache=true，且 cmd/eval-live 装配侧显式不挂载回复缓存与检索缓存（双重隔离 /admin/eval 与 eval-live）；在 internal/config、.env.example、deploy/ecs-2g.env.example 与 deploy/docker-compose.ecs-2g.yml 提供带显式默认值的可选开关与 TTL（XLH_ASSISTANT_REPLY_CACHE_ENABLED 默认 true、XLH_ASSISTANT_REPLY_CACHE_TTL 默认 30m 且联网证据封顶 min(ttl, 10m)、XLH_KB_SEARCH_CACHE_ENABLED 默认 true、XLH_KB_SEARCH_CACHE_TTL 默认 1h 且健康空结果封顶 min(ttl, 5m)，仅当 Redis 缓存客户端已装配时生效、未装配自动停用）|管理端 /admin/eval 与 eval-live 命中缓存导致延迟与质量评测失真；线上异常或 64 MB Redis 吃紧时无法零改代码秒级关停回退|硬编码永久开启缓存且不隔离评测（破坏评测真实性且无紧急止血开关）|-|
|I8|EXISTING|U3 U4 R1 R4 R10 R15 R18|保持 AI 助手严格只读、单进程模块化单体与 2C2G/64MB Redis 容器限额不变，遵守 Clean Architecture 依赖边界（缓存适配器位于 repository/adapter 层，usecase/entity/presenter 零 go-redis/pgx/adapter/config 导入），保持前端零改动、不做公网频控限流、未传 bypassCache 的既有聊天/检索契约与会话落库不变，保持离线 make eval（8 fixture + 70 replay）与全仓架构门禁全绿|-|-|-|
|I9|PROPOSAL|U3 U4 R15|公网 AI 接口按用户/IP 频控与日配额、前端聊天页“重新生成”按钮与缓存徽标、语义/向量相似缓存及管理端清缓存 UI/API|本轮不做（已由 U3/U4 明确排除，不进入 AC）|后续如有需要单独建规格评审|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I6 I7 I8|精确回复缓存对 POST /api/chat/message 与 POST /api/chat/stream 透明生效：仅做保守归一化（严禁改写汉字/数字/词干），满足首轮空上下文、非 DeepSearch、中性空画像（含 PreferredLanguages 与 Inferred）、LoadWorkingState 无错为空、非强时效、未降级、非 emptyReply、无 SourceCatalog/SourceForum/Owned=true、T2_RESEARCH 时 len(Evidence)>0、<= 32 KiB 条件的 T0_DIRECT 与纯知识/稳定联网 T2_RESEARCH 在命中时 0 模型调用返回完整正文/引用/Degraded=&false 并正常落库；纯知识/直答默认 TTL 30m，含稳定联网证据封顶 min(replyTTL, 10m)；流式仅在干净 io.EOF 写穿且客户端断开/错误绝不写缓存；任意隐私/上下文/时效/降级/超限/一字之差专有名词/配置或 kbVersion 变更均不误命中；PG（kbVersion）与 Redis 异常均 fail-open 跳过读写且绝不使用固定占位键|
|AC2|I2 I6 I7 I8|Graphiti 检索缓存在 graphiti.Client.Search 生效：Query 仅做保守归一化，相同 kbVersion 与查询参数命中缓存时 0 次侧车 HTTP 调用直接返回，并发未命中经 context.WithoutCancel singleflight 合并为 1 次侧车请求且 waiter 独立响应取消；仅侧车 HTTP 200 且 !RerankDegraded 且 ResolveEpisodeSources 无错且 <= 32 KiB 写缓存（健康空结果封顶 min(kbTTL, 5m)，非空默认 1h），PG 降级与报错绝不写缓存；混合 kb_version 在本进程入库/删除（含部分失败）立即失效，离线 CLI 直写 PG 在 <= 10s 内自动失效且不因 PENDING/PROCESSING 状态抖动或硬删除倒退；PG（kbVersion）与 Redis 异常均 fail-open|
|AC3|I3 I8|Layer 1 直接提示词注入在 Generate、GenerateDiagnostic 与 Stream 均由静态模板直接短路拒答，answerer 0 次调用、ModelCalls=0、不读不写回复缓存、不被 bypassCache=true 绕过，返回非空文案、Tier=T0_DIRECT、SkillID="guardrail_refusal"、Route=string(legacy.RouteDirect)（"DIRECT_CHAT"）、Degraded=&false 非空指针，并正常持久化消息与输出有效 SSE event: message；非注入正常游戏提问（如“出招指令”“控制台指令”）不被误拦|
|AC4|I5 I7 I8|POST /api/chat/message、POST /api/chat/stream（JSON 可选 bypassCache）与 GET /api/knowledge/search（Query 可选 bypassCache，非法布尔返回 400）向后兼容支持 bypassCache；bypassCache=true 时跳过回复缓存与全链路下游知识检索缓存（含 ParallelRetriever、CorrectiveReplan、DeepSearchExecutor、ReActDeepSearchAgent kb_search）的读、写与 singleflight；GenerateDiagnostic、admineval KnowledgeRunner 与 cmd/eval-live 装配侧双重隔离缓存；XLH_ASSISTANT_REPLY_CACHE_ENABLED（默认 true、TTL 默认 30m）与 XLH_KB_SEARCH_CACHE_ENABLED（默认 true、TTL 默认 1h）可零改代码独立关停且未装配 Redis 缓存时自动停用|
|AC5|I4 I8|Prometheus /metrics 与 /api/admin/observability/overview 准确暴露低基数缓存操作计数（layer=assistant_reply/kb_search, outcome=hit/miss/bypass/error）与静态拦截计数，绝不含用户文本/会话 ID/用户 ID/缓存键等高基数标签；仅在开关开启且进入缓存查询/穿透判定路径时计入统计，不满足准入条件（多轮/画像/工作态/强时效/DeepSearch/注入）或开关关闭的请求不计入 miss；遵循 IsTelemetrySuppressed(ctx)；回复缓存命中与静态拦截不污染真实模型 TTFT 直方图；Graphiti 缓存命中不递增 xiaolanhe_lightrag_requests_total；不改变任何前端代码与既有 JSON 字段兼容|
|AC6|I7 I8|符合 Clean Architecture 依赖边界（usecase/entity/presenter 零 go-redis/pgx/adapter/config 导入）、不新增容器或改变 2C2G Compose 内存限额、离线 make eval 78/78 与 make pr-check/make ci 全绿，生产发布后经零副作用或低成本验证确认开关、指标、缓存命中与回退路径完好|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|开启回复缓存且 Redis 与 PG 正常，新会话首轮空上下文、中性空画像、非时效 T2_RESEARCH（仅 SourceLightRAG 证据或稳定联网证据）与 T0_DIRECT 问答|先经 POST /api/chat/stream 首问（读至 io.EOF），再经 POST /api/chat/message 与另一新会话 POST /api/chat/stream 重复同问（含首尾空格/末尾问号差异）；测试“百眼魔君怎么打”与“晦月魔君怎么打”对照；核验纯知识回复 TTL 30m 与含稳定联网证据回复 TTL <=10m；随后测试中途断开流、T2_RESEARCH 空证据、含 SourceCatalog（UserID>0 已购）/SourceForum、含 PreferredLanguages、LoadWorkingState 报错、第 2 轮有上下文、强时效词（如“今天多少钱/史低”）、WebDegraded=true、emptyReply、>32 KiB 响应、更改 AIModel/AIFastModel/Prompt/WebEnabled 及 PG（kbVersion）/Redis 故障|首次干净 EOF 写穿，精确归一化同问 0 模型调用命中并返回完整正文/引用/Degraded=&false 且落库；一字之差专有名词不碰撞；联网回复 TTL 封顶 <=10m；中途断开、空证据、已购目录、社区帖、有偏好、WorkingState 报错、多轮上下文、强时效、降级、emptyReply、超 32 KiB 均不写或不命中共享缓存；变更配置自动换键；PG（kbVersion）与 Redis 故障均 fail-open 跳过读写且不回退固定占位键|
|S2|AC2|开启检索缓存且连接真实/模拟 Redis 与 PG 17 TruthStore|以相同查询先冷查再热查（含首尾空格/末尾标点差异与一字之差专有名词对照）；并发发起 5 个相同未命中查询且取消其中 1 个 waiter；分别模拟侧车 500 降级 PG、HTTP 200+RerankDegraded=true、ResolveEpisodeSources 报错、健康空结果（校验 TTL <=5m）；随后执行本进程 FinalizeDocumentStatus(PROCESSED)、DeleteDocument、Delete 部分失败、以及绕过 Redis 的跨进程 PG INSERT/DELETE 写库，并验证 PENDING/PROCESSING 写入与硬删除回退反例及 PG/Redis 故障|冷查 1 次侧车、热查 0 次侧车且一字之差不碰撞；5 并发合并为 1 次侧车且被取消 waiter 立即返回 context.Canceled 不影响其余 4 个；PG 降级/RerankDegraded/ResolveEpisodeSources 报错绝不写缓存；健康空结果按 <=5m 短 TTL 缓存；本进程入库/删库/部分删除失败立即失效、跨进程写库 <=10s 内自动失效、PENDING/PROCESSING 不触发失效、硬删除不回退命中历史键；PG/Redis 异常 fail-open|
|S3|AC3|UnifiedAssistant 注入会报错的 triage/retriever/answerer 与有效回复缓存|分别经 Generate、GenerateDiagnostic 与 Stream 发送中英文直接提示词注入（同时测试 bypassCache=true），再发送合法游戏提问（如“街霸出招指令怎么看”）|注入请求在三条入口均 0 次调用 triage/retriever/answerer、ModelCalls=0、不读不写缓存、返回非空静态拒答、Tier=T0_DIRECT、SkillID=guardrail_refusal、Route=DIRECT_CHAT、Degraded=&false，SSE 发出有效 event: message 且对话落库；合法游戏提问不被误拦|
|S4|AC4|回复缓存与检索缓存均已预热热键|调用 POST /api/chat/message、POST /api/chat/stream（传 bypassCache:true 与不传）及 GET /api/knowledge/search（传 bypassCache=true、false、非法值 abc）；在 T2_RESEARCH/CorrectiveReplan/T4_DEEP_SEARCH 下传 bypassCache=true；调用 GenerateDiagnostic、admineval KnowledgeRunner 并检查 cmd/eval-live 装配侧缓存 wiring；测试默认配置值、关闭 XLH_ASSISTANT_REPLY_CACHE_ENABLED / XLH_KB_SEARCH_CACHE_ENABLED 与未装配缓存客户端|bypassCache=true 强制回源且跳过读/写/singleflight，所有下游检索点均穿透；非法布尔返回 400；GenerateDiagnostic、KnowledgeRunner 与 cmd/eval-live 双重隔离缓存；开关默认 true（回复 30m/联网 <=10m、检索 1h/空结果 <=5m），关闭开关或未装配缓存时不触发任何 Redis 缓存操作|
|S5|AC5|独立 Metrics Registry 接入回复缓存、检索缓存、静态拦截与 adminobs overview|依次触发回复 cache miss/hit/bypass/error、检索 cache miss/hit/bypass/error、Layer 1 静态拒答；再发送不满足回复缓存准入条件的请求（多轮上下文、带画像、强时效、DeepSearch）与关闭缓存开关后的请求；再在 WithSuppressTelemetry(ctx) 下重复触发；抓取 Prometheus /metrics 与 /api/admin/observability/overview|两类输出计数精确匹配，白名单外无任何用户输入/ID/缓存键标签；非准入请求与开关关闭请求均未增加 miss 计数；抑制上下文下零增量；缓存命中与静态拒答未增加 TTFT 样本计数；检索缓存命中未递增 xiaolanhe_lightrag_requests_total；既有 overview JSON 字段零破坏且前端代码零变更|
|S6|AC6|完整实现并提交 PR 前与发布至 ECS 后|运行单元测试、竞态测试、真实 Redis 7.4 + 真实 PG 17 联合集成测试、make eval、make pr-check、make ci 与前端 diff/status 核对；获人工批准发布 ECS 后，凭 Bearer XLH_METRICS_TOKEN 核查 /healthz、/readyz、/metrics 缓存与静态拒答指标（不伪造生产管理员 session），执行可控低成本探针（0 模型费用静态注入探针 + <=2 次百炼 Embedding/Rerank 的只读 kb_search 冷/热/穿透三连；在线回复探针与在线切开关演练须另获人工逐项授权），并只读校验 Compose 默认开关、Redis 内存与邻居容器重启数|所有 PRE_MERGE 门禁全绿且 frontend/ 零改动；生产发布后健康、指标精确增量、低基数脱敏、Redis used_memory < 50 MiB 且 evicted_keys 增量 0、邻居容器 0 新增重启与 Compose 4 项缓存默认开关就绪均获真实证据验证|
