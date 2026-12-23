# 24 题全链路黄金评测集与 Steam 社区内容导入

- Format: 2
- Status: READY
- Mode: FULL
- Risk: normal
- Branch: feat/golden-eval-and-community-ingest
- Base: 4a765d811faa400de9aaf8e1739575fdf05a19fe
- Owner: Antigravity

## 目标与边界

按用户确认的方案（`U1`–`U3`）与调研实证（[research.md](research.md)），在不改动 PostgreSQL Schema、不改动任何 HTTP 契约/鉴权边界、不改动线上 AI 助手推理/检索/Prompt/路由逻辑、不新增常驻进程或容器的前提下，交付两条解耦的一次性 CLI 工具与对应评测断言增强：

- **做**：
  1. **Steam 社区内容抓取与幂等导入（`internal/ingestion/steam/community.go` + `cmd/ingest-community`）**：
     - 扩展 `internal/ingestion/steam` 支持抓取 `steamcommunity.com/app/<appid>/reviews/?browsefilter=toprated&l=schinese&filterLanguage=schinese` 简体中文高赞玩家评测（过滤短评/空壳/噪音并清洗为规范 Markdown，文末附 `> 来源：Steam 社区精选玩家评测` 标注）及复用 `ISteamNews/GetNewsForApp` 抓取官方更新公告（统一中文前缀 `《游戏名》官方公告：...` 并附 `> 来源：Steam 官方公告` 标注）；每款游戏默认提取最多 2 篇高赞评测 + 1 篇官方公告，面向 45 款目录游戏产出约 80–120 篇高质量帖子。
     - `cmd/ingest-community` 支持两阶段运行以适配杭州 ECS 无法直连 Steam 的网络现状（`R4`）：`--export <file>` 在本地开发机限速抓取并输出干净 JSON 文件（不提交进 Git）；`--import <file|->` 在目标环境（或 ECS 容器）通过 `internal/storage`（连接池上限 `MaxOpenConnections=4, MaxIdleConnections=2`）幂等创建 6 个独立非管理员演示作者（`role='user'`、随机不可登录 bcrypt 哈希，零 session 写入且按大小写不敏感 `LOWER(user_name)` 保护绝不覆盖既有管理员账号），按 `game_slug` 解析 `game:<id>` 与最多 1 个启用中的官方频道（`Steam` / `PC 游戏`，满足 `position IN (1,2)`），游标分页读取各游戏板块既有已发布帖子按 `(game_id, title)` 去重后经 `draft.Normalize()` 与 `community.Store.CreatePost` 入库。
  2. **24 题全链路黄金评测集与 `admineval` 负向/技能断言补齐（`internal/admineval/golden` + `internal/admineval/{entity,usecase}` JSONB 可选字段）**：
     - 在现有 `eval_case.expected_json` JSONB 内向后兼容地增补 3 个可选评测断言字段（零 Schema 迁移、零 HTTP 破坏性变更、零 AI 助手业务逻辑修改）：`expectedSkill`（精确校验 `assistant_e2e` 路由技能如 `guardrail_refusal`）、`expectedErrorClass`（校验 `web_extract` 负向拦截探针如 `forbidden` 与 `empty_shell`，按预期拦截即判通过，意外放行判失败）、`expectNoDelta`（校验 `preference_extract` 零幻觉中性对话，任一字段非空即判失败）。
     - 在 `internal/admineval/golden` 固化版本化 24 题全链路黄金评测集（12 题 `assistant_e2e` 覆盖 T0 闲聊、Prompt 注入护栏、只读拒绝对写操作、T1 目录与多区实时价、T2 官网优先时效、T2 多源攻略、T2 社区玩家评价口碑以验证 `SourceForum` 召回、T2 站外游戏联网回落、T3 预算平台硬约束、T4 深度搜索；4 题 `kb_recall` 覆盖 LightRAG `mix`/`hybrid`/`local`/`global`；4 题 `web_extract` 覆盖官网正文/定向摘录/Cloudflare `empty_shell`/私网 SSRF `forbidden`；4 题 `preference_extract` 覆盖多维偏好/负向排除/多平台偏好/零幻觉中性对话），每题具备稳定 `case_key`（`golden-*`）并通过 `entity.ValidateAndNormalizeCase` 校验。
  3. **容器内真模型基线评测 CLI（`cmd/eval-live`）**：
     - 通过 `internal/storage`（连接池上限 `MaxOpenConnections=4, MaxIdleConnections=2`）完整对齐生产 `UnifiedAssistant`（含 `WorkingState`、`CorrectiveReplan`、`ReActDeepSearchAgent`+`DeepSearchExecutor`、`fastNaiveChain`、`tavilyFallbackChain`、`steamPriceClient`）、`knowledge.Service`、`webfetch.ChainFetcher`、`PreferenceExtractorNode`、`EinoJudgeRunner`（`structuredModelName`）及 `admineval.Service`（显式配置 `BatchOverallTimeout=600s`，不启动后台协程、不调用 `RecoverStaleRuns`，零绕过 HTTP 鉴权、保持 `GenerateDiagnostic` 严格只读 `UserID=0`/`SessionKey=""`）。
     - 支持 `--seed`（预查 `ListCases` + 捕获 `ErrConflict` 按 `case_key` 幂等补齐，不覆盖管理员手动编辑）、`--run-offline`、`--run-live`（经 `planLiveBatches` 按类型拆批，将 `deepSearch=true` 独立小批且每批严格满足 `len<=10`、`deepSearch<=3`）、`--case-type`、`--enable-judge`（默认 `false`）、`--label` 与 `--json` 结构化诊断摘要输出，所有批次直接落库 `eval_run`/`eval_run_item` 供 `/admin/eval` 可视化与对比。
  4. **容器构建集成与上线后顺序执行**：在 `Dockerfile` 并列编译 `/ingest-community` 与 `/eval-live`（同既有 `/ingest-steam` 模式）；待用户批准合并部署至杭州 ECS 后，**严格先执行社区导入并验证 `/api/community/posts` 非空，再执行 24 题黄金基线实跑（含 `LLM-as-a-Judge`）**，产出诊断报告与下一阶段链路优化建议清单。
