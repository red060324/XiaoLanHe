# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|额，要不考虑一下换架构，我们的lightrag现在遇到的问题没法根治，你调研一下现在开源/大厂实践的这种一般都是怎么做的，用的什么技术栈/组件/引擎|交互讨论（架构评估起轮）|
|U2|但是你有没有想过哦为什么要用lightrag？不就是能解决传统向量rag的问题的吗？我还是想要图谱的话怎么办|交互讨论（保留图谱诉求）|
|U3|我想用Graphiti；你仔细分析一下，确定这个必须4g？？？要不你再查一下呢？|交互讨论（指定评估 Graphiti 与 2G 可行性）|
|U4|试试2|交互讨论（批准杭州 2G ECS 隔离沙箱 POC 实测）|
|U5|A；你梳理一下修改后的架构和技术链路还有功能，分析存在的问题怎么优化，可以调研|交互讨论（选定方案 A：替换 LightRAG 为 Graphiti 1.0 + FalkorDB）|
|U6|1、可以 2、可以 3、先替换 对了我提一点，我们之前做的所有关于lightrag实现的一些测评啊什么的，那些关键数据还有指标啥的都保留下来作为对比啊，尽量全，可以记在一个md文档里或者其他的什么方式留下来，方便后续我们替换之后，对比|交互讨论（确认双通道、切换开关、范围边界及 LightRAG 评测基线归档要求）|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/lightrag-eval-baseline.md|归档 2026-12-23 至 2026-12-25 全部 39 次历史评测、`bilingual-v2` 最终基线（KB 17/18 均延迟 2,625.9 ms / 均 `entityRecall` 97.22% / Judge 4.26；`cap-kb-01` 真实 `FAIL` 且 `cap-kb-01/03/04/06` Judge 偏低 2.67–3.33；E2E 15/16 其中 `golden-e2e-07` 触发 30s `deadline`；Web 4/4、Pref 6/6）、28 篇/127 Chunks/1,601 实体/1,489 关系语料及 ECS 内存基线（LightRAG 峰值 277 MiB）|线上单机快照，评测含非确定性 Judge 打分，作为替换对照基线|
|R2|file|evidence/graphiti-poc-benchmark.md|2G ECS 隔离实测证实：`falkordb-server` 空载 17.25 MiB / 2 图 18.45 MiB，`graphiti-core 1.0.1` 峰值 102.7 MiB；物理分图零串扰；`cap-kb-04` 152 ms（RRF）/ 479 ms（`qwen3-rerank`）；双时态补丁在 `json_schema` + `enable_thinking=False` 下 13.12s 自动标旧边 `invalid_at`；同时暴露 FalkorDB 中文 BM25 0 命中、`json_object` 偶发回吐 Schema、单章 11–18 次 LLM 调用三个真实约束|仅实测 2 款冲突游戏 4 个 Episode，尚未测 28 篇全量导入总耗时与长期 RSS 曲线|
|R3|git|internal/knowledge/usecase/service.go#L17-L30|`knowledge.Service` 已通过 `Provider`（`Health/Search/Create/Track/List/Delete`）和 `GraphProvider`（`GraphLabels/Graph`）解耦外部引擎，可新增 `repository/graphiti` 替换实现而不侵入领域层|代码静态检查，当前唯一实现为 LightRAG|
|R4|git|internal/knowledge/entry/http.go#L45-L60|公开检索、管理文档 CRUD、追踪、URL 抓取与图谱浏览共 8 个 HTTP 端点均只依赖 `knowledge.Service`，保持契约稳定可避免破坏现有前端与客户端|管理图谱若要支持按游戏切图查看，需为 `graph/labels` 与 `graph` 增加可选 `gameCode` 参数（保持向后兼容）|
|R5|git|internal/assistant/repository/lightrag/search.go#L16-L142|Assistant `SearchAdapter` 仅消费 `KnowledgeSearcher` 接口，并按 `chunk/relationship/entity` 配额（`rerankByKindQuota`）与 `patchVerificationTag` 组装证据，可直接复用新引擎输出|L50 将 `legacy.Evidence.Source` 标为 `"lightrag"`、span 为 `assistant.lightrag.search`，过渡期需评估兼容以防破坏离线评测与观测断言|
|R6|git|cmd/xiaolanhe/main.go#L196-L230|主进程组合根构造 `knowledgeService` 并挂载 `/readyz`；可在组合根引入 `XLH_KNOWLEDGE_PROVIDER=lightrag｜graphiti` 双实现切换开关|`cmd/ingest-knowledge-wiki`、`cmd/ingest-steam`、`cmd/eval-live` 同样需复用同一 provider 工厂；`cmd/import-knowledge` 为旧 LightRAG 专用导入工具，属迁移债务|
|R7|git|deploy/docker-compose.ecs-2g.yml#L10-L155|当前 2G ECS 5 容器总限额 1,476 MiB（`postgres 420m + redis 96m + lightrag 512m + searxng 256m + xiaolanhe 192m`）；以 `falkordb 200m + graphiti 256m` 替代 `lightrag 512m` 总预算反降 56 MiB|切换过渡期若同机同时启动 LightRAG 与 Graphiti+FalkorDB 需错峰或短时停 LightRAG 导入，避免 2G 宿主机瞬时超载|
|R8|git|internal/knowledge/entity/knowledge.go#L227-L281|`NormalizeDraft` 结合 `xlh-g-<slug>-<64hex>.txt` 规范化 `GameCode/Title/SourceType/PatchVersion`，可确定性映射 Graphiti `group_id`（`-` 转 `_`，缺省 `global`）与 PG 文档真值表|历史无 `GameCode` 文档落入 `global` 图|
|R9|git|cmd/eval-live/main.go#L795-L830|`cmd/eval-live` 直接构造 `knowledgeService` 跑 18 道 `kb_recall` + 16 道 `assistant_e2e` + 4 道 `web_extract` + 6 道 `preference_extract` 并落库 `eval_run`/`eval_run_item`|切换 provider 后可直接同题对比 `bilingual-v2` 基线|

