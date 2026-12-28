# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|已修改 `deploy/graphiti/engine.py`（实现 `_select_pg_candidates` 替换 `_round_robin_by_source`、抽出 `_is_grounded_graph` 与 `_select_prioritized_graphs` 覆盖图文主分支及 `not chunks` 纯图早退分支并取消原第 159 行纯按分覆盖重排、在关系候选补齐 `episode_uuids` 同时保留 `episode_uuid`），并在 `deploy/graphiti/tests/test_graphiti_sidecar.py` 补齐 V1/V2/V3 反例单测|
|E2|T2|DONE|2|已修改 `internal/knowledge/repository/graphiti/client.go`（新增 `EpisodeUUIDs` 字段与 `candidateEpisodeUUIDs` 去重有序解析、单次批量调用 `ResolveEpisodeSources`、遇 `ctx` 取消/超时向上传播不吞错、非取消报错降级不伪造、校验非空 `SourceKey` 并同步更新 `ReferenceID`/`patch_version`），并在 `internal/knowledge/repository/graphiti/client_test.go` 补齐 `TestV4MultiUUIDSourceBackfillCrossLayerFilterAndCancellation`|
|E3|T3|DONE|4|已通过 `make spec-diff` 与 `git status --short` 确认仅修改 4 个代码/测试文件与本规格目录，未改动 `service.go`、Compose `200m` 与 LightRAG；完成直接相关离线套件与全仓 `make pr-check BASE_REF=origin/master` 门禁并准备 PR|
|E4|T4|TODO|0|归属 `ROLLOUT`：待 PR 通过远端 CI 并获用户批准合入后，记录旧 `xiaolanhe` ACR `RepoDigest` 与备份 `graphiti` 镜像标签、核验自动部署并显式同步重建 ECS `graphiti` 侧车、执行全部 20 款百炼生产回归准入|
|E5|T5|TODO|0|归属 `ROLLOUT`：待 `T4` 全部必过项通过且用户按 A2 单独明确确认 `160 MiB` 停批口径与首篇选型后，执行不停服留底备份与单篇试点逐批扩容|
|E6|V1|PASS|3|`make graphiti-static` 中 `test_v1_pg_candidate_selection_order_floor_and_rrf` 全部 3 组断言通过：PG 20 章第 11 位保持原序进精排并排第 1（单批 `<= 36`）、非预分散 20 章 `doc-b`/`doc-c` 获保底且位于尾部保序、RRF 回退保原输入下标顺序（`A2` 先于 `B1`/`C1`）|
|E7|V2|PASS|5|`make graphiti-static` 中 `test_v2_grounded_graph_priority_empty_chunks_fallbacks_and_rrf` 全部 5 组断言通过：`limit=5` 及 `limit=6/8/10` 恰好 1 条合格带来源关系加高分实体混排断言 `items[1]` 为关系且 `items[5]` 为实体、`chunks=[]` 纯图早退分支（`limit=3/5/6`）带来源关系前置、低分噪声/纯实体/空引用三类反例均回落最高分实体、RRF 降级（`"ent:" < "rel:"`）仍断言 `items[1]` 为带来源关系|
|E8|V3|PASS|9|`make graphiti-static` 全部 9 项离线单测通过（`Ran 9 tests in 0.005s OK`，0 失败 0 跳过），含 `test_v3_relationship_episode_uuids_and_backward_compat`（多引用与空引用兼容字段）及全部 6 项既有侧车单测|
|E9|V4|PASS|94|`go test -race -v -count=1 ./internal/knowledge/...` 全部 12 个有测试包共 94 项顶层测试通过、0 失败 0 跳过、`-race` 零竞态（`internal/knowledge/presenter` 无测试文件未计入）；`TestV4MultiUUIDSourceBackfillCrossLayerFilterAndCancellation` 实测单次批量去重（排除已有 `SourceKey` 项）、双已登记有序确定选 `ep-reg-1`、旧单字段兼容、全未登记与非取消 DB 报错不伪造、`Service.Search` `limit=3/4/5` 新旧序对照、助手 `SearchAdapter.SearchEvidence` 有值与空 `gameCode` 端到端标注，以及侧车与 `ResolveEpisodeSources` 两处取消均返回 `context.Canceled`|
|E10|V5|PASS|291|`make pr-check BASE_REF=origin/master` 退出码 0（`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test` 32/32、`graphiti-static` 9/9、Go 78 个有测试包通过、前端 `vitest` 17 文件 160/160，0 跳过），另跑非 DB `admineval` + 助手适配层竞态 `12/12`（`admineval/presenter` 无测试文件未计入）与 `make eval` 离线助手评测 `78/78`（fixture 8 + replay 70）；全仓既有 18 项外部中间件 opt-in `t.Skip` 已在下文逐项披露|
|E11|V6|TODO|0|归属 `ROLLOUT`：待 PR 合入部署 `xiaolanhe` 并显式同步重建 ECS `graphiti` 侧车后执行线上只读版本、健康与基线核验|
|E12|V7|TODO|0|归属 `ROLLOUT`：待侧车生效后在 ECS 用百炼生产模型执行全部 20 款回归准入、《矿井》多引用非首项回填实证与 18 题 `kb_recall`|
|E13|V8|TODO|0|归属 `ROLLOUT`：待 `T4` 全过且用户单独确认 `160 MiB` 监测口径与首篇选型后执行留底备份、单篇试点与逐批扩容验收|

