# 游戏助手统一自适应 Agent 架构与三级记忆演进 Plan

- Authoritative spec: [spec.md](./spec.md)
- Internal Agent contracts: [contracts/agent-contracts.md](./contracts/agent-contracts.md)
- Public Profile HTTP contract: [contracts/assistant-profile-http.md](./contracts/assistant-profile-http.md)

## 1. Selected Approach And Rejected Alternatives

### Selected Approach

采用 **「CloudWeGo Eino 确定性状态图编排 + 按需单步受限补查 Agent + Redis/MySQL 三级记忆 + Go 确定性约束与引用校验」** 的单一自适应架构：

1. **入口前置热加载**：所有请求进入对话用例后，并发从必选 Redis 7.4 读取 L1 工作态、L2 热会话窗口与 L3 画像缓存（未命中时回源 MySQL 并回填 Redis，彻底消除每轮 `SELECT ... FOR UPDATE` 写锁竞争）。
2. **单次分诊与规划合一（`TriageAndPlanNode`）**：结合热上下文一次性完成指代消解、会话临时约束合并与四级复杂度路由（`T0_DIRECT` / `T1_CATALOG_FACT` / `T2_RESEARCH` / `T3_PLANNING`）。
3. **确定性短路与并发检索**：
   - `T1_CATALOG_FACT` 直接走 Go 目录精确/别名/编辑距离消歧与含价详情服务，无需启动 ReAct Agent 或等待 LightRAG；
   - `T2_RESEARCH` 与 `T3_PLANNING` 使用 `errgroup` 并行调用允许的数据源，各自持有独立超时与错误隔离；仅当关键侧面缺失且剩余预算允许时触发最多 1 轮 `CorrectiveReplanAgent` 受限补查；
   - `T3_PLANNING` 中的游戏推荐硬约束（已拥有、硬预算上限、支持平台、目标区服）由 Go 领域引擎确定性过滤打分，避免大模型算错金额或放行违规候选。
4. **流尾零阻塞与用户可控长期记忆**：SSE `EOF` 落库并刷新 Redis 热滑窗后立即结束流；后台有界 Worker 队列异步完成 L2 四段结构化压缩，并仅在登录用户显式开启 `autoMemoryEnabled=true` 时异步提炼 `inferredPreferences`。

### Rejected Alternatives

- **保留基础/高级双模式开关**：两套编排导致行为、记忆刷新与测试矩阵长期分裂，线上真实业务只需一套按复杂度自适应分级的管线。
- **保留 LLM Supervisor 每步动态选子 Agent（原 `GameCopilot.nextAction`）**：当前业务合法转移完全确定（先检索证据、再按需约束规划、最后合成），用模型调用去选唯一合法动作只会白增 2~3 次串行 RTT 与成本。
- **默认向所有子任务 `fork` 全量多轮历史**：在线问答检索工具输出冗长，全量历史下放给每个检索器既浪费 Token，又容易让旧轮废弃话题污染检索词；由主控消解指代后下发类型化交接包更紧凑可靠。
- **无 Redis 的纯 MySQL 读写会话**：每轮前置加载会话、工作态与画像若全部打 MySQL，不仅增加主库锁争用，也使 L1 临时状态（如模糊消歧待确认槽位）缺乏自然 TTL 过期管理。

## 2. Clean Architecture And Dependency Flow

### Runtime Flow

```text
HTTP / SSE Entry (internal/entry, internal/assistant/entry)
  -> Presenter (internal/presenter, internal/assistant/presenter)
  -> Unified Chat & Assistant UseCases (internal/assistant/usecase)
       -> Memory Coordinator (Redis L1/L2/L3 hot cache + MySQL durable store)
       -> TriageAndPlan Node (internal/assistant/agent/eino)
       -> Tier Execution:
            T0: Synthesis Node
            T1: Catalog Disambiguation & Detail Port -> Synthesis Node
            T2: Parallel Retrieval -> Sufficiency Gate -> [0..1 CorrectiveReplanAgent] -> Synthesis Node
            T3: Parallel Retrieval -> Sufficiency Gate -> Go ConstraintEngine -> Synthesis Node
       -> Citation Validator & Stream Persister -> Async Compaction / Opt-in L3 Extractor Queue
```

### Compile-Time Ownership

