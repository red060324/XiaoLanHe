# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|12|完成 `internal/config/config.go`（`CacheConfig` 4 项可选配置与 `[1m,24h]` 校验）、`internal/platform/telemetry/telemetry.go` 统一抑制上下文、`internal/assistant/usecase/telemetry.go`、`internal/platform/metrics/{registry,observability_p3}.go`、`internal/adminobs/{entity/observability,repository/runtime/adapter,presenter/http}.go`、`internal/admineval/repository/runtime/runners_test.go`（纳入 `xiaolanhe_cache_`）及 3 个单测文件|
|E2|T2|DONE|10|完成 `internal/knowledge/entity/knowledge.go`（`SearchInput.BypassCache` 与内部 `SearchResult.Degraded`）、`internal/knowledge/usecase/truth_store.go`（`KnowledgeVersionProvider`）、`internal/knowledge/repository/postgres/store.go`（`WHERE status='PROCESSED'` 定长十六进制异或指纹）、`internal/knowledge/repository/redis/search_cache.go`、`internal/knowledge/repository/graphiti/{client,cache}.go`（无锁 `versionEpoch`、保守归一化、`WithoutCancel` singleflight、全降级禁写、全触点失效与遥测抑制）、`internal/knowledge/providerfactory/factory.go` 双开关解耦及 4 个单测/集成测试文件|
|E3|T3|DONE|3|完成 `internal/assistant/usecase/guardrails.go`（定稿零内部术语文案 `StaticPromptInjectionRefusal`、`cn_role_hijack` 细化放行合法“怎么/如何开启开发者模式”游戏提问）、`internal/assistant/usecase/unified.go`（`Generate`/`GenerateDiagnostic`/`Stream` 三入口 0 模型静态短路、`staticAnswerStream` 完整契约与对称日志/指标）及 `internal/assistant/usecase/guardrails_test.go`|
|E4|T4|DONE|6|完成 `internal/assistant/usecase/{reply_cache,parallel_retrieval,unified}.go`、`internal/assistant/repository/redis/reply_cache.go`（精确保守归一化、近邻年份窗口 `[year-1, year+2]` 与扩展实时游戏词表、前后置全门禁、含 `replanUnits`/`webUnit` 的 `executedUnits` 追踪、`KnowledgeDegraded`/`WebDegraded` 禁写、`advancedStream` 干净 `io.EOF` 有界写穿与 `cachedAnswerStream` 回放）及单测/真实 Redis 集成测试|
|E5|T5|DONE|17|完成 `internal/usecase/{chat,cache_context}.go`、`internal/presenter/chat.go`、`internal/knowledge/entry/http.go`、`internal/assistant/repository/lightrag/search.go`、`internal/admineval/repository/runtime/runners.go`、`cmd/xiaolanhe/main.go`（双开关矩阵装配）、`.env.example`、`deploy/ecs-2g.env.example`、`deploy/docker-compose.ecs-2g.yml`（4 项 `${VAR:-default}` 可选变量、0 新增必填键）及 7 个端到端/隔离/装配单测文件|
|E6|T6|DONE|6|完成全部 `PRE_MERGE` 门禁：4 包真实 PostgreSQL 17 + 真实 Redis 7.4 联合集成测试（每包 `PASS>0`、`0 SKIP`）、`make postgres-live` + `make redis-live`、`docker compose config` 最小环境变量校验、`make eval`（78/78）、`make pr-check BASE_REF=origin/master`、`make ci BASE_REF=origin/master` 与 `frontend/` 零改动核对|
|E7|T7|TODO|0|待 PR CI 全绿并获得明确人工合并与上线批准后执行 ECS 发布与 `V7` 探针验证（当前未触碰生产环境）|
|E8|V1|PASS|22|`internal/assistant/usecase` `-race -v` 精确回复缓存 4 组顶层测试共 21 个用例全绿（保守归一化与百眼/晦月不碰撞、流式干净 `io.EOF` 写穿与跨路径 0 模型命中、断连/超时/超 32 KiB/`emptyReply` 禁写、隐私/画像/`WorkingState`/强时效/`replanUnits`/`KnowledgeDegraded`/`WebDegraded`/指纹换键/fail-open 全反例）+ 真实 Redis 7.4 `TestReplyCacheWithUnifiedAssistantIntegration` 1/1 PASS、0 SKIP（实测 `{prefix}:assistant:reply:v1:*` 与 30m / <=10m TTL）|
|E9|V2|PASS|8|`internal/knowledge/repository/graphiti` `-race -v` 5 组顶层测试全绿（保守归一化、多维键与深拷贝、5 并发 singleflight 含 leader/waiter 取消屏障与并发 bypass、5 类降级禁写与健康空结果 <=5m、无锁 `versionEpoch` 并发防回写与遥测抑制）+ 真实 PG 17 `TestKnowledgeVersionIntegration`（1/1 PASS、0 SKIP）+ 真实 Redis 7.4 `TestSearchCacheIntegration`（1/1 PASS、0 SKIP）+ 真实 PG 17 + 真实 Redis 7.4 联合 `TestGraphitiCacheAndHybridVersionIntegration`（1/1 PASS、0 SKIP，实测冷热命中、2-episode 部分删除失败立即失效、硬删除不倒退、跨进程直写 PG 自动失效、本进程全量入库与部分入库失败立即失效）|
|E10|V3|PASS|44|`internal/assistant/usecase` `-race -v` `TestDetectDirectPromptInjection` 与 `TestUnifiedAssistantGuardrailStaticRefusal` 共 6 个用例全绿（覆盖三入口、DeepSearch/bypassCache 组合、0 模型调用、非空 `Degraded=&false`、`Route=DIRECT_CHAT`、`SourceCounts!=nil`、重复 `Recv` 幂等 `io.EOF`、`Close` 后 `context.Canceled` 及 4 类合法游戏提问放行）+ `internal/entry` `TestChatStreamStaticGuardrailRefusalEndToEndSSEAndPersistence` 1/1 PASS + 既有 `Degradation`/`Diagnostic` 8 组共 37 个用例全绿、0 SKIP|
|E11|V4|PASS|22|`internal/config` 3 组共 11 用例（默认值、`[1m,24h]` 边界、非法 bool、短 TTL 封顶不反向拉长）+ `internal/entry` `TestChatHTTPBypassCacheAndValidation`（message/stream 可选布尔、非布尔与未知字段 400）+ `internal/knowledge/entry` `TestKnowledgeSearchBypassCacheQueryParam`（非法布尔 400 `invalid_request`）+ `internal/assistant/repository/lightrag` `TestSearchAdapterPropagatesBypassAndDegraded` + `internal/assistant/usecase` `TestBypassPropagatesWhenReplyCacheDisabledAndTelemetrySuppressed` + `internal/admineval/repository/runtime` `TestKnowledgeRunnerAlwaysSetsBypassCacheTrue` + `cmd/xiaolanhe` `TestBuildKnowledgeCacheOptionsSwitchMatrix`（5 用例双开关矩阵）+ `cmd/eval-live` `TestEvalLiveWiresZeroReplyOrKBSearchCaches` 全绿（0 SKIP）；`docker compose --env-file <minimal> -f deploy/docker-compose.ecs-2g.yml config` 退出 0 确认 4 项缓存默认值且 0 新增必填键|
|E12|V5|PASS|7|`internal/platform/metrics` `TestCacheAndGuardrailStaticRefusalMetricsLowCardinalityAndSnapshot` 1/1 PASS + `internal/adminobs/entry` `TestUnifiedCacheMetricsOverviewIsolationAndLowCardinality` 1/1 PASS（单一独立 `metrics.NewRegistry()` 串联真实 `UnifiedAssistant`、`graphiti.Client` 与 `adminobs` HTTP，校验 hit/miss/bypass/error、5 并发 singleflight 归属、静态拒答+bypass、全非准入与关闭开关 0 miss、抑制上下文 0 增量、TTFT 0 污染、`QueriesTotal +1`/`TotalRequests +0` 与零高基数标签泄漏）+ `internal/admineval/repository/runtime` 5/5 PASS（含 `xiaolanhe_cache_` 前缀过滤守护）、0 SKIP|
|E13|V6|PASS|370|`make eval` 78/78（8 fixture + 70 replay 全绿）；`make pr-check BASE_REF=origin/master` 全绿（32 workflow-test + 9 graphiti-static + 74 Go 包 + 167 Vitest + fmt/vet/hooks/architecture/spec-drift）；`make ci BASE_REF=origin/master` 全绿（74 Go 包 `-count=1` 与 `-race`、78 eval、167 Vitest、9 graphiti-static、postgres-static、web-build 304802/512000B）；附加仓库真实中间件回归 `make postgres-live`（1/1）+ `make redis-live`（9/9）全绿；`git diff origin/master -- frontend/` 与 `git status --short -- frontend/` 均为空|
|E14|V7|TODO|0|待人工合并 PR 触发 `deploy-ecs` 后按 `V7` 限费与零伪造 session 红线实测并补录（未执行）|

