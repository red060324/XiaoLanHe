# 双语图谱标准化、健康观测与评测体系升级调查

|U|原话|出处|
|---|---|---|
|U1|我们做的更标准一点呗？这里抽取感觉有点问题：如图，搜索apex legends为啥和中文名（加上英文）是两个实体？对应的与其他的实体的关系都不一样？还有我想知道我们做的评测的完整的链路还有步骤以及标准什么的|2026-12-24 19:19 用户上传截图（搜索 Apex 显示 Apex Legends 与 Apex英雄(Apex Legends) 两个节点）并追问评测标准|
|U2|1、关于实体/关系的提取，中文主名，但是英文也要的吧？绝对不能丢掉的 2、关于测评，能不能呢个具体到指标上？在什么节点的测评关注什么样的指标，这里可以参考开源/公开/大厂的一些公认的去做；然后关于我们的测评集是不是也可以用严格的标准再审一下是不是效果不好？还是多了还是少了？|2026-12-24 19:23 用户明确双语保留英文的硬要求与分节点评测指标及题库审计需求|
|U3|唉关于评测集，评测的标准的候选是不是要你知道我们rag里的所有数据，然后根据输入判断应该候选到哪些做为候选？？还是别的方法？？这里应该有框架什么的吧？或者你看我们整个测评有没有可用的现成的合适的来用？|2026-12-24 19:28 用户询问标准候选构建与现成开源评测框架|
|U4|你看怎么让我们的效果好，可观测，有依据就怎么弄|2026-12-24 19:31 用户授权按“效果好、可观测、有依据”制定并推进标准化方案|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/mirror-and-health-audit.md|全量 1,631 节点中存在 30 组可安全自动归并的同游戏中英镜像（含 Apex Legends→Apex英雄(Apex Legends)，全部复核零误并，29/30 类型一致、1/30 同卡牌 `Juggernaut`）、6 组同类型歧义镜像待用户确认（均在 apex-legends）、1 个跨游戏跳过（催化剂(Catalyst)）；AGE 中 UNKNOWN 类型 24 个（1.47%），全角括号节点为 0；`/graphs?label=*` 截断在 1000 节点|线上只读扫描，未写入数据|
|R2|git|internal/knowledge/usecase/service.go#L247-L281|前端图谱搜索 `GraphLabels` 仅对实体标签字符串做大小写不敏感子串匹配，不搜描述；若节点名丢掉英文则搜英文无法命中|单入口只读搜索|
|R3|git|internal/knowledge/entity/alias_plan.go#L960-L993|现行 `pickCanonicalTarget` 优先选裸中文名，会把带括号英文的别名合并掉英文（相关单测见 `alias_plan_test.go#L28-L41`、`#L166-L202` 与 `graph_alias_test.go#L140-L165`）|PR #32 引入的既有实现|
|R4|git|internal/knowledge/entity/alias_plan.go#L200-L248|`GraphAliasCandidateNames` 仅按相同主名/品牌名/覆盖清单筛候选，未覆盖不同主名的跨语言镜像节点|候选预筛选入口|
|R5|git|internal/knowledge/entity/alias_plan.go#L815-L895|`validateOverrideGroup` 强制同一覆盖组内所有 `Names` 具有相同 `base`（否则报 `mixed_bases`），且现有嵌入清单 `cmd/normalize-knowledge-graph/alias_overrides.json` 中有 4 组已归并为裸中文目标（`劈棍`/`护符槽`/`消耗`/`观者`）|覆盖清单校验规则与旧清单兼容性|
|R6|file|evidence/lightrag-json-and-eval-audit.md|LightRAG 1.5.7 支持 `ENTITY_EXTRACTION_USE_JSON=true`（使用 `response_format=json_object` 与 `entity_extraction_json_examples`），并在 ECS `qwen3.8-flash`（`enable_thinking=false`）单次只读短请求返回合法 JSON，但尚未完成与完整自定义提示词的端到端长块验证；现有 `golden-pref-01/03` 实际 `genrePrecision=0.5` 因旧题漏写合理标签|线上源码、单次只读探测与 `run_id=24` 实测|
|R7|git|deploy/lightrag/entity_types_game.yaml#L1-L115|提示词中允许“仅在需要消歧时追加英文”且示例全部使用全角括号 `（...）`，与线上 AGE 1,631 个节点 100% 半角 `(...)` 不一致，易导致新旧抽取因全/半角括号差异分裂；亦未约定标准关系谓词词表|仅影响后续新文档抽取|
|R8|git|deploy/docker-compose.ecs-2g.yml#L105-L124|当前 ECS Compose 未设置 `ENTITY_EXTRACTION_USE_JSON`，默认走分隔符文本抽取（`deploy/docker-compose.lightrag.yml` 为 Milvus/NetworkX 参考编排，非 2G ECS 线上运行栈）|仅影响后续新抽取|
|R9|git|internal/admineval/golden/cases.go#L201-L426|既有 12 道 `golden-kb-*` 题目把 `ExpectedEntities` 全写在 `Prompt` 中，属于冒烟回归题，测不出无提示词多跳与英文召回|保留原 32 道 `golden-*` 题不变以维持历史可比性|
|R10|git|internal/admineval/usecase/service.go#L741-L824|`kb_recall` 评测仅计算 `keywordCoverage`/`entityRecall`/`cleanlinessRate`，未输出 BEIR 标准排名指标 MRR|现有 `kb_recall` 判定实现|
|R11|git|internal/admineval/usecase/service.go#L900-L940|`preference_extract` 已计算 Precision 但 `Passed` 仅检查 Recall，未检查 Precision 亦未校验 `RemoveGenres`；且 `computeSetMetrics`（`#L1178-L1211`）在 `len(expSet)==0` 且 `len(actSet)>0` 时仍返回 `precision=1.0`|现有偏好评测实现与空集精确度缺陷|
|R12|git|cmd/eval-live/main.go#L180-L360|`eval-live` 仅固定选择与同步 `golden-*` 前缀（`syncGoldenCases`/`selectGoldenCases`），且仅支持单轮运行，无 `--suite`（回归/能力分离）与 `--trials`（`pass@1`/`pass@k`/`pass^k`）；`MaxCaseListLimit=100`（`internal/admineval/entity/eval.go#L157`）足以容纳 32+12=44 道题|CLI 评测入口与列表上限|
|R13|file|evidence/standards-survey.md|业界标准：双语规范名 + 标准关系谓词 + 类 SHACL 结构巡检；BEIR MRR + RAGAS + Anthropic 回归/能力集分离与 `pass@k`/`pass^k`；Promptfoo 可作为 Go 后端外挂声明式框架候选，2G ECS 不适合自托管 Langfuse|检索摘要，需结合本仓约束落地|
|R14|file|evidence/eval-dataset-audit.md|全量审计 70 道离线回放题（7 类 × 10 题，stub 契约回归体量合理）与 32 道线上黄金题（`web_extract` 4 题扎实；`assistant_e2e` 缺禁词校验与拒编/防误拒；`kb_recall` 12 题均泄答案且无双语/MRR；`preference_extract` 缺精确度与撤销校验），明确新增 12 道 `cap-*` 能力题依据|基于当前分支只读全量盘点|
|R15|git|internal/admineval/usecase/service.go#L670-L740|`assistant_e2e` 判定 `Passed` 检查了字数、Tier/Skill/Route、引用合法性与 `ExpectedKeywords`，但未校验 `Expected.ForbiddenKeywords`（导致拒编/只读拒绝类题目无法用确定性禁词拦下违规回答）|现有端到端生成层评测判定|

