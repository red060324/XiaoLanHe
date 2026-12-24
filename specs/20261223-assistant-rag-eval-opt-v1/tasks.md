# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1 AC2 AC4|V1|更新 `internal/assistant/agent/eino/triage_node.go`（`readonly_refusal` 规则与具体游戏名写操作豁免、口碑问题按原句/`ResolvedQuery`/`u.Text` 纳入 `forum` 源、T3 `recommend_games` 强制包含 `catalog` 与轮次预算/平台 `ConstraintOverrides` 提取）、`prompts/main-agent-direct.md`（只读边界拒答话术）与 `internal/assistant/agent/eino/retrievers.go`（`ForumAdapter.SearchForum` 空查询保护、`<=100` runes 截断、最多 3 次有界拆词回退、超时保留部分命中与去重），补齐单测|
|T2|PRE_MERGE|AC3 AC4|V2|更新 `internal/knowledge/usecase/service.go`（`Service.Search` 按 `Game-Code:` 头 + `SourceKey` 二阶段过滤剔除跨游戏串台并扩取候选）、`internal/catalog/usecase/service.go`（可选 `MatchSummary` 默认 `false` 简介/类型同义词召回与泛推荐兜底）与 `internal/assistant/usecase/unified.go`（T3 `recommend_games` 截断 `<=100` runes 有界超时补召站内目录、`evidenceStore.Add` 注册并执行 `EvaluateCatalogCandidates` 硬约束过滤），补齐单测|
|T3|PRE_MERGE|AC5|V3|更新 `internal/assistant/usecase/unified.go`（T4 推导 `preferRecent` + URL 去重 + `capDeepSearchEvidence` 裁剪总证据 `<=20`、网页 `<=14`、单域名 `<=3`）、`internal/admineval/usecase/service.go`（向 Judge 透传未截断 `judgeOutput` 保持 `OutputPreview<=4000`）与 `internal/admineval/repository/runtime/runners.go`（Judge 输出窗口提升至 `5000` runes 与显式截断提示），补齐端到端与单测|
|T4|PRE_MERGE|AC6|V4|更新 `internal/assistant/agent/eino/preference_extractor.go`（规范词典提示 + 确定性中英同义词归一化、去重与 `<=6` 截断及 `preference_extractor_test.go`）、`internal/admineval/repository/runtime/runners.go`（`EinoJudgeRunner` 注入当前日期与 `WithClock`、按 4 类 `CaseType` 定制裁判提示词）、`internal/admineval/golden/cases.go`（校准 `golden-web-01/03`）与 `cmd/eval-live/main.go`（`evalServiceAPI.UpdateCase` + 独立可选 `--sync-golden`），补齐单测|
|T5|PRE_MERGE|AC7|V5|运行受影响 Go 包 `-race`、`make eval`（70/70）、`make architecture`、`make pr-check BASE_REF=origin/master`、`make spec-check CHANGE=20261223-assistant-rag-eval-opt-v1` 与 `deploy/docker-compose.ecs-2g.yml` 零改动核验，并完成独立 Code Diff Review|
|T6|ROLLOUT|AC7|V6|用户批准合并 PR 并部署至杭州 ECS 后，保留全部 `baseline-v1`（`runId=1..7`）历史批次，执行 `./eval-live --sync-golden --run-offline --run-live --enable-judge --label baseline-v2 --json`，验证 `/api/admin/eval/runs` 同时留存 `baseline-v1` 与 `baseline-v2`、对比指标提升并核查 ECS 健康/内存/重启指标|

顺序与依赖：`T1`、`T2`、`T3`、`T4` 相互独立可并行推进（注意 `unified.go` 由 `T2`/`T3` 协调、`runners.go` 由 `T3`/`T4` 协调）；`T5` 依赖 `T1`–`T4`；`T6` 依赖用户显式批准合并部署。
