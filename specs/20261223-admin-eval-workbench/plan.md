# 设计方案

## 1. 架构分层与模块边界（Clean Architecture）

新增独立业务模块 `internal/admineval`（与 `internal/adminops`、`internal/adminobs` 同级），严守 `.hooks/check-architecture.sh` 依赖方向——`entity`/`usecase`/`presenter`/`entry` 绝不导入 `pgx`、`eino`、`internal/adapter/*` 或外部供应商类型：

```text
HTTP (/api/admin/eval/*)
  -> internal/admineval/entry      (noStoreMiddleware -> RequireRole(RoleAdmin) -> requireStrictOrigin(writes))
  -> internal/admineval/presenter  (strict JSON DTOs, pagination caps & input validation)
  -> internal/admineval/usecase    (Service + liveBusy atomic lock + deterministic scorers + narrow consumer ports)
  -> internal/admineval/entity     (EvalCase / EvalRun / EvalRunItem / Badcase / Compare / Judge invariants)
  -> internal/admineval/repository/postgres  (wired via internal/storage.Bundle.AdminEval; 006_admin_eval.sql)
  -> internal/admineval/repository/runtime   (bridges assistant/eval, UnifiedAssistant.GenerateDiagnostic,
                                              knowledge.Service.Search, webfetch.ChainFetcher,
                                              DeepSearchNodes.ExtractRelevant, PreferenceExtractorNode,
                                              and optional temperature=0.0 Eino JudgeRunner)
```

## 2. 数据模型与幂等迁移（AC1）

新增 `migrations/postgres/006_admin_eval.sql`（自动嵌入 `migrations/postgres/embed.go`，全程 `CREATE TABLE IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS` 支持直接重复执行幂等）：

- **`eval_case`**：
  - `id BIGSERIAL PRIMARY KEY`、`case_key VARCHAR(128) NOT NULL UNIQUE`、`title VARCHAR(160) NOT NULL`
  - `case_type VARCHAR(32) NOT NULL CHECK (case_type IN ('assistant_e2e','kb_recall','web_extract','preference_extract'))`
  - `source VARCHAR(32) NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','badcase','seed'))`
  - `source_ref VARCHAR(128) NOT NULL DEFAULT ''`（编码规则：点踩记录为 `feedback:<chat_feedback.id>`，降级消息为 `degraded:<conversation_message.id>`；配局部唯一索引 `CREATE UNIQUE INDEX IF NOT EXISTS uk_eval_case_source_ref ON eval_case(source, source_ref) WHERE source_ref <> ''`，保障幂等沉淀）
  - `input_json JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (octet_length(input_json::text) <= 16384)`
  - `expected_json JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (octet_length(expected_json::text) <= 8192)`
  - `tags JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (octet_length(tags::text) <= 2048)`
  - `created_by BIGINT NOT NULL DEFAULT 0`、`created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`、`updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`eval_run`**：
  - `id BIGSERIAL PRIMARY KEY`、`run_type VARCHAR(32) NOT NULL CHECK (run_type IN ('offline_suite','live_batch','live_single'))`
  - `status VARCHAR(24) NOT NULL CHECK (status IN ('running','completed','failed','cancelled'))`
  - `label VARCHAR(120) NOT NULL DEFAULT ''`、`git_sha VARCHAR(64) NOT NULL DEFAULT ''`、`model_name VARCHAR(128) NOT NULL DEFAULT ''`
  - `enable_judge BOOLEAN NOT NULL DEFAULT FALSE`
  - `total_cases INT NOT NULL DEFAULT 0`、`passed_cases INT NOT NULL DEFAULT 0`、`pass_rate DOUBLE PRECISION NOT NULL DEFAULT 0`
  - `summary_json JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (octet_length(summary_json::text) <= 32768)`
  - `created_by BIGINT NOT NULL DEFAULT 0`、`started_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`、`finished_at TIMESTAMPTZ`
- **`eval_run_item`**：
  - `id BIGSERIAL PRIMARY KEY`、`run_id BIGINT NOT NULL REFERENCES eval_run(id) ON DELETE CASCADE`、`case_id BIGINT REFERENCES eval_case(id) ON DELETE SET NULL`
  - `case_key VARCHAR(128) NOT NULL DEFAULT ''`、`case_type VARCHAR(64) NOT NULL`（容纳 61 字符 `ReplayCase.ID` 与 29 字符 `ReplayCategory` 并保留余量）、`title VARCHAR(160) NOT NULL DEFAULT ''`
  - `passed BOOLEAN NOT NULL DEFAULT FALSE`、`latency_ms BIGINT NOT NULL DEFAULT 0`
  - `metrics_json JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (octet_length(metrics_json::text) <= 16384)`
  - `judge_json JSONB CHECK (judge_json IS NULL OR octet_length(judge_json::text) <= 4096)`
  - `output_preview TEXT NOT NULL DEFAULT '' CHECK (char_length(output_preview) <= 4000)`（Go 层先按 rune 截断 `<= 4000`）
  - `error_class VARCHAR(64) NOT NULL DEFAULT ''`、`created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **索引**：`idx_eval_case_type_updated(case_type, updated_at DESC)`、`idx_eval_run_started(started_at DESC)`、`idx_eval_run_status(status)`、`idx_eval_run_item_run(run_id, id)`。