## 变更与验证

### 范围与差异追溯

|项目|值|
|---|---|
|权威规格|`specs/20261228-graphiti-retrieval-and-source-backfill/`（`Format: 2`、`Mode: FULL`、`Risk: high`、`Status: READY`）|
|分支与基线|`fix/graphiti-retrieval-and-source-backfill`，基线 `1f6f8232b0151920f45f4364cdf566b092b65c8e`（`origin/master`）|
|生产代码与单测变更|`deploy/graphiti/engine.py`（AC1/AC2/AC3）、`deploy/graphiti/tests/test_graphiti_sidecar.py`（V1–V3）、`internal/knowledge/repository/graphiti/client.go`（AC3）、`internal/knowledge/repository/graphiti/client_test.go`（V4）|
|未修改边界确认|`internal/knowledge/usecase/service.go`、`deploy/docker-compose.ecs-2g.yml`、LightRAG 适配器/配置与 `migrations/postgres/` 均零变更|

### 实测命令与结果

|命令|执行结果|范围与限制|
|---|---|---|
|`make graphiti-static`|`Ran 9 tests in 0.005s OK`（9 PASS / 0 FAIL / 0 SKIP）|覆盖 V1、V2、V3 与全部 6 项既有侧车单测|
|`go test -race -v -count=1 ./internal/knowledge/...`|12 个有测试包 94 PASS / 0 FAIL / 0 SKIP（`presenter` 无测试文件）|覆盖 V4 与全部知识模块离线及竞态单测|
|`go test -race -v -count=1 ./internal/admineval/usecase ./internal/admineval/golden ./internal/admineval/entity ./internal/admineval/entry ./internal/admineval/presenter ./internal/assistant/repository/lightrag`|5 个有测试包 12 PASS / 0 FAIL / 0 SKIP（`admineval/presenter` 无测试文件）|覆盖非 DB `admineval` 与助手 `SearchAdapter` 竞态单测|
|`make eval`|`passed: true`（fixture 8/8 + replay 70/70）|确定性离线助手评测，不替代线上百炼模型实测|
|`make pr-check BASE_REF=origin/master`|EXIT 0（`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test` 32/32、`graphiti-static` 9/9、Go 78 个有测试包、前端 `vitest` 17 文件 160/160）|25 个 Go 包无测试文件；全仓 Go 测试中 18 项外部中间件 opt-in 集成测试因未配置连接环境变量跳过，见下方清单|

### 全仓既有外部中间件 opt-in 跳过项披露（18 项，不冒充已测）

经 `go test -v -count=1 ./...` 审计，全仓跳过的 18 项均为未配置实时 PostgreSQL / Redis / RocketMQ 环境变量时的既有 opt-in 集成用例，与本变更无直接代码路径交集：
- PostgreSQL 集成（8 项）：`TestIngestCommunityIntegration`、`TestPostgresMigrationIntegration`、`TestAdminEvalMigrationAndStoreIntegration`、`TestAdminEvalBadcaseAndPromoteIntegration`、`TestAdminOpsPostgresBeijingMetricsAndCoverageIntegration`、`TestAdminOpsPostgresSingleConnTimeoutAndIndexPlanIntegration`、`TestCommunityUpgrade`、`TestEnsureDemoUserIntegration`
- Redis 闪购集成（9 项）：`TestRedisAdmissionLifecycleIntegration`、`TestRedisTechnicalRollbackFencesOldReleaseAfterRetryIntegration`、`TestRedisStageCanReplaceUnusedDisabledDraftState`、`TestRedisAdmissionHighContentionIntegration`、`TestRedisAdmissionWindowAndCloseIntegration`、`TestRedisAdmissionFailsClosedAndReloadsScriptIntegration`、`TestRedisAdmissionExactEndIntegration`、`TestRedisPendingRecoveryLeaseAndCompletionIntegration`、`TestRedisPendingCompletionAcceptsExactReleasedMarkerIntegration`
- RocketMQ 事务集成（1 项）：`TestRocketMQTransactionCommitAndRollbackIntegration`