- **Entry (`internal/entry`, `internal/assistant/entry`)**：路由注册、`xlh_session` 认证提取、同源校验、`X-Request-Id` 注入与响应头回写、HTTP/SSE `context.Context` 取消传播。
- **Presenter (`internal/presenter`, `internal/assistant/presenter`)**：请求体大小与字段白名单校验（`DisallowUnknownFields`）、`autoMemoryEnabled` 与 `inferredPreferences` JSON 映射、统一错误信封映射。
- **UseCase (`internal/assistant/usecase`, `internal/catalog/usecase`)**：四级编排状态机、预算账本、并行检索调度、充分性判定、L1/L2/L3 读写协调、后台异步合并队列接口。**严禁导入** `cloudwego/eino`、`cloudwego/hertz`、`database/sql`、`go-sql-driver/mysql`、`redis/go-redis`。
- **Entity (`internal/assistant/entity`, `internal/catalog/entity`)**：`Tier`、`TriageDecision`、`EffectiveConstraints`、`WorkingState`、`StructuredSummary`、`InferredPreferences`、`EvidenceRecord`、硬/软约束评估纯函数、编辑距离/别名评分纯函数与内联 `[ev_id]` 解析器。
- **Repository / Adapter (`internal/assistant/repository/{mysql,redis,lightrag}`, `internal/assistant/agent/eino`, `internal/catalog/repository/mysql`)**：Eino 模型与受限补查 Agent 适配、Redis `go-redis/v9` 脚本与键管理、MySQL 事务读写、官方 LightRAG HTTP 调用与重排适配、SearXNG HTTP 搜索。
- **Composition Root (`cmd/xiaolanhe/main.go`)**：初始化必选 MySQL、必选 Redis、必选 LightRAG，装配单一 `UnifiedAssistant`、有界后台记忆队列与 `/readyz` 探针，优雅停机时先停 HTTP 入口再限时排空后台记忆队列。

`.hooks/check-architecture.sh` 同步把 `github.com/redis/go-redis` 加入 `usecase` 与 `entity` 禁用驱动列表。

## 3. AI / Agent Classification, Tools, And Budgets

### Node Versus Agent Classification

| 组件 | 分类 | 模型控制范围 | Go 确定性控制范围 |
|---|---|---|---|
| `TriageAndPlanNode` | **Bounded Node**（单次结构化输出） | 识别意图、消解指代、提取本轮约束变更、产出 `T0~T3` 分级与 1~4 个 `QueryUnit` | Schema 强校验、`requiredFacets` 并集 ≤ 8 裁剪、Skill 工具/模式白名单校验、非法时确定性安全回退 |
| `CatalogFactResolver` | **Deterministic Capability**（零模型） | 无 | 精确/别名/编辑距离匹配、批量加载版本与区服价格、写入/消费 L1 `pendingDisambiguation` |
| `ParallelRetrievalExecutor` | **Deterministic Fan-out**（零模型） | 无 | 按 `QueryUnit` 并发调用数据源、独立超时、去重截断、服务端生成 `ev_id`、LightRAG 图谱配额重排与版本核验 |
| `CorrectiveReplanAgent` | **Bounded Agent**（最多 1 轮迭代 / 2 次只读工具调用） | 仅在首轮存在 `MissingFacets` 时，针对缺失侧面改写查询词并从允许的只读工具中选择补查 | 硬限制 `maxIterations=1, maxToolCalls=2, timeout=6s`，禁止重复已失败源，身份与范围由服务端注入 |
| `ConstraintEngine` | **Deterministic Policy + Optional Trade-off Node** | 仅对已通过确定性校验的候选生成推荐理由与权衡摘要 | 硬过滤已拥有（`Owned`）、超 `hard` 预算、平台不符与缺区服报价项；计算软偏好匹配分 |
| `SynthesisNode` | **Bounded Streaming Node** | 依据有效证据、候选结果与 `MissingFacets` 组织流式自然语言回答并标注 `[ev_id]` | 剥离未授权/不存在的 `[ev_id]`，仅将正文实际引用的合法来源渲染为尾注 |
| `CompactionNode` | **Background Bounded Node** | 将滑出保留窗口的历史对话与旧摘要归纳为四段结构化 JSON | 双阈值触发、单会话租约防重、水位乐观锁 CAS 落盘 |
| `PreferenceExtractorNode` | **Background Opt-in Bounded Node** | 从已完结/压缩的对话中提取高置信度品类、平台、排斥标签 | **仅当 `userID > 0 && autoMemoryEnabled == true` 时允许调度**；输出字段白名单过滤，永不触碰显式硬约束 |

### Read-Only Tool Registry And Trusted Context

