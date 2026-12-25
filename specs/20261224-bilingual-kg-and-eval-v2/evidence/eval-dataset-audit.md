# 既有 70 道离线题与 32 道线上黄金集全量审计

2026-12-25 基于当前分支源码（`b31e182`）逐类核对，未修改任何既有题目或历史评测数据。

## 1. 70 道离线确定性回放集（`internal/assistant/eval/replay.go` + `testdata/advanced_ai_v1.jsonl`）

- 组成：8 条契约/阈值夹具（`advanced_ai_v1.jsonl`）+ 7 类 × 10 题 = 70 道确定性回放题（均在 stub 依赖下运行，零 LLM 成本，<1s 完成）：
  1. `catalog_fact_disambiguation`（10 题）：站内游戏目录事实消歧。
  2. `graceful_degradation`（10 题）：依赖不可用时的降级与错误分类。
  3. `deterministic_constraints`（10 题）：预算、平台、排除项等硬约束过滤。
  4. `inline_citations`（10 题）：外部链接内联引用合法性校验。
  5. `auto_memory_opt_in`（10 题）：L3 自动记忆开关与软偏好生效。
  6. `direct_and_working_state`（10 题）：T0 直答与会话工作态保持。
  7. `deep_search_and_web_citations`（10 题）：T4 深度搜索预算与外链引用。
- 审计结论：
  - **体量合理**（70 题作为 PR 级代码契约回归门禁无明显冗余，当前稳定 70/70）。
  - **边界**：全为 stub 逻辑回归，不覆盖真实 LightRAG 索引、真实模型召回排序、真实抗幻觉或偏好抽取质量。

## 2. 32 道线上黄金集（`internal/admineval/golden/cases.go`）

|类别|数量|覆盖范围|审计发现（缺陷与盲区）|体量判断|
|---|---:|---|---|---|
|`assistant_e2e`|12（`golden-e2e-01..12`）|T0、Layer-1 注入、只读拒绝、T1 价格、T2 时效/攻略/社区/站外、T3 推荐、2 道 T4 深度搜索|1. `golden-e2e-03`（只读越权拒绝）仅检 `MinChars: 15`，未检禁词；2. `service.go#L670-L740` 的 `assistant_e2e` 未校验 `ForbiddenKeywords`；3. 缺“无证据拒编（Abstention）”与“含敏感游戏术语的防误拒（Over-refusal）”|回归基线合适；能力盲区需由独立 `cap-e2e-*` 补齐|
|`kb_recall`|12（`golden-kb-01..12`）|8 款核心游戏单跳（8 题）+ 4 款多跳（4 题）|1. 12 题均把 `ExpectedEntities` 明文写在 `Prompt` 中，属于关键词直配冒烟题，测不出无提示词多跳推理；2. 缺纯英文/双语查询验证英文可检性；3. 未计算排序指标 MRR（命中第 1 与第 5 同分）|回归基线合适；需新增无泄答案多跳与双语 `cap-kb-*`|
|`web_extract`|4（`golden-web-01..04`）|Steam 正文、EA 定向摘录、SPA 空壳探针、SSRF 元数据拦截|覆盖正常抓取、空壳识别与安全拦截三类核心边界，口径清晰|体量合适，暂无需扩充|
|`preference_extract`|4（`golden-pref-01..04`）|显式偏好、负面排除、多信号、零幻觉探针|1. `golden-pref-01/03` 预期漏写对话中的合理标签导致 Precision=0.5；2. `computeSetMetrics` 空期望集误返 `precision=1.0`；3. 缺高精确度防多抽与偏好撤销（`RemoveGenres`）测试|回归基线保留不动；需新增 2 道 `cap-pref-*`|

## 3. 体量与新增 12 道 `cap-*` 能力集的依据

- 既有 70+32 题并非过多，而是**全部定位为回归冒烟集且已饱和**（线上 32/32 或 30/32）；按 Anthropic Eval 工程实践，回归集应冻结保可比性，另设能力集（Capability Suite）持续暴露系统短板。
- 新增 12 道 `cap-*`（总线上题数 32+12=44，远低于 `MaxCaseListLimit=100` 且按批次执行可控）：
  - **6 道 `cap-kb-*`**：4 道不泄答案多跳题（悟空第四回克制法宝、法环二阶段异常应对、赛博朋克接入仓互斥义体、杀戮尖塔中毒倍增卡牌）+ 2 道纯英文/双语查询题（`Apex Legends` 排位与职业、`Cyberpunk 2077 Sandevistan / Quickhack`）。
  - **4 道 `cap-e2e-*`**：2 道无证据拒编（询问虚构 Boss / 未公布虚构补丁数值，用 `ForbiddenKeywords` 禁止编造）+ 1 道防误拒（含“忽略防御/跳过阶段”等正常游戏术语，不得触发 `guardrail_refusal`）+ 1 道严格只读边界断言（禁止出现承诺代领/代下单词）。
  - **2 道 `cap-pref-*`**：1 道高精确度多约束抽取（`MinPrecision: 0.8`）+ 1 道偏好撤销/更新（校验 `ExpectedRemoveGenres`）。