## Readiness Checklist

### Artifacts

|Artifact|Required|Status|Evidence|
|---|---:|---|---|
|`spec.md`|yes|READY|Format 2、AC1–AC5、S1–S10 通过 `make spec-check`|
|`plan.md`|yes|APPROVED|覆盖架构边界、AC1–AC5 算法与 ECS 两步发布/回退方案|
|`tasks.md`|yes|PRE_MERGE DONE|`T1`–`T3` `DONE`，`T4`–`T5` 待合入后按 `ROLLOUT` 执行|
|`test-plan.md`|yes|PRE_MERGE PASS|`V1`–`V5` `PASS`，`V6`–`V8` 归属 `ROLLOUT`|
|`research.md` / `review.md`|yes|PASS|五阶段独立复核（`research`/`scope`/`product`/`technical`/`test`）均 `PASS` 且已记录 `- Approval:`|
|`report.md`|yes|READY|本文件，完整记录执行数、opt-in 跳过项与残余风险|

### Gates

|Gate|Status|Evidence|
|---|---|---|
|Human spec/design approval|PASS|`review.md` 已记录 `final = 183c845258e9105f68ba01db1e936e196640d5255d6ee399fef508d89e85eecf` 的人工批准|
|All PRE_MERGE tasks complete|PASS|`T1`–`T3` 均 `DONE`，`V1`–`V5` 均 `PASS`|
|Final diff-to-requirement traceability|PASS|`make spec-diff` 零警告，4 个代码/测试文件逐项映射至 AC1–AC4|
|Architecture boundary check|PASS|`.hooks/check-architecture.sh` 通过，侧车 DTO 封装在 `repository/graphiti`|
|Go tests/vet/format & race|PASS|`gofmt`、`go vet`、78 Go 包、`./internal/knowledge/...`（94 项）与非 DB `admineval`+助手（12 项）`-race` 全过|
|Sidecar & frontend tests|PASS|`make graphiti-static` 9/9、`web-test` 17 文件 160/160|
|Sensitive-data/temporary-fixture review|PASS|无密钥、无真实用户正文、无临时测试夹具|
|Migration and rollback|PASS|无 DB 迁移；保留 LightRAG 回退与可执行同版恢复步骤|
|CI & Rollout|PENDING|待推送创建 PR 后核验远端 GitHub Actions；合并与上线须获用户明确批准|

## 发布与风险

- **残余风险（承自 `I7`）**：
  - `slay-the-spire` 生产精排分比、`golden-kb-09` 零图信号精确成因、`vampire-survivors` 生产 `qwen3-rerank` 排序均待 `T4`（`V7`）线上百炼模型实测核验。
  - 线上 20 款基线 `docker stats` 为 `114.4 MiB` 而 `INFO memory used_memory` 已 `148.95 MiB`（存在约 35–42 MiB swap 换出），FalkorDB `signal 11` 根因未明；按用户 A2 确认，`T5` 的 `160 MiB` 监测口径（选项 A/B）与首篇选型留待 `T4` 实测后单独确认。
- **决策**：
  - Ready for review: YES（全部 `PRE_MERGE` 门禁已通过）
  - Ready for merge: 待远端 PR CI 通过及用户明确批准合入（注意：因含 `internal/` 改动，合入 `master` 将自动触发 `deploy-ecs.yml` 部署 `xiaolanhe`）
  - Ready for rollout: 待合入前在 ECS 记录旧 `xiaolanhe` ACR `RepoDigest` 与备份 `graphiti` 镜像标签后，分步执行 `T4`（侧车同步重建 + 20 款全量准入）与 `T5`（用户确认 `I7` 参数后备份与试点扩容）
