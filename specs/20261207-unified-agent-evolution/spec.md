# 游戏助手统一自适应 Agent 架构与三级记忆演进 Spec

- Status: `APPROVED — PHASE 1 IMPLEMENTING`
- Owner: red060324
- Source: 2026-12-07 游戏助手 Agent 深度调研与架构演进确认（统一四级状态图、必选 Redis 热记忆层、无断层压缩、用户可控自动记忆开关与真实执行评测门禁）
- Branch: `codex/unified-agent-evolution`
- Mode: `FULL`
- Supersedes Assistant orchestration, memory, and profile-inference rules in:
  `../20260904-advanced-ai-architecture/spec.md`
- Preserves relational MySQL 8.4 and official LightRAG + Milvus storage ownership from:
  `../20260907-mysql-milvus-migration/spec.md`

## Goal

将小蓝盒（XiaoLanHe）只读游戏助手从当前“基础模式 / 高级模式”割裂且串行高延迟的实验编排，升级为一套面向生产环境的**单轨四级（`Tier 0 ~ Tier 3`）自适应状态图 + Redis/MySQL 三级记忆体系 + 可验证证据与约束引擎**：

1. 消除 `GameCopilot.nextAction` 无效模型调用与串行工具阻塞，按问题复杂度动态短路；
2. 将 Redis 7.4 升级为平台与助手必选运行时依赖，构建 **L1 会话工作态 + L2 无断层热滑窗/异步结构化摘要 + L3 用户显式画像与默认关闭的可选自动记忆**；
3. 补齐站内目录版本/价格详情投影、别名与编辑距离模糊消歧、权威源短路兜底、LightRAG 版本感知重排及内联 `[ev_id]` 真实引用渲染；
4. 建立面向开发者的 `request_id -> run_id -> step` 全链路追踪与基于真实代码回放的可执行评测门禁，并按 **Phase 1 → Phase 2 → Phase 3** 三阶段有序交付验收。

## Decisions

1. **废弃双轨开关，统一为单套四级自适应编排管线**：
   移除 `XLH_ADVANCED_AI_ENABLED` 运行时分叉与 `GameCopilot` 中仅在唯一合法动作上付费调模型的 `nextAction` 循环。所有聊天请求（`POST /api/chat` 与 SSE 流式入口）统一经过同一编排管线，按 `TriageAndPlan` 节点判定的复杂度进入四条确定性分支：
   - `T0_DIRECT`（闲聊 / 寒暄 / 明确追问澄清）：直接进入流式回答或澄清输出；
   - `T1_CATALOG_FACT`（站内查价 / 查版本 / 查收录与已购状态）：走 Go 确定性目录精确+模糊消歧与含价详情服务，命中或确认站内未上架即刻合成返回，不触发 LightRAG；
   - `T2_RESEARCH`（攻略 / 机制 / 补丁资讯 / 跨源问答）：并行拉取允许的知识源（LightRAG、社区、目录、条件触发 Web），经充分性门禁（最多 1 次定向受限补查 Agent）后流式合成；
   - `T3_PLANNING`（预算/平台/偏好游戏推荐、阵容配队）：并行候选召回 → Go 确定性硬约束过滤与软偏好打分 → 单次权衡推理与流式输出。
2. **Redis 7.4 提升为平台与游戏助手必选运行时依赖**：
   将 `XLH_REDIS_URL`、`XLH_REDIS_ALLOW_INSECURE`、`XLH_REDIS_KEY_PREFIX` 从秒杀子配置提升为应用顶层必选配置（秒杀未开启时同样在启动阶段与 `/readyz` 探针强校验连接；生产环境维持 `rediss://` 默认安全契约，仅本地/CI 显式配置 `XLH_REDIS_ALLOW_INSECURE=true` 允许明文）。通过 `{prefix}:asst:*` 命名空间隔离助手热数据与秒杀 `{prefix}:fs:*` 数据；MySQL 8.4 继续作为会话原文、滚动摘要和用户画像的最终权威持久化存储（System of Record）。
3. **入口标准时序固定为「Redis 并行热加载 → 意图识别与指代消解」**：
   每轮对话先从 Redis 热层并行读取会话 L1 工作态、L2 摘要+未压缩消息滑窗以及登录用户 L3 画像缓存（Cache Miss 时回源 MySQL 并回填 Redis，不再在每轮读取路径上对 `conversation_session` 执行 `SELECT ... FOR UPDATE`），随后将有效上下文送入 `TriageAndPlan` 节点一次性完成指代消解、意图分级与本轮有效约束合并。
