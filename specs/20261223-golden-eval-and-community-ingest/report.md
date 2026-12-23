# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|3|已完成 `internal/ingestion/steam/client.go`（增补 `CommunityBaseURL`）与 `internal/ingestion/steam/community.go`（`FetchTopChineseReviews` 解析 Steam 社区简体中文高赞评测 HTML、`FetchCommunityBundle` 组合评测与官方公告、过滤 `<45` runes 与噪音、统一官方公告中文标题前缀与来源标注、单游戏异常优雅跳过）及 `community_test.go`|
|E2|T2|DONE|4|已完成 `internal/storage/storage.go` 大小写安全幂等 `EnsureDemoUser`（`LOWER(user_name)`、`role='user'`、`ON CONFLICT DO NOTHING`、零 `user_session`、`storage_test.go`）与 `cmd/ingest-community/{main.go,main_test.go}`（`MaxOpen=4/MaxIdle=2`，支持 `--export` 本地导出 JSON 与 `--import` 文件/`-` stdin 容器内幂等导入、6 个非管理员演示作者、游标分页按 `(game_id, title)` 去重、`draft.Normalize()` 与 `<=2` 频道约束）|
|E3|T3|DONE|5|已完成 `internal/admineval/{entity/eval.go,usecase/service.go}` 向后兼容增补可选 JSONB 断言字段 `expectedSkill`、`expectedErrorClass`、`expectNoDelta` 与 `service_expected_test.go`；新增 `internal/admineval/golden/{cases.go,cases_test.go}` 固化 24 题全链路黄金评测集（12 `assistant_e2e` 含护栏/只读拒绝/`SourceForum` 口碑/T1-T4 + 4 `kb_recall` + 4 `web_extract` + 4 `preference_extract`，全部通过 `ValidateAndNormalizeCase`）|
|E4|T4|DONE|2|已完成 `cmd/eval-live/{main.go,main_test.go}`（`MaxOpen=4/MaxIdle=2`、生产同构 `UnifiedAssistant` 及全套只读 Runner 装配、`BatchOverallTimeout=600s`、零后台协程/不调 `RecoverStaleRuns`、预查+`ErrConflict` 幂等 `--seed`、`--run-offline`、`planLiveBatches` 拆批 `--run-live`、`--case-type`、`--enable-judge` 默认关闭与 JSON 诊断输出）|
|E5|T5|DONE|1|已更新 `Dockerfile` 并列编译打包 `/ingest-community` 与 `/eval-live`，通过四二进制 `GOOS=linux` 交叉编译、`deploy/docker-compose.ecs-2g.yml` 零改动核验、PG17 实库 `0 SKIP` 集成测试、`make architecture`、`make pr-check BASE_REF=origin/master` 与 `make spec-check`；独立只读 `Code Diff Reviewer`（`2f6e84a3-f7b1-4ce0-b78b-b129d78dcead`）结论 **PASS**（零阻塞项），已采纳其 `randomHex` 快速失败与全 6 切片 `expectNoDelta` 单测建议并复验通过|
|E6|T6|TODO|0|待用户批准合入 PR 并触发杭州 ECS 自动部署后，按硬顺序执行：① 本地 `--export` → ECS `--import -` 填充 80–120 篇社区帖子并验证非空；② 容器内执行 `eval-live --seed --run-offline --run-live --enable-judge --label baseline-v1 --json` 产出全链路诊断报告与下一阶段优化清单|
|E7|V1|PASS|5|`go test -race -count=1 -v ./internal/ingestion/steam/...` 全部通过（含 `TestFetchCommunityBundleParsesChineseReviewsNewsAndFiltersNoise`），验证中文评测卡片解析、`<45` runes 短评过滤、HTML/BBCode 清洗、公告中文前缀与来源标注、`PostDraft.Normalize()` 校验与单游戏 HTTP 500 容错跳过|
|E8|V2|PASS|3|离线 `go test -race -count=1 -v ./cmd/ingest-community/...`（`TestExportWriteAndImportStdinRoundTripAndIdempotency` PASS）与本地临时 PG17 + pgvector 实库 `test -n "$XLH_POSTGRES_TEST_DSN" && go test -race -count=1 -v ./internal/storage/... ./cmd/ingest-community/... -run 'Integration$'`（`TestEnsureDemoUserIntegration` 2.92s PASS、`TestIngestCommunityIntegration` 28.56s PASS，断言 `0 SKIP`）全绿|
|E9|V3|PASS|5|`go test -race -count=1 -v ./internal/admineval/golden/... ./internal/admineval/entity/... ./internal/admineval/usecase/...` 全绿（含 `TestDefaultCasesValidityDistributionAndRuleCoverage` 24 题 12/4/4/4 校验与 `TestExpectedSkillExpectedErrorClassAndExpectNoDelta` 正反例可证伪单测）|
|E10|V4|PASS|3|`go test -race -count=1 -v ./cmd/eval-live/...` 全绿（`TestSeedGoldenCasesIdempotencyAndConflictRace`、`TestPlanLiveBatchesGoldenAndSyntheticBoundaries` 含 5 题 `deepSearch` + 14 题普通 + 13 题 KB 合成边界、`TestExecuteEvalCLIFilterJudgeAndJSON`）|
|E11|V5|PASS|1|四二进制 `CGO_ENABLED=0 GOOS=linux go build`（`xiaolanhe`/`ingest-steam`/`ingest-community`/`eval-live`）、`deploy/docker-compose.ecs-2g.yml` 零改动、`make architecture`、`make pr-check BASE_REF=origin/master` 与 `make spec-check CHANGE=20261223-golden-eval-and-community-ingest` 全部退出码 0|
|E12|V6|TODO|0|待合并部署至杭州 2G ECS 后按硬顺序执行社区导入、黄金集基线实跑与容器健康检查|

