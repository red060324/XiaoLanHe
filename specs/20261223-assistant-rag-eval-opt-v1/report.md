# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|4|已完成 `internal/assistant/agent/eino/triage_node.go`（`readonly_action`/`readonly_refusal` 规则与具体游戏名写操作豁免、口碑问题综合原句/`ResolvedQuery`/`u.Text` 自动补入 `forum` 源、T3 `recommend_games` 强制包含 `catalog` 并确定性提取轮次 CNY 预算与平台 `ConstraintOverrides`）、`prompts/main-agent-direct.md`（补充 `readonly_refusal` 只读边界拒答话术，保留 `off_topic_refusal` 与 `guardrail_refusal`）及 `internal/assistant/agent/eino/retrievers.go`（`ForumAdapter.SearchForum` 空查询保护、`<=100` runes 截断、停用词过滤、`<=3` 次有界拆词回退、超时保留部分命中、按 `post.ID` 去重与 `<=1200` runes 正文截断），并补齐 `triage_node_test.go` 与 `retrievers_test.go`|
|E2|T2|DONE|3|已完成 `internal/knowledge/usecase/service.go`（`Service.Search` 在 `GameCode` 非空时扩取候选至 `min(limit*2,10)` 并经 `Game-Code:` 信封头 + `SourceKey` 二阶段过滤剔除跨游戏串台 chunk/续片/entity/relationship，`GameCode=""` 零回归）、`internal/catalog/usecase/service.go`（增补默认 `false` 的 `DetailedSearchInput.MatchSummary`，按简介/平台/中英类型同义词召回且仅在泛推荐时兜底，零影响 T1 精确消歧）与 `internal/assistant/usecase/unified.go`（T3 `recommend_games` 零命中时截断 `<=100` runes + `500ms` 超时补召站内目录，注册 `evidenceStore` 并执行 `EvaluateCatalogCandidates` 硬约束过滤），补齐对应单测|
|E3|T3|DONE|3|已完成 `internal/assistant/usecase/unified.go`（T4 合成前推导 `preferRecent`、规范化 URL 去重并经 `capDeepSearchEvidence` 裁剪总证据 `<=20`、非网页 `<=6` 且优先保留 `catalog`/`forum`、网页 `<=14`、单域名 `<=3`）、`internal/admineval/usecase/service.go`（向 `JudgeRunner` 透传未截断 `judgeOutput` 同时维持 `OutputPreview <= 4000` 入库上限）与 `internal/admineval/repository/runtime/runners.go`（Judge 输出窗口提升至 `5000` runes 并在超长时附加显式截断提示），补齐对应单测|
|E4|T4|DONE|4|已完成 `internal/assistant/agent/eino/preference_extractor.go`（规范英文标签提示词与确定性 `normalizePreferenceDelta` 中英同义词归一化、未知标签小写保留、去重与每数组 `<=6` 截断及 `preference_extractor_test.go`）、`internal/admineval/repository/runtime/runners.go`（`EinoJudgeRunner.WithClock` 注入 `【当前日期】YYYY-MM-DD` 与按 4 类 `CaseType` 定制裁判系统提示）、`internal/admineval/golden/cases.go`（校准 `golden-web-01` 至 Steam 官方商店页、`golden-web-03` 至实测纯 SPA `heishenhua.com`）与 `cmd/eval-live/main.go`（`evalServiceAPI.UpdateCase` 与独立可选 `--sync-golden`，保持 `--seed` 不覆盖既有项且零删除历史运行），补齐对应单测|
|E5|T5|DONE|1|已完成全量受影响 Go 包 `-race` 单测、`make eval`（70/70）、`make architecture`、`deploy/docker-compose.ecs-2g.yml` 零改动核验、`make pr-check BASE_REF=origin/master`（Go 全量 + 24 workflow tests + 157 Web tests）与 `make spec-check CHANGE=20261223-assistant-rag-eval-opt-v1`；独立只读 `Code Diff Reviewer`（`3c58f091-4b5c-43c9-84cb-f9f5b164b652`）Round 1 指出 2 项真实阻塞项（T3 CNY 预算缺 `Region="CN"` 与 ASCII 短词无词边界匹配）及 4 项打磨建议，均已全部修复并补充负向回归单测，Round 2 独立复核结论 **PASS**|
|E6|T6|TODO|0|待用户显式批准合入 PR 并触发杭州 ECS 自动部署后，完整保留 `baseline-v1`（`runId=1..7`）历史批次，在容器内执行 `./eval-live --sync-golden --run-offline --run-live --enable-judge --label baseline-v2 --json` 并核查 ECS 健康指标与前后对比报告|
|E7|V1|PASS|3|`go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/assistant/usecase/...` 全绿，验证带具体游戏名写操作强制 `readonly_refusal`（不破坏 `off_topic_refusal` 与 `guardrail_refusal`）、`prompts/main-agent-direct.md` 三类拒答齐备、口碑问题自动补 `forum`、T3 强制 `catalog` 与轮次 CNY 预算/平台解析，以及 `ForumAdapter.SearchForum` 空查询/停用词/有界 `<=3` 次拆词/超时部分命中/去重与截断|
|E8|V2|PASS|3|`go test -race -count=1 ./internal/knowledge/usecase/... ./internal/catalog/usecase/... ./internal/assistant/usecase/...` 全绿，验证 `knowledge.Service.Search` 扩取与 `Game-Code:` + `SourceKey` 二阶段过滤、`catalog.Service.SearchDetailed` `MatchSummary=false/true` 分流、以及 `UnifiedAssistant` T3 `>100` runes 截断补召 + `EvaluateCatalogCandidates` 拦截 268 元 `max_price` 并保留 78 元 PC 肉鸽|
|E9|V3|PASS|3|`go test -race -count=1 ./internal/assistant/usecase/... ./internal/admineval/usecase/... ./internal/admineval/repository/runtime/...` 全绿，验证 T4 `capDeepSearchEvidence` URL 去重与 `<=6` 非网页 / `<=14` 网页 / `<=3` 单域名 / `<=20` 总上限、`admineval.Service.RunLive` 透传 `4500` runes 原文至 Judge 同时保持 `OutputPreview=4000`、以及 `EinoJudgeRunner` 对 `4500` 不截断、`6000` 截断至 `5000` 并附显式截断说明|
|E10|V4|PASS|4|`go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/admineval/repository/runtime/... ./internal/admineval/golden/... ./cmd/eval-live/...` 全绿，验证 L3 偏好中英同义词归一化/未知标签小写/每数组 `<=6`/中性空增量、`EinoJudgeRunner` 固定时钟日期注入与 4 类 `CaseType` 独立裁判提示词、24 题 `golden.DefaultCases()` 校验与独立 `--sync-golden` 仅更新 `golden-*` 不动自定义与历史|
|E11|V5|PASS|1|`make eval`（70/70）、`make architecture`、`test -z "$(git diff origin/master -- deploy/docker-compose.ecs-2g.yml)"`、`make pr-check BASE_REF=origin/master`（Go 全量测试 + 24 workflow tests + 157 Web tests）与 `make spec-check CHANGE=20261223-assistant-rag-eval-opt-v1` 全部退出码 0|
|E12|V6|TODO|0|待用户批准合并并部署至杭州 2G ECS 后执行 `baseline-v2` 实跑、校验 `baseline-v1`（`runId=1..7`）留存与 ECS 健康状态|