- **启动恢复**：`cmd/xiaolanhe/main.go` 装配后调用 `adminEvalService.RecoverStaleRuns(startupCtx)`，仅更新 `WHERE status = 'running'` 的遗留行：`status = 'failed'`、`finished_at = NOW()`、`summary_json = jsonb_set(COALESCE(summary_json, '{}'::jsonb), '{error}', '"interrupted_by_restart"', true)`（保持 `summary_json` 在 32 KiB 上限内，不影响 `completed`/`cancelled` 终态行）。

## 3. 核心业务链路设计（AC2–AC5）

- **离线回放落库与零观测污染（AC2）**：
  - 在 `internal/assistant/usecase/telemetry.go` 增补只读上下文开关 `WithSuppressTelemetry(ctx)`（使 `LogRunEvent`/`RecordAssistantEvent`/`RecordAssistantFallback` 在回放上下文中跳过写 `slog` 与全局 `platformmetrics.Default()`）；`runtime.OfflineEvaluator` 以 `telemetry.WithSuppressInfoLogRing(assistantuc.WithSuppressTelemetry(ctx))` 运行 `assistanteval.LoadDefault()`、`skill.Load(...)`、`dataset.ValidateRegistry(...)`、`assistanteval.Run(...)` 与 `assistanteval.RunReplaySuite(...)`，避免 70 题合成失败用例污染线上 `/metrics` 与 300 条 `LogRingBuffer`。
  - 写入 1 条 `eval_run`（`run_type = 'offline_suite'`、`total_cases = replay.TotalCases`、`passed_cases = replay.PassedCases`、`pass_rate = replay.PassRate`、`summary_json` 含 `fixture` 全部门槛指标、`byCategory` 与 `failures`）及 70 条 `eval_run_item`（`case_key = outcome.ID`、`case_type = string(outcome.Category)`、`passed`、`error_class`）。
