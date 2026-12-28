# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|收敛 internal/config（含 prod 默认 https://127.0.0.1:9622 与 Graphiti 超时预算校验）、providerfactory、cmd/ingest-knowledge-wiki、cmd/ingest-steam 与 deploy/graphiti/config.py 为 Graphiti 唯一默认引擎，补齐非空与旧变量拒绝 fail-fast 校验及全量单测|
|T2|PRE_MERGE|AC2|V2|在 deploy/graphiti/Dockerfile.ecs COPY 后添加 GRAPHITI_SOURCE_SHA256 标签、在 Compose 固定 image: xlh-graphiti:local，更新 scripts/check-deploy-needed.sh 运行时路径过滤与 .github/workflows/deploy-ecs.yml 原子暂存、固定序 SHA-256 指纹、构建前打 rollback 标签、先 graphiti（45s 校验+失败自动回滚）后 xiaolanhe（/healthz+/readyz）部署逻辑及 URL 感知离线演练测试|
|T3|PRE_MERGE|AC3|V3|在 entity/graphiti client/presenter 透传可选 validAt/invalidAt，前端 api.ts 实现游标去重分页 listAllGames() 与参数透传，更新 AdminTools.tsx 详情深链传 initialGameCode/initialGameName，KnowledgeGraphPage.tsx 与 styles.css 补齐游戏选择器、GraphSearchInput 联动、全局视图双重置、同节点对有效边优先+历史失效边展示与染色保留、无字面量「*」空态、竞态安全/重试与窄屏防溢出，并统一管理/图谱/观测/评测页文案与测试|
|T4|PRE_MERGE|AC4|V4|新增 TruthStore.CountDocumentsByStatus 及 PostgreSQL 大写聚合实现（纳入 postgres-static），扩展 platformmetrics 允许表（graph_labels/graph_snapshot），在 graphiti.Config 暴露可选 Metrics 注入并在 Client 补齐 Health/Backend（含 healthy->unhealthy）、Search 降级错误分类、管理/图谱请求耗时及文档状态上报，完成单测与真库执行验证|
|T5|PRE_MERGE|AC5|V5|删除 LightRAG/Milvus/Fence/AGE/旧 CLI 与过时部署文件，更新 Dockerfile、docker-compose.ecs-2g.yml（6 容器 1540m、falkordb 320m、6 个 XLH_GRAPHITI_* 必填、pgvector/pgvector:pg17 无 age）、docker-compose.middleware.yml、Makefile、.hooks/check-architecture.sh、deploy/*_test.go、scripts/smoke-product.sh 与全部文档链接，完成基线镜像真实 PG 17+AGE 切库演练与全仓检查|
|T6|PRE_MERGE|AC6|V6|核对阶段 3 全部保留符号、DTO/Prometheus 名称、wiki.LightRAGAdminAPI 编译兼容、cmd/ingest-steam 既有等待标志解析与 lightrag-eval-baseline.md 未改动，执行 make eval 与 assistant/admineval/adminobs/wiki/ingest-steam 回归测试|
|T7|ROLLOUT|AC7|V7|获人工批准后确认 PG 无在途入库，完成经 pg_restore -l 与 BGSAVE/tar -tf 校验的 26 款最新热备（保留 t5-pre-20261228）、备份 ecs-2g.env 与 Compose 并第一阶段增量追加 XLH_GRAPHITI_*，合并 PR 并验证 GitHub Actions deploy-ecs 绿灯与 graphiti/xiaolanhe 健康就绪|
|T8|ROLLOUT|AC7|V8|维护窗口核查全库 pg_extension/pg_db_role_setting/postgresql.auto.conf 无 age 残留、执行 DROP DATABASE IF EXISTS lightrag WITH (FORCE)、零拉取切 postgres 至本机 17.12 pgvector/pgvector:pg17、重建 falkordb（320m）、清理停用容器/旧镜像/旧卷/._graphiti/deploy/lightrag 与 ecs-2g.env 旧键，并按零百炼费用口径完成数据摘要、只读图谱、观测指标与邻居服务验收|

## 执行顺序与依赖

1. `T1` -> `T4` -> `T3` -> `T5` -> `T2` -> `T6`（`PRE_MERGE` 均完成且 `make pr-check`、`make ci`、`make docker-build`、隔离 PG 17+AGE 切库演练及真库 `CountDocumentsByStatus` 测试全绿后方可进入 `READY` 并开 PR）。
2. `T7` 依赖全部 `PRE_MERGE` 任务 `DONE` 及人工明确批准合并/发布。
3. `T8` 依赖 `T7` 自动化发布通过且经 `pg_restore -l` / `tar -tf` 验证的 26 款热备归档完成。
4. 后续独立工作（不属本规格交付）：`I10`（26 -> 45 款知识库增量扩容，以及阶段 3 跨模块内部符号 `lightrag` -> `knowledge` 重命名），须另建 Format 2 规格并经评审批准后实施。
