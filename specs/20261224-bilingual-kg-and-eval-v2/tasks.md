# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|更新 `deploy/lightrag/entity_types_game.yaml`（强制双语半角命名、整份 YAML 统一半角括号与海外示例补齐英文、新增标准关系谓词词表）并新增 `internal/knowledge/repository/lightrag/prompt_config_test.go`|
|T2|PRE_MERGE|AC2|V2 V3 V4 V5|升级 `internal/knowledge/entity/alias_plan.go`（`pickCanonicalTarget` 固定三段双语优先、`classifyBilingualEntity`、四阶段确定性规整状态机与跨语言覆盖双键空间 fail-closed 校验），同步更新旧行为单测并补齐链式收敛、反例与幂等单测|
|T3|PRE_MERGE|AC3|V6|新增 `internal/knowledge/entity/graph_health.go`、`lightrag` 有界 8 MiB/阶梯降级 `GraphTypeSnapshot` 与 `GraphEntityType`（空值记 `UNKNOWN`）、`GraphAliasService.Health` 及 `cmd/normalize-knowledge-graph` `--health`/`--full-type-scan` 模式与单测|
|T4|PRE_MERGE|AC4|V7 V8 V9|升级 `internal/admineval/entity/eval.go` 与 `internal/admineval/usecase/service.go`（`kb_recall` MRR、`assistant_e2e` `ForbiddenKeywords`、`preference_extract` 空集 Precision 修复、6 维 `overallPrecision`、可选 `MinPrecision`/`ExpectedRemoveGenres` 与 `NaN`/`Inf` 拦截）并补齐单测|
|T5|PRE_MERGE|AC4|V10|升级 `cmd/eval-live/main.go`（抽离可测 `runCLI`、`--suite` 套件隔离、`--trials=1..5` 与 `pass@1`/`pass@k`/`pass^k`、`--label<=96` 校验、`signal.NotifyContext` 取消、PG `pg_try_advisory_lock` 跨进程单活互斥与失败部分报告输出）并补齐单测|
|T6|PRE_MERGE|AC5|V11|新增 `internal/admineval/golden/capability_cases.go`（12 道 `cap-*` 能力题，不动 32 道 `DefaultCases()`）及 `capability_cases_test.go` 契约测试，编写 `docs/reference/evaluation-standard.md` 固化全链路、分节点指标、候选构建法、框架对比与 70+32 题审计结论|
|T7|PRE_MERGE|AC1 AC2 AC3 AC4 AC5|V1 V2 V3 V4 V5 V6 V7 V8 V9 V10 V11|执行 `make pr-check BASE_REF=origin/master` 与受影响包 `go test -race -count=1`，核对零 `[no tests to run]`、`make spec-drift`、`make spec-check`，更新 `report.md` 并将规格置为 `READY` 后提 PR（不启用自动合并）|
|T8|ROLLOUT|AC2 AC3 AC5|V12|仅在用户明确批准合并 PR 与线上操作后执行：合并部署、ECS 物理 `pg_basebackup -X stream` 备份并校验、`--health` 基线、预览并 `--apply --expect-plan` 归并 30 组镜像、复测 `--health` 与 `eval-live --seed --run-live --suite=all --enable-judge` 留存线上证据|

## 顺序、依赖与后续触发条件

- `PRE_MERGE` 顺序：`T1` 与 `T2` → `T3`（依赖 `T2` 的镜像规划分类）→ `T4` → `T5` 与 `T6`（依赖 `T4` 的新预期字段与指标）→ `T7`（全量门禁验证并提 PR）。
- `ROLLOUT` 触发条件：`T8` 仅在 `T7` 全部通过且获得用户**明确合并与线上操作授权**后方可执行。
- 未确认的 `I8`（Compose JSON 模式）、`I9`（6 组 Apex 覆盖清单写入）、`I10`（Promptfoo 外壳）均不列为本次任务；若用户在审稿阶段明确同意其中任一项，须先修订规格并重审受影响评审后才可加入任务。
