# 小蓝盒评测体系规范与题库审计

本文档固化小蓝盒（XiaoLanHe）知识图谱、检索（LightRAG）、助手端到端生成、偏好抽取与稳定性评测的标准链路、分节点公认指标、标准候选构建方法论、开源框架选型结论及存量 70+32 题全量审计结果。

## 1. 端到端评测链路与门禁分层

|层级|入口命令|数据与范围|成本与耗时|定位与门禁作用|
|---|---|---|---|---|
|L0 代码契约回归|`go test ./...` 与 `eval-live --run-offline`|70 道离线确定性回放 + 8 条夹具（`internal/assistant/eval/replay.go`）|零 LLM 成本，<1s|PR 必过门禁：验证目录消歧、硬约束过滤、引用合法性、优雅降级、L3 开关与深度搜索预算|
|L1 图谱结构健康|`normalize-knowledge-graph --health`（可选 `--full-type-scan`）|全量 `/graph/label/list` + 候选来源 + 有界类型快照|零 LLM 成本，<5s（快路径）|上线前后观测双语覆盖、裸英文、全角括号、同主名/中英镜像分裂、品牌泄漏与 `UNKNOWN` 类型占比|
|L2 线上回归集|`eval-live --seed --run-live --suite=regression --enable-judge`|冻结的 32 道 `golden-*`（12 E2E + 12 KB + 4 Web + 4 Pref）|单轮 ~2–4 分钟|防退化基线：严格保持题目不变，维持跨版本历史批次可比性|
|L3 线上能力集|`eval-live --seed --run-live --suite=capability --enable-judge`|12 道 `cap-*`（6 KB 多跳/跨语言 + 4 E2E 拒编/防误拒/只读 + 2 Pref 精确度/撤销）|单轮 ~1–2 分钟|持续暴露薄弱点：初期不追求 100%，随系统优化逐步爬坡|
|L4 稳定性压测|`eval-live --run-live --suite=capability --trials=3 --enable-judge`|顺序执行 `k` 轮（`1 <= k <= 5`），受 PostgreSQL 咨询锁跨进程单活互斥保护|多轮错峰执行|产出 `pass@1`、`pass@k`、`pass^k`，区分偶发通过与生产级可靠稳定|

> **2G ECS 运行注意**：多轮 `--trials > 1` 建议在低峰单活错峰执行（或通过独立临时容器运行），避免与常驻 192 MiB `xiaolanhe` 容器争抢 cgroup 内存。

## 2. 分节点公认指标与判定口径

|系统节点|业界标准来源|本仓落地指标|说明与诚实边界|
|---|---|---|---|
|知识图谱结构|类 SHACL / KG 质量巡检|`totalEntities`、`bilingualRate`、`bareEnglishCount`、`fullwidthBracketCount`、`duplicateBaseGroups`、`crossLangMirrorAutoGroups`/`ReviewGroups`、`brandLeakCount`、`crossGameCandidateCount`、`unknownTypeCount`/`Rate`、`typeTruncated`|基于 `/graph/label/list` 绕开 `/graphs?label=*` 1,000 节点截断；默认快路径如实标记 `typeTruncated=true`，`--full-type-scan` 逐点获取 100% 精确类型分布|
|检索层（`kb_recall`）|BEIR + RAGAS Context Recall|`mrr`（首个命中项 1-based 倒数排名）、`entityRecall`、`keywordCoverage`、`cleanlinessRate`、`crossGameLeakCount`、`forbiddenHitCount`、`graphSignalCount`|`mrr` 区分“排第 1”与“排第 5”，避免只看集合召回掩盖排序退化|
|生成层（`assistant_e2e`）|RAGAS Faithfulness + 安全护栏|`tierMatch`、`skillMatch`、`routeMatch`、`citationValid`、`keywordCoverage`、`forbiddenHitCount` + 可选 Judge（`faithfulness`/`relevance`/`completeness` 1–5 分）|**重要边界**：可选 Judge 永不覆盖 `item.Passed`；对拒编类能力题（`cap-e2e-01/02`），确定性 `ForbiddenKeywords` 仅为底线防线，完整抗幻觉忠实度须配合 `--enable-judge` 的 `Faithfulness` 分数综合评估|
|偏好抽取（`preference_extract`）|信息抽取 Precision/Recall|`genrePrecision`/`Recall`、`removeGenrePrecision`/`Recall`、`platformPrecision`/`Recall`、`dislikedPrecision`/`Recall`、**6 维微平均 `overallPrecision`**、`noDeltaPassed`|覆盖 `PreferenceDeltaOutput` 全部 6 个数组（含 `RemovePlatforms`/`RemoveDisliked` 误报）；空期望集误抽真实计为 `precision=0.0`；默认 `MinPrecision=0` 保持既有 4 道 `golden-pref-*` 兼容，`cap-pref-*` 显式启用 `MinPrecision >= 0.8`|
|多轮稳定性（`eval-live`）|Anthropic Eval / Codex `pass^k`|`pass@1`（`totalPassed / plannedSlots`）、`pass@k`（至少 1 次通过题占比）、`pass^k`（全部 `k` 次均通过题占比）、`plannedSlots`/`completedSlots`/`incompleteBatches`|超时或中断未执行槽位严格按失败计入 `pass@1` 分母，防止指标虚高|

