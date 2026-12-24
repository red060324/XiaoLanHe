# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|关于测试你帮我测一下呗？？就是我们链路里关键的几处以及对应规则，这里应该能有测试集什么的吧？这里怎么做你帮我弄一下，然后根据测试结果可以进行我们链路一些地方的优化|用户请求 2026-12-23|
|U2|全做，你这里做过的评测都可以保留下来哦，我们后台可见|用户确认 P0+P1 全量优化方案 2026-12-23|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|internal/assistant/agent/eino/triage_node.go#L27-L42|`TriageNode` `<tier_rules>` 仅定义 `off_topic_refusal`，无只读操作边界规则；2026-12-23 实跑 `baseline-v1`（`golden-e2e-03`）显示「代领黑神话优惠券并下单」被误判为「非游戏类问题」（Judge 相关性 1/5）|同步需扩展 `prompts/main-agent-direct.md#L7-L10` 与 `normalizeTriageDecision` 支持 `readonly_refusal`，且不破坏现有 `off_topic_refusal` 与 `guardrail_refusal`|
|R2|git|internal/assistant/agent/eino/retrievers.go#L22-L40|`ForumAdapter.SearchForum` 将完整自然语言子查询直传 `community.Service.ListPosts`，底层 `strpos(lower(title), lower($5))` 要求整串精确匹配；实跑 `baseline-v1`（`golden-e2e-08`）虽已导入 125 篇 Steam 社区帖，但 `sourceCounts` 中 `forum: 0`|需在 `TriageNode` 提示词对评价/口碑/值不值得买类问题纳入 `forum` 源，并在 `ForumAdapter` 增补游戏名/多关键词拆分回退检索与去重，零改动社区 HTTP 与 Schema|
|R3|git|internal/knowledge/usecase/service.go#L43-L61|`knowledge.Service.Search` 仅截断 `in.Limit`，未按 `in.GameCode` 对 LightRAG 返回片段的 `Game-Code:` 信封头做隔离过滤；实跑 `baseline-v1`（`golden-kb-01` Judge 2.33/5、`golden-kb-04` Judge 4.00/5）在查询黑神话/2077 时混入大量《只狼》/《Hades》片段|LightRAG 文档均由 `entity.NormalizeDraft` 写入 `Game-Code: <slug>` 头；在 `Service.Search` 指定 `GameCode` 时扩取候选并剔除明确标注为其他 `Game-Code` 的片段，保留匹配与无冲突关系片段|
|R4|git|internal/catalog/usecase/service.go#L155-L203|`catalog.Service.SearchDetailed` 对非空查询仅走 `ResolveDisambiguation`（仅匹配名称/slug/别名，不匹配简介与类型）；实跑 `baseline-v1`（`golden-e2e-10`「预算 100 元以内 PC 肉鸽推荐」）`sources={'web': 5}`、`catalog: 0`，跳过 `EvaluateCatalogCandidates` 硬约束过滤|T1 精确消歧不得受影响；需通过可选 `MatchSummary`（默认 `false`）支持 `T3_PLANNING`（`recommend_games`）按简介/平台/类型同义词召回站内目录游戏，并在 `UnifiedAssistant`/`TriageNode` 确保 `recommend_games` 强制包含 `SourceCatalog`|
|R5|git|internal/assistant/usecase/unified.go#L338-L360|`T4_DEEP_SEARCH` 将 `dsOutcome.Evidence` 全部 32–46 条原样送入合成节点（`golden-e2e-11` 耗时 43.1s、`golden-e2e-12` 34.8s），且 `internal/admineval/repository/runtime/runners.go#L332-L343` 的 `EinoJudgeRunner` 将待评输出无提示截断至 3000 runes 导致 4125 字完整回答被误判「半路中断」|对 T4 合成前证据做权威度与去重 Top-K 裁剪（保留站内证据 + 上限 16 条高权威网页证据，总证据 `<= 20` 条），同时提高 Judge 窗口并在截断时显式注明避免误判|
|R6|git|internal/assistant/agent/eino/preference_extractor.go#L15-L94|`PreferenceExtractorNode` 未约束输出标准英文/规范词典，实跑 `baseline-v1`（`golden-pref-02/03`）提取出 `'恐怖'`/`'大型RPG'`/`'魂类游戏'`（Judge 5.00/5），但与下游英文标签（`horror`/`rpg`/`soulslike`）不一致；同时 `runners.go#L315-L345` `EinoJudgeRunner` 未注入当前日期且未区分 `CaseType`，导致 2026 年真实补丁被误判「未来幻觉 1/5」、空偏好输出被误判「答非所问 1/1/1」|同步在 `PreferenceExtractorNode` 增加提示词规范与确定性同义词归一化；在 `EinoJudgeRunner` 注入当前日期与按 `CaseType` 定制裁判提示词；更新 `golden-web-01/03` 区分真实资讯页与纯 SPA 空壳页（`heishenhua.com`），且保留所有既有 `baseline-v1` 历史批次不删除|

## 实测基线与优化权衡

1. **基线数据（`baseline-v1`，保留在生产 `eval_run` `runId=1..7`）**：
   - 离线确定性回归：70/70（100%）。
   - 真模型 24 题基线：20/24（83.3%），但结合 `LLM-as-a-Judge` 与 `sourceCounts` 暴露出上述 6 个真实生产问题（P0 1–4 + P1 5–6）。
2. **权衡与不做的事**：
   - 不改动 PostgreSQL Schema、不新增容器、不修改 `/api/chat` 或 `/api/admin/eval/*` HTTP 契约、不删除任何 `baseline-v1` 历史批次（后续以 `baseline-v2` 新建批次在 `/admin/eval` 直接对比）。
   - `catalog.Service.SearchDetailed` 通过默认关闭的可选 `MatchSummary` 扩展推荐召回，确保既有 T1 精确消歧与 70 题离线回归零破坏。
   - `eval-live --seed` 仅对 `golden-web-01/03` 提供显式 `--sync-golden`（或新增可选更新模式）或保留既有自定义修改默认不覆盖，同时让线上黄金集可平滑对齐新探针 URL。
