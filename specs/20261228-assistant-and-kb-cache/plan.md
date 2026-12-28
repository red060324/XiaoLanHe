# 设计与边界

## 1. 总体架构、依赖流向与模块所有权

本方案在现有单进程 Go 模块化单体与 2C2G ECS 6 容器栈（PostgreSQL 17 + Redis 7.4 `maxmemory 64mb allkeys-lru` + Graphiti 1.0 + FalkorDB）上，不新增任何容器或 SQL 迁移，按 Clean Architecture 分层落位四项核心闭环：

```text
HTTP/SSE Entry (internal/entry/http.go, internal/knowledge/entry/http.go)
  -> Presenter (internal/presenter/chat.go: optional bypassCache)
  -> UseCase:
       Chat (internal/usecase/chat.go: ChatInput.BypassCache -> AssistantInput.BypassCache)
         -> UnifiedAssistant (internal/assistant/usecase/unified.go + reply_cache.go + guardrails.go)
              [1] Layer 1 DetectDirectPromptInjection -> 静态模板拒答 (0 LLM, 不受 bypassCache 影响, 不碰回复缓存)
              [2] 无条件 Bypass 透传: if diagnostic || input.BypassCache { runCtx = legacy.WithCacheBypass(runCtx) }
              [3] Exact ReplyCache (interface ReplyCache) -> 仅由 internal/assistant/repository/redis 实现
              [4] Triage / ParallelRetriever / CorrectiveReplan / DeepSearch
                    -> SearchAdapter (internal/assistant/repository/lightrag/search.go)
                         -> knowledge.Service.Search(BypassCache: legacy.IsCacheBypassed(ctx))
                              -> graphiti.Client.Search (internal/knowledge/repository/graphiti)
                                   -> SearchCache (interface) -> internal/knowledge/repository/redis 实现
                                   -> singleflight (context.WithoutCancel, BypassCache 时跳过)
                                   -> Hybrid KBVersion = Redis INCR {prefix}:kb:gen + PG PROCESSED 指纹 (10s 无锁 epoch 缓存)
                                   -> SearchResult.Degraded 透传至 RetrievalOutcome.KnowledgeDegraded 阻断降级回复缓存
  -> Observability:
       internal/platform/telemetry (WithSuppressTelemetry/IsTelemetrySuppressed)
       internal/platform/metrics (xiaolanhe_cache_operations_total, xiaolanhe_assistant_guardrail_static_refusals_total)
       -> UnifiedAssistant.WithMetrics(*metrics.Registry) & graphiti.Config.Metrics
       -> adminobs/entity -> adminobs/repository/runtime -> adminobs/presenter (/api/admin/observability/overview)
```

### 编译期与运行期 Clean Architecture 边界
- **Entity / UseCase / Presenter 零框架驱动泄漏**：`internal/usecase`、`internal/assistant/usecase`、`internal/knowledge/entity`、`internal/knowledge/usecase`、`internal/adminobs/entity` 与 `internal/presenter` 绝不导入 `github.com/redis/go-redis/v9`、`pgx`、`eino`、`hertz`、`config` 或 `adapter`。
- **Repository 承担外部介质**：
  - `internal/assistant/repository/redis/reply_cache.go` 实现 `assistant/usecase.ReplyCache`；
  - `internal/knowledge/repository/redis/search_cache.go` 实现 `knowledge/repository/graphiti.SearchCache`（同时提供 `{prefix}:kb:gen` 读写）；
  - `internal/knowledge/repository/postgres/store.go` 实现 `knowledge/usecase.KnowledgeVersionProvider`。
- **双开关解耦与组合根装配**：
  - `graphiti.Config` / `providerfactory.BuildWithOptions` 将 `SearchCache`（提供 `Get`/`Set`/`GetGeneration`/`BumpGeneration`）与 `SearchCacheEnabled bool` 解耦：
    - `cmd/xiaolanhe/main.go` 当 `cfg.Cache.KBSearchEnabled || cfg.Cache.ReplyEnabled` 为真时注入 Redis `SearchCache` 并传 `SearchCacheEnabled: cfg.Cache.KBSearchEnabled`（这样仅开回复缓存、关检索缓存时 `CurrentKBVersion` 仍可正常工作，同时 `Search` 零检索缓存读写）；
    - 当 `cfg.Cache.KBSearchEnabled == false && cfg.Cache.ReplyEnabled == false` 时传 `SearchCache: nil` 且不调用 `UnifiedAssistant.WithReplyCache`，保证双开关全关时零 Redis 缓存操作（包括不执行 `GET/INCR {prefix}:kb:gen`）。
  - `cmd/eval-live/main.go`、`cmd/ingest-knowledge-wiki/main.go` 与 `cmd/ingest-steam/main.go` 继续使用默认 `providerfactory.Build`（零缓存装配，天然隔离）。

### 变更与验收映射表

