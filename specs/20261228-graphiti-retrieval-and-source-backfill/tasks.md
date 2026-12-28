# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1 AC2 AC3|V1 V2 V3|修改 `deploy/graphiti/engine.py`：实现 `_select_pg_candidates` 替换 `_round_robin_by_source`、抽出 `_select_prioritized_graphs` 覆盖主分支与 `not chunks` 早退分支并取消第 159 行纯按分覆盖重排、在关系候选补齐 `episode_uuids`（兼容保留 `episode_uuid`），并补齐 `deploy/graphiti/tests/test_graphiti_sidecar.py` 离线单测与反例。|
|T2|PRE_MERGE|AC2 AC3|V4|修改 `internal/knowledge/repository/graphiti/client.go`：解析 `episode_uuids` 与 `episode_uuid`，单次批量去重调用 `ResolveEpisodeSources`（遇 `ctx` 取消/超时向上传播、非取消报错降级不伪造），按序选用首个命中 PG 且 `SourceKey` 非空的登记来源回填 `SourceKey`/`ReferenceID`/`patch_version`，并补齐 `client_test.go`（含跨层 `Service.Search` `limit=3/4/5`、助手 `SearchAdapter.SearchEvidence`、双已登记有序反例与 `-race` 竞态验证）。|
|T3|PRE_MERGE|AC4|V5|核验变更范围与架构边界（`make spec-diff` 与 `git status --short` 确认未改动 `service.go`、Compose `200m` 与 LightRAG 资产），运行直接相关离线测试套件与全仓 `make pr-check BASE_REF=origin/master`，记录实测与既有 opt-in 跳过项，准备 PR。|
|T4|ROLLOUT|AC5|V6 V7|合入前记录旧 `xiaolanhe` ACR `RepoDigest` 并为当前 `graphiti` 镜像打本地备份标签；PR 获批合入触发 `xiaolanhe` 自动部署后，核验缓存一致并显式同步重建 ECS `graphiti` 侧车；在杭州 2G ECS 用百炼生产模型执行全部 20 款既有游戏回归准入（19 款全过双通道、`vampire-survivors` 观察、《矿井》多引用非首项回填实证与 18 题 `kb_recall` 18/18 及 `golden-kb-09` 观察）。|
|T5|ROLLOUT|AC5|V8|仅在 `T4` 全部必过项通过且用户单独明确确认 `160 MiB` 停批监测口径（cgroup v1 + `used_memory`）与首篇试点选型后执行：无在途写入窗口盘空间核查、持久化健康检查与不停服留底备份（`appendonlydir/` 为权威源、禁手工 `BGSAVE`），再单篇试点并逐批扩容至 45 款，严格区分 `160 MiB` 健康容量停批与故障/质量阻断并落实受控删除与回退保护。|

## 执行顺序与依赖

1. **规格审批闸门**：完成本规格三方独立评审并取得用户明确批准（写入 `- Approval:`）前，不修改任何生产代码。
2. **合入前实施顺序**：`T1`（侧车）与 `T2`（Go 仓储适配层）完成后执行 `T3` 全仓门禁并创建 PR。因 PR 命中 `^internal/`，用户批准合并即同时授权 `xiaolanhe` 经 `deploy-ecs.yml` 自动部署。
3. **两步上线门控**：PR 合入后先执行 `T4`（同步重建 `graphiti` 侧车 + 20 款全量百炼回归准入），无需被 `I7` 扩容参数卡住；仅当 `T4` 全部必过项通过**且**用户单独明确确认 `160 MiB` 停批监测口径（选项 A/B）与首篇选型后，方可启动 `T5` 留底备份与单篇试点扩容。