所有工具均为**永久只读**；`userID`、已购权益视角、允许的 `LightRAGMode` 与超时全部来自服务端可信 `context.Context`，模型参数中不得传入用户身份：

| 工具名 | 归属数据源 | 单次硬超时 | 输出与边界 |
|---|---|---|---|
| `search_catalog_detailed` | `internal/catalog` (MySQL) | `500ms` | 返回 Top-K 游戏概览 + 别名命中原因 + 完整 `Editions`、区服/`GLOBAL` 现行 `Prices`、`Platforms` 与当前用户 `Owned` 标记 |
| `search_lightrag` | `internal/knowledge` (LightRAG 1.5.7) | `4.5s` | 调用官方 `/query/data`（仅限 `local/global/hybrid/mix`），经 Go 层配额重排（保底高分图谱关系）并附 `patchVersion` / `versionVerified` 标签 |
| `search_forum` | `internal/community` (MySQL) | `600ms` | 返回已发布且未封禁的社区讨论帖标题、摘要片段与站内链接 |
| `search_web` | `internal/adapter/websearch` (SearXNG) | `4.0s` | 仅当 `SearchEnabled=true` 且满足 `freshness=="recent"`、站内无该游戏通用资讯或补查升级时可用；结果强制打上 `external_web` 标签 |

### Request Budgets And Cancellation

| 复杂度等级 | 最大模型调用 | 最大工具调用 | 端到端总截止时间 |
|---|---:|---:|---:|
| `T0_DIRECT` | 2 | 0 | `15s` |
| `T1_CATALOG_FACT` | 2 | 2（纯本地 MySQL 目录读取） | `10s` |
| `T2_RESEARCH` | 3（含补查时 4） | 6 | `25s` |
| `T3_PLANNING` | 3（含补查时 4） | 8 | `30s` |

客户端断开 HTTP/SSE 连接时，`ctx.Done()` 立即取消在途模型流、并行检索 `errgroup` 及下游数据库/HTTP 请求；客户端已取消的请求不触发错误的重试提示，后台摘要队列仅对已成功落库的完整消息运行。

## 4. Storage, Schema, And Memory Lifecycle

### Top-Level Mandatory Redis Configuration & Keys

顶层新增 `RedisConfig`（承接原环境变量名 `XLH_REDIS_URL`、`XLH_REDIS_ALLOW_INSECURE`、`XLH_REDIS_KEY_PREFIX`，新增可选池与超时配置，保持向后兼容）：

| Redis Key 模式 | 类型 | TTL | 用途 |
|---|---|---|---|
| `{prefix}:asst:sess:{sessionKey}:state` | Hash / JSON | `24h`（活跃续期） | L1 工作态：`activeGameSlug`、`pendingDisambiguation`、本会话临时 `ConstraintOverrides`、更新版本号 |
| `{prefix}:asst:sess:{sessionKey}:window` | String (JSON) | `24h`（活跃续期） | L2 热快照：`sessionDBID`、`ownerUserID`、`structuredSummary`、`summaryThroughMessageID`、水位后未压缩消息列表 |
| `{prefix}:asst:prof:{userID}` | String (JSON) | `1h`（写时主动失效） | L3 用户画像读缓存（含显式偏好、`autoMemoryEnabled` 及 `inferredPreferences`） |
| `{prefix}:asst:lock:mem:{sessionDBID}` | String (SET NX PX) | `30s` | 后台异步摘要压缩与偏好提炼租约锁，防止多请求/多协程并发重复调模型 |

### MySQL 8.4 Additive Schema & JSON Namespace

1. **目录增量迁移（`migrations/mysql/` 新增向后兼容版本，单文件单 DDL）**：
   - 在 `game` 表新增 `platforms JSON NOT NULL`（默认 `JSON_ARRAY()`）与 `aliases JSON NOT NULL`（默认 `JSON_ARRAY()`），附 `JSON_TYPE(...) = 'ARRAY'` 检查约束；种子与后台保存接口同步支持平台和别名读写，未传时默认为空数组，不影响任何既有交易表。
2. **会话表复用**：
   - 复用现有 `conversation_session`（`summary_text` 存四段结构化 JSON 序列化文本或向后兼容旧纯文本摘要，`summary_through_message_id` 保持单调递增乐观水位，`metadata` 异步备份 L1 工作态以便 Redis TTL 过期后恢复会话仍能衔接）。
   - 优化 `FindOrCreateSession`：已存在会话走无锁主键/唯一键点查校验归属权（仅在首次创建冲突或属主绑定变更时进入短事务），消除每轮 `FOR UPDATE` 热点锁。