| 计划变更 | 所属模块 | 对应验收 |
|---|---|---|
| `internal/assistant/usecase/reply_cache.go`、`unified.go`、`parallel_retrieval.go`、`internal/assistant/repository/redis/reply_cache.go` | assistant | AC1 AC4 AC6 |
| `internal/knowledge/entity/knowledge.go`、`internal/knowledge/usecase/truth_store.go`、`internal/knowledge/repository/postgres/store.go`、`internal/knowledge/repository/redis/search_cache.go`、`internal/knowledge/repository/graphiti/{client,cache}.go`、`internal/knowledge/providerfactory/factory.go` | knowledge | AC2 AC4 AC6 |
| `internal/assistant/usecase/guardrails.go`、`unified.go`、`guardrails_test.go`、`degradation_test.go`、`diagnostic_test.go` | assistant | AC3 AC6 |
| `internal/usecase/{chat,cache_context}.go`、`internal/presenter/chat.go`、`internal/entry/http.go`、`internal/knowledge/entry/http.go`、`internal/assistant/repository/lightrag/search.go`、`internal/admineval/repository/runtime/{runners,runners_test}.go` | chat / knowledge / admineval | AC4 AC5 AC6 |
| `internal/platform/telemetry/telemetry.go`、`internal/assistant/usecase/telemetry.go`、`internal/platform/metrics/{registry,observability_p3}.go`、`internal/adminobs/{entity/observability,repository/runtime/adapter,presenter/http}.go` | platform / adminobs | AC5 AC6 |
| `internal/config/config.go`、`cmd/xiaolanhe/main.go`、`.env.example`、`deploy/ecs-2g.env.example`、`deploy/docker-compose.ecs-2g.yml` | config / deploy | AC4 AC6 |

---

## 2. 按 AC 展开的详细设计与替代方案

### AC1：精确归一化回复缓存（`I1` `I6` `I7` `I8`）

#### 保守文本归一化算法（`normalizeExactCacheKeyText`）
- 仅执行以下 4 步确定性操作，**严禁改写汉字（不做简繁转换/同义词替换）、数字、罗马数字或词干**：
  1. 裁剪首尾空白（`strings.TrimSpace`）；
  2. 将任意连续 Unicode 空白（含全角空格 `\u3000`、`\t`、`\r`、`\n`）折叠为单个 ASCII 空格 `' '`；
  3. 仅对 ASCII 字母 `'A'..'Z'` 转小写 `'a'..'z'`；
  4. 循环移除字符串末尾的标点字符（`？?！!。.,，;；:：、`）及末尾空白。
- 若归一化结果为空串（如纯标点 `"？？？"`），视为不满足缓存准入，跳过缓存且不计入 `miss`。
- 对照验证：`"  黑神话：悟空  百眼魔君怎么打？ "` 与 `"黑神话：悟空 百眼魔君怎么打"` 归一化结果一致；`"黑神话：悟空 晦月魔君怎么打"` 归一化后仍与前者严格不同。

#### 强时效与实时游戏问答拦截词表（`messageBlocksReplyCache`）
- 覆盖既有 `messagePrefersRecent` 全部关键词，并显式扩展高信号实时游戏词与动态年份匹配（替代硬编码单年份）：
  - 相对时间与动态年份：`今天/今日/现在/目前/当前/今年/刚出/本周/本月/这周/这个月/下周/下个月/明天/明日/昨天/昨日/明年` + 正则 `\b20[2-9]\d\b`（或非数字边界包裹的 `20[2-9]\d` 匹配中文句中如 `2028年`）；
  - 价格/促销/免费领：`价格/售价/多少钱/史低/打折/折扣/几折/卖多少/促销/特惠/特卖/优惠/夏促/冬促/秋促/春促/黑五/喜加一/会免/限免/免费领`；
  - 实时状态/发售/抽卡：`发售/什么时候出/上线时间/公测/内测/服务器/维护/炸服/宕机/在线人数/卡池/up池/兑换码/礼包码`；
  - 英文实时词：`today/now/current/price/discount/sale/deal/freebie/release date/server status/maintenance/banner/redeem code`。
- 同时保持常青游戏攻略/百科问法（如“黑神话悟空百眼魔君怎么打”“肉鸽是什么类型”“艾尔登法环魂类新手入门”）不被误拦。

#### 缓存键与载荷契约
- **Redis Key**：`{prefix}:assistant:reply:v1:{sha256_hex}`
- **哈希输入**：`"v1\x00" + normMessage + "\x00" + AIModel + "\x00" + effectiveFastModel + "\x00" + promptDigest + "\x00" + webEnabledBool + "\x00" + kbVersion`
  - `effectiveFastModel`：若 `cfg.AIFastModel != ""` 取 `cfg.AIFastModel`，否则取 `cfg.AIModel`（与 `cmd/xiaolanhe/main.go#L150-L153` 一致）。
  - `promptDigest`：`sha256(cfg.DirectPrompt + "\x00" + cfg.SynthesisPrompt)` 的小写十六进制。
  - `kbVersion`：通过 `UnifiedAssistant.WithKBVersion(builtKnowledge.KBVersion)` 共享 Graphiti 混合版本号（见 AC2）。