## 变更与验证

### 1. 基线、分支与审批依据
- **Base SHA**：`1cbe6130e3f2e3b40e9c069affaac70687ba5459`
- **Branch**：`feat/assistant-and-kb-cache`
- **Approved Spec Final Digest**：`29c0661389e52fe0a7509ed3ea66dbaa884e4516cad9f51838cfa6f3a038bfd9`（用户于 2026-12-28 明确回复“批准”，授权 `T1`–`T6` 实施、本地与隔离容器验证及创建 PR；PR 合并与 ECS `T7` 部署须另获明确人工批准）
- **PR**：将由本分支提交后立即创建，GitHub Actions `Repository checks` 结果随交接一并回报。

### 2. 实际变更文件与 AC 映射
- **AC1（精确归一化回复缓存与流式安全写穿）**：
  - `internal/assistant/usecase/reply_cache.go`（新增）、`internal/assistant/usecase/unified.go`、`internal/assistant/usecase/parallel_retrieval.go`
  - `internal/assistant/repository/redis/reply_cache.go`（新增）
  - 测试：`internal/assistant/usecase/reply_cache_test.go`（新增）、`internal/assistant/repository/redis/reply_cache_integration_test.go`（新增）
- **AC2（Graphiti 检索缓存、同步 Singleflight 与混合 `kb_version`）**：
  - `internal/knowledge/entity/knowledge.go`、`internal/knowledge/usecase/truth_store.go`
  - `internal/knowledge/repository/postgres/store.go`、`internal/knowledge/repository/redis/search_cache.go`（新增）
  - `internal/knowledge/repository/graphiti/client.go`、`internal/knowledge/repository/graphiti/cache.go`（新增）
  - `internal/knowledge/providerfactory/factory.go`
  - 测试：`internal/knowledge/repository/postgres/store_test.go`、`internal/knowledge/repository/redis/search_cache_integration_test.go`（新增）、`internal/knowledge/repository/graphiti/cache_test.go`（新增）、`internal/knowledge/repository/graphiti/cache_integration_test.go`（新增）
