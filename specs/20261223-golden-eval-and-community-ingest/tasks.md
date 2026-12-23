# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|新增 `internal/ingestion/steam/community.go`（`FetchTopChineseReviews` 解析 Steam 社区简体中文高赞评测 HTML + `FetchCommunityBundle` 组合评测与官方公告、中文公告标题前缀、清洗噪音、附来源标注并裁剪符合 `PostDraft.Normalize()` 约束）及 `community_test.go`|
|T2|PRE_MERGE|AC2|V2|在 `internal/storage/storage.go` 增补大小写安全幂等的 `EnsureDemoUser`（`LOWER(user_name)`、`role='user'`、`ON CONFLICT DO NOTHING`、零 session）；新增 `cmd/ingest-community/main.go`（`MaxOpen=4, MaxIdle=2`，支持 `--export` 本地导出与 `--import` 文件/stdin 幂等入库，创建 6 个非管理员演示作者、游标分页按 `(game_id, title)` 去重、`draft.Normalize()` 后绑定 `game:<id>`+最多 1 个启用官方频道写入）及 `main_test.go` + PG17 实库集成测试|
|T3|PRE_MERGE|AC3|V3|在 `internal/admineval/{entity/eval.go,usecase/service.go}` 向后兼容增补可选 JSONB 断言字段 `expectedSkill`/`expectedErrorClass`/`expectNoDelta` 及单测；新增 `internal/admineval/golden/cases.go` 定义 24 题全链路黄金评测集（12 `assistant_e2e` 含护栏/只读拒绝/`SourceForum` 口碑/T1-T4 + 4 `kb_recall` + 4 `web_extract` + 4 `preference_extract`，全部通过 `ValidateAndNormalizeCase`）及 `cases_test.go`|
|T4|PRE_MERGE|AC4|V4|新增 `cmd/eval-live/main.go`（`MaxOpen=4, MaxIdle=2`，生产同构装配 `UnifiedAssistant` 及全部只读 Runner 并复用 `admineval.Service`，`BatchOverallTimeout=600s`，不启后台协程/不调 `RecoverStaleRuns`，支持预查+`ErrConflict` 幂等 `--seed`、`--run-offline`、`planLiveBatches` 按类型与 `deepSearch` 独立拆批 `--run-live`、`--case-type`、`--enable-judge` 与 JSON 诊断输出）及 `main_test.go`|
|T5|PRE_MERGE|AC5|V5|更新 `Dockerfile` 并列编译打包 `/ingest-community` 与 `/eval-live`；验证四二进制 `GOOS=linux` 交叉编译、`deploy/docker-compose.ecs-2g.yml` 零改动、全量 Go `-race`、PG17 实库集成测试、`make architecture`、`make pr-check BASE_REF=origin/master`、`make spec-check` 并完成独立 Code Diff Review|
|T6|ROLLOUT|AC6|V6|用户批准合入 PR 并触发杭州 ECS 自动部署后，按硬顺序执行：① 本地 `--export` 抓取 45 款游戏 Steam 社区包 → ② 管道导入 ECS `./ingest-community --import -` 验证退出码 0 且 `GET /api/community/posts` 非空（80–120 篇） → ③ 执行 `./eval-live --seed --run-offline --run-live --enable-judge --label baseline-v1 --json` 产出全链路诊断报告与下一阶段优化建议，同时核查 ECS 健康/内存/重启指标|

顺序与依赖：`T1` 与 `T3` 可并行；`T2` 依赖 `T1`；`T4` 依赖 `T3`；`T5` 汇总 `T1`–`T4` 打包并执行全量门禁与独立评审；`T6` 依赖用户显式批准合入并部署。
