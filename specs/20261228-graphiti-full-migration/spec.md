# Graphiti + FalkorDB 全架构迁移与 LightRAG 彻底下线

- Format: 2
- Status: COMPLETE
- Mode: FULL
- Risk: high
- Branch: feat/graphiti-full-migration
- Base: 14cfe917cb64e8cd51ffa9e07f88479e255e248d
- Owner: XiaoLanHe Engineering

## 背景与限制

详见 [research.md](research.md) 与 [ECS 基线快照](evidence/ecs-live-baseline.md)。线上 26 款游戏（74 篇文档、461 章节）已稳定运行在 Graphiti 1.0 + FalkorDB，但代码默认引擎、2G ECS Compose 编排、CI/CD 发布流水线、前端图谱交互与可观测性、以及 LightRAG / Milvus / Apache AGE 旧基建仍停留在半迁移态。用户已明确先暂停 26 → 45 款扩容（`U2`），先完成阶段 1（Graphiti 扶正、补齐 CI 侧车部署与前端图谱链路）与阶段 2（彻底下线清理 LightRAG 引擎、旧基建与 AGE），阶段 3 内部符号重命名后续单做（`U3`），并以现有 26 款验证 + PG/FalkorDB 最新热备作为下线放行基线、不额外花费百炼费用重跑全量 44 题（`U4`）。