- **不做**：本次变更不修改 AI 助手/检索/Prompt/路由/Triage/WebFetch 任何线上推理业务逻辑（链路优化须等实测报告产出并经用户确认后另开独立 Spec）；不新增 PostgreSQL 迁移；不改动 `/api/admin/eval/*` 或 `/api/community/*` HTTP 路由、鉴权与前端；不架设 ECS 代理或定时爬虫守护进程；不造假评论/点赞/收藏；不把抓取的大体积 JSON 文件提交进 Git。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U3|扩展 `internal/ingestion/steam` 抓取 Steam 高赞简体中文玩家评测与官方公告，清洗截断并附来源标注（含公告中文标题前缀）|无法获得真实中文游戏社区评测与公告内容|无更小替代（`R4` 已证实 `store.steampowered.com/appreviews/` 返回 302 且 ECS 直连 Steam 超时）|-|
|I2|USER|U3|提供 `cmd/ingest-community` 支持 `--export` 本地导出与 `--import`（文件/stdin）容器内幂等入库，创建 6 个非管理员不可登录演示作者并游标分页按 `(game_id, title)` 去重写入 45 个游戏板块（约 80–120 篇）|无法在 ECS 无直连 Steam 条件下向 45 个空板块幂等导入帖子|复用 `storage.Bundle` 最小只增用户辅助与既有 `community.Store.CreatePost`，零 Schema 变更|-|
|I3|USER|U2|在 `internal/admineval/golden` 定义 24 题覆盖全链路核心规则（含护栏、只读拒绝、`SourceForum` 口碑、T1/T2/T3/T4、LightRAG 四模式、SSRF/`empty_shell`、L3 零幻觉）的稳定 `case_key` 黄金评测集，并在 `admineval` 现有 JSONB `expected_json` 增补可选 `expectedSkill`/`expectedErrorClass`/`expectNoDelta` 断言|缺少可证伪的全链路测试集（既有评分对 SSRF/空壳反向判失败、对零幻觉与护栏技能无法证伪）|仅扩展向后兼容 JSONB 可选字段，零 Schema 迁移、零 AI 链路修改|-|
|I4|USER|U2|提供 `cmd/eval-live` 通过 `internal/storage` 生产同构装配并复用 `admineval.Service`，支持幂等 `--seed`、离线回放与防超时分批（`<=10` 且 `deepSearch<=3` 独立小批、`BatchOverallTimeout=600s`）真模型实跑（可选 `--enable-judge`）并输出 JSON 诊断摘要|无法在不绕过管理后台鉴权的前提下在线自动化完成 24 题基线实跑并沉淀至 `/admin/eval`|直接复用现有 `admineval.Service` 与 `admineval/repository/runtime`，零重复实现评测逻辑|-|
|I5|REQUIRED|I2 I4 R2|在 `Dockerfile` 并列构建 `/ingest-community` 与 `/eval-live` 二进制，确保零新增容器、零常驻内存增量且可通过 `docker exec` 先社区导入后基线实跑|部署后 ECS 容器内缺少可执行 CLI，无法完成线上社区填充与基线实跑|复用现有 `Dockerfile` 的 `/ingest-steam` 同构构建段|-|
|I6|REQUIRED|I2 I4 R6|在 `internal/storage/storage.go` 增补大小写安全的 `EnsureDemoUser`（`LOWER(user_name)` 校验、`role='user'`、`ON CONFLICT DO NOTHING`、零 session）并保持 Clean Architecture 边界零违规|`cmd/ingest-community` 无法绕开 `Account.Register` 的多余 session 写入或会被迫直连 `pgxpool` 违反架构门禁|在 `storage.Bundle` 增加单方法，零改 `account` HTTP 契约|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|`internal/ingestion/steam` 能稳定解析 Steam 社区简体中文评测 HTML 与官方公告 JSON，清洗 HTML/BBCode、过滤 `<45` runes 短评/空壳噪音、裁剪满足 `community/entity.PostDraft.Normalize()` 约束并附清晰来源标注（评测标注 + 官方公告中文标题前缀与来源标注）；单款游戏抓取失败仅记录告警并继续其余游戏|
|AC2|I2 I6|`cmd/ingest-community` 支持 `--export` 写出结构化 JSON 与 `--import`（文件或 `-` stdin）幂等导入：创建非管理员演示账号（`role='user'`、随机 bcrypt 哈希、零 session、按 `LOWER(user_name)` 拒绝覆盖既有管理员或非 `user` 账号）、校验 `draft.Normalize()` 并精准绑定 `game:<id>` + 至多 1 个启用官方频道（`position IN (1,2)`）、游标分页按 `(game_id, title)` 幂等跳过重复帖，且重复导入产生 0 条重复数据|
|AC3|I3|`internal/admineval/golden.DefaultCases()` 返回恰好 24 题（12 `assistant_e2e` + 4 `kb_recall` + 4 `web_extract` + 4 `preference_extract`），全部通过 `entity.ValidateAndNormalizeCase` 校验、`case_key` 唯一且覆盖全部核心规则（含护栏 `expectedSkill=guardrail_refusal`、只读写操作拒绝、`SourceForum` 社区评价、T1 价格、T2 官网优先、T3 硬约束、T4 深度搜索、LightRAG 四模式、SSRF `expectedErrorClass=forbidden`、`empty_shell` `expectedErrorClass=empty_shell`、L3 `expectNoDelta=true` 零幻觉）；`admineval.Service` 正确执行 3 项可选 JSONB 断言且向后兼容既有评测用例|
|AC4|I4|`cmd/eval-live` 生产同构装配并复用 `admineval.Service`（连接池 `MaxOpen=4, MaxIdle=2`、`BatchOverallTimeout=600s`、不启后台任务/不调 `RecoverStaleRuns`）：`--seed` 经预查 + `ErrConflict` 幂等写入不覆盖既有自定义修改；`--run-live` 按类型与 `deepSearch` 独立拆批确保每批严格满足 `len<=10` 且 `deepSearch<=3`；支持 `--case-type` 过滤与 `--enable-judge`（默认 `false`）透传；所有批次结果落库 `eval_run`/`eval_run_item` 并输出 JSON 诊断摘要|
|AC5|I5 I6|`Dockerfile` 成功构建 `/xiaolanhe`、`/ingest-steam`、`/ingest-community`、`/eval-live`（四二进制 `GOOS=linux` 交叉编译通过），`deploy/docker-compose.ecs-2g.yml` 零改动（5 容器与 `mem_limit` 未变），`make architecture`、`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿|
|AC6|I2 I4 I5|合并部署至杭州 ECS 后，按严格顺序执行：① 本地 `--export` → ECS `--import -` 退出码 0 且 `GET /api/community/posts` 确认填充约 80–120 篇真实 Steam 评测/公告帖后；② 执行 `eval-live --seed --run-offline --run-live --enable-judge --label baseline-v1 --json` 完成 24 题基线实跑，产出真实诊断报告（含 Judge 分、各环节失分与优化清单），且 `xiaolanhe` 保持 `restarts=0`、`oom=false`、内存 `< 192MiB`|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|本地 `httptest` 模拟 Steam 社区评测 HTML（含推荐/游玩时长/短评噪音/特殊字符）与 `ISteamNews` JSON（含英文公告与单款游戏 500 错误）|调用 `FetchTopChineseReviews` 与 `FetchCommunityBundle`|过滤短评噪音、清洗 HTML/BBCode、生成符合 `PostDraft.Normalize()` 且带来源标注与公告中文标题前缀的帖子草稿；异常游戏被优雅跳过不中断其余条目|
|S2|AC2|真实 PG17 测试库（含既有游戏、官方频道、既有大小写变体 `Admin` 账号）与 `--export` 产出的导入 JSON（含单板块多帖）|先测试 `--export` 写出 JSON 与 `--import -`（stdin）离线往返；再在 PG17 实库连续两次执行导入并测试 `EnsureDemoUser` 遇既有 `Admin` 拒绝|首次创建非管理员演示账号（0 条 `user_session`、`Admin` 未变）并写入帖子及 `game:<id>`+官方频道关联；第二次经游标分页全部命中 `(game_id, title)` 幂等跳过，总帖数与账号数不变|
|S3|AC3|离线单测环境与桩 Runner|调用 `golden.DefaultCases()` 执行 `ValidateAndNormalizeCase` 校验与分类统计；在 `admineval/usecase` 测试 `expectedSkill`、`expectedErrorClass`（`forbidden`/`empty_shell` 及意外放行判失败）与 `expectNoDelta`（空增量通过、任意幻觉增量判失败）|总数=24（12/4/4/4）、`case_key` 全部唯一且以 `golden-` 开头；3 项新增 JSONB 断言均具备正/反例可证伪性且既有测试零回归|
|S4|AC4|内存/桩 `admineval.Store` 与 `admineval.Service`|测试 `--seed` 重复执行（含已存在 `ErrConflict`）、`planLiveBatches` 对合成边界输入（含 `>=4` 题 `deepSearch=true` 与 `>10` 题普通用例）的切分、以及 `--case-type` 与 `--enable-judge` 透传|重复 `--seed` 零重复创建且不覆盖自定义项；每批严格满足 `len<=10` 且 `deepSearch<=3`；`--case-type` 与 `--enable-judge` 精准生效；JSON 摘要含批次通过率、延迟与失败明细|
|S5|AC5|当前工作区全量代码|执行四二进制 `CGO_ENABLED=0 GOOS=linux go build`、`make architecture`、全量 Go `-race`、`make pr-check BASE_REF=origin/master`、`make spec-check` 与 Compose 零改动核验|全部退出码 0，零 Clean Architecture 违规，`Dockerfile` 覆盖 4 二进制，5 容器与 `mem_limit` 未变|
|S6|AC6|PR 合并并触发杭州 ECS 自动部署完成|① 本地 `--export` 生成 45 款游戏 Steam 社区包；② 管道导入 ECS `./ingest-community --import -` 并验证 `GET /api/community/posts` 非空；③ 执行 `./eval-live --seed --run-offline --run-live --enable-judge --label baseline-v1 --json`|步骤 ② 退出码 0 且线上社区填充约 80–120 篇真实帖覆盖活跃板块；步骤 ③ 完成 24 题离线+真模型（含 Judge）实跑并产出完整诊断报告与优化建议；容器 `restarts=0`、`oom=false`、`MEM < 192MiB`|
