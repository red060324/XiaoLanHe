# P2 PostgreSQL 运营工作台现状调研与依据

|U|原话|出处|
|---|---|---|
|U1|关于管理员，我感觉是不是应该单独加一个页面/子目录来管理，而不是把所有东西都放在个人主页。。。还有知识图谱可视化也应该和其他的配置放在一个层级吧？？还有关键的业务/技术监控/日志观测；你看看；|管理员初次反馈第 2 项|
|U2|ok我觉得可以，那就按这个方向来，能交给哈基米的都让他来|四阶段路线调研后接受方向|
|U3|嗷嗷部署完了，那你继续干之后的|P1 部署上线后指示启动 P2|
|U4|直接放在 /admin 首页（上方运营看板 + 下方 5 个工具入口），不新增额外子路由|P2 入口布局澄清确认（A1）|
|U5|补全轻量持久化字段（向后兼容写入降级标记与原因），历史未采集时段标「未采集」且零样本标「无样本」|P2 助手降级率口径澄清确认（A2）|
|U6|历史创建口径（按北京时间 created_at 计，包含后续被软删/隐藏的帖子和评论，避免删帖回改历史），同时可附注当前有效存量|P2 社区内容口径澄清确认（A3）|
|U7|支持切换「今日 / 近 7 天 / 近 30 天」，展示核心 KPI 卡片 + 按日趋势（折线/柱状或明细表）|P2 时间窗口与展示形态澄清确认（A4）|