3. **用户画像 JSON 契约扩展（零表结构破坏，扩展 `player_profile.preferences->'$.assistant'`）**：
   - 在 `$.assistant` JSON 对象内新增：
     - `autoMemoryEnabled`: `boolean`（缺省解码为 `false`）；
     - `inferred`: `{"favoriteGenres":[...], "preferredPlatforms":[...], "dislikedTags":[...], "updatedAt":"..."}`（独立子对象，总 `$.assistant` 编码体积上限仍受 `4 KiB` 约束）。
   - **冻结与清空语义实现**：
     - `PUT /api/me/assistant-profile`：在 `ReadCommitted` 事务内读取现存 `$.assistant.inferred` 并原样保留，仅替换显式偏好字段与 `autoMemoryEnabled`（即使 `autoMemoryEnabled` 设为 `false`，旧 `inferred` 依然冻结保留在库中），随后删除 Redis `{prefix}:asst:prof:{userID}` 缓存；
     - `DELETE /api/me/assistant-profile/inferred`：在事务内仅执行 `JSON_REMOVE(preferences, '$.assistant.inferred')` 并失效 Redis 画像缓存，保留用户的显式偏好与 `autoMemoryEnabled` 值；
     - `DELETE /api/me/assistant-profile`：维持清空整个 `$.assistant` 命名空间与 `default_region` 的幂等语义，并失效 Redis 画像缓存；
     - 后台异步写入 `inferred` 时：在事务内先二次核验 `JSON_EXTRACT(preferences, '$.assistant.autoMemoryEnabled') = true`，若用户在提炼期间已关闭开关，则直接放弃写入（防止竞态越权落盘）。

## 5. Failure, Partial Result, And Degradation Matrix

| 故障点 | 行为与返回契约 |
|---|---|
| 启动时 Redis / MySQL / LightRAG 不可达或安全配置违规 | **Fail-closed**：启动直接退出，拒绝带病接流；`/readyz` 任一必选依赖超时返回 `503` |
| 对话中 Redis 瞬时超时/断连 | 会话归属校验与 L2 读取安全回源 MySQL 只读完成本轮回答（记录 `redis_degraded` 指标与告警日志），若 MySQL 也不可用则返回 `503` |
| `T1` 站内查价时 LightRAG 故障 | **完全不受影响**（`T1` 不调用 LightRAG），正常返回站内价格或模糊候选 |
| `T2/T3` 中 LightRAG 超时，但 Catalog/Forum 有可用证据 | **优雅降级（`partial`）**：使用已获站内证据作答，显式在回答备注中声明攻略知识库暂时繁忙，不返回 `504` |
| `T2/T3` 所有允许检索源均失败 | 返回可恢复的“当前检索源暂时不可用”受限说明且**不生成任何尾注引用**，不编造事实 |
| `TriageAndPlan` 输出非法 JSON | 触发确定性规则回退并显式记录 `fallback_reason` 指标与结构化事件 |
| 后台异步摘要或 L3 提炼超时/失败 | 仅记录 `assistant.memory` 错误指标与日志，水位保持不变留待下轮重试，**绝不影响已完成的玩家对话** |

## 6. Security, Privacy, And Observability

- **信任与鉴权边界**：`/api/me/assistant-profile` 与 `DELETE /api/me/assistant-profile/inferred` 强制校验 `xlh_session` Cookie 与写操作同源策略（Same-Origin）；未登录请求返回 `401 unauthenticated`，跨源写请求返回 `403 forbidden`。
- **防提示词注入**：所有来自 LightRAG、社区帖子与 SearXNG 网页的文本均包装在不可信证据边界内，内联引用校验器仅允许服务端本次运行签发的 `ev_1..ev_N` 及安全 URL（`http/https` 或 `/api/` 站内路径）。
- **开发者可观测性**：
  - HTTP 入口确保每个响应头携带 `X-Request-Id`；
  - 统一步骤日志 `event="assistant.step"` 记录 `request_id, run_id, session_id, tier, skill_id, step, latency_ms, ttft_ms, cache_hit, fallback_reason, outcome, error_class`；
  - Prometheus `/metrics` 新增低基数指标：`xiaolanhe_assistant_tier_total`、`xiaolanhe_assistant_ttft_seconds`、`xiaolanhe_assistant_step_duration_seconds`、`xiaolanhe_assistant_fallback_total`、`xiaolanhe_assistant_memory_cache_total`、`xiaolanhe_assistant_inferred_memory_total`（标签严格使用固定枚举白名单，零高基数 ID 与零用户输入）。