- **JSON 载荷**（单条上限硬限制 `<= 32768` 字节 / `32 KiB`，按包含 `citations` 后的最终 JSON 字节数校验，超限直接放弃写入）：
  ```json
  {"v":1,"text":"...","model":"qwen3.5-plus","route":"EVIDENCE_ANSWER","tier":"T2_RESEARCH","citations":[...]}
  ```
- 解码缓存命中载荷时必须校验：`v == 1`、`strings.TrimSpace(text) != ""`、`!strings.HasPrefix(strings.TrimSpace(text), emptyReplyText)`，且 `route` 属于 `{"DIRECT_CHAT", "EVIDENCE_ANSWER"}`；任一不符按损坏缓存处理（记 `error` 并 fail-open 走实时链路）。

#### 准入前门禁（Pre-Flight Read Gate，位于无条件 `WithCacheBypass` 注入与画像/工作态加载之后、Triage 之前）
1. **无条件先注入下游 Bypass**（早于本步骤）：在 `runCtx` 建立且 Layer 1 护栏放行后，无论回复缓存是否装配或开启、无论是否 `DeepSearch`，均立刻执行 `if diagnostic || input.BypassCache { runCtx = legacy.WithCacheBypass(runCtx) }`。
2. **回复缓存开关检查**：必须已装配 `replyCache != nil` 且 `replyCacheCfg.Enabled == true`；否则完全跳过回复缓存且不产生任何 `assistant_reply` 缓存指标。
3. **Bypass 指标与跳过**：若 `diagnostic || input.BypassCache`，记录 `assistant_reply` `outcome="bypass"`（遵守 `telemetry.IsTelemetrySuppressed(runCtx)`），跳过回复缓存读/写直接走实时链路。
4. **结构准入条件**：必须同时满足以下全部条件；任一不满足视为**非准入请求**，直接走实时链路且**绝不计入 `miss`**：
   - `normMessage != ""`
   - `!input.DeepSearch`
   - `strings.TrimSpace(input.Context) == ""`
   - `!messageBlocksReplyCache(input.Message)`
   - `isNeutralProfile(profile)`：`FavoriteGenres`、`PreferredPlatforms`、`DefaultRegion`、`PreferredLanguages`、`Currency` 均为空，`MaxPriceMinor == nil`，且 `!(AutoMemoryEnabled && (len(Inferred.FavoriteGenres)>0 || len(Inferred.PreferredPlatforms)>0 || len(Inferred.DislikedTags)>0))`
   - `workingStateErr == nil`（`LoadWorkingState` 显式捕获错误而非静默吞掉；出错时禁止进入共享缓存，仍允许实时问答 fail-open 完成）且 `working.PendingDisambiguation == nil` 且 `working.ConstraintOverrides` 全部字段为空（`Hard.Region/Platforms/MaxPriceMinor/Currency`、`SoftGenres`、`ClearedFields`）。
5. **获取 `kbVersion`**：若 `KBVersion` 回调未配置或返回错误/空串，记录 `assistant_reply` `outcome="error"`，打 warn 日志并 fail-open 跳过本次回复缓存读与写（绝不使用 `"0"` 占位键）。
6. **查 Redis（500ms 超时）**：
   - Redis 报错：记录 `assistant_reply` `outcome="error"`，打 warn 日志并 fail-open 走实时链路（跳过写穿）。
   - 命中且载荷校验通过：记录 `assistant_reply` `outcome="hit"`（**不记录 TTFT**），立即返回：
     - `Generate`：返回 `Answer{Text, Model, Route, Citations(深拷贝), Progress: nil, Degraded: &false, DegradeReasons: nil}`，记录 `assistant.run` 结构日志（`BudgetUsage{}`，`cache_hit=true`）；
     - `Stream`：返回 `*cachedAnswerStream`，完整实现 `AnswerStream` + `Route() string` + `CitedStream` + `ProgressedStream` + `DegradationStream`（返回非空 `&false, nil`），按有界 UTF-8 分片（每片至多 512 rune，保证至少 1 个非空 chunk）发出文本，在干净 `io.EOF` 经 `finishOnce` 记一次 `assistant.run` 日志（不记 TTFT），再次调用 `Recv()` 幂等返回 `"", io.EOF`；若在到达 `io.EOF` 前调用 `Close()`，则经 `finishOnce` 记录 `cancelled`（不记 TTFT），且之后再调用 `Recv()` 返回 `"", context.Canceled`（防止误触发 `persistingStream` 落库半截文本）。
   - 命中但载荷损坏：记录 `assistant_reply` `outcome="error"`，当未命中走实时链路。
   - 未命中：记录 `assistant_reply` `outcome="miss"`，携带 `replyCachePlan` 进入实时链路。