- **AC3（Layer 1 直接提示词注入零模型静态拒答）**：
  - `internal/assistant/usecase/guardrails.go`、`internal/assistant/usecase/unified.go`
  - 测试：`internal/assistant/usecase/guardrails_test.go`、`internal/entry/chat_cache_http_test.go`（新增）
- **AC4（可选 `bypassCache`、全链路透传、评测双重隔离与配置/Compose 默认值）**：
  - `internal/usecase/cache_context.go`（新增）、`internal/usecase/chat.go`、`internal/presenter/chat.go`、`internal/knowledge/entry/http.go`
  - `internal/assistant/repository/lightrag/search.go`、`internal/admineval/repository/runtime/runners.go`
  - `internal/config/config.go`、`cmd/xiaolanhe/main.go`、`.env.example`、`deploy/ecs-2g.env.example`、`deploy/docker-compose.ecs-2g.yml`
  - 测试：`internal/config/cache_config_test.go`（新增）、`internal/entry/chat_cache_http_test.go`（新增）、`internal/knowledge/entry/search_bypass_test.go`（新增）、`internal/assistant/repository/lightrag/search_bypass_test.go`（新增）、`internal/admineval/repository/runtime/cache_isolation_test.go`（新增）、`cmd/xiaolanhe/cache_wiring_test.go`（新增）、`cmd/eval-live/cache_isolation_test.go`（新增）
- **AC5（低基数缓存/静态拒答指标与 `/api/admin/observability/overview` 只读扩展）**：
  - `internal/platform/telemetry/telemetry.go`、`internal/assistant/usecase/telemetry.go`
  - `internal/platform/metrics/registry.go`、`internal/platform/metrics/observability_p3.go`
  - `internal/adminobs/entity/observability.go`、`internal/adminobs/repository/runtime/adapter.go`、`internal/adminobs/presenter/http.go`
  - `internal/admineval/repository/runtime/runners_test.go`
  - 测试：`internal/platform/metrics/cache_metrics_test.go`（新增）、`internal/adminobs/entry/cache_overview_test.go`（新增）
