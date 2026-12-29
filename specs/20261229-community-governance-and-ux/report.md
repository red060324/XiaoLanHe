# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|10|新增 `migrations/postgres/009_community_governance.sql`（含 `lock_timeout='5s'` 与 6 条独立幂等约束）、`entity` `PostAttribution`/`AdminPostUpdate`/`ImportPostMeta`、`usecase` 管理接口与单帖向量入队、`postgres/store.go` 管理读写与 `ListReplies` 联表隔离修复、`entry/http.go` 全组 `no-store` 与 `/api/admin/community/posts*` 路由及 `governance_test.go`|
|E2|T2|DONE|4|统一 `store.go` 与 `recommend.go` 三路召回搜索谓词为 `strpos` 并关联 `game.name`/`slug`/`aliases` 与 `summary`；标准列表搜索切偏移分页并拆分 `TestServiceListPosts` 键集/偏移用例；`RankAndRerank` 按 `PrimaryMatch` 分层（`pinned -> primary -> secondary`）消除高热正文偶提插队，补齐 `forum_integration_test.go`|
|E3|T3|DONE|6|更新 `internal/ingestion/steam/cleaner.go`（显式成对单字母标签与严格属性白名单、保留 `[T]`/`[W][A][S][D]`/`[I]`/`[P]`/`[i want a refund]` 与 `[expand]` 正文、剥离占位符与 `[url="..."]` 引号）、`community.go`（千分位时长、`maxlength=0` 与段落截断、稳定原评直链与哈希 `source_ref`、防书名号套娃、取消机械打标）及 `cmd/ingest-community/main.go`（`--status` 默认 `hidden` 与非法退出码 2、非删除态双重去重与并发冲突归跳过）|
|E4|T4|DONE|7|更新 `frontend/xiaolanhe-web/src/lib/markdown.tsx`（`<hr>`、行内代码优先与 ASCII 裸外链、`formatPostExcerpt`、`toSafeHttpUrl`/`toSafeHttpsUrl`）、`api.ts`、`CommunityPage.tsx`（`.page-stage` 滚动恢复与 `preventScroll` 焦点、`initialPost`/详情切筛选归零、原创与转载/游戏方公告结构化署名）、`styles.css` 与 `community-v3.css` 及单测|
|E5|T5|DONE|7|更新 `adminRoute.ts`（第 7 项 `posts`「内容管理」）、`AdminWorkspace.tsx`、`AdminTools.tsx`，新增 `AdminCommunityPostsPage.tsx`/`AdminCommunityPostsPage.css` 及 `AdminCommunityPostsPage.test.tsx`/`AdminCommunityPostsGate.test.tsx`，更新 `AdminWorkspace.test.tsx`|
|E6|T6|DONE|11|本地全仓门禁 11 项全部通过（`make fmt-check`、`make vet`、`make architecture`、`make test`、`make eval`、`make postgres-static`、8 包 `-race`、`make web-test`、`make web-build`、`make pr-check BASE_REF=origin/master`、`make spec-diff`）|
|E7|T7|TODO|0|待用户单独批准合并与生产部署后执行|
|E8|V1|PASS|4|隔离 PostgreSQL 17 实测 `TestEmbeddedPostgresMigrationsPresentAndNonEmpty`、`TestPostgresMigrationIntegration`、`TestCommunityUpgrade` 与 `TestCommunityGovernanceMigrationAndConstraints`（全新空库与 `001`–`008` 升级库独立建库，幂等复跑、6 条 CHECK 约束、双空 `source_ref` 共存、6 并发同 `source_ref` 竞争、软删重导、旧列读写回退兼容，0 SKIP）|
|E9|V2|PASS|18|Go 单元/HTTP 契约测试（`internal/community/{entity,usecase,entry,presenter}`，含 401/403/Origin 403/全组及 `channels?view=manage` `no-store`/越界字段 400/已删 404/超时 504）与隔离 PG 17 `TestCommunityGovernanceAdminAndIsolation` 真实管理读写（`#ID`/别名/来源筛选翻页与受保护列零改动）全部通过|
|E10|V3|PASS|5|隔离 PG 17 `TestCommunityGovernanceAdminAndIsolation` + `TestForumAdapterAliasSearchAndHiddenIsolationPostgres` 实测 `published`/`hidden` 切换对公开列表/详情/三路召回/话题/`ForumAdapter`/`ListComments` 与 `ListReplies`（仓储 + HTTP `?rootId=` 三类反例均 404）完全隔离，单帖向量入队计数与 `enqueuer == nil` 均符合预期|
|E11|V4|PASS|6|隔离 PG 17 `TestCommunityGovernanceSearchRanking` 与 `TestForumAdapterAliasSearchAndHiddenIsolationPostgres` 实测中文别名（`星露谷物语`/`杀戮尖塔`）、大小写、`slug`、`summary`、`%`/`_` 字面匹配；`latest`/`hot`/`recommend`（三路召回全执行）与 `ForumAdapter` 均把目标游戏主命中排在高热精华正文偶提之前，连续小页翻 >=4 页零漏重，畸形与跨模式游标返 400|
|E12|V5|PASS|10|`go test -v -race -count=1 ./internal/ingestion/steam ./cmd/ingest-community`（隔离 PG 17）：`steam` 7 项测试（含千分位 `1283.9`、按键与 `[expand]` 保留、4 条复用路径回归、`maxlength=0` 段落截断、稳定 `source_ref`）+ `ingest-community` 3 项测试（`--status` 非法退出码 2 零写库、默认 `hidden` 隔离、改题后 `source_ref` 去重、空键存量隐藏标题兜底、删后重导与 5 并发竞争 `Imported=1 Skipped=4 Failed=0`）全绿（0 SKIP）|
|E13|V6|PASS|24|`npm --prefix frontend/xiaolanhe-web test -- src/lib/markdown.test.tsx src/components/CommunityPage.test.tsx`：4 项 Markdown/安全 URL/摘要剥离测试 + 20 项社区展示/转载与游戏方公告署名/无「已获转载许可」测试全部通过|
|E14|V7|PASS|7|隔离真实前后端联调 Headless Chrome（本地 Go 服务 + 隔离 PG 17 + 生产 `dist` 构建；模拟移动与桌面视口，非真机）：7 视口 `320/375/390/639/641/768/1440px` 全通过，均满足 `actualInnerWidth === requestedWidth`、`scrollWidth <= actualInnerWidth`、作者栏 `metaWidth >= 193px`、作者/日期与分区按钮矩形相交数 `0`、卡片长标题 3 行收束、7 个详情交互控件 `elementFromPoint` 无遮挡可达|
|E15|V8|PASS|4|隔离真实前后端联调 Chrome（375px 与 1440px 模拟视口）：列表 `.page-stage.scrollTop` `480 -> 0 -> 480` 且焦点回到源卡片（`data-post-card-id="8"`）并保留筛选；真实 `游戏库 -> 游戏详情 -> 相关社区讨论`（`initialPost`）`0 -> 0`；详情内点话题归零 `0`；Vitest 补齐快切竞态、删帖安全与切换账号清快照测试全绿|
|E16|V9|PASS|20|Vitest 19 项（`AdminWorkspace.test.tsx` 13、`AdminCommunityPostsPage.test.tsx` 5、`AdminCommunityPostsGate.test.tsx` 1，覆盖 7 项工具、防开放重定向、未保存切帖确认、草稿保留、失败恢复、`AbortController`、单帖锁、401/403 降权阻断清空与无 `I9` 控件）+ 隔离真实前后端 Chrome 实联（双入口登录回跳与主站菜单、真实 PG 编辑刷新持久化、一键发布/隐藏与公开社区别名搜索实时联动、0 条空态重置、`375/900/901/1440px` 零溢出与抽屉/键盘可达）全绿|
|E17|V10|PASS|78|`make fmt-check`、`make vet`、`make architecture`、`make test`（78 个 Go 包 PASS）、`make eval`、`make postgres-static`（5 包 PASS）、8 包 `-race`、`make web-test`（20 文件 197 项 PASS）、`make web-build`（入口包 `312951/512000` bytes）、`make pr-check BASE_REF=origin/master`（含 32 项 workflow 测试与 9 项 Graphiti 测试）与 `make spec-diff` 全部退出码 0；合并后 PG 17 实测总计 21 PASS / 0 SKIP|
|E18|V11|TODO|0|待获单独批准合并并部署杭州 ECS 后执行只读生产基线与真实管理员 `/admin/posts` 验收|