- **线上 Badcase 池与精确配对（AC3）**：
  - `postgres.Store.QueryBadcases(ctx, filter)` 使用 `pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}` + `SET LOCAL statement_timeout = '3000ms'`（SQLSTATE `57014` 映射 `context.DeadlineExceeded`）。
  - 分页上限：`badcases` `limit` 1–50（默认 20）；窗口按 `Asia/Shanghai` 边界（`today`/`7d`/`30d`，默认 `7d`）；摘要查询 `chat_feedback`（`up`/`down` 与 `reason` 分组计数）与 `conversation_message`（`role='assistant'` 总数、`metadata ? 'degraded'`、`metadata->>'degraded' = 'true'`）。
  - **点踩消息关联（修复 R3 前端 UUID 不匹配，且显式限定 `rating = 'down'`）**：
    ```sql
    FROM chat_feedback cf
    LEFT JOIN conversation_session s ON s.session_key = cf.session_key
    LEFT JOIN LATERAL (
        SELECT m.id, m.message_key, m.content, m.model_name, m.metadata, m.created_at
        FROM conversation_message m
        WHERE m.session_id = s.id AND m.role = 'assistant'
          AND (m.message_key = cf.message_id OR m.created_at <= cf.created_at + INTERVAL '2 seconds')
        ORDER BY CASE WHEN m.message_key = cf.message_id THEN 0 ELSE 1 END, m.created_at DESC, m.id DESC
        LIMIT 1
    ) am ON TRUE
    LEFT JOIN LATERAL (
        SELECT u.content
        FROM conversation_message u
        WHERE u.session_id = s.id AND u.role = 'user' AND am.id IS NOT NULL AND u.id < am.id
        ORDER BY u.id DESC
        LIMIT 1
    ) um ON TRUE
    WHERE cf.rating = 'down' AND cf.created_at >= $1 AND cf.created_at < $2
    ```
  - **降级消息关联与无损合并**：降级列表从 `conversation_message`（`role='assistant' AND metadata->>'degraded' = 'true' AND created_at >= $1 AND created_at < $2`）经 `LEFT JOIN LATERAL` 关联前序最近 `role='user'` 消息。当 `kind = 'all'` 时，**保留全部** `feedback:<cf.id>` 点踩条目（即使 `am.id IS NULL` 或同会话多次点踩回退到同 `am.id` 均不丢行），仅对 `assistant_message_id > 0` 且已出现在点踩集合中的降级行执行合并抑制（把 `degraded=true` 与 `degradeReasons` 合并到对应点踩条目，不输出重复 `degraded:<msg_id>` 卡片）。返回前截断 `userPrompt <= 400` runes、`answerPreview <= 600` runes，且绝不返回 `user_id` 或凭据。
  - `POST /api/admin/eval/badcases/promote` 校验 `sourceRef`（`feedback:<id>` 或 `degraded:<id>`）、非空 `prompt`（`<= 1000` runes）与 `title`，写入 `eval_case`（`source = 'badcase'`）；命中 `uk_eval_case_source_ref` 时幂等返回原用例并带 `alreadyExists: true`。
