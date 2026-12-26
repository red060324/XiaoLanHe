# 验证计划

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|本地 Python 单测|执行 `make graphiti-static`|6/6 PASS、0 skipped，覆盖显式 `cross_encoder`、单批 <=36、多主题跨文档与聚焦低分噪声过滤反例|
|V2|PRE_MERGE|S2|本地 Go 单测|执行 `go test -race -count=1 ./internal/knowledge/wiki ./cmd/ingest-knowledge-wiki ./internal/knowledge/repository/postgres`|`DefaultPageSpecs()` 精准包含 20 款游戏 64 篇且无重复页面、筛选与 PG 按文档窗口 SQL 断言全过、零竞态|
|V3|PRE_MERGE|S1 S2|本地全仓门禁|执行 `make pr-check BASE_REF=origin/master` 与 `make spec-check`|fmt/vet/hooks/architecture/spec-drift/workflow-test/graphiti-static/Go test/web-test 全过且零警告|
|V4|ROLLOUT|S3|杭州 2G ECS|导出并中文标准化新增 40 篇语料，增量入库 Graphiti+FalkorDB，检查 20 游戏物理分图、内存 RSS 与重跑 18 题 `kb_recall`|20 款游戏全部入库 0 失败、FalkorDB <=200m 且零 OOM 零重启、`cap-kb-01` 转 PASS 且 `crossGameLeakCount==0`|