已确认的四阶段路线上下文（U2 所指背景，非新增用户原话）：P0 图谱搜索修复与 P1 `/admin` 独立管理后台均已合入 `master` 并部署上线；P2 在 `/admin` 内提供基于现有 PostgreSQL 的运营工作台，候选指标为新增用户、发帖数与独立发帖人数、评论量、助手问答与降级率（不纳入订单、券、游戏目录或自定义报表），遵守 2G 共享 ECS 资源边界，不迁回旧 MySQL 看板、不引入付费 BI 或独立数仓、不扩容机器；P3 技术监控/脱敏日志/链路追踪另行推进，本期不做占位。

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|migrations/postgres/001_initial_schema.sql#L5-L18|`user_account` 包含 `role`（`user`/`admin`）、`status`（`active`/`disabled`）及 `created_at`（`TIMESTAMPTZ`），当前仅建有用户名唯一索引，缺少 `created_at` 索引。|仅核对建表 DDL，未实测线上用户行数。|
|R2|git|migrations/postgres/001_initial_schema.sql#L156-L194|`community_post` 与 `community_comment` 均为软删除表（`status` 取 `published`/`hidden`/`deleted` 并记 `deleted_at`），保留创建时刻 `created_at`；`community_post` 仅有 `WHERE status = 'published'` 局部时间索引，`community_comment` 无以 `created_at` 开头的索引。|已核对 `002`–`004` 迁移均未新增覆盖全量 `created_at` 窗口的索引。|
|R3|git|internal/community/repository/postgres/store.go#L101-L130|发帖（`CreatePost` `#L101-L130`）与发评（`CreateComment`/`CreateReply` `#L411-L443`）写主表并在同事务记 `community_event`；删帖（`DeletePost` `#L181-L189`）与删评（`DeleteComment` `#L455-L469`）只软更新 `status='deleted'` 不物理删行，故按主表 `created_at` 可统计稳定历史创建量，按 `status='published'` 可得当前有效存量。|仅覆盖应用层写路径，不涵盖数据库手工物理删除。|
|R4|git|migrations/postgres/001_initial_schema.sql#L63-L98|`conversation_message` 存 `session_id`、`role`（`user`/`assistant`）、`model_name`、`metadata`（`JSONB`）与 `created_at`，仅有 `(session_id, created_at)` 与 `(session_id, id)` 索引，无 `(role, created_at)` 索引；`chat_feedback` 已有 `(rating, created_at DESC)` 索引。|历史助手消息的 `metadata` 缺省为 `{}`。|
|R5|git|internal/usecase/chat.go#L364-L376|`Chat.Run`（`#L254-L270`）与流式 `persistingStream.Recv`（`#L431-L454`）仅在回答成功完成后写 `role='assistant'` 行，`Answer`/`AnswerStream`（`#L58-L76`）目前无降级字段；且 `saveAssistantMessage`（`#L364-L376`）在 `deepSearch`/`citations`/`progress` 均空时退化调用 `SaveMessageWithKey` 写入 `{}`，扩展 `MessageMetadata`（`internal/usecase/citations.go#L32-L36`）时必须把 `meta.Degraded != nil` 纳入 `hasMeta`，否则 T0 正常直答与 guardrail 拒答会被排除出分母而虚高降级率。|上游失败/中断仍不写助手消息，不含在已完成问答分母内（系统失败归 P3）。|
|R6|git|internal/assistant/usecase/unified.go#L345-L351|`UnifiedAssistant` 在 `triage` 降级（`#L345-L351`）、`all_sources_failed`（`#L525-L529`）、`replan` 降级（`#L567-L569`）、`partial_source`（`#L581-L584`）时仅记录进程内存 `RecordAssistantFallback`，重启清零；`DeepSearchExecutor` 全源失败（`internal/assistant/usecase/deep_search.go#L577-L579`）记 fallback，而部分来源失败（`#L581-L583`）仅写 `notes` 未记 fallback；`progress` 内的 `status="degraded"` 另含网页精读退回摘要（`unified.go#L1016-L1028`、`deep_search.go#L465-L482`）。|需通过结构化字段显式传递与持久化降级状态，不依赖易失内存指标或脆弱的 `progress` 推断。|
|R7|git|deploy/docker-compose.ecs-2g.yml#L10-L43|2G 共享 ECS 中 PostgreSQL `mem_limit: 420m`、`shared_buffers=128MB`、`work_mem=4MB`、`max_connections=40`（与 LightRAG 共享），Go 应用 `mem_limit: 192m`（`#L130-L148`），连接池默认 `max_open=25`（`internal/config/config.go#L524`）。|未连接生产库实测行数与查询耗时，需在本地隔离库验证执行计划与并发开销。|
|R8|git|frontend/xiaolanhe-web/src/components/AdminWorkspace.tsx#L168-L197|P1 已在 `/admin` 首页展示标题与 5 个工具卡片（`frontend/xiaolanhe-web/src/lib/adminRoute.ts#L1-L29`），所有 `/admin` 视图受 `AdminGate`（`frontend/xiaolanhe-web/src/components/AdminGate.tsx#L19-L65`）七态门禁保护。|当前 `/admin` 首页尚无运营数据概览与趋势展示组件。|
|R9|git|frontend/xiaolanhe-web/src/lib/api.ts#L299-L315|`api.ts` 已自动为所有 `/api/admin/` 前缀请求注入 `adminSession` 的 `AbortController` 与 401/403 拒绝回调 `watchAdminDenials`。|新增 `/api/admin/...` 只读接口可自动继承 P1 切号/离页取消与降权复核。|
|R10|git|internal/storage/storage.go#L32-L86|`internal/storage.Bundle` 是唯一数据库装配边界，`.hooks/check-architecture.sh`（`.hooks/check-architecture.sh#L14-L53`）强制 `usecase`/`entity`/`presenter` 隔离 `pgx`/`hertz`/`adapter`/`storage`，且 `cmd/*` 须经 `internal/storage` 注入仓储。|新增运营统计模块须遵循 Clean Architecture 分层并经 `storage.Bundle` 装配。|
|R11|git|internal/community/entry/http.go#L60-L67|既有管理接口统一挂载于 `/api/admin/...` 并经 `httpauth.RequireRole(auth, auth.RoleAdmin)` 校验管理员权限（`internal/platform/httpauth/middleware.go#L54-L69`）。|只读统计接口复用同一管理员鉴权中间件并做参数白名单校验。|
|R12|git|internal/entry/http.go#L285-L304|Hertz `registerWeb` 对非 `/api/*` 路径回退 `index.html`，未知 `/api/*` 返回 404；前端继续在 `/admin` 首页承载看板，不新增管理子路由。|不改变既有路由回退或反代配置。|
|R13|git|internal/assistant/agent/eino/deep_search_react.go#L316-L443|生产主入口装配的是 `ReActDeepSearchAgent`（`cmd/xiaolanhe/main.go#L290-L346`），`DeepSearchExecutor` 仅作回退兜底；`ReActDeepSearchAgent` 在工具初始化/绑定/首轮模型失败回退（`#L316-L344`、`#L392-L398`）、超时/模型预算耗尽（`#L365-L374`）、中途模型报错（`#L401-L403`）、工具预算耗尽（`#L425-L429`）与零证据收尾（`#L441-L443`）时均未调用 `RecordAssistantFallback`，且 `DeepSearchOutcome`（`internal/assistant/usecase/deep_search.go#L122-L126`）无降级字段。|必须扩展 `DeepSearchOutcome` 与 `UnifiedAssistant`/`Answer`/`AnswerStream` 透传完整降级标记与低基数原因，才能避免生产深度搜索大面积漏计（假阴性）。|
|R14|git|internal/adapter/postgres/migrate.go#L88-L106|应用内置迁移器在单个事务内执行每个 `.sql` 文件并写入 `schema_migration`，因此 PostgreSQL 禁止在迁移文件中使用 `CREATE INDEX CONCURRENTLY`。|新增 `005` 索引迁移须使用 `SET LOCAL lock_timeout='5s'` 与 `CREATE INDEX IF NOT EXISTS`（沿用 `004` 锁超时保护惯例）。|