- **只读诊断钩子与按需三合一真模型实测（AC4）**：
  - `internal/assistant/usecase/unified.go`：抽取内部共享 `generateWithDiagnostic(ctx, input)`，保持 `Generate` 零行为变化；新增 `GenerateDiagnostic(ctx, input) (DiagnosticAnswer, error)`，返回 `Answer`、`Tier`、`SkillID`（非 Triage 分支：`guardrail_refusal` 返 `"guardrail_refusal"`、`TierDeepSearch` 返 `"research_guide"`）、`EvidenceCount`、`CitableEvidenceCount`（按公网 `http(s)://` 且非空 host、无 userinfo 规则统计 `request.Evidence`，与 `einoadapter.splitCitableEvidence` 严格一致）、`SourceCounts`（`catalog`/`lightrag`/`forum`/`web`）与 `BudgetUsage`。
  - **单次/批量上限、输入上限与超时预算**：
    - 单次即席输入硬上限：`prompt <= 1000` runes、`url <= 2048` bytes、`extractQuery <= 200` runes、`dialogText <= 4000` runes、`expectedKeywords <= 20` 个（每个 `<= 64` runes）。
    - 批量硬上限：`<= 10` 条顺序执行（最大并发 `1`），其中含 `deepSearch=true` 的批量硬上限 `<= 3` 条，超限直接返回 `400 Bad Request`。
    - 单条超时：`assistant_e2e` `45s`（`deepSearch=true` `90s`）、`kb_recall` `8s`、`web_extract` `12s`（叠加可选摘录 `+15s`）、`preference_extract` `12s`、`judge` `15s`。
    - **整批硬超时**：`live_single` 总预算 `120s`、`live_batch` 总预算 `180s`（均基于 `context.WithTimeout(reqCtx, budget)`）。
    - **单活并发闸门**：`if !s.liveBusy.CompareAndSwap(false, true) { return EvalRun{}, entity.ErrLiveRunBusy }`（HTTP `409 Conflict`，不写脏 `eval_run`），`defer s.liveBusy.Store(false)` 确保成功/失败/取消后必释放。
    - **四类评测确定性指标**：
      - `assistant_e2e`：固定 `UserID: 0`、`SessionKey: ""`；输出 `tier`、`skillId`、`route`、`model`、`tierMatch`、`routeMatch`、`evidenceCount`、`citableEvidenceCount`、`sourceCounts`、`citationApplicable = diag.CitableEvidenceCount > 0`、`citationCount`、`validCitationCount`、`citationValid`、`keywordCoverage`、`degraded`、`degradeReasons`、`latencyMs`。
      - `kb_recall`：校验 `mode`（`mix`/`hybrid`/`local`/`global`）与 `limit`（1–10），施加 `8s` 超时调用 `KnowledgeSearchRunner.Search`，输出 `hitCount`、`kindCounts`（`chunk`/`entity`/`relationship`）、`uniqueSources`、`keywordCoverage`、片段预览（`<= 10` 条，每条 `<= 400` runes）与 `latencyMs`。
      - `web_extract`：经 `ChainFetcher.Fetch`（fail-closed SSRF，不绕过预校验）施加 `12s` 超时；`ErrBlockedURL` 标 `ssrfBlocked: true, errorClass: "forbidden"`，`ErrInsufficientContent` 标 `emptyShell: true, errorClass: "empty_shell"`；成功时记录 `provider`、`markdownChars`、`truncated`、`keywordCoverage`；若提供 `extractQuery` 则在 `15s` 超时下调用 `PageContentExtractor.ExtractRelevant` 记录 `extractedChars`、`compressionRatio` 与摘录预览。
      - `preference_extract`：施加 `12s` 超时调用 `PreferenceExtractRunner.Extract`（`cmd/xiaolanhe/main.go` 复用同一 `PreferenceExtractorNode` 实例），计算 `extractedDelta` 与期望 `genres`/`platforms`/`disliked` 精确/召回率。
    - **可选 `LLM-as-a-Judge`**：默认 `enableJudge = false`；开启且主输出非空时（空输出跳过裁判），调用 `JudgeRunner.Evaluate`（`15s` 超时，单次调用显式传 `model.WithTemperature(0)` 强制 `temperature=0.0`）；严格校验 JSON 中 `faithfulness`/`relevance`/`completeness` 均为 `1..5` 整数（拒绝 `0`/`6`/小数/缺字段），`rationale` 截断 `<= 300` runes；任何错误仅记录低基数 `judgeError`（经 `telemetry.ErrorClass`），绝不阻断或覆写主结果。
    - **取消与总超时收敛**：客户端断开（`reqCtx.Err() == context.Canceled`）时停止后续条目，以 `context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)` 落库已完成条目并将 `eval_run.status` 置为 `cancelled`（`summary_json.error = "client_cancelled"`）；整批总超时（`batchCtx.Err() == context.DeadlineExceeded` 且 `reqCtx.Err() == nil`）时停止后续条目，以 `context.WithoutCancel` 落库已完成条目并将 `eval_run.status` 置为 `failed`（`summary_json.error = "batch_timeout"`），HTTP 返回 `200` 及已持久化的部分 `EvalRun` 便于管理员直接审阅。
- **自定义用例、历史查询与跨版本对比（AC5）**：
  - 分页上限：`GET /cases` `limit` 1–100（默认 50），`GET /runs` `limit` 1–50（默认 20）。
  - `GET /api/admin/eval/compare?baseRunId=&targetRunId=`：校验两个正整数 ID 且存在（缺失返回 `404`），校验 `base.RunType == target.RunType`（跨类型对比返回 `400`）；计算 `passRateDelta`、`avgLatencyMsDelta`、`judgeAvgDelta`（仅两批均含有效 Judge 分时非 `nil`）；逐题优先按 `case_id`（非空时）再按 `case_key` 对齐，输出 `regressed`/`improved`/`unchanged`/`added`/`removed`。