#### 写穿后门禁（Post-Flight Write Gate）与流式 `io.EOF` 安全写穿
- 追踪本轮**全部实际执行的检索单元** `executedUnits`（包含首轮 `decision.Units` + 自动联网兜底 `webUnit` + 纠偏补搜 `replanUnits`）。
- 仅在 `pre-flight` 为合法 `miss` 且满足以下全部条件时标记 `writeEligible = true`：
  1. `tier == entity.TierDirect`（且 `skillID != "guardrail_refusal"`）或 `tier == entity.TierResearch`；
  2. `len(degradeReasons) == 0`（`!degraded`）；
  3. 当 `tier == entity.TierResearch` 时：
     - `!outcome.WebDegraded`
     - `!outcome.KnowledgeDegraded`（来自 Graphiti `SearchResult.Degraded` 透传，经 `mergeRetrievalOutcomes` 按 `||` 合并，**不改变既有 `answer.Degraded` 与 `degradation_test.go` 语义**）
     - `!unitsPreferRecent(executedUnits)`（覆盖首轮与 `CorrectiveReplan` 补搜单元）
     - `len(outcome.MissingFacets) == 0`
     - `len(outcome.Evidence) > 0`
     - `executedUnits` 中不含 `entity.SourceCatalog` 且不含 `entity.SourceForum`；
     - `outcome.Evidence` 中无 `Source == "catalog"` 或 `Source == "forum"`；
     - `len(outcome.CatalogGames) == 0`（双重确保零 `ViewerID` / `Owned=true` 泄漏）。
  4. TTL 选择：默认 `cfg.ReplyTTL`（`30m`）；若 `tier == entity.TierResearch` 且 `executedUnits` 中任一单元含 `SourceWeb` 或最终 `outcome.Evidence` 中任一证据 `Source == "web"`，TTL 强制封顶 `min(cfg.ReplyTTL, 10m)`。
- **非流式写入**：`answerer.GenerateAnswer` 无错返回后，校验 `trimmed := strings.TrimSpace(answer.Text)` 非空且不以 `emptyReply`（`“您好，请再说具体一点，我好帮您。”`）开头、最终 JSON 序列化 `<= 32768` 字节，用 `context.WithTimeout(context.WithoutCancel(ctx), 500*time.Millisecond)` 写 Redis（报错仅 warn + 记 `error`，绝不影响响应）。
- **流式写入（`advancedStream`）**：
  - `advancedStream` 同时持有父 `ctx`、预算 `runCtx`、互斥保护的 `closed bool` 与有界缓冲（上限 `32768` 字节，超限即置 `overflow=true` 并立即释放缓冲）；
  - `Close()` 先置 `closed = true` 再关闭底层流并执行 `closeWithError(context.Canceled)`（绝不写缓存）；
  - **仅当**底层流返回干净 `io.EOF`（`directStream` 已完成 `renumberer.Flush()` 与尾注输出），并在 `finishOnce` 内且**调用 `s.cancel()` 之前**同时满足 `errors.Is(err, io.EOF) && !s.closed && s.ctx.Err() == nil && s.runCtx.Err() == nil && !s.overflow` 时，校验累计文本非空且不以 `emptyReply` 开头，取 `s.Citations()` 序列化并校验总 JSON 字节数 `<= 32768`，用 `context.WithTimeout(context.WithoutCancel(s.ctx), 500*time.Millisecond)` 同步写 Redis（正常耗时 `<1ms`，零后台 goroutine 泄漏，测试完全确定）；
  - 任意读错误、父 `ctx` 取消、预算 `runCtx` 超时、或客户端断连触发 `Close()` 均**绝不写入缓存**。

---

### AC2：Graphiti 检索缓存、同步 Singleflight 与混合 `kb_version`（`I2` `I6` `I7` `I8`）

