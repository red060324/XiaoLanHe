# 两道召回题与实体命名调查

|U|原话|出处|
|---|---|---|
|U1|合并 PR #31，继续优化剩下两道召回题和实体误命名、别名拆分问题|2026-12-24 16:12 用户消息，PR #31 已按此合并并核验部署|
|U2|规格评审通过后实现、验证并提 PR，先不合并；线上图谱规整等你再次批准|2026-12-24 用户在交付方式问题中选择该项|
|U3|这里遇到的问题你有调研吗？开源/大厂实现怎么做的怎么解决的|2026-12-24 16:24 用户追问业界做法|
|U4|1|2026-12-24 16:28 用户选择方案 1：新增规整命令，同一游戏内按中文主名合并，小蓝盒名按英文名归并，默认只预览，批准后先备份再调用 LightRAG 合并接口，同时修正提示词防止复发|
|U5|(Recommended) 默认不合并，只列进待复核；另外支持一份逐组归属清单。本轮我按游戏资料写一版草稿，写明哪些合并、哪些保持分开，给你审核后再执行|2026-12-24 用户回答 14 组中文名相同但英文名不兼容的实体如何处理|
|U6|(Recommended) 只从组内已有的名字里选：有只写中文的版本（如「义体」）就用它；没有就用括号里英文最短且未被截断的那个（如「玛莲妮亚(Malenia)」）。这样不会生成新名字，也不会和别的游戏的同名实体撑在一起|2026-12-24 用户回答合并后统一用哪个名字|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/retrieval-budget.md|完整复现 12 题评测规则的四组对照：现状（默认 6k/8k、总 12k）10/12；3k/3k/12k 12/12 但 kb-06/10 正文减至 4 且图谱实体减半；4k/4k/20k 与 6k/8k/30k 均 12/12，全部 12 题满正文、零禁用词、零串游戏；6k/8k/30k 耗时 480ms、响应 105KB（上限 2MiB）且对助手零图谱削减|Python 复现脚本探测，非应用二进制实测；关键词提取可能命中 LLM 缓存|
|R2|git|internal/knowledge/repository/lightrag/client.go#L1255-L1258|查询只设 max_total_tokens=12000，未设 max_entity_tokens/max_relation_tokens；忽略 input.Limit，由 normalizeEvidence（L1672-L1755）按 16/8/8 配额并回填至 32|助手与评测共用此查询入口，maxResponseBytes=2MiB（L30）|
|R3|file|evidence/lightrag-157-source.md|1.5.7 默认实体 6000、关系 8000、总计 30000，正文用总预算扣除图谱上下文后的剩余；/query/data 不调用答案生成 LLM；合并接口检查管线忙、转移关系、更新向量且不可撤销|线上安装包源码|
|R4|git|internal/knowledge/usecase/service.go#L103-L157|filterEvidenceByGameCode 剔除冲突来源，按同游戏优先、无归属其次排序并按 limit 截断|同游戏条目内保持上游正文、关系、实体顺序|
|R5|git|internal/admineval/usecase/service.go#L826|通过需 hits>=minHits、keywordCoverage>=1.0、entityRecall>=0.8、crossGameLeakCount==0、forbiddenHitCount==0|评测口径与题目不变（kb-01..08 limit=5，kb-09..12 limit=6）|
|R6|file|evidence/alias-groups.md|全量 1750 标签扫描：仅 1 个含小蓝盒/XiaoLanHe（小蓝盒(Slay the Spire)），主名空白标点变体 0 个；同游戏同主名 121 组，收紧词边界规则（仅限空格/逗号/冒号/连字符，排除 + 与 /）后兼容 104 组（88 组单别名对均逐一核查、16 组多别名，211 实体）与不兼容 17 组（39 实体，含 Prepared+、Calculated Gamble+ 与 电击(Zap/Zap+)）；跨游戏跳过 7 个|只读统计；单别名对依赖同游戏中文主名唯一性，执行前须人工审阅预览|
|R7|git|deploy/lightrag/entity_types_game.yaml#L1-L113|首句含 XiaoLanHe (小蓝盒)，命名规则仅为 Prefer 建议，L26-L113 示例混用纯中文与双语括号且含空格变体（赛博朋克 2077）|影响后续抽取，不改变已有图谱|
|R8|file|evidence/industry-survey.md|业界分层：命名约束、归一精确合并、候选加 LLM 判定、阈值合并、同义边、本体对齐；均提示同名异义风险|除 LightRAG 外为检索摘要|
|R9|file|evidence/probe-scripts.md|R1 四组预算完整对照与 R6 全量 1750 标签扫描脚本原文，可在 LightRAG 容器内只读复算|脚本复现客户端与评测逻辑，但仍不等同应用二进制实跑|
|R10|file|evidence/review-groups.md|全部 17 组不兼容实体描述：劈棍/战争领域牧师/护甲等级/普通骨灰/观者/电击(Zap与Zap/Zap+) 为同对象；消耗与护符槽为组内部分合并（2+1）；专注/愤怒/爆发/猛击/献祭/真言/蛇之戒为不同对象（蛇之戒线上描述有误）；准备就绪与精算赌博为基础卡与 + 升级卡；部分描述含《小蓝盒》|描述由 LLM 抽取存在错误，须结合游戏资料人工审定|
|R11|git|internal/knowledge/entity/knowledge.go#L265-L285|每篇入库文档首行硬编码信封头 XiaoLanHe-Knowledge-v1，与 SUMMARY_LANGUAGE=Simplified Chinese 叠加可能是“小蓝盒”污染来源之一|改动信封头会影响 ParseEnvelopeMetadata 与既有文档，需在提示词排除项明确禁止抽取|