## 核对方法、替代方案与反证边界

### 1. 代码核对与现状分类
- **可复用实现**：P1 `/admin` 壳层与 `AdminGate` 权限状态机（R8）、`api.ts` 对 `/api/admin/` 的统一会话中止与降权监听（R9）、`httpauth.RequireRole` 鉴权（R11）、`internal/storage.Bundle` 与嵌入式事务迁移器（R10、R14）、软删除保留创建时间戳的 `community_post`/`community_comment` 主表（R2、R3）。
- **需补齐的缺口**：
  1. `user_account`、`community_post`（含非 published 行）、`community_comment`、`conversation_message(role='assistant')` 均缺少覆盖 `created_at` 时间窗范围聚合的轻量索引（R1、R2、R4）。
  2. 助手落库路径缺少显式结构化降级标记：既缺少 `DeepSearchOutcome` / `Answer` / `AnswerStream` / `MessageMetadata` 透传（R5、R6、R13），也需修改 `saveAssistantMessage` 的 `hasMeta` 条件确保 T0 正常直答同样写入 `degraded: false`（R5）。
- **未证实项（未知边界）**：当前生产 PostgreSQL 各表精确行数与峰值连接数未直接探测（遵循未获批不操作生产原则）；将在本地隔离 PostgreSQL 构造代表性数据量做执行计划（`EXPLAIN`）与并发对照验证，并在发布验收阶段做只读核对。

### 2. 方案对比与取舍
- **看板载体**：
  - 保留现状（无看板）：无法满足运营日常查看诉求。
  - 新增独立 `/admin/analytics` 子路由：增加导航项与 History 路由变更，违背 U4 确认。
  - **选定最小方案（U4）**：直接嵌入 `/admin` 首页上方，下方保留 5 个工具卡片，不改动 `adminRoute.ts` 白名单与深链契约，且仅进入 `/admin` 首页时按需拉取数据（进入 `/admin/channels` 等子页不发看板请求）。