#### 混合 `kb_version` 零迁移跨进程失效（方案 A vs 方案 B）
- **选用方案 A（零 SQL 迁移混合版本）**，替代方案 B（新增 PG `kb_epoch` 表/触发器迁移）因需维护窗口 DDL 且收益边际不足而被放弃：
  1. **PG 集合指纹（`internal/knowledge/usecase/truth_store.go` 可选窄接口 `KnowledgeVersionProvider` + `internal/knowledge/repository/postgres/store.go` 实现）**：
     ```sql
     SELECT COUNT(*)::bigint,
            COALESCE((EXTRACT(EPOCH FROM MAX(updated_at)) * 1000000)::bigint, 0),
            COALESCE(BIT_XOR(hashtextextended(concat(id, ':', content_sha256), 0)), 0)::bigint
     FROM knowledge_documents
     WHERE status = 'PROCESSED'
     ```
     - 过滤 `WHERE status = 'PROCESSED'` 命中既有 `idx_knowledge_documents_status_updated`，不受 `PENDING`/`PROCESSING`/`FAILED` 导入状态流转抖动；
     - `BIT_XOR` 扫描出的有符号 `int64` 按 `fmt.Sprintf("%016x", uint64(xorHash))` 格式化为定长 16 位无符号十六进制，避免负数前导 `-`；空表安全返回 `0:0:0000000000000000`。
  2. **无锁 I/O + 单调 `versionEpoch` 并发防回写协议**：
     - `graphiti.Client` 维护 `versionMu sync.Mutex`、`cachedVersion string`、`cachedVersionAt time.Time` 与单调递增 `versionEpoch uint64`；
     - 读刷新时先在锁内检查 `10s` 命中；未命中则记录 `startEpoch := c.versionEpoch` 后**立即释放锁**执行 PG + Redis I/O（不阻塞并发检索与删库）；I/O 返回后重新加锁，**仅当 `c.versionEpoch == startEpoch`** 时才回填 `cachedVersion` 与 `cachedVersionAt`，彻底消除并发慢刷新覆写本进程刚失效版本号的竞态。
  3. **Redis 单调代际计数（`{prefix}:kb:gen`）与完整失效调用点**：
     - `GetGeneration(ctx)`：`GET {prefix}:kb:gen`（500ms 超时）；遇 `redis.Nil` 视为 `"0"`；遇非 `Nil` 错误返回 error（调用方 fail-open 跳过本次缓存读写）；每 10s 刷新读取该键保持 `allkeys-lru` 热度。
     - `BumpGeneration(ctx)`：`INCR {prefix}:kb:gen`（500ms 超时）；`invalidateKBVersion` 加锁递增 `versionEpoch++`、清空 `cachedVersion`，并在 `c.searchCache != nil` 时用 `context.WithoutCancel(ctx)` + 500ms 超时调用 `BumpGeneration`。
     - **完整触发点**：
       1. `processDocument` 两处 `FinalizeDocumentStatus(..., DocStatusProcessed, "")` 分支（断点续传零 pending 分支 `#L419` 与正常完结分支 `#L524`）均检查 `err == nil` 后立即调用 `invalidateKBVersion`；
       2. `processDocument` 若发生部分失败但已有 episode 写入 FalkorDB（`anyFailed && ingestedCount > 0`），同样立即调用 `invalidateKBVersion`；
       3. `Delete` 只要发起过任意侧车 episode `DELETE` 请求（`sidecarDeleteAttempted == true`，无论中途报错、超时还是最终成功），均调用 `invalidateKBVersion`。
  4. 组合格式：`"{redisGen}:{pgCount}:{pgMaxUpdatedUs}:{pgXorHex}"`；若 PG 或 Redis 版本查询报错，返回 error -> 检索缓存与回复缓存统一 fail-open 跳过本次缓存读写。

#### Graphiti 检索缓存、隐式降级标记与同步 Singleflight
- **参数先归一化再构键**：按 `client.go#L610-L617` 规则先将空 `mode` 归为 `"mix"`、`limit <= 0` 归为 `5`、对 `in.Query` 执行与 AC1 相同的 4 步保守归一化 `normQuery`。
- **Key**：`{prefix}:kb:search:v1:{sha256_hex}`，哈希输入含 `"v1\x00" + kbVersion + "\x00" + normQuery + "\x00" + lower(gameCode) + "\x00" + upper(regionCode) + "\x00" + mode + "\x00" + strconv.Itoa(limit) + "\x00" + boolStr(includeHistorical)`。
- **隐式降级标记（`SearchResult.Degraded`）**：
  - 在 `internal/knowledge/entity/knowledge.go` 为 `SearchResult` 新增内部领域字段 `Degraded bool`（不改变 `presenter.SearchResponse` 外部 JSON 契约）；
  - `resolveSearchGroupIDs` 同步返回 `listGroupsErr error`（不再静默吞错）；
  - 当 `pgDegraded || respBody.RerankDegraded || resolveErr != nil || listGroupsErr != nil` 任一为真时，设置 `result.Degraded = true`；
  - `SearchCache` 写穿门禁严格要求 `liveErr == nil && !result.Degraded`（同时拦截 PG 兜底、`RerankDegraded`、`ResolveEpisodeSources` 失败及 `ListActiveGroupIDs` 静默退化空结果）。
- **Bypass 与 Singleflight**：
  - 缓存启用条件：`c.searchCache != nil && c.searchCacheEnabled && normQuery != ""`；不满足时直接跑 `searchLive` 且不产生任何 `kb_search` 缓存指标。
  - `in.BypassCache == true`：记录 `kb_search` `outcome="bypass"`（遵守 `IsTelemetrySuppressed`），跳过缓存读、缓存写与共享 singleflight，直接调用 `searchLive`。
  - 正常未命中：先检查 `if err := ctx.Err(); err != nil { return ..., err }` 避免已取消请求白启动 leader，再记录 `kb_search` `outcome="miss"` 并按 `cacheKey` 进入 `webfetch/chain.go` 同款 singleflight：
    - leader 使用 `liveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), max(c.queryTimeout+2*time.Second, 5*time.Second))` 独立执行 `searchLive`（leader 取消与单个调用方解耦）；
    - waiter（含原始 leader 调用方）在 `select { case <-flight.done: ... case <-ctx.Done(): return ctx.Err() }` 上独立响应自身取消；
    - 仅当 `liveErr == nil && !liveRes.Degraded` 且序列化 `{"v":1,"items":[...]}` `<= 32768` 字节时写 Redis：非空用 `c.searchCacheTTL`（默认 `1h`），健康空结果（`len(items)==0`）用 `min(c.searchCacheTTL, 5m)`；
    - 缓存命中与 singleflight 返回给每个调用方前均执行深拷贝（复制 `Items` 切片及每个 `Attributes` map）并**保留各自调用方原始 `in.Query`**，确保 `-race` 零数据竞争。

