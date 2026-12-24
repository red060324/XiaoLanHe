# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|e37373e7a5c6f726ab27c6f0d7c17253ae6ccae30a6aa4fdb96ab49272573f3c|Blind Scope Reader (`e09a5a07-1bac-42e6-b7d2-046c466cc7f8`)|最小必要范围涵盖 5 项解耦定向改动：① 扩展 `TriageNode` 与 `prompts/main-agent-direct.md` 支持写操作 `readonly_refusal`（不破坏 `off_topic_refusal`/`guardrail_refusal`），并将口碑类问题路由至 `forum` 源配合 `ForumAdapter.SearchForum` 有界拆词回退与去重；② 在 `knowledge.Service.Search` 指定 `GameCode` 时扩取候选并按 `Game-Code:` 信封头剔除跨游戏冲突片段，保留匹配与无冲突关系片段；③ 在 `catalog.Service.SearchDetailed` 增加默认关闭的 `MatchSummary` 并确保 T3 `recommend_games` 命中 `SourceCatalog` 触发硬约束；④ 在 `UnifiedAssistant` T4 合成前对证据做权威度与去重 Top-K 裁剪（`<=20` 条）并拓宽 Judge 窗口附显式截断提示；⑤ 在 `PreferenceExtractorNode` 增补规范词典提示与确定性同义词归一化，在 `EinoJudgeRunner` 注入当前日期与按 `CaseType` 定制提示，提供显式可选的 `golden-web-01/03` 同步选项且完整保留 `baseline-v1`（`runId=1..7`）历史批次，零 Schema 迁移与 HTTP 契约改动。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|scope|82bfe922e519dc75d3297132124bdac4335dc0cba1553db9e6f1908e324cbc86|Blind Scope Reader (`e09a5a07-1bac-42e6-b7d2-046c466cc7f8`)|RESOLVED|Round 1 范围通过，后续因补齐 `service.go` Judge 透传、T3 轮次 `ConstraintOverrides`、LightRAG `SourceKey` 二阶段过滤及 `golden-web-01` 官方页校准更新范围，待 `J5` 复核。|
|J2|product|2e05ec39ecc7df8813a18cb8f1bc088bd957dbb70acf2b23f3033b9e3bf91df2|Product Spec Reviewer (`d454cde2-7ae3-4480-b54f-9592f51f7d83`)|RESOLVED|Round 1 指出 3 项产品阻断（`service.go:900` 4000-rune 预截断导致 Judge 5000 窗口失效、T3 缺轮次 `ConstraintOverrides` 致硬过滤失效、未验证 Cloudflare Wiki `golden-web-01`）与 2 项加固（LightRAG `SourceKey` 联动、`triage_node.go:32` 豁免与 `ResolvedQuery` 社区检测）；已在 Round 2 全部修复，待 `J6` 复核。|
|J3|technical|2e05ec39ecc7df8813a18cb8f1bc088bd957dbb70acf2b23f3033b9e3bf91df2|Technical Spec Reviewer (`b059f821-fb5b-4a34-8701-3768b4b1bf85`)|RESOLVED|Round 1 指出 2 项技术阻断（`service.go:900` 预截断、`T3` 补召 query 超 100 runes 与 `evidenceStore` 注册）及 3 项边界（`ForumAdapter` 空查询/超时部分命中、T4 `preferRecent` 与 URL 去重、`eval-live` `UpdateCase`/独立 `--sync-golden`）；已在 Round 2 全部修复，待 `J7` 复核。|
|J4|test|2e05ec39ecc7df8813a18cb8f1bc088bd957dbb70acf2b23f3033b9e3bf91df2|Test Spec Reviewer (`4c4e0ed3-ba8a-48a1-b1b7-68e95d4d51a8`)|RESOLVED|Round 1 指出 3 项测试缺口（`V1` 补跑 `./internal/assistant/usecase/...` 覆盖 `guardrail_refusal` 与 `prompts/main-agent-direct.md`、`V4`/`S6` 补齐每数组 `<=6` 上限、`T1`/`V1` 补齐 `AC4`/`S4` 追溯）；已在 Round 2 全部修复，待 `J8` 复核。|
|J5|scope|4ea69e3766f8f10a276243282d36c3a2d6ab2ac471a84499cd59a37b31d35513|Blind Scope Reader (`e09a5a07-1bac-42e6-b7d2-046c466cc7f8`)|PASS|Round 2 全部加固（`service.go` Judge 透传、T3 轮次 `ConstraintOverrides`、LightRAG `SourceKey` 二阶段过滤及 `golden-web-01` 官方 Steam 页校准）均为实现 `R1`–`R6` 端到端闭环所必需，未突破 `B1` 最小范围，完整保留 `baseline-v1`、T1 精确消歧与零 DB/HTTP/容器改动。|
|J6|product|3ef082fc18589a6e6531a656e82a3ca561c314899076572bdc265d1153831023|Product Spec Reviewer (`d454cde2-7ae3-4480-b54f-9592f51f7d83`)|PASS|Round 1 全部 3 项阻断与 2 项加固闭环：`service.go` 透传完整 `judgeOutput` 使 5000-rune 窗口生效；T3 `ConstraintOverrides` 配合 `MatchSummary` 使硬约束过滤真正拦截超预算游戏；`golden-web-01/03` 分别对齐一级官方 Steam 页与实测纯 SPA `heishenhua.com`；LightRAG `SourceKey` 二阶段过滤、`triage_node.go:32` 豁免、`ResolvedQuery` 社区检测及独立 `--sync-golden` 完备，完整保留 `baseline-v1`。|
|J7|technical|3ef082fc18589a6e6531a656e82a3ca561c314899076572bdc265d1153831023|Technical Spec Reviewer (`b059f821-fb5b-4a34-8701-3768b4b1bf85`)|PASS|Round 1 全部 2 项技术阻断与 3 项边界闭环：`service.go` Judge 透传、T3 补召 `<=100` runes 与 `500ms` 超时/`evidenceStore.Add`、`ForumAdapter` 空查询/停用词/超时部分命中保护、T4 `preferRecent` 与 URL 去重、`eval-live` `UpdateCase`/独立 `--sync-golden` 与 `preference_extractor_test.go` 同步均完整对齐既有契约与 Clean Architecture。|
|J8|test|3ef082fc18589a6e6531a656e82a3ca561c314899076572bdc265d1153831023|Test Spec Reviewer (`4c4e0ed3-ba8a-48a1-b1b7-68e95d4d51a8`)|PASS|Round 1 全部 3 项测试阻断闭环（`V1` 含 `./internal/assistant/usecase/...` 与 `prompts/main-agent-direct.md`、`V4`/`S6` 含未知标签小写与每数组 `<=6`、`T1`/`V1` 对称引用 `AC4`/`S4`），新增端到端 `Service -> JudgeRunner` 透传、T3 `Rejected`/`Eligible`、LightRAG `SourceKey` 与 `ForumAdapter` 边界断言均严格离线可证伪，含 70 题 `make eval` 门禁与 `V6` `baseline-v1` 留存+`baseline-v2` 对比。|

- Approval: 3ef082fc18589a6e6531a656e82a3ca561c314899076572bdc265d1153831023 user 2026-12-24 批准
