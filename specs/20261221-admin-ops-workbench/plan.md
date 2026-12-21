# P2 PostgreSQL 运营工作台实现方案

基线：`4c31a4750282270361899f597fc677fdd8abaca3` ｜ 分支：`feat/admin-ops-workbench` ｜ 状态：`DRAFT`

## 1. 选定方案与架构分层（AC1、AC5、AC6）

严格遵守 Clean Architecture 依赖规则与仓库垂直业务模块组织原则，新增只读运营统计模块 `internal/adminops`：

```text
HTTP GET /api/admin/ops/overview?window=today|7d|30d
  -> internal/adminops/entry (Hertz 路由、RequireRole(RoleAdmin)、参数解析、Cache-Control: no-store)
  -> internal/adminops/presenter (Window 参数白名单校验与 JSON 响应映射)
  -> internal/adminops/usecase (北京时间自然日窗口切分、定容 30s 缓存、singleflight 收敛、3s 查询超时、零填充与覆盖率计算)
  -> internal/adminops/entity (纯领域类型、覆盖态枚举、错误定义；零外部依赖)
  <- internal/adminops/repository/postgres (实现 usecase.OverviewStore，单连接 READ ONLY REPEATABLE READ 事务查询 PG)
  <- internal/storage (在 Bundle 新增 AdminOps 字段并注入 adminopspg.NewStore(pool))
  <- cmd/xiaolanhe/main.go (组合根装配 Service 与 HTTP Entry)
```

- **拒绝的替代方案**：
  - 不新建独立 `/admin/analytics` 子路由（违背 U4，且会破坏 P1 白名单简洁性）。
  - 不在聊天热路径新建独立 `assistant_run_event` 表（避免 2G ECS 写放大与额外清理策略）。
  - 不使用旧 MySQL Grafana 面板、第三方 BI 或重型前端图表库（避免额外内存/包体积/费用）。
  - 不新增前端独立手动刷新按钮（`research.md` 早期构想已在范围评审中裁减；正常态复用 30s 缓存，仅失败态提供局部「重试」按钮）。

## 2. 助手降级标记持久化链路（AC3）

在不新增写入事务、不改变 Agent 只读安全边界的前提下，向后兼容扩展助手回答落库元数据：

- **节点与 Agent 归类**：不新增 Agent 或工具，不修改 T0–T4 迭代/工具/超时预算，不改变 `UnifiedAssistant` 只读约束与 `TriageNode`/`CorrectiveReplanNode`/`ReActDeepSearchAgent`/`DeepSearchExecutor` 的控制流；仅收集已有回退/降级事实并随最终回答结构化落库。
- **元数据契约**（`internal/usecase/citations.go`）：
  ```go
  type MessageMetadata struct {
      DeepSearch     bool            `json:"deepSearch,omitempty"`
      Citations      []Citation      `json:"citations,omitempty"`
      Progress       []ProgressEvent `json:"progress,omitempty"`
      Degraded       *bool           `json:"degraded,omitempty"`
      DegradeReasons []string        `json:"degradeReasons,omitempty"`
  }
  ```
  - 使用 `*bool` 确保新消息的 `degraded: false` 不会因 `omitempty` 被省略，序列化 JSON 明确含 `"degraded":false` 或 `"degraded":true`，从而在 PostgreSQL 中通过 `metadata ? 'degraded'` 与历史 `{}` 严格区分。
  - `saveAssistantMessage`（`internal/usecase/chat.go`）更新 `hasMeta` 条件纳入 `meta.Degraded != nil || len(meta.DegradeReasons) > 0`，确保 T0 直答、guardrail 拒答与 T1–T4 回答全部显式落库 `degraded`。
  - 在 `Answer` 增加 `Degraded *bool` 与 `DegradeReasons []string`，新增可选流接口 `DegradationStream { Degradation() (*bool, []string) }` 供 `persistingStream.Recv` 在 `io.EOF` 落库时读取；遗留测试桩未实现该字段/接口时保持 `nil`，不破坏既有单测；端侧 REST/SSE 响应体不透出内部降级字段。