## 变更与验证

- 基线：`4a765d811faa400de9aaf8e1739575fdf05a19fe`（分支 `feat/golden-eval-and-community-ingest`）
- 批准摘要：`15077cb81e0297608cdefcc831a075b39c5ab587ff2f455c317bc8b447edb9d1`
- 验证命令与结果：
  1. `go test -race -count=1 -v ./internal/ingestion/steam/... ./internal/admineval/golden/... ./internal/admineval/entity/... ./internal/admineval/usecase/... ./cmd/ingest-community/... ./cmd/eval-live/...` — PASS（0 race）
  2. 本地临时 PostgreSQL 17 + pgvector 实例（`/opt/homebrew/opt/postgresql@17/bin`，端口 `55445`，测试后自动停库清理）：`test -n "$XLH_POSTGRES_TEST_DSN" && go test -race -count=1 -v ./internal/storage/... ./cmd/ingest-community/... -run 'Integration$'` — PASS（`0 SKIP`）
  3. `CGO_ENABLED=0 GOOS=linux go build -o /dev/null ./cmd/{xiaolanhe,ingest-steam,ingest-community,eval-live}` + `make architecture` + `git diff origin/master -- deploy/docker-compose.ecs-2g.yml` — PASS
  4. `make pr-check BASE_REF=origin/master && make spec-check CHANGE=20261223-golden-eval-and-community-ingest` — PASS
- 明确排除项：`V1`–`V5` 全部基于本地 `httptest`、桩对象与本地临时 PG17 实例，零真实外网或付费模型调用；`V6` 线上社区导入与 24 题基线实跑待用户批准合并部署后顺序执行。

## 发布与风险

- 架构与安全：零 PostgreSQL Schema 迁移、零 HTTP 路由/鉴权/前端改动、零线上 AI 助手推理/检索/Prompt/路由逻辑改动；`make architecture` 零违规；`EnsureDemoUser` 按 `LOWER(user_name)` 严格拒绝覆盖既有 `admin` 且零 `user_session` 写入；`eval-live` 维持 `UserID=0`/`SessionKey=""` 只读隔离；5 容器与 `mem_limit` 未变；独立只读 `Code Diff Reviewer`（`2f6e84a3-f7b1-4ce0-b78b-b129d78dcead`）结论 **PASS**。
- 回退措施：异常可直接回滚前序镜像版本零损恢复；社区导入帖均归属 6 个可识别的独立 `demo_*` 账号，可按作者集合干净清理，不影响真实用户数据。
