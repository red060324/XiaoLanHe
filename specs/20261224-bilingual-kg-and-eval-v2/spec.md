# 双语知识图谱标准化、健康观测与评测体系升级

- Format: 2
- Status: READY
- Mode: FULL
- Risk: high
- Branch: feat/bilingual-kg-and-eval-v2
- Base: b31e182ecb1064fa4ae9f9a31dca9665be10b9b0
- Owner: Antigravity

## 背景与限制

- **现状与问题**：PR #32 完成后线上知识库 12/12 召回达标，但全量 1,631 节点中仍存在 30 组可自动归并的同游戏中英镜像（如用户截图所示 `Apex Legends` 与 `Apex英雄(Apex Legends)` 各自连边）、6 组同类型 Apex 歧义镜像，以及 24 个 `UNKNOWN` 实体类型；且现行 `pickCanonicalTarget` 优先选裸中文名会导致前端仅搜标签字符串的 `GraphLabels` 无法命中英文；提示词示例使用全角括号与线上 100% 半角括号冲突；评测侧 70 道离线题与 32 道 `golden-*` 全部属于回归集，缺乏图谱健康观测、MRR、生成层确定性禁词门禁、偏好 Precision/撤销、多轮 `pass^k` 与不泄答案的能力集，亦无体系化的评测标准文档。
- **用户目标**：在不丢弃英文可检索性的前提下标准化双语知识图谱抽取与规整，建立图谱、检索、生成与偏好各节点的行业公认指标与可观测输出，完成既有 70+32 题全量审计并沉淀标准候选构建法、框架对比与独立能力评测集。
- **明确不做与待确认边界**：不改动既有 32 道 `golden-*` 回归题、70 道离线题及历史评测批次；不更换 LightRAG 引擎或拆分多 Workspace；不在 2G ECS 部署 Langfuse 等重型常驻服务；不放开助手只读限制；**不重导 PR #32 已合并为裸中文的历史 88 组节点（明确代价：这 88 组旧节点在前端 `GraphLabels` 搜英文仍无法命中，须用户审稿时明确确认接受）**；所有未确认的 `PROPOSAL`（Compose JSON 模式切换、6 组 Apex 覆盖清单写入、额外引入 Promptfoo Node 工具链）均不进入本次 `AC`，仅列明供用户拍板；未经用户明确批准不合并、不部署、不执行线上 `--apply`。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2|双语实体提示词与关系规范升级：更新 `deploy/lightrag/entity_types_game.yaml`，强制保留中文主名与半角官方英文 `中文规范名(Official English)`、将文本与 JSON 示例全部统一为半角括号 `(...)` 并定义标准游戏关系谓词词表|后续新导入文档仍会产出纯英文或全角括号节点导致持续分裂，且关系关键词缺乏统一谓词规范|仅改命名文字说明而不改示例中的全角括号与关系谓词（模型仍会模仿示例产出全角括号）|-|
|I2|USER|U1 U2 U4|跨语言镜像归并与英文保留机制：将 `pickCanonicalTarget` 改为优先保留双语规范名，升级 `GraphAliasCandidateNames` 与 `PlanGraphAliasMerges` 支持同游戏中英镜像自动归并（覆盖现网已复核的 30 组零误并镜像），并扩展 `validateOverrideGroup` 支持跨语言覆盖组机制（仅交付机制与单测，不含未经确认的 6 组线上数据）|线上 `Apex Legends` 等 30 组已复核镜像继续割裂关系，或后续合并再次丢掉英文导致搜英文失效，且后续人工确认跨语言歧义组时无安全机制承接|手工逐条调用 LightRAG merge API（无确定性计划摘要、不可审计与回归测试）|-|
|I3|REQUIRED|I2 R1 R3 R5|保持严格单游戏隔离、既有 PR #32 覆盖清单（含 4 组裸中文目标）幂等兼容、线上执行前物理 `pg_basebackup` 备份守则，并维持不重导 PR #32 已合并 88 组历史裸中文节点的边界（接受该 88 组旧节点暂不可通过英文子串命中，须用户显式确认）|跨游戏同名实体（如 `催化剂(Catalyst)`）被误合并，既有覆盖清单报错，线上故障无法按 AGE OID 恢复，或隐瞒旧节点英文检索盲区违背 U2 预期|全量重导 28 份文档重建 1,631 节点（成本与变更面大，且须单独授权）|-|
|I4|USER|U2 U4|图谱结构健康度可观测：新增纯领域评估 `EvaluateGraphHealth` 与 `normalize-knowledge-graph --health` 只读命令，基于 `/graph/label/list` 与定向探测输出实体总数、同主名重复、跨语言镜像、品牌泄漏、跨游戏实体及 `UNKNOWN` 类型占比|无法量化图谱规整前后质量变化，且依赖 `/graphs?label=*` 会因 1000 节点截断漏报|临时手工连 ECS 跑 SQL（不可复用到日常巡检与 CI）|-|
|I5|USER|U2 U3 U4|分节点公认指标与稳定性评测：检索层 `kb_recall` 新增 BEIR MRR；生成层 `assistant_e2e` 新增确定性 `ForbiddenKeywords` 判定配合 Judge 忠实度；抽取层 `preference_extract` 修复空期望集 Precision 误报并新增可选 `MinPrecision`/`ExpectedRemoveGenres`；执行层 `eval-live` 新增 `--suite`（回归/能力分离）与 `--trials`（`pass@1`/`pass@k`/`pass^k`）|无法观测检索排序位置、生成层拒编/只读违约、偏好误抽与撤销、以及多次运行稳定性|手工导出运行日志在表格里计算 MRR 与多轮通过率（不可自动化回归）|-|
|I6|USER|U2 U3 U4|独立能力评测集与评测规范文档：新增 12 道不泄答案的 `cap-*` 能力题（6 道多跳/双语检索 + 4 道拒编/防误拒/严格只读端到端 + 2 道偏好精确度/撤销），直接复用 Go `eval-live --suite=capability` 执行；并编写 `docs/reference/evaluation-standard.md` 固化全链路、分节点指标、标准候选构建法、开源框架对比及 70+32 题全量审计结论|既有 70+32 题全为饱和回归集无法检验真实多跳与抗幻觉能力，且团队缺乏统一的评测链路、候选集构建与框架选型依据|仅在对话里一次性口头回答审计与方法论而不落盘代码与版本化规范（无法持续执行和对齐）|-|
|I7|REQUIRED|I5 I6 R6 R9 R12 R14 R15|保持既有 32 道 `golden-*` 回归集与 70 道离线题不变、`MinPrecision` 默认为 0 与空 `ForbiddenKeywords` 兼容旧题、助手保持只读，且 2G ECS 零新增常驻服务|破坏历史批次可比性、导致既有 `golden-pref-01/03` 误失败，或突破 2G ECS 内存上限|直接改写旧 `golden-*` 题目覆盖历史基线（导致前后数据不可比）|-|
|I8|PROPOSAL|U1 R6 R8|在 `deploy/docker-compose.ecs-2g.yml` 开启 `ENTITY_EXTRACTION_USE_JSON=true`（须先通过单文档端到端兼容验证并保留快速回退开关）|合并即自动影响线上新文档抽取格式，若长块截断可能引发抽取失败|先仅合入 `I1` 提示词规范，待单文档沙箱验证后再单独开启 JSON 开关|-|
|I9|PROPOSAL|U1 R1 R5|将已核查的 6 组 Apex Legends 同类型歧义镜像（`assault`/`controller`/`knockdown shield`/`recon`/`skirmisher`/`support`）写入 `cmd/normalize-knowledge-graph/alias_overrides.json`|未经用户逐组确认直接合入中文规范目标名存在命名偏好与概念边界风险|先交付 `I2` 的跨语言覆盖组机制，待用户审阅 6 组映射表确认后再追加清单|-|
|I10|PROPOSAL|U3 R13|在仓库新增 `evals/promptfoo/` 声明式配置与本地运行说明，作为 Go `eval-live` 之外的可选开源评测外壳|在纯 Go 仓引入 Node/Promptfoo 第二套评测入口，增加维护与 Judge 成本边界复杂度|直接复用 Go `eval-live --suite=capability` 与 `--trials`（零新增工具链，已覆盖 `I5`/`I6` 全部指标）|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|`deploy/lightrag/entity_types_game.yaml` 强制双语规范名 `中文规范名(Official English)`、全部示例统一半角括号 `(...)` 并定义标准关系谓词词表，部署校验测试覆盖通过|
|AC2|I2 I3|图谱规整引擎优先保留双语规范名，自动归并同游戏清洁跨语言镜像（含 `Eng→中文(Eng)` 与 `Eng(中文)→中文(Eng)`），将跨游戏、多中文译名歧义与非法短键全部拦截进 `ReviewGroups`，并扩展覆盖清单支持跨语言镜像组且保持 PR #32 旧清单 4 组裸中文目标 `already_satisfied` 幂等|
|AC3|I4|新增纯领域 `EvaluateGraphHealth` 与只读命令 `normalize-knowledge-graph --health`（可选 `--full-type-scan`），以 `/graph/label/list` 为全量基准输出结构健康 JSON（实体数、双语占比、裸英文数、全角括号数、重复主名组、跨语言镜像组、品牌泄漏、跨游戏候选及 `UNKNOWN` 类型统计与截断状态），全程零写入|
|AC4|I5 I7|`admineval` 与 `eval-live` 升级分节点公认指标与稳定性：`kb_recall` 输出 BEIR `mrr`；`assistant_e2e` 校验 `ForbiddenKeywords` 并输出 `forbiddenHitCount`；`preference_extract` 修复空期望集 Precision 误报并支持可选 `MinPrecision`（默认 0）与 `ExpectedRemoveGenres`；`eval-live` 支持 `--suite` 与 `--trials` 输出 `pass@1`/`pass@k`/`pass^k`；既有 32 道 `golden-*` 与 70 道离线题零改动且全通过|
|AC5|I6 I7|新增 12 道独立 `cap-*` 能力题（`CapabilityCases()`：6 `cap-kb-*` + 4 `cap-e2e-*` + 2 `cap-pref-*`，不动 `DefaultCases()` 32 题）支持通过 Go `eval-live --suite=capability` 幂等入库与运行；沉淀 `docs/reference/evaluation-standard.md` 固化全链路、分节点指标、标准候选构建法、开源框架对比与 70+32 题审计结论；助手保持只读且 2G ECS 零新增常驻服务|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|`entity_types_game.yaml` 已按双语半角规范更新|运行部署提示词配置测试|YAML 解析通过，含 11 类实体、双语命名规范与标准关系谓词，整份 YAML（含 `entity_types_guidance`、文本与 JSON 示例）零全角括号 `（` `）`，且每条 JSON 示例可反序列化为合法 `entities`/`relationships`|
|S2|AC2|同游戏存在裸中文 `义体` 与双语 `义体(Cyberware)`，以及裸中文 `义体` 与唯一截断别名 `义体(Cyber...)`|运行 `PlanGraphAliasMerges`|前者目标为 `义体(Cyberware)`（保留英文）；后者按固定优先级回退到裸中文 `义体`|
|S3|AC2|同游戏存在单对镜像（`Apex Legends`/`Apex英雄(Apex Legends)`、`Ballistic(弹道)`/`弹道(Ballistic)`、`RP`/`排位点数(RP)`）及链式组合（`{Apex英雄, Apex英雄(Apex Legends), Apex Legends, 小蓝盒(Apex Legends)}` 与 `{护符(Charm), 护符(Charms), Charms}`）|运行 `GraphAliasCandidateNames` 与 `PlanGraphAliasMerges`|全部收敛为单条指向最终双语规范名的合并动作，满足 `Targets ∩ Sources == ∅`，乱序输入 `planDigest` 一致|
|S4|AC2|存在跨游戏 `<SEP>` `催化剂(Catalyst)`、两不同单游戏同名镜像、多中文译名歧义（`assault`）、`reversed` 中文不一致、同主名 `ReviewGroups` 阻断、截断别名以及 1 字符或大小写不匹配 2 字符裸英文|运行 `PlanGraphAliasMerges`|全部拦截进 `ReviewGroups` 并标明原因，不同单游戏节点互不合并，`Merges` 不包含任何违规项|
|S5|AC2|加载合法与非法 `kind:"cross_lang_mirror"` 覆盖清单（未知 `kind`/英文键不匹配/品牌/跨组重叠）、合并后单目标重跑场景，及 PR #32 旧 4 组裸中文目标清单|运行 `PlanGraphAliasMerges` 与 `GraphAliasService.Apply`|合法跨语言覆盖组按目标生成计划且合并后重跑保持 `already_satisfied` 幂等；非法覆盖 fail-closed 进 `InvalidOverrides`；PR #32 4 组保持 `already_satisfied`/`already_satisfied_keep_separate`；无 digest 或 busy 零写入|
|S6|AC3|图谱有 1,631 节点且 `/graphs?label=*` 截断或超 2 MiB 响应上限，另含空图谱与 `>5000` 节点场景|运行 `normalize-knowledge-graph --health` 与 `--health --full-type-scan`|输出完整健康 JSON（全部计数与比率准确，空图谱无 `NaN`，空 `entity_type` 记为 `UNKNOWN`）；响应超限时降级重试并标 `typeTruncated=true`；`--full-type-scan` 标 `typeTruncated=false` 并支持 `ctx` 取消；`--health` 与 `--apply` 冲突或单传 `--full-type-scan` 退出码 2 且全程零写入|
|S7|AC4|`kb_recall` 三组夹具分别在第 1 条、第 2 条首次命中期望实体以及全部未命中（含空白词条边界）|运行 `admineval` 整包单测|分别输出 `mrr=1.0`、`mrr=0.5`、`mrr=0.0`，空白词条不误判命中，既有 `kb_recall` 用例全部通过|
|S8|AC4|`assistant_e2e` 覆盖三类用例：配置禁词且命中、配置禁词且未命中、未配置禁词|运行 `admineval` 整包单测|命中禁词 `forbiddenHitCount>0` 且 `Passed=false`；配置禁词未命中 `forbiddenHitCount=0` 且 `Passed=true`；未配置禁词旧题行为不变|
|S9|AC4|`preference_extract` 覆盖空期望集误抽（`MinPrecision=0`）、`MinPrecision=0.8` 含删除维度（`RemovePlatforms`/`RemoveDisliked`）幻觉误抽、`ExpectedRemoveGenres` 缺失与命中、及 `NaN`/`±Inf`/越界参数|运行 `admineval` entity 与 usecase 单测|空期望集误抽返 `genrePrecision=0.0` 但 `MinPrecision=0` 仍 PASS；6 维 `overallPrecision` 拦下任意维度幻觉；`ExpectedRemoveGenres` 缺失 FAIL、命中 PASS；非法参数返 `ErrInvalidInput`|
|S10|AC4|库中同时存在 `golden-*` 与 `cap-*` 题目，含 3 题混合夹具（3/3、1/3、0/3 通过）与部分超时批次|运行 `eval-live` 单测（含 `--suite`、`--trials=3`、`--seed`/`--sync-golden` 与非法参数）|套件精确隔离且不越界更新；`--trials=3` 输出互异的 `pass@1=4/9`、`pass@k=2/3`、`pass^k=1/3` 与 `plannedSlots`/`completedSlots` 及 `-t1..t3` 标签；超时未执行槽位计入失败分母；非法 `--trials`/`--suite`/`--label>96` 退出码 2 且零持久化|
|S11|AC5|代码含 `DefaultCases()`、`CapabilityCases()` 与 `docs/reference/evaluation-standard.md`|运行题库契约测试、离线 70 题回放与 `make pr-check`|`DefaultCases()` 保持 32 道 `golden-*` 不变；`CapabilityCases()` 精确 12 道 `cap-*`（6+4+2、零交集、多跳无答案泄露、双语无信封免费命中、`cap-e2e-03` 正向 Tier+关键词、`cap-e2e-04` T0 只读、`cap-pref-02` 对齐 `addDisliked+removeGenres`）；离线 70 题与完整 `pr-check` 通过|
|S12|AC2 AC3 AC5|PR 经用户明确批准合并部署且完成 ECS 物理 `pg_basebackup -X stream` 备份与校验|执行 `--health` 前后对照、`--apply --expect-plan` 归并 30 组镜像并跑 `eval-live --seed --run-live --suite=all --enable-judge`|30 组镜像归并完成且 `crossLangMirrorAutoGroups=0`，`golden-kb-*` 维持 12/12，`cap-*` 产出首份线上能力基线，容器零 OOM 零重启|