4. **三级记忆分层与优先级契约（`L1 > L3 显式 > L3 自动提炼`）**：
   - **L1 会话工作态（Working State）**：存于 Redis Hash 并异步同步至 `conversation_session.metadata`，记录 `activeGameSlug`、`pendingDisambiguation`（待玩家确认的模糊候选列表与原查询槽位）及本会话临时约束覆盖（如“今天预算 60 元”），优先级最高；
   - **L2 会话情景记忆（Gapless Rolling Window & Structured Summary）**：读端加载 `summary_text` + **`id > summary_through_message_id` 的全部未压缩消息**（受最大安全 Token/字符上限保护），彻底消除固定 `LIMIT 8` 与 `12,000` 字压缩阈值之间的失忆断层；流式回答在 `EOF` 落库与更新 Redis 后立即向客户端结束流，由后台按 `session_id` 合并的有界异步队列在未压缩消息 `>= 12 条` 或 `>= 6,000 字符` 时保留最近 4 条（2 轮）、将更早完整轮次压缩为结构化四段摘要（`confirmed_facts` / `active_constraints` / `rejected_items` / `open_questions`），通过单调水位 CAS 写回 MySQL 与 Redis；
   - **L3 跨会话用户画像（Explicit + Opt-in Inferred）**：存于 `player_profile.preferences` 的 `$.assistant` 命名空间并通过 Redis 读缓存加速。
5. **用户可控的 L3 自动记忆开关（默认关闭，关闭时冻结不删，配独立清空接口与按钮）**：
   - 在用户助手画像中新增布尔开关 `autoMemoryEnabled`，**默认值为 `false`（关闭）**；未登录访客恒为关闭且不可读写 L3；
   - 当 `autoMemoryEnabled == false` 时：后台**不执行**跨会话偏好提炼，对话编排**不注入**任何 `inferredPreferences`；
   - 当用户主动开启 `autoMemoryEnabled == true` 时：会话完结或压缩节点触发后台异步提炼任务，仅向独立的 `inferredPreferences` 子结构写入推断出的品类、平台与排斥标签（绝不修改 `defaultRegion`、`maxPriceMinor` 等显式硬约束字段）；
   - 当用户将 `autoMemoryEnabled` 从 `true` 切回 `false`（`PUT /api/me/assistant-profile`）时：**立即暂停新提炼并停止向助手上下文注入自动记忆，但冻结保留已有 `inferredPreferences` 数据不删除**；
   - 新增幂等接口 `DELETE /api/me/assistant-profile/inferred`（返回 `204`）并在前端「账号 -> 助手偏好」面板提供独立的**“清空自动记忆”**按钮与当前已提炼标签展示；原有的 `DELETE /api/me/assistant-profile`（“清空偏好”）则一并清空显式偏好、开关状态与自动记忆。
6. **子任务隔离采用「自包含类型化交接包 + Run-Local 共享黑板」**：
   所有并行检索器与受限补查 Agent 均不接收原始多轮聊天记录，仅接收由 `TriageAndPlan` 消解完指代的自包含 `QueryUnit` 与 `EffectiveConstraints`；工具原始返回留在执行器局部，校验去重并分配服务端 `ev_id` 后写入单次运行级 `EvidenceStore` 黑板。
7. **目录检索含价详情、别名/编辑距离模糊消歧与并行熔断降级**：
   - 为游戏目录补充结构化支持平台（`platforms`）与常用别名（`aliases`）元数据，站内检索按 `精确 Slug/名称 -> 别名匹配 -> 编辑距离近似排序` 执行；单个高置信度近似候选发起反问确认，2~3 个相近候选列出供选；
   - 目录工具与推荐校验批量加载候选游戏的 `Editions + 区服/GLOBAL 有效 Prices + Platforms + Owned`，消除“有链接无价格”盲区；
   - 多源检索使用并行 `errgroup` 与独立超时；可选源或部分源超时降级为 `partial` 并诚实说明，不再把目录已命中的可答请求拖成 `HTTP 504`；硬预算超标或已拥有的游戏在 `recommend_games` 合格清单中确定性剔除。
8. **内联证据绑定与版本感知重排**：
   - `Evidence.ID`（如 `ev_1`）保留至 `AnswerNode`，提示词要求可核查事实（价格、版本、补丁数值、机制结论）标注 `[ev_id]`；服务端解析正文实际引用的合法 `ev_id` 渲染尾注来源列表，彻底废除“无脑拼接全部检索结果”的假引用；
   - Go 知识适配层对 LightRAG `/query/data` 返回的 `chunks / entities / relationships` 采用类型配额保底（防止纯文本块挤掉关键图谱关系）与补丁版本适用性核验；无法确认适用版本时标注 `版本待核实`。