## 复现与根因

- 截图现象：`Apex Legends`（12 边）与 `Apex英雄(Apex Legends)`（6 边）分别出自不同分块，LightRAG 仅按精确字符串合并导致节点和关系割裂；PR #32 仅按相同主名分组（`alias_plan.go#L266-L315`、`R4`）未覆盖跨语言镜像，且 `pickCanonicalTarget`（`R3`）优先选裸中文会丢失英文搜索词（`R2`）；同时 `entity_types_game.yaml`（`R7`）示例使用全角括号且不强制保留英文，与线上 100% 半角括号（`R1`）冲突。
- 评测短板：既有 70 道离线题与 32 道 `golden-*` 全为回归集（`R9`、`R14`），缺乏图谱结构健康度观测（受 `/graphs?label=*` 1000 节点截断限制必须基于 `/graph/label/list`，`R1`）、`kb_recall` MRR（`R10`）、`assistant_e2e` 确定性禁词门禁（`R15`）、`preference_extract` 精确度与空集误报修复/撤销校验（`R11`）、多轮 `pass^k` 稳定性与套件分离（`R12`），以及体系化的评测规范与能力集。

## 现有代码分类与兼容边界

- 可复用：`StrictSingleGameCode`、清单优先与部分合并幂等机制、`GraphAliasStore` 4 个严格方法与 `MergeTimeout`、`admineval` 持久化与 `eval-live` 分批执行框架。
- 待升级：
  - `entity_types_game.yaml`（强制双语 `中文规范名(Official English)`、半角括号 `(...)`、标准关系谓词）；
  - `pickCanonicalTarget`（改为保留双语名优先；同步更新 3 处既有旧行为单测并保持 PR #32 嵌入清单 4 组裸中文目标 `already_satisfied` 幂等兼容）；
  - `GraphAliasCandidateNames`、`PlanGraphAliasMerges`、`validateOverrideGroup`（新增同游戏中英镜像候选筛查、自动归并及跨语言覆盖组校验机制）；
  - `EvaluateGraphHealth` 与 `normalize-knowledge-graph --health`（基于 `/graph/label/list` + 定向探测输出结构健康指标）；
  - `admineval` 指标（`kb_recall` MRR、`assistant_e2e` 确定性 `ForbiddenKeywords` 检查、`preference_extract` 修正空集 Precision 与新增可选 `MinPrecision`/`ExpectedRemoveGenres`）与 `eval-live`（`--suite=regression|capability|all`、`--trials` 输出 `pass@1`/`pass@k`/`pass^k`）；
  - 12 道 `cap-*` 能力评测集（直接由 Go `eval-live --suite=capability` 执行）与仓库文档 `docs/reference/evaluation-standard.md`（固化全链路、分节点指标、标准候选构建法、开源框架对比与 70+32 题审计结论）。
- 待用户拍板的 `PROPOSAL`（未确认前不进入交付 `AC`）：
  1. 是否在 ECS Compose 启用 `ENTITY_EXTRACTION_USE_JSON=true`（需先经单文档端到端验证并提供回退开关）；
  2. 是否将已核查的 6 组 Apex 歧义镜像逐组写入 `alias_overrides.json`；
  3. 是否额外引入 `evals/promptfoo/`（Node 声明式评测封装，更小替代是仅使用 Go `eval-live --suite=capability`）。
- 明确不做与边界披露：不改既有 32 道 `golden-*` 题、70 道离线题与历史批次；不更换 LightRAG 引擎或拆分多 Workspace；不在 2G ECS 部署 Langfuse 等重型常驻服务；**不重导 PR #32 已合并为裸中文的历史 88 组节点**（明确代价：该 88 组历史节点在前端 `GraphLabels` 仅搜英文时仍无法命中，须由用户显式确认接受）。
