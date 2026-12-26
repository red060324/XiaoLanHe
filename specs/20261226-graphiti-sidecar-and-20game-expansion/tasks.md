# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|整理并核验 `deploy/graphiti/{app,adapters,engine}.py` 线上修复与 `deploy/graphiti/tests/test_graphiti_sidecar.py` 6 项零跳过离线单测|
|T2|PRE_MERGE|AC1 AC2|V2 V3|扩展 `internal/knowledge/wiki/sources.go` 至 20 款游戏 64 篇（补齐悟空第四回/赛博朋克槽位 4 篇 + 新增 12 款热门游戏 36 篇），在 `internal/knowledge/repository/postgres/store.go` 增加按文档窗口分散排序，同步更新对应单测并运行全仓 `make pr-check`|
|T3|ROLLOUT|AC3|V4|合并 PR 并同步 ECS，导出并中文标准化新增 40 篇语料包，增量导入 Graphiti+FalkorDB，复测 18 题 `kb_recall`、20 游戏物理分图与 2G ECS 内存水位|
