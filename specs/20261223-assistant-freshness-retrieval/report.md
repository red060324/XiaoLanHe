# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|已完成 `internal/assistant/agent/eino/triage_node.go`（`WithClock`、`【当前日期】`、`triageInstruction`、`fallbackTriage` 补齐赛季/当前版本词与 `<=95` 截断追年）与 `internal/assistant/usecase/unified.go`（`q_web_fallback` 继承 `preferRecent`）及单测|
|E2|T2|DONE|6|已完成 `internal/usecase/search.go`（`WebSearchOptions`、`WebSearchOptionsClient`、`RunWithOptions` 无条件透传）、`internal/adapter/websearch/{tavily.go,searxng.go,fallback.go}`（`time_range=month`→`<2` 放宽 `year` 去重与第 2 轮非取消保首轮结果、低基数 `search.freshness`）、`internal/platform/telemetry/trace_ring.go`（白名单放行 `search.freshness`）、`retrievers.go` 与 `parallel_retrieval.go` 及单测|
|E3|T3|DONE|7|已完成 `internal/usecase/agent.go`、`internal/assistant/entity/agent.go`、`evidence.go`、`retrievers.go`、`source_authority.go`（`RankAndCapWebEvidenceWithFreshness` 权威日期解析、综合分排序、缺失/非法中性、精准首段外语路径降权、`>365` 天淘汰）、`nodes.go`（`published_at` 输出）与 `prompts/synthesis.md` 时效约束及单测|
|E4|T4|DONE|3|已完成 `cmd/xiaolanhe/main.go`（`buildAssistantWebFetchers` 共享 `PageCache` 对齐 `RawMaxChars` 及条件装配独立 `tavily`-only `fallbackFetcher`）与 `internal/assistant/usecase/unified.go`（`enrichTopWebEvidence` 在 `preferRecent` + `naive` 0 命中时跳过外语页单篇 `4.5s` 兜底）及单测|
|E5|T5|DONE|1|8 个目标 Go 包 `-race -count=1`、`make eval`（`passed: true`）、`make pr-check BASE_REF=origin/master`、`make spec-check` 全绿，且独立只读 `Code Diff Reviewer` 首轮复核 **PASS**（0 阻塞项）|
|E6|T6|TODO|0|待用户批准合并 PR 并触发杭州 2G ECS 自动部署后执行只读线上验收|
|E7|V1|PASS|8|`go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/assistant/usecase/...` 全绿，覆盖固定时钟 `2026-12-23` 日期注入、`最新`/`赛季`/`当前版本`、`2025`/`2026` 不重复追加、超长 100 字符上限、`stable` 不污染及 `q_web_fallback` 继承 `preferRecent`|
|E8|V2|PASS|12|`go test -race -count=1 ./internal/adapter/websearch/... ./internal/usecase/... ./internal/platform/telemetry/... ./internal/assistant/agent/eino/...` 全绿，覆盖 `Limit==0` 透传、Tavily/SearXNG `month→year` 放宽去重、第 2 轮 500 降级保留首轮且零 SearXNG 误切换、`ctx` 取消传播、`stable` 无 `time_range` 与 `TraceRingBuffer` 保留 `search.freshness`|
|E9|V3|PASS|14|`go test -race -count=1 ./internal/assistant/usecase/... ./internal/adapter/eino/...` 全绿，覆盖 RFC3339/`YYYY-MM-DD`/RFC1123/缺失/非法/异常超前日期与 `-2..90` 天时区偏差，`/pl/`/`/PL/`/`/pt_br/` 降权与 `/play/`/`/en-us/`/`/zh-cn/`/`/games/pl/` 不误伤，`preferRecent=false` 保持原权威序及 `answerMessages` 输出 `published_at`|
|E10|V4|PASS|8|`go test -race -count=1 ./internal/assistant/usecase/... ./internal/adapter/webfetch/... ./cmd/xiaolanhe/...` 全绿，覆盖 `recent` + `naive` 0 命中跳过 `/pl/` 单篇兜底、`naive` 命中或 `stable` 零兜底、兜底失败保持 `degraded=false`、共享缓存不发生 8000 字截断污染及 `buildAssistantWebFetchers` 条件装配|
|E11|V5|PASS|1|`make eval`（`passed: true`）、`make pr-check BASE_REF=origin/master`（含 24/24 workflow tests、全量 Go 单测、15/15 Vitest 152 tests、架构与漂移检查）与 `make spec-check` 全部退出码 0|
|E12|V6|TODO|0|待合并部署至杭州 2G ECS 后执行只读验收|

## 变更与验证

- 基线：`6c0eca8de5c57ca63892f09a34d19b043d5654ba`（分支 `fix/assistant-freshness-retrieval`）
- 验证命令与结果：
  1. `go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/assistant/usecase/... ./internal/adapter/websearch/... ./internal/adapter/webfetch/... ./internal/adapter/eino/... ./internal/usecase/... ./internal/platform/telemetry/... ./cmd/xiaolanhe/...` — PASS（0 race）
  2. `make eval` — PASS（`passed: true`）
  3. `make pr-check BASE_REF=origin/master` — PASS（含 `fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、24 workflow tests、全量 Go 单测、15/15 Vitest 152 tests）
  4. `make spec-check` — PASS（`warnings: []`）
- 明确排除项：未修改 PostgreSQL Schema，未运行 `make postgres-live`；未产生付费真实模型或外网 API 调用。

## 发布与风险

- 架构与安全：`make architecture` 通过，无 provider 参数泄漏进 `usecase`/`entity`，助手保持严格只读，零新增容器与零 DDL 迁移；独立只读 `Code Diff Reviewer` 复核结论 **PASS**（零阻塞项）。
- 回退措施：合并 PR 触发自动构建部署；如线上发现异常可直接回滚前序镜像版本零损恢复；上线后将执行 `T6`/`V6` 只读验收。