## 故障现象、反证与替代方案比较

### 1. 现状问题与反证（为何放弃在 LightRAG 上继续打补丁）
- **单图跨游戏碰撞无法根治**：LightRAG 1.5.7 Server 为单进程单 `workspace`，实测带 `LIGHTRAG-WORKSPACE: nonexistent_probe_ws` 请求头仍返回 `xiaolanhe_v1` 数据；8 款游戏混存导致 10/1,601 处跨游戏同名实体合并（如《杀戮尖塔》与《Apex 英雄》共用 `催化剂(Catalyst)`）。上游至 1.5.9rc2 仍无生产可用多工作区管理器。
- **查询延迟高、无提示多跳质量偏弱且无原生双时态**：LightRAG `bilingual-v2` 18 题 KB 召回平均耗时 `2,625.9 ms`（6 道 `cap-kb` 达 `2,791–3,900 ms`，并间接导致 `golden-e2e-07` 触发 30s `deadline`）；`cap-kb-01` 真实 `FAIL`（`entityRecall=50.0%`，Judge `2.67`），`cap-kb-03/04/06` 虽过确定性检查但因无二次精排且几乎全为 `chunk`（17/18 题 `R/E` 为 `0/0`），Judge 相关性/完整性仅 `2.67–3.33`；游戏版本补丁无法自动失效旧机制边，只能删除重建。
- **PG Apache AGE 维护债务**：`lightrag` 库依赖 Apache AGE，导致 `pg_dump`/`pg_restore` 脆弱；迁移完成并清理后可彻底卸掉 AGE 扩展。

### 2. 实测反例与关键约束（Graphiti + FalkorDB 不是银弹）
- **反例 1（中文 BM25 失效与 2 字中文词边界）**：POC 实测 FalkorDB `db.idx.fulltext` 查 `'中毒'` 返回 0 节点 0 边，纯 BM25 查中文整句与 `jieba` 分词均返回 0。**替代方案比较**：① 社区常见做法是入库前对全文插空格，但会污染实体名与展示事实（`"静默 猎手"`）；② 本方案利用现有 PG17 建 `knowledge_document_episodes` 存原始章节，结合 PG 2-gram/词元数组 GIN 索引与 `pg_trgm`/`ILIKE` 混合精确词召回（兼顾“中毒”“骨钉”“劈棍”等 2 字高频中文游戏词与 3+ 字长词，耗时 <5ms），与 FalkorDB 向量/图多跳一起进 `qwen3-rerank` 精排——零文本污染且同时补齐长表格/列表原文细节与 FalkorDB 灾备重建真值源。
- **反例 2（`qwen3.8-flash` 思考模式与 Schema 回吐）**：不关思考单章卡超 5 分钟；`json_object` 模式第 50 次调用偶发把 JSON Schema 原样回吐导致 Pydantic 崩溃。实测 `enable_thinking=False` + 原生 `structured_output_mode="json_schema"` 彻底消除（13.12s，8/8 通过）。
- **反例 3（入库 LLM 放大与批量语义边界）**：单章 `add_episode` 需 11–18 次 LLM 调用（15–33s）。冷启动导入静态攻略使用 Graphiti 1.0 `add_episode_bulk`（或 `ConcurrentIngestionConfig`），增量补丁走单条 `add_episode` 以确保双时态失效判定完整执行；同时保留结构化校验失败重试与 PG 文档/章节级断点续传，避免 28 篇全量重建中断重来。

### 3. 架构方案对比
- **保留现状（LightRAG + 人工消歧补丁）**：短期改动小，但跨游戏每增新游戏都要维护人工映射表、无双时态、查询延迟 2.6s 且背负 Apache AGE。
- **一步硬切删除 LightRAG**：风险过高，若 28 篇全量评测未达标无法快速回退。
- **选定方案（双实现开关平滑替换 + PG 章节双通道）**：新增 `internal/knowledge/repository/graphiti`、PG 文档/章节真值表、轻量 FastAPI Sidecar 与 `falkordb-server`，保留 `XLH_KNOWLEDGE_PROVIDER=lightrag|graphiti` 开关；待 28 篇全量导入与 `eval-live` 实测全面优于 `bilingual-v2` 基线后，在独立后续清理 PR 中下线 LightRAG 与 AGE。

### 4. 代码分类与仍未知事项
- **可复用**：`internal/knowledge/usecase.Service`、`Provider`/`GraphProvider` 接口、`internal/knowledge/entry/http.go`、`internal/assistant/repository/lightrag/search.go`、`internal/admineval/*`、`internal/knowledge/entity.NormalizeDraft`。
- **迁移债务（过渡期保留，后续清理 PR 移除）**：`internal/knowledge/repository/lightrag/*`、`deploy/lightrag/*`、`cmd/import-knowledge`、`cmd/normalize-knowledge-graph`、PG `lightrag` 库与 Apache AGE。
- **未知事项（留待全量灰度实测确认）**：① 28 篇完整语料（~150–200 章节）在 `add_episode_bulk` 下的真实总导入耗时、Token 与 FalkorDB RSS 内存终值；② 18 道 `kb_recall` 与 16 道 `assistant_e2e` 在全量图谱下的真实通过率与 Judge 分数（须在上线切流前实测达标，不得提前假设）。