- **HTTP 安全与中间件顺序（AC5）**：
  - `internal/admineval/entry/http.go`（零修改全局 `httpauth.RequireOrigin`）：
    - `base := router.Group("/api/admin/eval", noStoreMiddleware())`（所有状态码含 `400`/`401`/`403`/`404`/`409`/`5xx` 均带 `Cache-Control: no-store`）
    - `read := base.Group("", httpauth.RequireRole(h.auth, auth.RoleAdmin))` 挂载 `GET /badcases`、`/cases`、`/runs`、`/runs/:runId`、`/compare`
    - `write := base.Group("", httpauth.RequireRole(h.auth, auth.RoleAdmin), requireStrictOrigin(h.origin))` 挂载 `POST/PUT/DELETE /cases`、`POST /badcases/promote`、`POST /runs/offline`、`POST /runs/live`（匿名先由 `RequireRole` 返 `401`，非管理员返 `403`，已鉴权管理员缺失或非法 `Origin` 由 `requireStrictOrigin` 返 `403` 且零副作用；未配置 `publicOrigin` 时比对当前请求 `Host` 同源）

## 4. 前端懒加载工作台（AC6）

- `frontend/xiaolanhe-web/src/lib/adminRoute.ts`：`adminTools` 新增第 6 项 `eval`（「效果评测」）。
- `frontend/xiaolanhe-web/src/components/AdminWorkspace.tsx`：`ICONS` 新增 `eval` 图标；同步更新 `AdminWorkspace.test.tsx` 校验 6 项工具与 `/admin/eval`/`/admin/eval/` 路由规范化。
- `frontend/xiaolanhe-web/src/components/AdminTools.tsx`：`const AdminEvalPage = lazy(() => import('./AdminEvalPage'))` 懒加载拆包，构建产物输出独立 `AdminEvalPage-*.js`，主入口 `index-*.js` 保持 `<= 512000` 字节。
- `frontend/xiaolanhe-web/src/lib/api.ts`：新增 `/api/admin/eval/*` 类型化客户端函数。
- `frontend/xiaolanhe-web/src/components/AdminEvalPage.tsx` + `AdminEvalPage.css`：4 标签（离线回放基线 / 线上 Badcase 池 / 按需实测与用例集 / 历史与版本对比），无关联提问的 Badcase 禁用一键沉淀或提示补填提问，`enableJudge` 默认关闭，显式展示 `409 Conflict` 繁忙提示、SSRF（`forbidden`）/空壳（`empty_shell`）徽章与版本回归高亮。
- `ARCHITECTURE.md`：在模块清单增补 `admineval`。

## 5. AC 映射

- AC1 → `migrations/postgres/006_admin_eval.sql`、`internal/admineval/{entity,repository/postgres}`、`internal/storage/storage.go`、`cmd/xiaolanhe/main.go`
- AC2 → `internal/assistant/usecase/telemetry.go`、`internal/admineval/{usecase,repository/runtime/offline.go}`
- AC3 → `internal/admineval/{repository/postgres/badcases.go,usecase/badcases.go}`
- AC4 → `internal/assistant/usecase/unified.go`、`internal/admineval/{usecase/live.go,repository/runtime/{assistant.go,knowledge.go,extract.go,judge.go}}`
- AC5 → `internal/admineval/{usecase/compare.go,presenter/http.go,entry/http.go}`
- AC6 → `frontend/xiaolanhe-web/src/{lib/adminRoute.ts,lib/api.ts,components/AdminWorkspace.tsx,components/AdminTools.tsx,components/AdminEvalPage.tsx,components/AdminEvalPage.css}`、`ARCHITECTURE.md`
- AC7 → Go `-race`、PG 实库迁移与仓储测试、Vitest、`make web-build`、`make eval`、`make pr-check BASE_REF=origin/master`、`make spec-check`