9. **面向开发者的全链路可观测与两层真实评测 Harness**：
   - 保持玩家界面干净，不向终端玩家暴露内部排障 ID；通过 HTTP 响应头 `X-Request-Id` 与后端结构化事件中的 `request_id + run_id + session_id + step` 贯通全链路，补齐首字延迟（TTFT）、各源耗时、缓存命中与隐式回退原因指标（严禁记录对话原文、画像明文与密钥）；
   - 将 `cmd/eval-assistant` 从“读取预填静态观察值”升级为**真实执行编排管线与固定工具回放快照**的确定性评测器（覆盖 60 题黄金种子契约中的核心回归集），支持离线 CI 零网络门禁与准生产真实模型回放两种运行模式。
10. **保持永久只读安全红线与三阶段渐进交付**：
    助手不拥有任何领券、下单、支付、秒杀预约或社区发帖/删帖写工具。实施过程严格划分为 **Phase 1（统一四级状态图 + 目录含价/消歧 + 真实引用）→ Phase 2（必选 Redis 热层 + 无断层 L1/L2 记忆 + L3 自动记忆开关与前端）→ Phase 3（1 步受限补查 Agent + 后台自动画像提炼 + 60 题可执行评测与全链路观测）** 分步推进验收。

## Scope

### In scope

- 顶层必选 Redis 配置解析、TLS/明文门禁校验、连接池生命周期与 `/readyz` 并发健康检查集成。
- 移除 `XLH_ADVANCED_AI_ENABLED` 双轨分支与 `GameCopilot.nextAction` 模型选动作循环，落地统一四级自适应编排器。
- 游戏目录新增结构化 `platforms` 与 `aliases` 支持（含向后兼容的增量 MySQL 迁移与种子数据更新）、模糊匹配消歧及批量含价详情读取能力。
- 并行多源检索执行器（LightRAG、Catalog、Forum、条件触发 SearXNG Web）、图谱关系配额重排、补丁版本标记、充分性检查与最多 1 轮受限补查 Agent。
- Go 确定性推荐约束引擎（区分 `hard` 硬过滤与 `soft` 偏好加分）及 `MissingFacets` 缺口向 `AnswerNode` 的透传。
- 内联 `[ev_id]` 引用校验器与流式安全尾注渲染器。
- Redis + MySQL 协同的 L1 工作态、L2 无断层水位滑窗与后台异步四段结构化摘要压缩器。
- L3 用户画像 `autoMemoryEnabled`（默认 `false`）、冻结保留语义的 `inferredPreferences`、后台异步偏好提炼器、`DELETE /api/me/assistant-profile/inferred` 接口及 React 账号设置页开关与“清空自动记忆”交互。
- Eino 节点/工具边界统一观测事件（含 TTFT、步骤耗时、回退原因、缓存命中率）与可执行回放版 `cmd/eval-assistant`（含 60 题黄金评测集结构）。
- 更新 `ARCHITECTURE.md`、环境变量示例、Compose/CI 配置与最终交付报告 `report.md`。

### Non-goals

- 不引入任何交易、优惠券、秒杀、支付或社区内容修改类写操作工具。
- 不替换官方 HKUDS LightRAG `1.5.7` 或直连读写 Milvus；不在业务 MySQL 中复制 LightRAG 文档/向量表。
- 不将 LightRAG 或独立单节点 Milvus 宣称为多副本高可用集群。
- 不对未登录访客或 `autoMemoryEnabled=false` 的登录用户执行任何后台会话偏好挖掘。
- 不向普通玩家前端气泡暴露 `run_id` 或内部错误堆栈。
- 未经单独授权，不在常规单测或 CI 中调用付费外部大模型/Embedding API。

## Current-State Evidence

### Reusable

- `internal/knowledge/repository/lightrag/client.go`：官方 LightRAG `1.5.7` 认证 HTTP 客户端、Fence 校验、文档异步管理与 `/query/data` 解析契约完备，可直接复用并在上层增强重排与版本核验。
- `internal/assistant/usecase/budget.go`、`telemetry.go` 与 `internal/platform/metrics/registry.go`：请求级并发安全预算账本与低基数 Prometheus 指标注册表可复用并扩展步骤级指标。
- `internal/assistant/skill/`：嵌入式声明式 Skill 注册表与启动强校验机制可保留，扩展支持 `T0~T3` 路由与统一 `requiredFacets` 并集上限。
- `internal/assistant/repository/mysql/memory.go` 与 `profile.go`：基于 `summary_through_message_id` 乐观水位 CAS 更新 SQL，以及基于 `player_profile.preferences` `$.assistant` JSON 命名空间与 `ReadCommitted` 事务对账的存储底座可直接扩展。
- `internal/flashsale/repository/redis/` 与 `github.com/redis/go-redis/v9` 依赖：仓库已引入 `go-redis/v9` 及 Compose Redis 7.4 服务，可提炼共享的平台级 Redis 连接装配。