## 7. Phased Delivery Milestones

1. **Phase 1 — 统一四级状态图、目录含价/消歧与真实引用底座**：
   提升顶层必选 Redis 配置与基础连接探活；移除 `XLH_ADVANCED_AI_ENABLED` 与 `GameCopilot.nextAction`；落地 `T0~T3` 自适应编排、目录 `platforms/aliases` 增量迁移与模糊消歧含价详情、并行检索熔断、确定性推荐硬约束引擎与 `[ev_id]` 真实尾注渲染。
2. **Phase 2 — Redis/MySQL 三级记忆、无断层压缩与用户自动记忆开关**：
   落地 Redis L1 工作态、L2 无断层水位滑窗与后台异步四段结构化摘要；扩展 `player_profile` `autoMemoryEnabled`（默认 `false`）、冻结保留语义、`DELETE /api/me/assistant-profile/inferred` 接口及 React `AccountSettings` 开关与“清空自动记忆”按钮。
3. **Phase 3 — 受限补查 Agent、异步画像提炼、全链路追踪与 60 题真实评测门禁**：
   落地 `CorrectiveReplanAgent`（1 步定向补查）与 LightRAG 图谱配额/版本重排；接入 `autoMemoryEnabled=true` 时的后台偏好提炼 Worker；补齐 TTFT/步骤级观测指标与真实执行回放版 `cmd/eval-assistant`（60 题黄金种子集），完成全量门禁与 `report.md`。

## 8. Architecture Compliance And Traceability

| Planned change | Owner/module | Requirement |
|---|---|---|
| 顶层必选 Redis 配置、TLS/明文校验、连接池与 `/readyz` 探针；禁用 `usecase/entity` 导入 `go-redis` | `config`, `platform`, `cmd/xiaolanhe`, `.hooks` | AC2 |
| 移除 `XLH_ADVANCED_AI_ENABLED` 与 `GameCopilot.nextAction`，实现单套 `T0~T3` 自适应编排器 | `assistant/usecase`, `assistant/agent/eino`, `cmd/xiaolanhe` | AC1 |
| 前置 Redis 并行加载 L1/L2/L3 与 `TriageAndPlan` 指代消解、`EffectiveConstraints` 优先级合并 | `assistant/usecase`, `assistant/entity`, `assistant/repository/redis` | AC3 |
| 读端 `id > watermark` 无断层滑窗、SSE 流尾异步解耦与四段结构化摘要单调 CAS | `assistant/usecase`, `assistant/repository/{redis,mysql}` | AC4 |
| `autoMemoryEnabled`（默认 `false`）、关闭时冻结保留 `inferred`、`DELETE /api/me/assistant-profile/inferred` 与前端开关/清空按钮 | `assistant/{entity,usecase,presenter,entry,repository}`, `frontend/xiaolanhe-web` | AC5 |
| 目录 `platforms/aliases` MySQL 增量迁移、别名/编辑距离消歧、批量含价详情与 `T1` 短路 | `migrations/mysql`, `catalog/{entity,usecase,repository/mysql}`, `assistant` | AC6 |
| `errgroup` 并行多源检索、独立超时、`partial` 降级与联网搜索触发边界 | `assistant/usecase`, `adapter/eino`, `adapter/websearch` | AC7 |
| 统一 `requiredFacets <= 8`、Go 确定性推荐硬约束过滤打分、`CorrectiveReplanAgent` 与 `MissingFacets` 透传 | `assistant/entity`, `assistant/usecase`, `assistant/agent/eino` | AC8 |
| LightRAG `chunk/entity/relationship` 配额重排与补丁版本适用性标记 | `knowledge`, `assistant/repository/lightrag` | AC9 |
| `Evidence.ID` 全链路保留、内联 `[ev_id]` 解析校验与按实际引用渲染尾注 | `assistant/entity`, `assistant/agent/eino`, `adapter/eino` | AC10 |
| `X-Request-Id` 响应头、`request_id + run_id` 步骤结构化日志与 TTFT/回退 Prometheus 指标 | `platform/httpx`, `platform/metrics`, `assistant/usecase` | AC11 |
| 真实执行回放版 `cmd/eval-assistant`（60 题种子集）、架构与静态门禁、文档更新及 `report.md` | `assistant/eval`, `cmd/eval-assistant`, `ARCHITECTURE.md`, `specs` | AC12 |