- **降级判定与受控 8 值低基数词表**：
  - 仅允许以下 8 个固定枚举值写入 `degradeReasons`（经白名单过滤、去重排序，严禁写入原始报错串、提示词、URL 或用户内容）：
    1. `triage_fallback`：`TriageNode` 返回非空 `fallbackReason`（在 T0 直答、T1 目录、全源失败等所有提前返回出口均完整保留，不得丢失）。
    2. `retrieval_partial`：`ParallelRetriever` 存在部分来源失败（`outcome.Partial`）；修复 `mergeRetrievalOutcomes` 在 `len(merged.SourceErrors) > 0 && !merged.AllSourcesFailed` 时强制置 `merged.Partial = true`（确保本地三源全挂但自动联网补搜成功时仍记录 `retrieval_partial`）；当自动联网补搜失败时保留 `webOut.SourceErrors` 到 `outcome.SourceErrors` 并置 `Partial = true`（若此前已全失败则维持 `AllSourcesFailed = true`）；当 `CorrectiveReplan` 二次检索 `retryErr != nil` 时同样记录 `retrieval_partial`。
    3. `retrieval_all_failed`：多源检索最终 `outcome.AllSourcesFailed == true`。
    4. `replan_fallback`：将 `CorrectiveReplanNode.Replan` 的降级判定移出 `if replanErr == nil && len(replanUnits) > 0` 内层分支——凡 `replanErr != nil`（如预算耗尽）或 `replanReason != ""` 且非 `"no_missing_facets"`（如 `model_error`、`invalid_json`、`no_healthy_sources`）均记录 `replan_fallback`。
    5. `deep_search_fallback`：`ReActDeepSearchAgent` 任意回退至 `a.fallback.Execute(...)` 的出口（含 `a.model == nil`、`fallback_tool_init`、`fallback_tool_info`、`fallback_with_tools`、`fallback_model_error`）均捕获返回结果 `fbOut`，保留其下游 `DegradeReasons` 并合并去重加入 `deep_search_fallback` 且置 `Degraded = true`。
    6. `deep_search_partial`：`DeepSearchExecutor` 命中 `len(allEvidence) > 0 && len(sourceErrors) > 0`，以及生产主路径 `ReActDeepSearchAgent` 的 `reactRunState` 记录工具侧来源失败（`web_search` 报错或熔断、`kb_search` / `catalog_lookup` 返回错误或 `len(outcome.SourceErrors) > 0`）且最终 `len(evList) > 0 && hasSourceError` 时均记录 `deep_search_partial`。
    7. `deep_search_all_failed`：`DeepSearchExecutor` 最终 `len(allEvidence) == 0`，或 `ReActDeepSearchAgent` 满足 `len(evList) == 0 && (totalTools > 0 || hasSourceError || stopReason != "complete")`（显式排除 0 工具调用且 `stopReason == "complete"` 的正常非游戏垂类拒答，防假阳性）。
    8. `deep_search_interrupted`：`ReActDeepSearchAgent` 的 `stopReason` 为 `"timeout"`、`"model_budget"`、`"model_error"` 或 `"tool_budget"`。
  - **非降级路径（显式写入 `degraded: false` 且 `degradeReasons` 为空）**：正常 `T0_DIRECT`、guardrail 拒答、`T1_CATALOG_FACT`、`T2` 网页快速精读退回搜索摘要（仍持有原始搜索证据）、`ReActDeepSearchAgent` 零工具调用的正常非游戏拒答，以及 ReAct 带证据正常收束（`complete`、`diminishing_returns` 或带证据无中断的 `max_iterations`）。
  - **已知边界**：上游异常/取消导致回答未完成时仍遵循既有不落库原则，不计入已完成问答分母；系统失败率留归 P3 指标/追踪观测。

## 3. 北京时间口径、API 契约与四态覆盖计算（AC2、AC3、AC5）

- **时区基准**：Go 侧使用 `time.FixedZone("Asia/Shanghai", 8*3600)`（零运行时 `tzdata` 依赖风险）；PostgreSQL 侧按 `(created_at AT TIME ZONE 'Asia/Shanghai')::date` 分桶，边界 `[startUTC, endUTC)` 由 Go 依据北京时间自然日 `00:00:00+08:00` 精确计算为 UTC `TIMESTAMPTZ` 参数，确保范围扫描命中 `created_at` B-Tree 索引：
  - `today`：当日 1 天；`7d`：含今日在内连续 7 天；`30d`：含今日在内连续 30 天。
- **核心口径**：
  - `newUsers`：`user_account` 按 `created_at` 历史创建口径计数（含后续改角色或禁用账号）。
  - `postsCreated`：`community_post` 按 `created_at` 历史创建口径计数（含后续 `deleted`/`hidden`）。
  - `uniquePostAuthors`：窗口总卡片独立执行 `COUNT(DISTINCT author_id)` 跨日去重；按日行执行当日 `COUNT(DISTINCT author_id)`。
  - `commentsCreated`：`community_comment` 按 `created_at` 历史创建口径计数（含后续 `deleted`/`hidden`）。
  - `stock.publishedPosts` / `stock.publishedComments`：截至当前的全站 `WHERE status = 'published'` 有效存量（不随时间窗变化）。
  - 助手指标：基于 `conversation_message WHERE role = 'assistant' AND created_at >= $1 AND created_at < $2` 聚合 `totalAnswers`、`trackedAnswers`（`metadata ? 'degraded'`）、`degradedAnswers`（`metadata->>'degraded' = 'true'`），计算 `untrackedAnswers = totalAnswers - trackedAnswers` 与四态 `coverage`：
    - `totalAnswers == 0` → `no_samples`（`degradedRate: null`）
    - `totalAnswers > 0 && trackedAnswers == 0` → `uncollected`（`degradedRate: null`）
    - `trackedAnswers > 0 && untrackedAnswers > 0` → `partial`（`degradedRate = degradedAnswers / trackedAnswers`）
    - `trackedAnswers > 0 && untrackedAnswers == 0` → `complete`（`degradedRate = degradedAnswers / trackedAnswers`）