## 复现与解释

- 现象：kb-01 前 5 条全为关系，缺劈棍、立棍、戳棍；kb-07 缺进阶。
- 调用链：评测调用知识服务，知识服务调用 LightRAG 客户端（客户端忽略 `providerIn.Limit`，由 `normalizeEvidence` 按 16/8/8 配额并回填至 32 条）；随后知识服务经 `filterEvidenceByGameCode` 剔除他游戏来源、按同游戏优先与无归属其次排序并按每题 `KBLimit`（5 或 6）截断。
- 根因：R2 与 R3 叠加，客户端将 `max_total_tokens` 设为 12000 却未设实体/关系预算，沿用 1.5.7 默认 6000 + 8000，图谱上下文挤占正文预算。kb-01 原始正文为 0，kb-07 过滤前后正文均为 2 且“进阶”排在第 6 位实体被截断。
- 方案对比与反证：仅改应用侧排序 kb-01 仅 0.75（R1）；3000/3000/12000 虽 12 题通过，但把图谱实体从 51 砍到 29 且 kb-06/10 掉落正文条数；显式传 LightRAG 默认 6000/8000/30000 既对共用此入口的助手零图谱削减，又给正文留出约 15,000 token，12 题全过且满正文、耗时与响应大小均可控（480ms / 105KB）。
- 命名与误命名：同名拆分来自 LightRAG 精确名合并；单别名对已全量核查，词边界规则避免了 `+` 升级卡误并（R6/R10）。“小蓝盒”污染同时来自提示词首句（R7）与文档信封头 `XiaoLanHe-Knowledge-v1`（R11），改提示词时须去掉首句产品名并在严格排除项显式禁止 `XiaoLanHe-Knowledge-v1`/`XiaoLanHe`/`小蓝盒`。

## 现有代码分类

- 可复用：知识服务游戏过滤、评测判定、LightRAG 客户端鉴权与管线状态检查、文档信封格式。
- 迁移债务：客户端固定查询参数仅传 `max_total_tokens=12000`，缺少实体与关系上限。
- 已确认与划界：U5/U6 明确不兼容组默认待复核并支持逐组归属清单、目标从组内已有名称选；跨游戏同名实体合并与实体描述文本中残留的《小蓝盒》不在本次范围。
