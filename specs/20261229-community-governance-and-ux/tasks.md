# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC5 AC7|V1 V2 V3|新增 `009_community_governance.sql`（含 `lock_timeout` 与 6 条独立幂等约束）向后兼容迁移与 schema 校验；实现 `PostAttribution`/`AdminPostUpdate`/`ImportPostMeta` 领域模型、Postgres 管理读写（含 `#ID` 查询）与 `ListReplies` 隐藏帖/隐藏根评论隔离修复、`Service` 管理用例与单帖向量入队、`/api/admin/community/posts*` 路由与全组（含 `channels?view=manage`）`Cache-Control: no-store` 及隔离库/契约测试|
|T2|PRE_MERGE|AC3|V4|统一 `store.go` 与 `recommend.go` 三路召回搜索谓词支持关联游戏名/slug/中文别名与 `summary`，替换未转义 `LIKE` 为 `strpos`，实现标准列表偏移分页与 `recommend` 三路召回+`RankAndRerank` 主命中分层排序（同步拆分 `TestServiceListPosts` 键集/偏移用例），补齐含高热偶提反例与 `ForumAdapter` 真实库集成测试|
|T3|PRE_MERGE|AC4|V5|修复 `internal/ingestion/steam`（千分位时长、显式成对/属性白名单 BBCode 保留 `[T]`/`[W][A][S][D]`/`[I]`/`[P]`/`[i want a refund]` 与 `[expand]` 折叠正文、块级换行与占位符清理、`maxlength=0` 与段落截断、稳定原评直链与确定性 `source_ref`、防书名号套娃与取消机械打标）及 `cmd/ingest-community`（`--status` 默认 `hidden`/非法退出码 2、非删除态 `source_ref`+标题双重去重及并发冲突归跳过），补齐 4 条复用路径与集成测试|
|T4|PRE_MERGE|AC1 AC2|V6 V7 V8|修复社区前台展示与交互：`SafeMarkdown` 分隔线与行内代码优先的 ASCII 安全外链、卡片结构化摘要与安全纯文本剥离、原创与转载/游戏方公告清晰署名、窄屏作者栏/转载栏防重叠与长标题 3 行收束、`CommunityPage` `.page-stage` 滚动归零/普通返回恢复位置与 `preventScroll` 焦点/`initialPost` 与详情内切筛选归零及账号切换/删帖竞态处理，完成 Vitest 与多视口隔离浏览器实联验证|
|T5|PRE_MERGE|AC6|V9|在管理后台新增 `/admin/posts`「内容管理」页与前端 API（状态/来源/中文别名与 `#ID` 筛选、分页、完整只读正文查看、U6 限定字段编辑、一键发布或隐藏与编辑面板/单状态列表同步、未保存切帖确认、草稿保留、空态/加载失败恢复、竞态取消、单帖锁与鉴权失效清空），更新 `adminRoute.ts`/`AdminWorkspace.tsx`/`AdminTools.tsx` 与单测及隔离前后端实联验证|
|T6|PRE_MERGE|AC7|V10|执行本地可确定性闭环的全仓门禁（`make fmt-check`、`make vet`、`make architecture`、`make test`、`make eval`、`make postgres-static`、改动与助手包竞态测试、`make web-test`、`make web-build`、`make pr-check BASE_REF=origin/master` 与 `make spec-diff` 追溯检查），确认全绿后按交接规范开 PR 并在合并前单独核对 GitHub Actions `verify` 全绿（不自动合并或部署）|
|T7|ROLLOUT|AC1 AC2 AC3 AC5 AC6 AC7|V11|在用户额外明确批准合并与部署后，先记录上一版 ACR 镜像回退锚点与生产基线备份校验和，合并部署后核对镜像摘要、`009` 单次迁移、125 篇存量聚合校验和零变动、`/healthz` 与 `/readyz` 200、公网只读展示/中文别名搜索与匿名 401+`no-store` 及真实管理员 `/admin/posts` 验收，记录上线证据|

## 执行顺序与依赖

1. `T1` 先行落地数据模型、兼容迁移与后端治理/隔离契约（`T2`、`T3`、`T5` 均复用 `009` 新增列与接口契约）。
2. `T2`（搜索修复）、`T3`（采集与清洗修复）与 `T4`（前台展示与交互修复）可在 `T1` 契约稳定后并行推进；`T5`（后台内容管理页）依赖 `T1` 管理接口并在联调阶段联合校验 `T2` 中文别名搜索。
3. `T6` 在 `T1`–`T5` 全部通过窄测试与隔离实联后执行全部本地 `PRE_MERGE` 门禁，达成 `READY` 后开 PR；PR 打开后的远端 GitHub Actions `verify` 全绿作为合并前外部交接门禁单独核验汇报，不与 `PRE_MERGE` 报告形成二次提交循环。
4. `T7` 仅在 PR 远端门禁通过且获得用户额外合并/部署授权后执行；生产上线后 125 篇存量帖的逐篇审核与三篇原创稿发布均由用户另行操作或另案推进，不作为本轮 `T7` 自动写入动作。