- **HTTP 契约**：`GET /api/admin/ops/overview?window=today|7d|30d`（缺省 `7d`，其余值返回 `400 invalid_request`），响应头设置 `Cache-Control: no-store`，`days` 固定按北京时间日期升序连续输出 1/7/30 条（零填充缺失日）：
  ```json
  {
    "window": "7d",
    "timezone": "Asia/Shanghai",
    "rangeStart": "2026-12-15",
    "rangeEnd": "2026-12-21",
    "generatedAt": "2026-12-21T19:30:00+08:00",
    "summary": {
      "newUsers": 12,
      "postsCreated": 18,
      "uniquePostAuthors": 7,
      "commentsCreated": 45,
      "assistant": {
        "totalAnswers": 30,
        "trackedAnswers": 20,
        "untrackedAnswers": 10,
        "degradedAnswers": 2,
        "degradedRate": 0.1,
        "coverage": "partial"
      }
    },
    "stock": {
      "publishedPosts": 120,
      "publishedComments": 540
    },
    "days": [
      {
        "date": "2026-12-15",
        "newUsers": 0,
        "postsCreated": 2,
        "uniquePostAuthors": 2,
        "commentsCreated": 5,
        "assistant": {
          "totalAnswers": 4,
          "trackedAnswers": 0,
          "untrackedAnswers": 4,
          "degradedAnswers": 0,
          "degradedRate": null,
          "coverage": "uncollected"
        }
      }
    ]
  }
  ```

## 4. 存储迁移、2G ECS 查询预算与并发收敛（AC4）

- **向后兼容索引迁移**（`migrations/postgres/005_admin_ops_indexes.sql`）：
  - 在单个事务内执行（符合 `internal/adapter/postgres/migrate.go`），先设 `SET LOCAL lock_timeout = '5s';`，随后幂等创建 4 个轻量 B-Tree 索引：
    1. `idx_user_account_created_at ON user_account (created_at)`
    2. `idx_community_post_created_at_author ON community_post (created_at, author_id)`（覆盖窗口发帖量与去重作者数）
    3. `idx_community_comment_created_at ON community_comment (created_at)`
    4. `idx_conversation_message_assistant_created_at ON conversation_message (created_at) WHERE role = 'assistant'`
- **查询资源保护与快照一致性**：
  - 全部聚合在**单个只读可重复读事务**（`pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}`）内顺序执行，固定单一 MVCC 快照消除并发写入导致的汇总与按日明细矛盾，且仅占 1 条数据库连接，绝不扇出多连接挤压 `max_connections=40`。
  - 事务内设 `SET LOCAL statement_timeout = '3000ms'`，仓储层将 PostgreSQL SQLSTATE `57014`（`query_canceled`）统一包装为 `context.DeadlineExceeded`，使 `entry` 层通过 `httpx.WriteDeadlineError` 确定映射为 `504 deadline_exceeded`（其他依赖故障映射为 `503 dependency_unavailable`）。
  - `usecase.Service` 内置**按 `window` 键定容 `<= 3` 项**的 `30s` 进程内缓存（条目存 `beijingDate`、`expiresAt` 与 `overview`，读时双检日期与过期时间避免跨午夜脏读和长期跨日内存膨胀，并返回 `Days` 浅拷贝确保并发调用无竞态）及按 `(window, beijingDate)` 隔离的上下文感知单飞合并器：入口先检 `if ctx.Err() != nil` 立即短路返回而不触库，随后以 `context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)` 执行单次共享查库，任一调用方中途取消仅返回自身 `ctx.Err()` 不中断同组同伴。
  - **2G ECS 对照阈值**：在本地隔离 PG 17 预置 `>= 10,000` 行跨越 `> 30` 天样本并执行 `ANALYZE` 后，验证 4 张表窗口聚合走新建索引，记录实测代理延迟对照（目标冷查 `< 200ms`、硬上限 `3s`、缓存命中 `< 5ms`、单次请求 `MaxConns=1` 连接通过），并在报告中诚实注明本地模拟行数不能替代生产行数。

## 5. 前端 `/admin` 首页集成与故障隔离（AC1、AC2、AC5、AC6）

