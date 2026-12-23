# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|关于测试你帮我测一下呗？？就是我们链路里关键的几处以及对应规则，这里应该能有测试集什么的吧？这里怎么做你帮我弄一下，然后根据测试结果可以进行我们链路一些地方的优化；还有我觉得你是不是也可以爬一些帖子啥的？把我们的社区的填充一下|用户请求 2026-12-23|
|U2|AI 链路评测与优化选择：建 20-24 题全链路黄金测试集并在线实跑（含 LLM-as-a-Judge），输出诊断报告与优化方案|用户多选确认 2026-12-23|
|U3|社区内容填充选择：抓取 Steam 公开高赞中文评测 + 官方公告，给站内 45 个游戏板块铺约 80-120 篇帖子（配独立演示作者账号）|用户多选确认 2026-12-23|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|internal/admineval/usecase/service.go#L370-L435|已上线的 `/admin/eval` 模块提供 `RunOfflineSuite` 与 `RunLive`（单批最多 `MaxLiveBatchCases=10`、`deepSearch<=3`、单活原子锁、支持 `assistant_e2e`/`kb_recall`/`web_extract`/`preference_extract` 与可选 `LLM-as-a-Judge`），结果统一落库 `eval_run`/`eval_run_item`|生产 HTTP `/api/admin/eval/*` 需要管理员 Cookie，不能绕过鉴权；需遵循现有 `cmd/ingest-steam` 模式提供容器内 CLI 直接复用 `admineval.Service`|
|R2|git|Dockerfile#L14-L28|生产镜像已支持并列构建多个 Go CLI 二进制（`./xiaolanhe` 与 `./ingest-steam`）并由同一运行容器环境变量驱动，无需新增容器或读取 `.env`|新增 CLI 二进制体积极小且按需一次性执行，不增加常驻进程 `192m` 内存占用|
|R3|git|internal/ingestion/steam/roster.go#L12-L61|站内默认目录已收敛为 45 款 Steam 旗舰游戏（含 18 款 `KnowledgeTier: true` 与 27 款普通游戏），且 `internal/ingestion/steam/cleaner.go` 已提供 HTML/BBCode 到 Markdown 清洗与单行安全截断|2026-12-23 线上只读验证：杭州 ECS `GET /api/community/posts?limit=20` 返回空列表，全部 45 个游戏板块 `postCount=0, replyCount=0`|
|R4|git|internal/ingestion/steam/client.go#L130-L160|`internal/ingestion/steam` 已封装 `ISteamNews/GetNewsForApp` 官方公告抓取与清洗，尚无 Steam 玩家中文高赞评测抓取与社区发帖导入能力|2026-12-23 网络实测：杭州 ECS 访问 `store.steampowered.com` 与 `api.steampowered.com` 均 15s 超时；本地开发机访问 `steamcommunity.com/app/<appid>/reviews/?browsefilter=toprated&l=schinese&filterLanguage=schinese` 与 `api.steampowered.com/ISteamNews/GetNewsForApp/v2` 均返回 HTTP 200（`store.steampowered.com/appreviews/` 返回 302 跳转），因此抓取端需支持本地导出 JSON、ECS 容器导入 JSON 两阶段模式|
|R5|git|internal/community/repository/postgres/store.go#L101-L132|`community/repository/postgres.Store.CreatePost` 在单事务内写入 `community_post`（含 `hot_score`）、`community_post_channel`（支持 `game:<id>` 与 `official:<id>`）和 `community_event`，无需改动 PostgreSQL Schema|受 `community/entity/community.go#L112-L120` 约束：标题 1–160 runes、正文 1–10000 runes、话题最多 5 个且单项 `<= 24` runes|
|R6|git|internal/storage/storage.go#L152-L170|`storage.Bundle.SeedDemo` 已采用 `INSERT INTO user_account ... ON CONFLICT (user_name) DO UPDATE` 创建账户；导入社区演示作者时应限定 `role = 'user'` 且写入随机不可登录 bcrypt 哈希，严禁授予 `admin` 权限|去重需按 `(game_id, title)` 检查已发布帖子，避免重复执行导入脚本产生重复帖子|
|R7|git|internal/assistant/usecase/unified.go#L170-L220|`UnifiedAssistant.GenerateDiagnostic` 已实现严格只读隔离（强制 `UserID: 0`, `SessionKey: ""`），返回 `Tier`/`SkillID`/`EvidenceCount`/`CitableEvidenceCount`/`SourceCounts`/`BudgetUsage`|真模型批跑会消耗线上模型与联网搜索额度，应限制为 24 题黄金基准集并顺序分批执行，且仅作为诊断基线；链路代码优化须待实测报告出炉并由用户确认后再另开变更实施|

## 复现与方案权衡

1. **现状与痛点**：
   - `/admin/eval` 工作台已于 PR #25 上线并运行在杭州 2G ECS，但 `eval_case` 目前为空，尚未沉淀一套覆盖全链路关键规则（T0/护栏/T1/T2 官网优先/T3 硬约束/T4 深度搜索、LightRAG 四模式召回、网页抓取/SSRF/空壳、L3 偏好提取）的黄金基准集，也缺少在容器内一键种子化与分批执行真模型基线评测的 CLI 工具。
   - 线上社区 45 个游戏板块当前全部 0 帖 0 回复，既让社区界面空旷，也导致 AI 助手的多源并行检索器中 `SourceForum`（社区论坛召回）完全没有真实帖子可命中。
2. **关键环境约束（实测反证）**：
   - 最初假设可在杭州 ECS 直接抓 Steam 接口，但 2026-12-23 实测证实 ECS 出网访问 `store.steampowered.com` 与 `api.steampowered.com` 均超时，而本地开发机访问 `steamcommunity.com/app/<appid>/reviews/?browsefilter=toprated&l=schinese&filterLanguage=schinese` 与 `api.steampowered.com/ISteamNews/GetNewsForApp/v2` 均稳定返回 HTTP 200 且含高质量中文评测与公告。
   - 因此社区导入工具必须采用「本地 `--export` 抓取清洗输出 JSON + ECS 容器 `--import` 幂等入库」的两阶段架构（同时兼容直连导入用于本地测试）。
3. **最小方案与边界**：
   - 方案仅新增两个只读/幂等 CLI（`cmd/eval-live` 与 `cmd/ingest-community`）及对应业务包（`internal/admineval/golden`、`internal/ingestion/steam/community.go`），在 `Dockerfile` 并列编译打包，**零 Schema 迁移、零生产 HTTP 契约修改、零新增容器、零常驻内存增长**。
   - 替代方案（如在线通过管理后台手动逐条粘贴 24 题、或在 ECS 架设代理直接抓 Steam）操作成本高且引入运维风险，不如版本化 CLI + 导出导入文件可复现、可测试、可对比。
   - 尚无法在改动前证实的事项：24 题在线真模型实测后的具体得分与链路瓶颈，需待部署后执行 `eval-live` 拿到真实诊断数据，再按实测证据向用户提出下一轮链路优化方案。