### Migration debt to replace

- `cmd/xiaolanhe/main.go` 与 `internal/config/config.go`：`XLH_ADVANCED_AI_ENABLED` 双套助手装配、基础模式缺失摘要刷新、以及 Redis 配置耦合在 `FlashSaleConfig` 内部。
- `internal/assistant/agent/eino/game_copilot.go`：`nextAction` 每次扣预算调模型选择唯一合法动作；向子任务仅传 `truncateCopilotText(input.Message, 500)` 且直接用静态账户 `Profile` 覆盖会话临时约束；丢弃 `MissingFacets`。
- `internal/usecase/chat.go` 与 `internal/adapter/mysql/conversation.go`：读端写死 `LIMIT 8` 导致与 `12,000` 字压缩阈值之间出现失忆黑洞；每轮 `FindOrCreateSession` 执行 `FOR UPDATE` 行锁；流式 `Recv()` 在 `io.EOF` 同步刷新摘要阻塞响应收尾。
- `internal/adapter/eino/research_agent.go` 与 `internal/assistant/agent/eino/planning_agent.go`：`ExecuteSequentially: true` 串行阻塞；`search_catalog` / `read_catalog` 缺失版本与价格详情；`score_constraints` 忽略平台且 `revalidate` 未剔除硬预算超标游戏；`researchFacetCoverage` 仅做英文小写子串匹配。
- `internal/adapter/eino/nodes.go`：`citationSuffix` 将所有检索到的证据无论是否采信全部拼入“来源”。
- `internal/assistant/eval/`：评测 JSONL 预填静态 `baseline`/`advanced` 观察值，未真实驱动编排逻辑执行。

## Acceptance Criteria