## 变更与验证

- **基线与分支**：基于 `origin/master`（`9556ceaea929bc552839e649aed3639137b070a7`），工作分支 `feat/community-governance-and-ux`。
- **范围与约束核对**：`make spec-diff` 与最终 diff 确认全部改动严格落在 `migrations/postgres`、`internal/community`、`internal/ingestion/steam`、`cmd/ingest-community`、`internal/assistant/agent/eino`（仅测试）与 `frontend/xiaolanhe-web`；未修改知识库条目、AI 配额参数、只读助手工具集或 `adminops` 模块；三篇社区原创稿未进入生产代码；未触碰任何线上生产数据。
- **隔离真实环境执行记录**：
  - 隔离 PostgreSQL 17 + pgvector 集成测试（`XLH_POSTGRES_TEST_DSN` 与 `XLH_COMMUNITY_EMPTY_TEST_DSN` 均非空前置校验，每项测试独立临时数据库）：`go test -v -count=1 ./migrations/postgres ./internal/adapter/postgres ./internal/community/repository/postgres ./internal/assistant/agent/eino ./cmd/ingest-community` -> **21 PASS / 0 SKIP**；叠加 `internal/ingestion/steam` 与 `cmd/ingest-community` `-race` 实测全部通过。
  - 隔离真实前后端多视口浏览器联调（本地 Go Hertz 服务 + 隔离 PostgreSQL 17 + `frontend/xiaolanhe-web/dist` 生产包 + Headless Chrome CDP，模拟移动与桌面视口，非真机）：V7（7 视口）、V8（375px/1440px 滚动恢复与 `initialPost` 旅程）、V9（双入口、真实库 CRUD 刷新持久化、公私同步、空态、抽屉与键盘）全部通过。
