# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|fadfcd805de99495a72c9678e1d26c37c04a39dad991c170eb08593c9fa34c87|Blind Scope Reader G1|最小结果：归档完整 LightRAG 测评基线文档；落地 Graphiti 1.0 + FalkorDB（图+向量）与 PG 章节原文/`pg_trgm` 精确词补位 → `qwen3-rerank` 精排双通道；保留 `XLH_KNOWLEDGE_PROVIDER` 双实现开关；在 2G ECS 完成 28 篇攻略全量重建与 `eval-live` 同口径对比；梳理架构、链路与优化。必须保留：现役 LightRAG/AGE 实现与开关、图谱能力、历史测评数据与 28 篇攻略/评测集口径、PG 补位与 L3 个人记忆现状、2G 部署约束。无法推出：本阶段删除 LightRAG/AGE、将 L3 个人记忆迁入 Graphiti、升配 4G 或多机集群、引入未经确认的新引擎、新增无关业务/前端重构。未知：2G 同机全量导入峰值内存与稳定性、量化验收红线、历史基线完整度、28 篇真实隔离与双时态实效、双通道融合/降级策略、导入耗时成本与幂等重试。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|research|7f48be8420ca8f5a7dc118f8b6e8354406cb51a46148ed169d7c797edb620792|Research Reviewer G1|RESOLVED|阻塞项：`research.md` 与 `lightrag-eval-baseline.md` 误将 `bilingual-v2` 失败题写为 `cap-kb-04`（实际唯一 FAIL 为 `cap-kb-01`，`cap-kb-04` 为确定性 PASS 但 Judge 3.33 偏低）。解决：已对照 Runs #36–#37 原始导出表同步修正双份归档与 `research.md`，并补正 R5/R7/R8 行号、`cmd/import-knowledge` 迁移债务及 2 字中文词与批量/补丁时态边界。|
|J2|research|ae8eb54bc76b1778e5e6e53941442ddbfd7753bc80ea6d3003a3929d1db25dc1|Research Reviewer G1|PASS|二次复核通过：双份基线文档字节一致且与 Runs #36–#37 逐题数据严密自洽，R3–R9 行号与反例/未知边界核对无误，无遗留阻塞项。|
|J3|scope|4c7b725661e71132abbead321a3b7a5e67075ca09d8b758c956d9757c8a04a33|Blind Scope Reader G1|PASS|Round 2 范围复核通过：`I1`–`I8` 完整覆盖最小结果与必须保留项，无越界交付、无伪造确认、未将未知前提误当结论；附建议（200m/256m 定为初始预算上限、错峰冷切协议、PG 双通道降级与省略 `gameCode` 默认行为、定量验收红线）将在 `AC`/`plan`/`test-plan` 逐项落实。|
|J4|technical|73de4dd1ac0ed3fcb5b4ce957ce66a6701b2d2b6e4e189d93f59c980d69fa56a|Technical Reviewer G1|RESOLVED|阻塞项 B1–B5：① PG 迁移 `000018_.up/.down` 与 `//go:embed *.sql` 冲突；② Compose `profiles`/`depends_on`/空 Key 与 `deploy-ecs.yml` 自动发布冲突；③ PG 仓归属、`cmd/ingest-knowledge-wiki` 接线及 `processing` 崩溃恢复未闭环；④ `filterEvidenceByGameCode` 缺受管 `SourceKey` 回填、`GraphProvider` 签名破坏 LightRAG 零改动、`[historical ...]` 未接 `SearchAdapter`、超时接线未对齐；⑤ Go/Sidecar 重复切片与批量 OOM 风险。解决：改为单文件 `007_knowledge_graphiti_store.sql`；移除 `xiaolanhe.depends_on.lightrag`、`graphiti` profile 与条件校验并更新 `release_workflow_test.go`；PG 仓放 `internal/knowledge/repository/postgres` 经 `internal/storage.Bundle` 暴露、补 `RecoverStaleProcessing`/`Shutdown` 与 CLI 接线；明确回填受管 `SourceKey`、可选 `ScopedGraphProvider`、`annotateEvidenceContent` 渲染 `[historical ...]` 与 `QueryTimeout` 接线；单一 Go 切片 + 批≤3 + 单次 RTT 搜索 DAG + FalkorDB 固定 tag 与 `REDIS_ARGS`。|
|J5|test|73de4dd1ac0ed3fcb5b4ce957ce66a6701b2d2b6e4e189d93f59c980d69fa56a|Test Reviewer G1|RESOLVED|阻塞项 B1–B4：① `V16` 延迟 `< 1,000 ms` 与基线 `< 800 ms` 漂移、缺 E2E Judge 下限、`cap-kb` 改善不可证伪、`S13` 条件执行存在零执行风险；② `V2`/`V3`/`V15` 缺真库 PG17 迁移与 GIN 实测且迁移命名有崩库风险；③ 缺 `-race` 检测且 Python 单测未入 `pr-check` 与防零执行；④ 缺 `repository/graphiti -> SearchAdapter` 联调与 `V5` 重试耗尽反例。解决：对齐 `AC8`/`S12`/`V16` 至 `< 800 ms`、E2E Judge `>= 4.80`、`cap-kb-01/03/04/06` 各自高于基线且均值 `>= 3.67`；拆出无条件 `V17` 回退就绪核验；`V2` 跑 `make postgres-static` 与顺序校验、`V15` 加真库 PG17 幂等迁移/2字中文 GIN/级联删除；`V8`/`V9`/`V12`/`V14` 补 `-race` 且将零跳过离线 Python 单测纳入 `pr-check`；`V8` 补 `SearchAdapter` 端到端联调，`V5` 显式覆盖首轮恢复与连续 3 次耗尽报错。|
|J6|test|59d7e154ce25c1a8c003ba2a4a71c0d854c8dae424babd1de8102534d449e88e|Test Reviewer G1|RESOLVED|该版二次测试复核原判 PASS；后因响应产品评审 `J8` 修订 `plan.md`/`test-plan.md`，由新版 `J10`（`86262bb2`）复核替代。|
|J7|technical|59d7e154ce25c1a8c003ba2a4a71c0d854c8dae424babd1de8102534d449e88e|Technical Reviewer G1|RESOLVED|该版二次技术复核原判 PASS；后因响应产品评审 `J8` 修订 `plan.md`/`test-plan.md`，由新版 `J9`（`86262bb2`）复核替代。|
|J8|product|59d7e154ce25c1a8c003ba2a4a71c0d854c8dae424babd1de8102534d449e88e|Product Reviewer G2|RESOLVED|阻塞项 B1–B2：① 普通双通道检索未对 PG 原始章节做按查询维度的失效拦截，易经 `SearchAdapter` `chunkQuota` 泄露旧版本数值违背 `S3`；② 管理后台 `Delete` 未拦截 `PENDING`/`PROCESSING` 在途文档（竞态产生永久孤儿图谱）、`Create` 未定义在途重提返回既有 `TrackID`、PG 状态小写与 `Service.List`/前端大写契约冲突。解决：已在 `plan.md` AC3 明确 PG 候选带 `episode_uuid` 由 Sidecar 按查询维度过滤/标注失效来源章节并补齐中英文历史关键词；在 AC5 统一状态为大写 `PENDING｜PROCESSING｜PROCESSED｜FAILED`、在途重提返回既有 `TrackID` + `Replayed=true`、在途 `Delete` 返回 `ErrConflict`（409）、非法 `includeHistorical` 返回 400 且单图标签回退复用 `ScopedGraphProvider`；同步补齐 `V2`/`V4`/`V8`/`V9`/`V10` 反例断言。|
|J9|technical|86262bb2803dcd1ab9c347e3e01a418c63a2d3ce0fe15bcccdc83e8b07663c74|Technical Reviewer G1|PASS|增量技术复核通过：`EntityEdge.episodes` 在单次 `/v1/search` 内存 $O(1)$ 过滤过期 PG 章节无额外 RTT，状态大写与在途重提/409 删除护栏完全匹配 `usecase`/`entry` 既有契约且保持 `repository/lightrag` 零改动。|
|J10|test|86262bb2803dcd1ab9c347e3e01a418c63a2d3ce0fe15bcccdc83e8b07663c74|Test Reviewer G1|PASS|增量测试复核通过：`V2`/`V4`/`V8`/`V9`/`V10` 新增过期 PG 章节过滤反例、大写状态筛选、在途重提与在途删除 409、非法 `includeHistorical` 400 及单图标签回退断言全部可证伪，原有 `V1`–`V18` 无回归。|
|J11|product|86262bb2803dcd1ab9c347e3e01a418c63a2d3ce0fe15bcccdc83e8b07663c74|Product Reviewer G2|PASS|产品二次复核通过：原 B1（普通双通道检索按 `episode_uuid` 拦截过期 PG 章节防旧数值泄露）与 B2（统一大写状态、在途重提返回既有 `TrackID`、在途删除 409 防孤儿图谱）及两项非阻塞建议全部闭环，全入口向后兼容且无范围越界。|

- Approval: 86262bb2803dcd1ab9c347e3e01a418c63a2d3ce0fe15bcccdc83e8b07663c74 用户于评审交付后明确回复 ok 批准本规格及 T1–T6 实现与本地验证（合并与线上部署另行审批）