- **AC6（架构边界、前端零改动与规格交付）**：
  - `specs/20261228-assistant-and-kb-cache/{research,spec,plan,tasks,test-plan,review,report}.md`
  - `frontend/`：**0 个文件修改或新增**（已通过 `git diff --stat origin/master -- frontend/` 与 `git status --short -- frontend/` 双重确认）

### 3. 命令执行记录与真实结果
1. **真实 PostgreSQL 17 + 真实 Redis 7.4 联合隔离集成测试（零跳过门禁）**：
   - 环境：临时 Colima 实例 `xlh-cache-test` 启动 `pgvector/pgvector:pg17`（`127.0.0.1:55432`）与 `redis:7.4-alpine --maxmemory 64mb --maxmemory-policy allkeys-lru --requirepass testpass`（`127.0.0.1:56379`）；测试结束后已删除容器、切回默认 Docker context 并执行 `colima delete --profile xlh-cache-test --force` 完全清理。
   - `XLH_POSTGRES_TEST_DSN=... go test -race -count=1 -v ./internal/knowledge/repository/postgres -run '^TestKnowledgeVersionIntegration$'` -> `PASS=1 SKIP=0`（1.528s）
   - `XLH_TEST_REDIS_URL=... go test -race -count=1 -v ./internal/assistant/repository/redis -run 'Integration$'` -> `PASS=1 SKIP=0`（1.712s）
   - `XLH_TEST_REDIS_URL=... go test -race -count=1 -v ./internal/knowledge/repository/redis -run 'Integration$'` -> `PASS=1 SKIP=0`（1.473s）
   - `XLH_POSTGRES_TEST_DSN=... XLH_TEST_REDIS_URL=... go test -race -count=1 -v ./internal/knowledge/repository/graphiti -run '^TestGraphitiCacheAndHybridVersionIntegration$'` -> `PASS=1 SKIP=0`（2.239s，含冷热命中、2-episode 部分删除失败立即失效、全量硬删除不倒退、跨进程 PG 直写自动失效、本进程全量入库与部分入库失败立即失效 6 项真实验证）
   - 附加全仓既有中间件回归：`make postgres-live` -> `PASS=1 SKIP=0`（0.558s）；`make redis-live` -> `PASS=9 SKIP=0`（0.639s）
2. **Compose 零新增必填键校验**：
   - `docker compose --env-file <minimal-without-4-cache-vars> -f deploy/docker-compose.ecs-2g.yml config` -> exit 0，确认渲染 `XLH_ASSISTANT_REPLY_CACHE_ENABLED="true"`、`XLH_ASSISTANT_REPLY_CACHE_TTL=30m`、`XLH_KB_SEARCH_CACHE_ENABLED="true"`、`XLH_KB_SEARCH_CACHE_TTL=1h`，6 容器内存限额（`420m/96m/320m/256m/256m/192m`）与 Redis `64mb allkeys-lru` 零变更。
3. **窄包竞态测试与 `V1`–`V5` 精确计数**：
   - `go test -race -count=1 ./internal/config ./internal/platform/telemetry ./internal/platform/metrics ./internal/adminobs/... ./internal/knowledge/... ./internal/assistant/... ./internal/usecase ./internal/presenter ./internal/entry ./internal/admineval/... ./cmd/xiaolanhe ./cmd/eval-live ./deploy` -> 32 个有测 Go 包全绿（含 `deploy`）。
   - 分项 `-race -v` 核验：`V1_unit` 4/21 PASS、`V2_unit` 5/5 PASS、`V3_guardrail_uc` 2/6 PASS、`V3_http_sse` 1/1 PASS、`V3_degrad_diag` 8/37 PASS、`V4` 8 组 22 用例 PASS、`V5` 3 组 7 用例 PASS，全部 `SKIP=0`。
4. **全仓门禁**：
   - `make eval` -> `fixture` 8/8（0 failures）+ `replay` 70/70（7 分类 × 10）= **78/78 PASS**。
   - `make pr-check BASE_REF=origin/master` -> exit 0（`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test` 32/32、`graphiti-static` 9/9、`test` 74 包、`web-test` 17 文件 167/167）。
   - `make ci BASE_REF=origin/master` -> exit 0（耗时 2m52s，`test` 74 包、`test-race` 74 包、`eval` 78/78、`web-test` 167/167、`hooks`、`architecture`、`postgres-static`、`graphiti-static` 9/9、`spec-drift`、`web-build` 304802/512000 字节）。
   - `git diff --stat origin/master -- frontend/` 与 `git status --short -- frontend/` -> 均为空（`FRONTEND_ZERO_DIFF_CONFIRMED`）。