### 明确不做（Non-Goals）
- 不执行 26 → 45 款知识库扩容或新增语料摄取（`U2`）。
- 不重命名阶段 3 跨模块内部符号与既有标志（`internal/assistant/repository/lightrag/`、`Source: "lightrag"`、`internal/knowledge/wiki/builder.go` `LightRAGAdminAPI`、`cmd/ingest-steam` `--wait-lightrag`/`--lightrag-wait-timeout`、`adminobs` JSON key `lightrag`、Prometheus `xiaolanhe_lightrag_*`、Trace 属性 `lightrag.*`、评测集及 `docs/reference/lightrag-eval-baseline.md`）（`U3`）。
- 不运行产生额外百炼费用的全量 44 题 `eval-live` 或全量重抽图谱（`U4`）。
- 不改动同机共驻服务（`kirastream-*`、`redverse-gateway`）或升配/拆服。
- 不在前端图谱页新增图谱写操作或无关 UI 大改版。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U2 U3|将 Graphiti + FalkorDB 扶正为唯一默认知识引擎，移除配置、工厂、CLI（ingest-knowledge-wiki、ingest-steam）与 2G ECS Compose 中的 LightRAG 默认与切换分支，显式传入 XLH_KNOWLEDGE_PROVIDER=lightrag 时 fail-fast 报迁移提示|-|保留双引擎默认值会持续产生误选与配置漂移|-|
|I2|USER|U2 U3|补齐 Graphiti 侧车 CI/CD 自动部署链路：check-deploy-needed.sh 精确监听 deploy/graphiti 运行时文件（排除 tests），deploy-ecs.yml 自动同步侧车、基于运行容器镜像标签 xlh.graphiti.source_sha256 按需构建并先于 xiaolanhe 校验 /health|-|继续手工 SSH 同步 engine.py 无法闭环且易漂移|-|
|I3|USER|U2 U3|补齐前端图谱与管理端链路：图谱页接入分页全量游戏选择器（gameCode 同步传给搜索建议与快照）、includeHistorical 历史关系开关与 Graphiti 7 类实体配色图例，并更新知识管理、图谱、观测与评测页中面向用户的 LightRAG 文案|-|保留旧图谱页将无法按 26 款分图浏览且文案与实际引擎矛盾|-|
|I4|USER|U3 U4|彻底下线清理 LightRAG 引擎、旧导入/别名合并 CLI、Milvus/Fence 脚本与测试、自定义 AGE PG 镜像（切用 pgvector/pgvector:pg17 并移除 shared_preload_libraries=age）及文档/env 模板；在完成 26 款最新 PG+FalkorDB 热备与 ecs-2g.env 两阶段键迁移后，清理 ECS 上 lightrag 库、停用容器、旧镜像与旧卷，保持 26 款 74 篇 461 章数据完整|-|保留死代码、AGE 扩展与 74 MB 过期旧库将持续增加维护和构建负担|-|
|I5|REQUIRED|I1 R17|在 Graphiti Go 客户端接入既有 internal/platform/metrics 指标上报（新增 TruthStore.CountDocumentsByStatus，在 Health 同步更新 SetLightRAGHealth 与 SetLightRAGBackend，记录请求/检索耗时并将图谱操作纳入低基数允许表）|删除 LightRAG 后 /admin/observability 与 Grafana 知识引擎健康/检索/文档数指标永久归零失明|隐藏观测页卡片（会丧失线上故障与 P95 延迟观测能力）|-|
|I6|REQUIRED|I3 R14|在 Go entity.GraphEdge、graphiti client 与 HTTP presenter 透传可选 validAt/invalidAt（omitempty），供前端在 includeHistorical=true 时区分当前有效边与历史失效边|开启历史关系开关后历史失效边与当前事实混排无法分辨，开关形同虚设|仅传 includeHistorical=true 而不展示边状态（前端无法判别哪条关系已失效）|-|
|I7|REQUIRED|I1 I4 R4 R22|在 2G ECS Compose 扶正 falkordb 时将其 mem_limit 由 200m 提升至 320m（整栈 6 容器限额 1540m，较旧 7 容器编排 1932m 低 392m，较当前运行态 6 容器 1420m 上调 +120m，严格仅服务现有 26 款稳态）|现有 26 款 FalkorDB used_memory 已达 162.09M，200m 限额已导致约 72 MiB 换出至 swap 且 RDB/AOF 后台落盘 CoW 余量不足，扶正后存在延迟抖动与 OOM 风险|维持 200m 限额（释放 512m LightRAG 后仍人为压迫唯一生产图库持续换页）|-|
|I8|REQUIRED|I1 I2 I4 R2 R7 R10 R11 R18 R19 R20 R21 R24|同步更新受清理影响的构建、配置校验与检查项：根 Dockerfile 移除 normalize-knowledge-graph、deploy/graphiti/config.py 补齐 LLM 非空 fail-fast、config.go 迁移 L660/L756 校验与单测、docker-compose.middleware.yml 切用 pgvector/pgvector:pg17、更新 deploy/*_test.go、Makefile、.hooks/check-architecture.sh、scripts/smoke-product.sh 与文档链接|make docker-build、make pr-check、本地 middleware pgvector 迁移与 .hooks/check-doc-links.sh 将直接失败|跳过或关闭受影响测试与文档链接检查（违背仓库零跳过质量门禁）|-|
|I9|EXISTING|U3 U4 R8 R9 R22 R23|保持阶段 3 跨模块内部符号与既有标志不变（assistant/repository/lightrag、Source="lightrag"、wiki.LightRAGAdminAPI、cmd/ingest-steam --wait-lightrag/--lightrag-wait-timeout、adminobs DTO/Prometheus/Trace 名称、评测集与 make eval、lightrag-eval-baseline.md），保持线上 26 款数据与同机共驻服务不受影响，不触发付费 44 题评测|-|-|-|
|I10|PROPOSAL|U2 R22|26 至 45 款知识库增量扩容与阶段 3 内部符号全面重命名|本轮不做（已推迟）|后续单独建规格推进|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I8|Graphiti 成为配置、工厂、Wiki/Steam 导入 CLI 与侧车的唯一默认知识引擎，显式指定 lightrag 或未知值时 fail-fast 报迁移提示；prod 下无参默认 https://127.0.0.1:9622（AllowInsecure=false）且校验 Graphiti Timeout/QueryTimeout 不超过 OverallTimeout，侧车移除 XLH_LIGHTRAG_* 回退并对 GRAPHITI_LLM_BASE_URL/API_KEY 非空 fail-fast|
|AC2|I2 I8|check-deploy-needed.sh 精确仅在 deploy/graphiti 运行时文件变化时触发发布（纯 tests/README/._* 变更返回 false）；deploy-ecs.yml 原子暂存并校验 Compose 与 8 个运行时文件、以固定文件序 SHA-256 比对运行容器标签 xlh.graphiti.source_sha256、构建前标记 xlh-graphiti:rollback、先于 xiaolanhe 验证 9622/health（失败自动回滚 graphiti 且绝不重启 xiaolanhe），再滚动主应用并验证 /healthz 与 /readyz|
|AC3|I3 I6|前端图谱页（含 /admin/graph?game=<slug> 详情深链入口）支持分页全量游戏选择器（突破 20 款截断，同步向标签建议与图谱快照传 gameCode）、includeHistorical 历史关系开关（经 Go 与 HTTP 可选透传 validAt/invalidAt 清晰区分同节点对的当前有效边与历史失效边）、Graphiti 7+1 类实体配色图例、竞态安全与失败重试及窄屏自适应布局，且知识管理/图谱/观测/评测页可见文案去除过时 LightRAG 字样|
|AC4|I5|Graphiti Go 客户端经可选 Metrics 注入接入既有 internal/platform/metrics，Health 同步更新 SetLightRAGHealth 与 SetLightRAGBackend（含 healthy->unhealthy 切换），Search 降级 PG 时按实际侧车错误分类计入请求错误与查询指标（不伪报 ok），保留错误类型包装，TruthStore.CountDocumentsByStatus 聚合全量状态计数并经真实 PG 17 执行验证|
|AC5|I4 I7 I8|代码库彻底移除 LightRAG 引擎、旧导入/别名合并 CLI、Milvus/Fence 脚本与测试、自定义 AGE PG 镜像与过时文档链接，Compose 扶正 6 容器（1540m、falkordb 320m、graphiti 固定 image: xlh-graphiti:local 且 6 个 XLH_GRAPHITI_* 必填、pgvector/pgvector:pg17 无 age、xiaolanhe depends_on graphiti），middleware.yml 切用 pgvector/pgvector:pg17，通过全仓检查、镜像构建与真实 PG 17+AGE 切库演练|
|AC6|I9|阶段 3 延后的跨模块内部符号与契约（assistant/repository/lightrag、Source="lightrag"、wiki.LightRAGAdminAPI、cmd/ingest-steam --wait-lightrag/--lightrag-wait-timeout、adminobs JSON/Prometheus/Trace 名称、评测集与 lightrag-eval-baseline.md）完全兼容，make eval 78/78 与助手/观测/评测/CLI 回归全绿且不引入 45 款扩容或付费 44 题调用|
|AC7|I4 I7 I9|ECS 完成经 pg_restore -l 与 BGSAVE/tar -tf 校验的 26 款最新热备、Compose/env 备份与 ecs-2g.env 两阶段键迁移，经 CI 自动发布 graphiti 与 xiaolanhe，维护窗口安全删除 lightrag 库、零拉取切 postgres 至本机已缓存 pgvector/pgvector:pg17、调 falkordb 至 320m 并清理停用 LightRAG 容器/旧镜像/旧卷/残留文件，按零百炼费用口径核验 26 款 74 篇 461 章摘要、只读图谱、观测指标与邻居服务零退化|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|测试零 XLH_LIGHTRAG_* 环境、仅传旧 XLH_LIGHTRAG_LLM_* 环境与 prod 默认环境|分别测试 config.Load 零旧变量、留空/graphiti/lightrag/未知 provider、prod 缺省 HTTPS 与明文 http 反例、Graphiti Timeout/QueryTimeout 超 OverallTimeout、双 CLI 构造分支，以及侧车空 LLM URL/Key 与仅旧变量回退反例|留空与 graphiti 及 prod 默认 https://127.0.0.1:9622 正常初始化；lightrag/未知值/prod 明文 http/任一超时越界/空 LLM URL 或 Key/仅旧变量回退均 fail-fast 返回明确错误|
|S2|AC2|仓库修改 deploy/graphiti 运行时文件、纯 tests/README/._* 文件或故障侧车|运行 check-deploy-needed.sh 路径矩阵与 deploy-ecs.yml URL 感知离线演练（含标签一致健康跳过、标签一致但容器停用恢复、标签变更构建并先验 9622/health 再滚 xiaolanhe 验 healthz+readyz、9622/health 失败或标签错配自动回滚 xlh-graphiti:local 且阻断 xiaolanhe、坏 Compose 不改现网文件）|运行时 3 类文件返回 true、非运行时返回 false；全部 5 种发布分支与自动回滚精确符合契约，绝不波及健康主应用与有状态服务|
|S3|AC3|目录含超过 20 款游戏（两页分页），含 /admin/graph?game=<slug> 深链，图谱返回同节点对的当前有效边与历史失效边（validAt/invalidAt）及 Graphiti 7+1 类大写实体|测试详情深链预选游戏与非法 slug 降级、选择第 21+ 款游戏联动搜索建议与快照、点击「全局视图」重置游戏与中心、同对双边开启 includeHistorical 保留有效边并展示历史失效边标记与时间、空游戏不出现字面量「*」、请求失败保留条件且可重试、窄屏防溢出，及知识管理/图谱/观测/评测页文案|深链正确定图、全量游戏可选、同节点对有效边不丢且历史失效边清晰标识、空态与重试闭环、7+1 类图例完整、所有目标页零 LightRAG 过时文案|
|S4|AC4|Graphiti 客户端通过 Config.Metrics 注入独立 Registry，连接 stub 侧车与 stub/真实 PG 17 TruthStore（>20 条多状态文档）|依次调用 Health（正常与失败切换、CountDocumentsByStatus 报错韧性）、Search（成功与降级 PG）、Create/Track/List/Delete、GraphLabelsScoped/GraphScoped，并经 adminobsruntime.NewMetricsAdapter 与真实 PG 17 验证 CountDocumentsByStatus|正常时 Healthy=true 与 xiaolanhe_lightrag_service_healthy=1、失败切换时两者均回落 0；Search 降级 PG 真实计入错误计数而非 ok；Documents 状态计数覆盖 >20 条全表；graph_labels/graph_snapshot 不落入 unknown 且无敏感词泄漏|
|S5|AC5|已完成全部 LightRAG/Milvus/Fence/AGE 删除与 Compose/Dockerfile/middleware.yml/Makefile/smoke-product.sh/文档更新，另备由基线提交构建的隔离 PG 17+AGE 容器（含真实 AGE 图与 001–007 迁移及 vector 数据）|运行 make pr-check、make ci、make docker-build、make middleware-config、逐一缺失 6 个 XLH_GRAPHITI_* 必填键的 compose config 反例、architecture 负例与 smoke-product.sh 语法检查，并在隔离 PG 容器执行 DROP DATABASE lightrag WITH (FORCE) 后切 pgvector/pgvector:pg17 重启并跑真库单测|全仓检查/单测/构建/文档链接全绿，6 个缺键反例与 architecture 负例均非零拒绝；隔离 PG 切换后 0 报错、shared_preload_libraries 为空、vector 与业务数据完好且真库 CountDocumentsByStatus 0 跳过通过|
|S6|AC6|LightRAG Go 适配器与旧 CLI 已删除|运行 make eval、assistant/admineval/adminobs/wiki/ingest-steam 回归测试，核对阶段 3 保留符号、--wait-lightrag 标志解析、LightRAGAdminAPI 编译兼容与 lightrag-eval-baseline.md 未改动|make eval 78/78 全绿；阶段 3 全部保留契约、CLI 标志与历史基线文档完好无破坏|
|S7|AC7|ECS 26 款运行正常且 0 条在途入库，已获人工合并与发布授权|完成经 pg_restore -l 与 BGSAVE/tar -tf 校验的 26 款最新热备（保留 t5-pre-20261228）、备份 ecs-2g.env 与 Compose 并第一阶段增量追加 XLH_GRAPHITI_*，合并 PR 触发 CI deploy-ecs|备份均可读且 SHA-256 归档；GitHub Actions deploy-ecs 绿灯通过，graphiti 标签匹配且先于 xiaolanhe 通过 9622/health，主应用通过 /healthz 与 /readyz，零百炼调用|
|S8|AC7|S7 通过且热备可读性已确认，已进入维护窗口|检查全库 pg_extension/pg_db_role_setting/postgresql.auto.conf 无 age 残留 -> DROP DATABASE IF EXISTS lightrag WITH (FORCE) -> 零拉取切 postgres 至本机 17.12 pgvector/pgvector:pg17 -> 重建 falkordb（320m）-> 清理停用容器/旧镜像/旧卷/._graphiti/deploy/lightrag 与 ecs-2g.env 旧键 -> 零百炼费用只读验收|lightrag 库与旧资产均移除，postgres shared_preload_libraries 为空，26 款 74 篇 461 章 md5 摘要不变，falkordb 限额 320m 无新增重启，观测概览 healthy=true / totalRequests>0 / processed=74（queriesTotal=0，禁调搜索/对话），邻居服务 RestartCount 不变|
