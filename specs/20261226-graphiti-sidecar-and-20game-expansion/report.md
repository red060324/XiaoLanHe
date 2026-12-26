# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|4|同步上线已验证的 Sidecar 修正：`deploy/graphiti/{app,adapters,engine}.py`（显式 `_NoopCrossEncoder`、持久 `httpx.AsyncClient`、`<=36` 单批精排上限、分数门控跨文档均衡配额）与 `deploy/graphiti/tests/test_graphiti_sidecar.py`（6/6 单测）|
|E2|T2|DONE|5|扩展 `internal/knowledge/wiki/sources.go` 至 20 款平台游戏 64 篇（原 8 款 24 篇 + 悟空/赛博朋克补缺 4 篇 + 新增 12 款 36 篇），增强 `internal/knowledge/repository/postgres/store.go` 按文档窗口分散排序，同步更新 `builder_test.go`、`cmd/ingest-knowledge-wiki/main_test.go` 与 `store_test.go`|
|E3|T3|TODO|0|待 PR 合入部署后在杭州 2G ECS 导出并增量入库新增 40 篇语料、检查 20 游戏分图/内存并复测 `kb_recall`|
|E4|V1|PASS|6|`make graphiti-static`：`Ran 6 tests in 0.004s OK`（0 skipped），覆盖显式 `cross_encoder`、单批 `<=36`、多主题跨文档分散与低分无关文档拦截反例|
|E5|V2|PASS|4|`go test -race -v -count=1 ./internal/knowledge/wiki ./cmd/ingest-knowledge-wiki ./internal/knowledge/repository/postgres` 全过（零竞态），验证 20 游戏 64 篇无重复、`elden-ring + cyberpunk-2077` 筛选 8 篇与 PG `PARTITION BY document_id` 多文档窗口 SQL|
|E6|V3|PASS|198|`make spec-check`（`Status: READY`, `"warnings": []`）与 `make pr-check BASE_REF=origin/master` 退出码 0（`workflow-test` 32/32、`graphiti-static` 6/6、Go 全仓测试、前端 `vitest` 17 文件 160/160）|
|E7|V4|TODO|0|归属 `ROLLOUT`：待合并部署后在杭州 2G ECS 执行 40 篇语料导出/入库与 18 题 `kb_recall` 复测|

## 变更与验证

- **Sidecar 修正同步（`T1`）**：`deploy/graphiti/{app,adapters,engine}.py` 与 6 项离线单测全过（`make graphiti-static` 0 skipped）。
- **20 款游戏扩展与 PG 分散（`T2`）**：`DefaultPageSpecs()` 扩充至 20 款平台目录游戏共 64 篇（且已从杭州 ECS 实测 14 个目标 Wiki API 14/14 返回 HTTP 200），`buildExactSearchSQL` 新增按文档窗口分散排序并保留 `d.game_code` 隔离。
- **全仓门禁**：`make pr-check BASE_REF=origin/master` 与 `make spec-check` 均零错误零警告通过。

## 发布与风险

- **基线提交**：`e0a9fdcf880a9083519af3fb39895fb2ed0a9595`
- **内存监控**：扩容至 20 款游戏预计 `falkordb` 内存升至 ~150–175 MiB（限额 `200m`），若入库期间观察到 `used_memory_rss` 逼近 180 MiB 立即暂停余下批次并反馈调整限额，不触发 OOM。
- **回退方案**：新增文档均为增量导入，原有 8 款游戏图谱与 PG `lightrag` 回退库完全不受影响。