- **按需挂载**：不改动 `frontend/xiaolanhe-web/src/lib/adminRoute.ts` 白名单与深链逻辑。在 `AdminWorkspace.tsx` 的 `page === 'home'` 分支内，于标题下方、5 个工具卡片网格上方挂载 `AdminOpsPanel`，确保进入其余 5 个 `/admin/*` 子页时绝不触发 `/api/admin/ops/overview` 请求。
- **状态管理、切窗隔离与并发防竞态**：
  - 默认初始窗口为「近 7 天」（`7d`）；调用 `getAdminOpsOverview(window, signal)`（`/api/admin/` 前缀自动接入 `api.ts` 的 `adminSession` 中止与 `watchAdminDenials` 401/403 降权复核）。
  - 组件维护递增 `reqSeq` 与局部 `AbortController`：主动切窗或卸载触发的 `AbortError` 静默忽略不报错；渲染数据时严格校验 `data && data.window === activeWindow`，切窗加载失败时清空/不展示他窗旧数值，仅显示当前窗口错误与原地「重试」按钮。
- **展示口径与响应式**：
  - 看板顶部附一行简洁口径说明（北京时间自然日历史创建口径；助手降级率仅统计已完成落库回答，不含上游中断失败）。
  - 5 张紧凑 KPI 卡片：新增用户、发帖数（副文案明确标「全站当前发布态存量 N」）、独立发帖人数（窗口内去重）、评论量（副文案明确标「全站当前发布态存量 N」）、助手降级率（`no_samples` 显「无样本」；`uncollected` 显「未采集」；`partial` 显百分比并明示分母如 `已采集 X 条中降级 Y 条，另 Z 条未采集`；`complete` 显百分比与已完成数）。
  - 单一轻量按日趋势明细表：基于 API 升序 `days` 在前端按最新日期倒序展示（三窗共用表结构，「今日」展示 1 行）。
  - 桌面 1280px 多列卡片与完整表格；窄屏 375px 卡片折行、表格使用限高内滚（含横向内滚）容器并将 loading 态以固定紧凑骨架占位，确保页面根容器 `scrollWidth <= innerWidth` 零横向溢出、降低首屏布局抖动、不遮挡抽屉与工具入口。
- **局部降级**：看板接口返回 500/503/504/超时/网络错误时仅在看板区域报错并提供「重试」按钮，下方 5 个工具卡片始终可点击；401/403 交由 `AdminGate` 统一隔离旧视图并复核 `getMe`。

## 6. 权限、可观测性、兼容与回退（AC4、AC5、AC6）

- **权限与安全**：`GET /api/admin/ops/overview` 严格要求管理员会话 Cookie（`httpauth.RequireRole(auth, auth.RoleAdmin)`），不接受任何前端传入的 `userId` 或 SQL 片段，仅返回聚合数值与低基数状态，不返回任何用户隐私或文本正文。
- **可观测性**：仅通过现有 `slog.InfoContext` / `slog.WarnContext` 记录 `event="admin.ops.overview"`、`window`、`cache_hit`、`latency_ms`、`outcome` 与 `request_id`，遵循低基数无 PII 约束；不新增 P3 监控栈或外部采集组件。
- **兼容性与回退**：
  - 数据库迁移 `005` 仅增量添加索引，零表结构破坏，代码回退时旧版本 Go 进程完全兼容已有索引与 `conversation_message.metadata` 中的可选 `degraded`/`degradeReasons` 字段。
  - 若上线后发现查询影响主业务稳定性或口径需调整，可直接按单次 PR 提交整体回退前端看板与后端路由，无需破坏性降级迁移。
- **保留债务**：上游异常中断未落库的助手失败请求不计入本次已完成问答分母，留待 P3 通过指标与链路追踪补齐端到端失败率。

## 7. 架构合规与需求追溯

| 计划变更 | 归属模块 | 对应验收 |
|---|---|---|
| `MessageMetadata`/`Answer`/`DegradationStream`/`saveAssistantMessage` 与 `UnifiedAssistant`/`ReActDeepSearchAgent`/`DeepSearchExecutor` 降级透传 | `internal/usecase`、`internal/assistant` | AC3 |
| `migrations/postgres/005_admin_ops_indexes.sql` 轻量时间索引 | `migrations/postgres` | AC4 |
| `internal/adminops/{entity,usecase,presenter,entry,repository/postgres}` 与 `internal/storage`、`cmd/xiaolanhe` 装配 | `internal/adminops`、`internal/storage`、`cmd/xiaolanhe` | AC2、AC3、AC4、AC5 |
| `api.ts`、`AdminOpsPanel.tsx` 与 `AdminWorkspace.tsx` 首页上方按需嵌入及样式 | `frontend/xiaolanhe-web` | AC1、AC2、AC3、AC5、AC6 |