### 4. 实施中遇到的异常与修复历史（如实保留）
1. `internal/config/cache_config_test.go` 初版测试用 Redis URL 缺少鉴权密码导致 `config.Load` 报安全校验错 -> 修正为带密码 URL `redis://:secret@127.0.0.1:6379/0` 后通过。
2. `internal/assistant/usecase/reply_cache_test.go` 中 `CorrectiveReplan` 反例初版在第 1 轮已满足 `mechanics` 面未真正触发补搜 -> 改为两轮序列 retriever 并显式断言 `replanSpy.calls == 1` 后通过。
3. `internal/entry/chat_cache_http_test.go` 初版用 `ut.PerformRequest` 测 Hertz SSE 触发 `sse.NewWriter` 的 `chunkedBodyWriter` panic -> 改用仓库既有 `captureWriter` + `h.stream(...)` 方式后通过。
4. 真实 PostgreSQL 17 首次执行 `TestKnowledgeVersionIntegration` 与 `TestGraphitiCacheAndHybridVersionIntegration` 时，测试夹具 `INSERT` 语句在 `id TEXT` 与 `title VARCHAR(512)` 间复用 `$1` 触发 PG 17 `SQLSTATE 42P08` -> 拆分为独立参数后全部零跳过通过，并补齐了本进程全量入库与部分入库失败的真 PG 17 + 真 Redis 7.4 联合断言。
5. 未执行与排除项：`T7`/`V7`（ECS 生产发布与在线低成本探针）等待人工合并与上线批准；按 `test-plan.md`，本次不适用前端浏览器点测（`frontend/` 零改动，已跑全量 `web-test` + `web-build`），不跑与秒杀相关的 `make rocketmq-live` 与付费 44 题 `eval-live`。

## 发布与风险

- **架构边界核对**：`.hooks/check-architecture.sh` 零违规；`usecase`/`entity`/`presenter` 零 `go-redis`/`pgx`/`eino`/`hertz`/`config`/`adapter` 导入；AI 助手严格只读；2C2G ECS 6 容器资源限额与 Redis 64 MB `allkeys-lru` 配置保持不变；`frontend/` 零改动；未引入公网限流/配额或语义缓存。
- **保留债务（按 `I9` 不纳入本轮）**：公网 AI 接口按用户/IP 频控与配额、前端聊天页“重新生成”按钮与缓存徽标、语义/向量相似缓存、管理端清缓存 UI/API、26 -> 45 款知识库扩容以及阶段 3 内部 `lightrag` 符号重命名，均继续留待独立规格评审。
- **上线授权门禁**：本分支合并至 `master` 将自动触发 `.github/workflows/deploy-ecs.yml` 发布至杭州 2C2G ECS，须待 PR CI 全绿并获得明确人工合并与部署批准后方可合并，再按 `V7` 红线执行 `/healthz`、`/readyz`、`Bearer XLH_METRICS_TOKEN` `/metrics`、0 模型费注入探针与 `<=2` 次百炼 Embedding/Rerank 的只读 `kb_search` 三连核查（不伪造生产管理员 session；在线 Chat 回复探针与在线改 `ecs-2g.env` 重启演练须另行逐项获批）。
- **控制措施与回退路径**：
  - 零代码秒级止血：在 `deploy/ecs-2g.env` 设置 `XLH_ASSISTANT_REPLY_CACHE_ENABLED=false` 和/或 `XLH_KB_SEARCH_CACHE_ENABLED=false` 并重启 `xiaolanhe` 即可独立关停对应缓存层（双关时零 Redis 缓存操作）。
  - 整包回滚：无 SQL 迁移、无必填环境变量新增，直接回滚 `xiaolanhe` 容器镜像至上一版本即可，Redis 中残余 `assistant:reply:v1:*` 与 `kb:search:v1:*` 键按短 TTL 自然过期。
- **后续责任人**：XiaoLanHe Engineering（待人工确认合并 PR 后执行 `T7`/`V7` 并归档规格）。
