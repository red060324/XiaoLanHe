# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|更新 `deploy/lightrag/entity_types_game.yaml` 并新增 `internal/knowledge/repository/lightrag/prompt_config_test.go`|
|E2|T2|DONE|2|升级 `internal/knowledge/entity/alias_plan.go` 四阶段状态机与跨语言覆写机制并更新/新增 `alias_plan_test.go`|
|E3|T3|DONE|8|新增 `internal/knowledge/entity/graph_health.go` 与测试，扩展 `lightrag/graph_alias.go`、`usecase/graph_alias.go` 与 `cmd/normalize-knowledge-graph/main.go` 及单测|
|E4|T4|DONE|4|升级 `internal/admineval/entity/eval.go`、`internal/admineval/usecase/service.go` 及 `eval_test.go`/`service_expected_test.go`|
|E5|T5|DONE|3|在 `internal/storage/storage.go` 新增会话级 PG 咨询锁，升级 `cmd/eval-live/main.go` 与 `main_test.go`|
|E6|T6|DONE|3|新增 `internal/admineval/golden/capability_cases.go`、`capability_cases_test.go` 与 `docs/reference/evaluation-standard.md`|
|E7|T7|DONE|1|执行受影响 10 包 `go test -race -count=1`、全量 `make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿后提开放 PR|
|E8|T8|TODO|0|上线阶段（ROLLOUT）：等待用户明确批准合并 PR 与 ECS 线上操作后执行|
|E9|V1|PASS|2|`go test -count=1 -v ./internal/knowledge/repository/lightrag/... -run '^TestEntityTypesPromptConfig$'`（1/1 PASS）与 `./deploy -run '^TestObservabilityConfigsAndECS2GResourceBounds$'`（1/1 PASS）|
|E10|V2|PASS|13|`go test -count=1 -v ./internal/knowledge/entity/... -run '^TestPlanGraphAliasMerges$'`（13 个子用例全 PASS，含双语优先与截断回退）|
|E11|V3|PASS|2|`go test -count=1 -v ./internal/knowledge/entity/... -run '^TestPlanGraphAliasCrossLangMirror$'`（2 个子用例全 PASS，含链式收敛与 `Targets ∩ Sources == ∅`）|
|E12|V4|PASS|1|`go test -count=1 -v ./internal/knowledge/entity/... -run '^TestPlanGraphAliasCrossLangMirrorGuards$'`（1/1 PASS，覆盖 8 类反例）|
|E13|V5|PASS|8|`go test -count=1 -v ./internal/knowledge/entity/... ./internal/knowledge/usecase/... ./cmd/normalize-knowledge-graph/...`（覆盖 `TestGraphAliasOverrides`、`TestGraphAliasService`、`TestNormalizeCLI`、`TestEmbeddedOverrides` 全 PASS）|
|E14|V6|PASS|4|`go test -count=1 -v ./internal/knowledge/entity/... ./internal/knowledge/usecase/... ./internal/knowledge/repository/lightrag/... ./cmd/normalize-knowledge-graph/...`（覆盖 `TestEvaluateGraphHealth`、`TestGraphHealthService`、`TestGraphHealthSnapshotAndType`、`TestGraphHealthCLI` 全 PASS）|
|E15|V7|PASS|6|`go test -count=1 -v ./internal/admineval/usecase/...`（整包 PASS，含 `TestKBRecallMRR` 及既有 `kb_recall` 回归）|
|E16|V8|PASS|6|`go test -count=1 -v ./internal/admineval/usecase/...`（整包 PASS，含 `TestAssistantE2EForbiddenKeywords` 命中/未命中/旧题三分支）|
|E17|V9|PASS|8|`go test -count=1 -v ./internal/admineval/entity/... ./internal/admineval/usecase/...`（整包 PASS，含 `TestValidateAndNormalizeExpected` 与 `TestPreferenceExtractMetrics`）|
|E18|V10|PASS|5|`go test -count=1 -v ./cmd/eval-live/...`（5 组测试全 PASS，含 3/3·1/3·0/3 混合夹具与 `runCLI` 退出码 2 及锁冲突）|
|E19|V11|PASS|195|`go test -count=1 -v ./internal/admineval/golden/... ./internal/assistant/eval/...`（32 题黄金集 + 12 题能力集 + 70 题离线回放全 PASS）+ `make pr-check BASE_REF=origin/master`（含 32 项 workflow-test、全部 Go 测试与 160 项 Vitest 前端测试全 PASS）|
|E20|V12|TODO|0|上线阶段（ROLLOUT）：待合并部署与物理 `pg_basebackup -X stream` 后在 ECS 执行|

## 变更与验证

- **基线提交**：`b31e182ecb1064fa4ae9f9a31dca9665be10b9b0`（分支 `feat/bilingual-kg-and-eval-v2`）
- **文件与 AC 映射**：
  - `AC1`：`deploy/lightrag/entity_types_game.yaml`、`internal/knowledge/repository/lightrag/prompt_config_test.go`
  - `AC2`：`internal/knowledge/entity/alias_plan.go`、`internal/knowledge/entity/alias_plan_test.go`
  - `AC3`：`internal/knowledge/entity/graph_health.go`、`internal/knowledge/entity/graph_health_test.go`、`internal/knowledge/repository/lightrag/graph_alias.go`、`internal/knowledge/repository/lightrag/graph_alias_test.go`、`internal/knowledge/usecase/graph_alias.go`、`internal/knowledge/usecase/graph_alias_test.go`、`cmd/normalize-knowledge-graph/main.go`、`cmd/normalize-knowledge-graph/main_test.go`
  - `AC4`：`internal/admineval/entity/eval.go`、`internal/admineval/entity/eval_test.go`、`internal/admineval/usecase/service.go`、`internal/admineval/usecase/service_expected_test.go`、`internal/storage/storage.go`、`cmd/eval-live/main.go`、`cmd/eval-live/main_test.go`
  - `AC5`：`internal/admineval/golden/capability_cases.go`、`internal/admineval/golden/capability_cases_test.go`、`docs/reference/evaluation-standard.md`
- **异常与修复历史**：
  1. 首次 `make pr-check` 检出 2 个 Go 文件（`internal/admineval/entity/eval.go`、`internal/knowledge/entity/alias_plan.go`）需 `gofmt`，已格式化解决。
  2. 首次全仓 `go test ./...` 检出 `deploy/observability_config_test.go#L138` 断言 `NAMING CONSISTENCY` 须保留 `exact same` 跨分块一致短语；已在 `deploy/lightrag/entity_types_game.yaml` 补回 `"Always reuse the exact same canonical bilingual name for the same entity across all chunks..."`，随后 `deploy` 与 `V1` 均通过。
  3. 完整复跑受影响 10 包 `go test -race -count=1` 与最终 `make pr-check BASE_REF=origin/master` 零失败、零 `[no tests to run]`。

## 发布与风险

- **架构边界**：`.hooks/check-architecture.sh` 通过；纯领域规整与健康评估位于 `internal/knowledge/entity`，PG 咨询锁封装于 `internal/storage/storage.go`，无 LightRAG/pgx/Eino DTO 泄漏，助手维持严格只读，2G ECS 零新增常驻服务。
- **保留债务与未纳入提案**：
  - PR #32 已合并为裸中文的历史 88 组节点本次不重导（用户在审稿批准时已明确接受该英文子串搜索盲区）。
  - `I8`（Compose JSON 抽取开关）、`I9`（6 组 Apex 歧义覆盖清单写入）、`I10`（Promptfoo Node 外壳）未纳入本次 PR。
  - 前端 `AdminEvalPage.tsx` 当前列表请求上限为 `50`（已在 `docs/reference/evaluation-standard.md` 备注）。
- **上线授权与回退**：本次仅提交开放 PR、不启用自动合并；合并 master 与 ECS 线上 `--apply`（含 `pg_basebackup -X stream` 物理备份及三容器回滚守则）留待用户另行批准后执行。