## 变更与验证

- 基线：`fd4f0448f60c6daa86305c8b582651d1d921b401`（分支 `feat/assistant-rag-eval-opt-v1`）
- 批准摘要：`3ef082fc18589a6e6531a656e82a3ca561c314899076572bdc265d1153831023`
- 验证命令与结果：
  1. `go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/assistant/usecase/... ./internal/knowledge/usecase/... ./internal/catalog/usecase/... ./internal/admineval/... ./cmd/eval-live/...` — PASS（0 race）
  2. `make eval` — PASS（70/70 离线确定性回放通过）
  3. `make architecture` + `test -z "$(git diff origin/master -- deploy/docker-compose.ecs-2g.yml)"` — PASS
  4. `make pr-check BASE_REF=origin/master` — PASS（`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、24 workflow tests、全量 Go 测试、157 Web 测试全部通过）
  5. `make spec-check CHANGE=20261223-assistant-rag-eval-opt-v1` — PASS
- 明确排除项：`V1`–`V5` 全部基于本地离线单测与桩对象，零真实外网或付费模型调用；`V6` 杭州 ECS `baseline-v2` 线上实跑与 `baseline-v1` 前后对比待用户批准合入并部署后执行。

## 发布与风险

- 架构与安全：零 PostgreSQL Schema 迁移、零 HTTP 路由/鉴权/前端改动、零 Compose 容器/资源上限改动；助手维持严格只读能力边界；`make architecture` 零违规；`baseline-v1`（`runId=1..7`）所有历史记录保持完整不可变；独立只读 `Code Diff Reviewer`（`3c58f091-4b5c-43c9-84cb-f9f5b164b652`）Round 2 复核结论 **PASS**。
- 回退措施：若线上指标出现异常，可直接回滚前序 Docker 镜像零损恢复；`--sync-golden` 仅更新 2 条 `golden-web-*` 探针用例配置，不影响任何已落库的 `eval_run` / `eval_run_item` 历史批次。