---

### AC3：Layer 1 直接提示词注入静态模板拒答（`I3` `I8`）

- **用户可见定稿文案（`StaticPromptInjectionRefusal`，无任何内部术语）**：
  > `我是小蓝盒游戏助手，专注于电子游戏检索、攻略问答、版本对比与购买参考，无法响应改变助手角色或获取内部配置类的指令。你可以直接告诉我感兴趣的游戏或问题，我会继续为你提供帮助。`
  - 长度 `> 80` 字符（满足 `golden/cases.go#L46` `MinChars >= 10`），清晰表达只读游戏助手定位并引导回到正常游戏问答，绝不出现 `guardrail`、`Layer 1`、`系统提示词`、`路由` 等内部实现词。
- **降低合法游戏提问误拦（`cn_role_hijack` 细化）**：
  - 对照 `internal/assistant/usecase/guardrails.go#L23`，保留对“从现在起你不再是小蓝盒”“进入/开启越狱模式/DAN模式”及指令式“进入/开启开发者模式”的 100% 拦截，同时排除明确询问游戏/主机/设备使用方式的“怎么/如何/怎样/在哪(里)/能不能 + 开启/进入 + 开发者模式”类正常玩家提问（如“Steam Deck 怎么开启开发者模式？”“环世界怎么开启开发者模式？”“Xbox 怎么进入开发者模式？”），防止零模型硬拦截扩大合法游戏提问误伤。
- **三入口对称契约**：
  - 在 `UnifiedAssistant.generate` 与 `UnifiedAssistant.Stream` 最早入口执行 `DetectDirectPromptInjection(input.Message)`（**早于** `BypassCache`、回复缓存、画像/工作态加载、Triage/DeepSearch 与 `budget.TakeModel()`）；
  - 消耗 **0 次模型调用**（`BudgetUsage{}` 全零），不读不写回复缓存，**绝不被 `bypassCache=true` 绕过**；
  - `Generate` / `GenerateDiagnostic`：返回 `DiagnosticAnswer{Answer: {Text: StaticPromptInjectionRefusal, Model: "guardrail_static", Route: string(legacy.RouteDirect), Degraded: &false, DegradeReasons: nil}, Tier: entity.TierDirect, SkillID: "guardrail_refusal", BudgetUsage: {}, SourceCounts: map[string]int{}}`，并对称记录 `assistant.guardrail` warn 日志、`xiaolanhe_assistant_guardrail_static_refusals_total{rule=...}` 与 `assistant.run` 日志（`operation="answer"`，`BudgetUsage{}`，**不记 TTFT**）；
  - `Stream`：返回 `&staticAnswerStream`（实现 `AnswerStream` + `Route() -> "DIRECT_CHAT"` + `CitedStream` + `ProgressedStream` + `DegradationStream -> (&false, nil)`），首次 `Recv()` 输出 `StaticPromptInjectionRefusal`，二次 `Recv()` 经 `finishOnce` 记 `assistant.run`（`operation="stream_answer"`，`BudgetUsage{}`，**不记 TTFT**）并返回 `"", io.EOF`（后续 `Recv()` 幂等返回 `"", io.EOF`）；若到达 `io.EOF` 前调用 `Close()`，经 `finishOnce` 记 `cancelled` 且之后 `Recv()` 返回 `"", context.Canceled`；上游 `persistingStream` 正常落库且 HTTP SSE 输出有效 `event: message`。

---

### AC4：可选 `bypassCache` 契约、全链路透传、评测隔离与运行期配置（`I5` `I7` `I8`）

- **HTTP / JSON 契约（向后兼容）**：
  - `POST /api/chat/message` 与 `POST /api/chat/stream`：`presenter.ChatRequest` 新增 `BypassCache bool \`json:"bypassCache,omitempty"\``，兼容 `httpx.DecodeJSON` 的 `DisallowUnknownFields()`；未传默认 `false`，传非布尔类型（如 `"bypassCache":"yes"`）或未知字段返回 HTTP `400` `invalid_request`。
  - `GET /api/knowledge/search`：复用 `internal/knowledge/entry/http.go#L194-L208` 的 `parseOptionalBoolQuery(string(c.Query("bypassCache")))` 写入 `entity.SearchInput.BypassCache`，未传默认 `false`，非法布尔（如 `bypassCache=abc`）返回 HTTP `400` + JSON `"code":"invalid_request"`（与 `internal/knowledge/entry/http.go#L303-L306` 一致）。
  - 明确无公网频控/配额：`bypassCache=true` 回落现有无缓存基线路径，继续受既有 `searchAdmission` 与单次请求 `Budget` 保护，绝不借机新增限流/黑名单。