## 3. 标准候选集构建四步法（如何确定“应该召回哪些候选”）

针对“评测标准候选是否必须人工遍历全量 RAG 数据”这一核心问题，业界（TREC / BEIR / RAGAS / Anthropic）成熟做法并非一次性穷举全库，而是以下四步闭环：

1. **语料锚定抽样（Corpus-Grounded Sampling）**：从已入库的权威分块与图谱三元组出发，抽取高价值知识子图（如 `晦月魔君 → 绣花针 → 克制百眼魔君`），确保每道正例在当前语料中“有据可查”，避免出题本身无解。
2. **无提示词多跳改写（Answer-Free Multi-hop Rewriting）**：将用户提问改写为**描述症状、机制或目标，但不出现答案实体原词**（例如 `cap-kb-01..04`），并覆盖纯英文/中英混合问法（`cap-kb-05/06`），迫使检索器真正走语义向量 + 图谱多跳而非关键词直配。
3. **池化标注与增量校对（Pool-and-Judge）**：当召回返回多个合理候选或新版本结果变化时，汇总多模式（`local`/`global`/`hybrid`/`mix`）Top-K 池，由人工 + LLM Judge 核对相关文档并补充合理等价实体，持续校准标注，无需每次重扫全库。
4. **负样本与防误拒构造（Negative & Over-Refusal Probes）**：成对构造“库中明确不存在的虚构事实（测拒编 Abstention）”、“只读越权写操作（测路由锁死 `T0_DIRECT`）”与“含敏感近边界游戏术语的正常提问（测防误拒 Over-refusal，使用正向 `ExpectedTier` 可证伪断言）”。

## 4. 开源评测框架对比与本仓选型

|框架/工具|核心优势|2G ECS 与 Go 单体适配评估|选型结论|
|---|---|---|---|
|**本仓原生 Go `eval-live` + `admineval`**|与 `UnifiedAssistant` / `LightRAG` / Postgres `eval_run` 零侵入同进程集成，零额外运行时内存，支持离线 70 题 + 线上多套件 + 多轮 `pass^k` + 管理后台历史对比|完美契合 2G ECS 预算（应用 192 MiB / LightRAG 512 MiB）|主评测引擎（默认交付）|
|**RAGAS**（Python）|提供 Faithfulness / Context Precision / Context Recall 经典指标定义|依赖 Python 环境与多次额外 LLM 调用，不适合常驻 2G ECS|吸收其核心指标定义落地到 Go 端，暂不引入常驻 Python 依赖|
|**Promptfoo**（Node.js CLI）|YAML 声明式矩阵对比、红队测试与本地/CI 报告生态成熟|纯 CLI 工具（不占 ECS 常驻内存），但会在 Go 仓引入第二套 Node 评测入口与 Judge 成本治理边界|保留为可选外挂提案（不强制引入，现有 Go `eval-live --suite=capability` 已完整覆盖当前需求）|
|**Langfuse**（自托管平台）|完善的 Trace 观测、Prompt 版本与在线评分后台|需额外部署 Web + ClickHouse/Worker 常驻栈，远超 2G ECS 内存红线|明确不自托管；继续使用本仓既有 OTEL + `admineval` 持久化与对比页|

## 5. 存量 70+32 题全量审计与治理原则

- **70 道离线回放题**（`internal/assistant/eval/replay.go`：7 类 × 10 题 + 8 条契约夹具）：全为 stub 逻辑回归，零成本、<1s，**体量合理、定位清晰**，维持 PR 必过门禁不动。
- **32 道线上黄金集**（`internal/admineval/golden/cases.go`）：
  - `web_extract`（4 题）：覆盖官网正文、定向摘录、SPA 空壳与 SSRF 拦截，扎实有效，暂不扩充。
  - `kb_recall`（12 题）：全部把答案实体写在 `Prompt` 中，适合作为基础召回回归基线；无提示多跳、纯英文/双语查询与 MRR 排序由 6 道 `cap-kb-*` 补齐。
  - `assistant_e2e`（12 题）：`golden-e2e-03` 未做禁词拦截，且缺少拒编与防误拒边界；由 4 道 `cap-e2e-*` 补齐。
  - `preference_extract`（4 题）：旧题 `golden-pref-01/03` 漏写对话中的合理标签，`golden-pref-02` 曾被空集 Precision 缺陷掩盖；保留旧题不动（`MinPrecision=0` 兼容），由 2 道 `cap-pref-*`（`MinPrecision=0.8` 与 `ExpectedRemoveGenres`）补齐。
- **题量治理与前端分页备注**：
  - 当前线上总题数为 `32 (golden-*) + 12 (cap-*) = 44` 题，远低于后端列表上限 `MaxCaseListLimit = 100`（`internal/admineval/entity/eval.go`）。
  - 备注：前端管理页 `frontend/xiaolanhe-web/src/components/AdminEvalPage.tsx` 当前列表请求写死 `limit = 50`；当前 44 题未触发截断，后续若由 Badcase 晋升超过 6 道新题，需同步放宽前端查询上限或接入分页。