- **助手降级率持久化方式与降级词表边界**：
  - 方案 A（仅从现有 `metadata.progress` 推断）：漏掉 `triage`/`replan` 降级与 `ReActDeepSearchAgent` 回退/超时/预算/零证据路径（R6、R13），且混入普通网页精读退回摘要，口径失真。
  - 方案 B（新建 `assistant_run_event` 事件表）：在聊天热路径新增跨表写与数据留存治理，对 2G ECS 增加写放大与存储占用。
  - **选定最小方案（U5）**：向后兼容扩展 `MessageMetadata`（新增可空指针 `*bool` 字段 `degraded` 与低基数枚举切片 `degradeReasons`），并将 `meta.Degraded != nil` 纳入 `saveAssistantMessage` 的 `hasMeta` 条件，使所有新生成的已完成助手回答（含 T0 直答与 guardrail 拒答）单次落库即显式携带 `degraded: false` 或 `degraded: true`。
  - **降级判定与低基数原因词表**：
    - 计入降级（`degraded = true`）：`triage_fallback`（Triage 模型/解析/契约回退）、`retrieval_partial`（并行检索部分源失败）、`retrieval_all_failed`（并行检索全源失败）、`replan_fallback`（Replan 回退）、`deep_search_fallback`（ReAct 执行器因工具初始化/绑定/首轮模型失败回退到确定性执行器）、`deep_search_partial`（深度搜索部分来源失败）、`deep_search_all_failed`（深度搜索零证据或全源失败）、`deep_search_interrupted`（深度搜索中途超时/模型报错/模型或工具预算耗尽）。
    - 不计入降级（`degraded = false`）：正常 `T0_DIRECT` / `T1_CATALOG_FACT` / `T2_RESEARCH` / `T3_PLANNING` / `T4_DEEP_SEARCH`（`complete`、`diminishing_returns` 或带证据的 `max_iterations` 正常收束），以及 `T2` 快速精读回退到搜索摘要（仍持有原始有效搜索证据）。
    - **口径诚实性**：查询端依据 `metadata ? 'degraded'` 严格分离已采集样本与历史未采集样本——窗口内无任何助手回答标 `no_samples`（无样本）；有回答但均无 `degraded` 键标 `uncollected`（未采集）；新旧混存窗口仅基于已采集样本计算降级率并标 `partial` 与未采集条数。同时明示该比率分母为**已完成落库的助手回答**，不含上游中断未落库请求（归属 P3）。
- **2G ECS 查询保护**：
  - 每次刷新直扫全表且无并发收敛：可能挤压 `max_connections=40` 与 `work_mem=4MB`（R7）。
  - **选定最小方案**：通过向后兼容迁移 `005`（含 `SET LOCAL lock_timeout='5s'`，R14）补齐 4 个轻量时间索引；只读查询强制只读事务与独立超时（`3s`）；按窗口键（`today`/`7d`/`30d`）叠加短 TTL 进程内缓存（`30s`）与并发单飞（`singleflight`），前端提供带冷却节流的手动刷新按钮，看板失败时仅局部展示错误与重试，不阻塞下方 5 个管理工具入口。

### 3. 反例与推翻条件
- **反例 1（历史 0% 假阳性）**：若旧消息 `metadata = {}` 被当作 `degraded = false` 计入分母，上线首日查询近 7 天会把历史全算成 0% 降级，直接推翻“口径可信”目标。
- **反例 2（T0 直答漏出分母假阳性）**：若扩展 `MessageMetadata` 时未将 `meta.Degraded != nil` 纳入 `saveAssistantMessage` 的 `hasMeta`，T0 正常直答仍写入 `{}` 并被 `metadata ? 'degraded'` 排除出分母，会导致降级率系统性虚高。
- **反例 3（生产 ReAct 深度搜索假阴性）**：若仅在 `RecordAssistantFallback` 调用点打标而遗漏 `ReActDeepSearchAgent` 回退/超时/预算/零证据路径及 `DeepSearchExecutor` 部分源失败路径，线上深度搜索降级将大面积漏计。
- **反例 4（删帖回改历史）**：若社区发帖/评论按 `WHERE status = 'published'` 统计趋势，管理员删除昨天 1 篇违规帖会导致昨天发帖量与发帖人数减少，推翻 U6 历史创建口径。
- **反例 5（子页多余请求）**：若看板拉取写在 `AdminWorkspace` 外层而未限定 `page === 'home'`，管理员直达 `/admin/graph` 也会触发 PG 聚合查询，违背 P1 按需加载边界并增加 PG 压力。
- **反例 6（时区错日）**：若 SQL 直接按 UTC `DATE(created_at)` 分桶，北京时间 `00:00–07:59` 的数据会被计入前一天，推翻 U6 北京时间自然日口径。