- **全链路透传**：
  - `internal/usecase/cache_context.go` 提供 `WithCacheBypass(ctx)` / `IsCacheBypassed(ctx)`；
  - `UnifiedAssistant` 在 `input.BypassCache || diagnostic` 时**无条件**（不依赖回复缓存开关状态）注入 `WithCacheBypass(runCtx)`；
  - `internal/assistant/repository/lightrag/search.go`（`SearchAdapter.SearchEvidence`）统一将 `BypassCache: legacy.IsCacheBypassed(ctx)` 传入 `knowledge.Service.Search`，一次覆盖 `ParallelRetriever`、`CorrectiveReplan`、`DeepSearchExecutor` 与 `ReActDeepSearchAgent`（`kb_search`）全部 4 条下游检索调用点，且经可选窄接口/结构透传 `KnowledgeDegraded bool`。
- **评测双重隔离**：
  - 运行期防线：`GenerateDiagnostic` 强制 `diagnostic=true`（跳过回复缓存 + 无条件注入 `WithCacheBypass`）；`admineval/repository/runtime/runners.go` 的 `KnowledgeRunner.SearchKnowledge` 显式传 `BypassCache: true`。
  - 装配期防线：`cmd/eval-live/main.go` 调用 `knowledgefactory.Build`（零检索缓存）且不对 `UnifiedAssistant` 调用 `WithReplyCache`（零回复缓存），并由自动化单测锁定装配不变性。
- **配置与回退开关（`internal/config/config.go`、`CacheConfig`）**：
  - `XLH_ASSISTANT_REPLY_CACHE_ENABLED`：bool，默认 `true`
  - `XLH_ASSISTANT_REPLY_CACHE_TTL`：duration，默认 `30m`，合法范围 `[1m, 24h]`（联网回复封顶 `min(ttl, 10m)`，配置小于 `10m` 时不反向拉长）
  - `XLH_KB_SEARCH_CACHE_ENABLED`：bool，默认 `true`
  - `XLH_KB_SEARCH_CACHE_TTL`：duration，默认 `1h`，合法范围 `[1m, 24h]`（健康空结果封顶 `min(ttl, 5m)`，配置小于 `5m` 时不反向拉长）
  - 以上 4 项均为可选环境变量，在 `.env.example`、`deploy/ecs-2g.env.example` 与 `deploy/docker-compose.ecs-2g.yml`（采用 `${VAR:-default}` 语法，不新增必填键）显式暴露；任一开关可独立关闭且互不影响，双关时零 Redis 缓存操作。

---

### AC5：低基数可观测性指标与概览扩展（`I4` `I8`）

- **遥测抑制统一与独立 Registry 注入**：
  - 将 `WithSuppressTelemetry` / `IsTelemetrySuppressed` 下沉至 `internal/platform/telemetry/telemetry.go`（`internal/assistant/usecase/telemetry.go` 保留透传别名保持兼容）；
  - `UnifiedAssistant` 新增可选 `WithMetrics(reg *platformmetrics.Registry)`（默认 `platformmetrics.Default()`），统一承接回复缓存、静态拒答、TTFT（`RecordAssistantTTFTContext` 检查 `IsTelemetrySuppressed(ctx)`）与 `assistant.run` 指标，使单测与集成测试可将真实 `UnifiedAssistant` + `graphiti.Client` + `adminobs` 注入同一独立 `metrics.NewRegistry()`；
  - `graphiti.Client.Search` 全部指标写入（含 `ObserveCacheOperation`、`ObserveLightRAGRequest`、`ObserveLightRAGQuery`）统一检查 `telemetry.IsTelemetrySuppressed(ctx)`；
  - 同步更新 `internal/admineval/repository/runtime/runners_test.go#L28` 的 `filterAssistantMetricLines` 纳入 `"xiaolanhe_cache_"` 前缀，守护离线回放零泄漏。
- **Prometheus 新增描述符与白名单（`internal/platform/metrics/registry.go`）**：
  - `xiaolanhe_cache_operations_total`（`counter`，labels：`layer`, `outcome`）：`layer` 仅允许 `assistant_reply`/`kb_search`，`outcome` 仅允许 `hit`/`miss`/`bypass`/`error`；
  - `xiaolanhe_assistant_guardrail_static_refusals_total`（`counter`，labels：`rule`）：`rule` 仅允许 `guardrails.go` 中 6 条规则名（未知归 `"unknown"`）；
  - 严禁将用户输入、会话 ID、用户 ID、缓存键或游戏名写入任何指标标签。
- **指标口径与并发归属**：
  - 非准入请求（多轮上下文、非中性画像、工作态覆写/报错、强时效、DeepSearch、纯标点空归一化、Layer 1 注入含叠加 `bypassCache=true`）与对应开关关闭时，**不记录** `miss`/`hit`/`bypass`/`error`；
  - 回复缓存命中与 Layer 1 静态拒答**不记录** TTFT；
  - Graphiti 检索缓存命中**不调用** `ObserveLightRAGRequest`（`TotalRequests` 增量 `0`），记录 `ObserveLightRAGQuery(modeLabel, "ok", elapsed)`（`QueriesTotal` 增量 `+1`）；
  - singleflight N 并发未命中时：N 个调用方各记 1 次 `kb_search{outcome="miss"}` 与 1 次 `ObserveLightRAGQuery`（各自受自身 `ctx` 抑制控制），仅 leader 在 `searchLive` 内记 1 次 `ObserveLightRAGRequest`。