- **AC1 — 单轨四级自适应编排**：移除 `XLH_ADVANCED_AI_ENABLED` 双轨分支与无效 Supervisor 选动作调用；单轮请求按 `T0_DIRECT`、`T1_CATALOG_FACT`、`T2_RESEARCH`、`T3_PLANNING` 路由执行，其中 `T0` 模型调用 ≤ 2 次、`T1` 模型调用 ≤ 2 次、`T2/T3` 常规路径模型调用 ≤ 3 次（触发补查时 ≤ 4 次），对外 `/api/chat` REST 与 SSE 协议完全兼容。
- **AC2 — 必选 Redis 基础设施与整洁边界**：启动与 `/readyz` 强制要求并并发探活已认证的 Redis 7.4（生产默认 `rediss://`，仅 `XLH_REDIS_ALLOW_INSECURE=true` 允许本地/CI 明文）；`usecase` 与 `entity` 包零 `go-redis` 导入，通过 `make architecture` 门禁。
- **AC3 — 前置并行热加载与指代/约束合一解析**：入口在意图路由前完成 Redis 热会话（L1+L2）与用户画像（L3）加载；多轮省略指代（如“那第二款的豪华版呢”“预算改到 60 元以内再推荐两款”）在 `TriageAndPlan` 中准确消解为自包含目标与 `EffectiveConstraints`，且优先级严格满足 `L1 本轮/会话临时约束 > L3 显式设定 > L3 已启用自动记忆`。
- **AC4 — 无断层 L2 滑窗与非阻塞结构化摘要**：未压缩消息无论处于第 9 条还是第 15 条，在被写入 `summary_text` 水位之前 100% 保留于模型可见上下文中；达到条数或字符阈值后由后台异步生成四段结构化摘要并单调推进水位，不阻塞 SSE `EOF`，已撤销的旧约束不会在后续轮次死灰复燃。
- **AC5 — L3 自动记忆默认关闭、冻结暂停与独立清空**：新老用户 `autoMemoryEnabled` 默认均为 `false`；关闭状态下后台提炼任务 0 次触发且 `inferredPreferences` 0 次进入模型输入；开启后异步提炼仅写入 `inferredPreferences` 且不篡改显式硬约束；从开启切回关闭时暂停提炼与注入但完整保留已有 `inferredPreferences`；调用 `DELETE /api/me/assistant-profile/inferred`（及点击前端“清空自动记忆”按钮）幂等清空自动记忆且保留显式偏好与开关状态。
- **AC6 — 站内目录含价详情、模糊消歧与权威短路**：站内查价/查版本能精确返回各版本区服现价与已购状态；别名或轻微错别字输入可召回近似候选并写入 L1 `pendingDisambiguation` 进行确认，玩家下一轮确认后直接定位对应游戏；站内限定查价在目录成功返回后立即结束，LightRAG 超时或故障不会使该请求返回 504。
- **AC7 — 并行多源检索、熔断降级与联网搜索边界**：多源检索并发执行并各自受独立超时约束；部分非致命源超时时系统利用已获有效证据返回 `partial` 降级回答而非整单失败；联网搜索仅在 `SearchEnabled=true` 且满足时效性（`recent`）、站内未收录通用资讯或首轮站内证据不足补查时触发，且外网价格绝不混充站内售价。
- **AC8 — 规划契约一致性与确定性硬约束过滤**：`QueryPlan` 与任务契约统一限制 `requiredFacets` 去重并集 ≤ 8；`recommend_games` 由 Go 确定性引擎过滤已拥有、硬预算超限及平台不匹配项，合格推荐清单硬约束违约率为 0%；无完全符合项时诚实告知；检索缺失侧面（`MissingFacets`）显式传至生成节点如实说明。
- **AC9 — LightRAG 图谱配额重排与版本核验**：知识检索对 LightRAG 返回的 `chunks`、`entities`、`relationships` 执行配额保底重排，确保高相关图谱关系不被前排普通文本块完全挤出；补丁版本冲突或未标注版本的旧资料显式降级标记为 `版本待核实`。
- **AC10 — 内联证据绑定与真实尾注引用**：`Evidence.ID` 贯通至生成层，尾注“来源”列表仅渲染回答正文中实际引用且经服务端白名单核验存在的合法来源，未采信的检索结果不出现在尾注中，伪造 ID 被拦截剥离。
- **AC11 — 开发者全链路可观测与隐私保护**：HTTP 响应携带 `X-Request-Id`，后端结构化日志与低基数 Prometheus 指标通过 `request_id + run_id` 串联各步骤耗时、TTFT、Token 用量、缓存命中及回退原因；玩家可见响应不暴露内部排障编号，日志与指标零私聊原文、零画像明文、零密钥泄露。
- **AC12 — 真实执行评测门禁与全仓回归**：重构后的 `make eval` 通过确定性回放真实执行四级编排、约束过滤、跨窗口记忆、模糊消歧与引用校验，60 题黄金种子集中的确定性门禁题全部通过；`make ci`（含 `test-race`、`web-test`、`web-build`、`architecture`、`mysql-static`、`lightrag-static`）及账号/社区/交易/秒杀回归测试全部通过。

## Assumptions And Open Questions

- 本地开发与 CI 环境均已具备 Redis 7.4 容器（见 `deploy/docker-compose.middleware.yml`）；将 Redis 设为顶层必选依赖后，`deploy/render.app-only.example.yaml` 与 `.env.example` 同步补充顶层 `XLH_REDIS_URL` 说明。
- 目录游戏支持平台（`platforms`）与搜索别名（`aliases`）通过新增向后兼容的 MySQL 增量迁移（如在 `game` 表增加 `platforms JSON` 与 `aliases JSON` 列并默认为空数组 `'[]'`）落地，现有目录管理与种子工具同步兼容，无需破坏既有订单和权益外键。
- 后台异步摘要压缩与 L3 自动记忆提炼在当前模块化单体架构下采用进程内带优雅停机排空（Graceful Shutdown Drain）的有界 Worker 池实现（辅以 Redis 短租约锁防并发重复执行），不为此单独引入新的 RocketMQ Topic，保持架构轻量可控。

## Clarify Decisions

- 2026-12-07（决策 1）：用户确认将 Redis 作为平台与游戏助手的**必选依赖**，不再保留无 Redis 退化分支。
- 2026-12-07（决策 2）：用户同意**直接废弃** `AdvancedAI.Enabled` 基础/高级双轨切换，统一收敛为单套四级（`Tier 0 ~ Tier 3`）自适应状态图。
- 2026-12-07（决策 3）：用户确认 L3 自动记忆增加用户级开关 `autoMemoryEnabled` 且**默认关闭（`false`）**；从开启切回关闭时**仅暂停提炼与上下文注入、冻结保留已提炼数据**，并在前端设置页单独提供**“清空自动记忆”**按钮。
- 2026-12-07（决策 4）：采用一份完整 Full Spec 统筹设计，代码实施按 `Phase 1 -> Phase 2 -> Phase 3` 三阶段分步推进验收，直接落地于本地 `work/XiaoLanHe` 仓库。