- **明确排除项与复测条件**：
  - 未对公网 Steam 站点执行实网大规模抓取，以确定性本地 `httptest` 夹具验证；*复测条件*：后续真实运行 `--export` 或 Steam 页面改版时抽样 2–3 款游戏实网核对导出 JSON。
  - 未执行 `make redis-live` 与 `make rocketmq-live`（本轮未修改 Redis 适配器与 RocketMQ 链路）；*复测条件*：后续若改 `internal/community/repository/redis` 或推荐缓存键须补跑。
  - 未调用付费大模型或写入生产库；*复测条件*：仅在用户单独批准的发布或付费测试窗口执行。
  - 未在真机 iOS Safari / Android Chrome 物理设备实测（本地自动化均为模拟移动视口）；*复测条件*：生产上线后在真机 375/390px 抽检长游戏名转载帖详情与滚动返回。

## 发布与风险

- **当前状态**：`PRE_MERGE` 阶段 `T1`–`T6` 与 `V1`–`V10` 已全部完成并通过，规格状态切换为 `READY`；合并前将单独提交 PR 并核验 GitHub Actions `verify` 对当前 HEAD 全绿。
- **未授权事项**：合并 PR、生产 ECS 部署（`T7`/`V11`）、处置线上 125 篇存量导入帖及发布三篇原创稿均尚未获准，待用户另行明确授权。
- **回退与残余风险**：`009_community_governance.sql` 仅追加带默认值列与索引并带 `lock_timeout = '5s'`，已在 `V1` 证实对 `001`–`008` 旧二进制读写完全向后兼容，生产发布前将记录上一版 ACR 镜像摘要与 tag 作为无损回退锚点。保留债务包括线上 125 篇存量帖逐篇转载许可人工核实与状态切换（U5）、三篇原创稿另案推进（U7）、既有 `adminops` 30s 缓存口径（R22/R43）及真机字体换行抽检（I8）。