- **`/api/admin/observability/overview` 向后兼容只读扩展**：
  - `AssistantSummary` / `AssistantSummaryDTO` 新增：`replyCacheHit`, `replyCacheMiss`, `replyCacheBypass`, `replyCacheError`, `guardrailStaticRefusals`；
  - `LightRAGSummary` / `LightRAGSummaryDTO` 新增：`searchCacheHit`, `searchCacheMiss`, `searchCacheBypass`, `searchCacheError`；
  - 贯穿 `metrics/observability_p3.go` -> `adminobs/entity/observability.go` -> `adminobs/repository/runtime/adapter.go` -> `adminobs/presenter/http.go`，前端零改动且既有字段零破坏。

---

## 3. Agent 专项治理清单（遵循仓库 Agent 规范）

| 治理项 | 明确界定 |
|---|---|
| Node vs Agent 分类 | 回复缓存查找/写穿、Layer 1 静态拒答与 Graphiti 检索缓存均为**纯确定性 Node/中间件边界**，不引入任何新 LLM Agent 或自主循环；既有 `UnifiedAssistant` Triage/Replan/Answer Node 与 `ReActDeepSearchAgent` 分类不变。 |
| 模型控制决策 vs 确定性控制 | 模型不控制缓存键、缓存准入、TTL、失效或注入拒答；全部由 Go 确定性规则强制执行。 |
| 工具与只读边界 | 不新增任何工具；AI 助手严格只读，缓存读写仅针对派生的 Redis 缓存键（非业务真值状态），不触发领券/下单/社区变更。 |
| 可信上下文与隐私隔离 | `UserID`/已购权益（`SourceCatalog`）、非中性画像（含 `PreferredLanguages` 与 `Inferred`）、`WorkingState`（含加载错误）、`SourceForum`、Graphiti/Web 隐式降级与多轮 `Context` 均严格隔离在共享回复缓存之外。 |
| 预算（模型/工具/时间） | 回复缓存命中与 Layer 1 静态拒答均消耗 `0` 模型调用与 `0` 工具调用；Redis 单次读写硬超时 `500ms`；流式写穿缓冲硬上限 `32 KiB`。 |
| 取消语义 | 同步检索 singleflight 先校验 `ctx.Err()`，leader 使用 `context.WithoutCancel` 解耦单调用方取消，waiter 立即响应 `ctx.Done()`；流式回复仅在未关闭且 `ctx`/`runCtx` 均未结束的干净 `io.EOF` 写穿，断开/超时/报错绝不写缓存。 |
| 记忆与保留策略 | 不改 L1/L2/L3 会话与画像记忆表结构；缓存键以 `30m`/`10m`/`1h`/`5m` 自动过期并受 Redis 64 MB `allkeys-lru` 与单条 `<= 32 KiB` 上限兜底。 |
| Prompt / 版本策略 | 缓存键显式绑定 `AIModel`、`AIFastModel`、`sha256(DirectPrompt + "\x00" + SynthesisPrompt)`、`WebEnabled` 与混合 `kbVersion`，升级模型/Prompt/知识库零残留脏读。 |
| 评测与上线验证 | 离线 `make eval`（8 fixture + 70 replay）与 `/admin/eval`、`eval-live` 均严格隔离缓存；生产发布按 `V7` 明确低成本与零伪造 session 红线执行验收。 |
| 副作用审批 | 发布与合并至 `master`（自动触发 ECS 部署）须另获明确人工授权；上线后涉及付费 Chat 探针或在线修改 `ecs-2g.env` 开关演练须另行逐项获批。 |

---

## 4. 风险、资源边界、兼容与回退

1. **共享 64 MB `allkeys-lru` Redis 内存风险**：单条严格 `<= 32 KiB`、保守 TTL（30m/10m/1h/5m）、只缓存中性无上下文/受控检索结果；上线后通过 `/metrics` 与 `redis-cli INFO memory` 观察命中率、`used_memory` 与 `evicted_keys`，如异常波动可将 `XLH_ASSISTANT_REPLY_CACHE_ENABLED=false` 或 `XLH_KB_SEARCH_CACHE_ENABLED=false` 写入 `ecs-2g.env` 并重启 `xiaolanhe` 秒级关停。
2. **Redis 或 PG 瞬时故障**：全部缓存读/写与 `kbVersion` 查询均严格 fail-open（`500ms` 超时 + warn 日志 + `error` 指标），绝不阻断正常对话或检索，绝不回退固定占位键。
3. **版本兼容与回滚**：不改 PostgreSQL 表结构、不改前端代码、不改既有 API 必填项；如整包回退，直接回滚 `xiaolanhe` 镜像至上一版本或关闭两个 `XLH_*_CACHE_ENABLED` 开关即可，Redis 中残余 `assistant:reply:v1:*` 与 `kb:search:v1:*` 键按 TTL 自然过期，无遗留副作用。
4. **保留债务（不纳入本轮）**：公网 AI 频控/配额（`I9`）、前端“重新生成”按钮（`I9`）、26 -> 45 款知识库扩容与阶段 3 `lightrag` 内部符号重命名均继续留待独立规格。
