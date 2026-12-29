# 设计与边界

## 方案选择与架构合规

本方案严格遵循仓库 Clean Architecture 依赖方向（`Entry -> Presenter -> UseCase -> Entity -> Repository -> External System`），全部后端能力收敛于既有 `internal/community` 与 `internal/ingestion/steam`（及 `cmd/ingest-community`），不引入新服务、新容器或外部搜索引擎，AI 助手继续保持严格只读且不改变 `aiquota` 与知识库规模。

### 计划变更与需求映射

| 计划变更 | 所属模块 | 对应验收 |
|---|---|---|
| `migrations/postgres/009_community_governance.sql` 新增结构化来源/摘要/内部 `source_ref` 列与独立约束索引 | `migrations/postgres` | AC5 AC7 |
| `PostAttribution`、`AdminPostUpdate`、`ImportPostMeta` 及协议/日期/字段校验 | `internal/community/entity` | AC2 AC5 |
| `AdminStore` 与 `ImportStore` 接口、`AdminListPosts`/`AdminGetPost`/`AdminUpdatePost`、`ModeratePost` 单帖向量入队、搜索主命中分层与偏移分页策略 | `internal/community/usecase` | AC3 AC5 |
| `ListReplies` 联表隔离修复、别名与 `strpos` 统一搜索、三路召回主命中优先、管理读写（含 `#ID` 查询）与导入去重 SQL | `internal/community/repository/postgres` | AC3 AC5 AC7 |
| `/api/admin/community/posts*` 路由、全组 `Cache-Control: no-store`、`channels?view=manage` 无缓存头及 DTO 扩展 | `internal/community/entry`、`presenter` | AC2 AC5 |
| `CleanMarkup` 显式配对/属性 BBCode 白名单与块级换行/占位符修复；`community.go` 千分位时长、`maxlength=0`、稳定原评直链与 `source_ref`、取消机械打标 | `internal/ingestion/steam` | AC4 AC7 |
| `--status`（默认 `hidden`，非法退出码 2）与非删除态 `source_ref`+标题双重去重及并发冲突归跳过 | `cmd/ingest-community` | AC4 |
| `SafeMarkdown` 分隔线与安全外链、卡片纯文本摘要、原创与转载/游戏方公告署名展示、滚动保存恢复与窄屏防压字样式 | `frontend/xiaolanhe-web`（Community） | AC1 AC2 |
| `/admin/posts`「内容管理」页、`adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx`、`api.ts` | `frontend/xiaolanhe-web`（Admin） | AC6 |

### 备选方案与否决理由

1. **新增独立 `pending_review` 状态 vs 复用 `status='hidden'`（AC5、AC7）**：选择复用 `hidden`。`community_post` 与所有既有公开查询、部分索引、频道/话题统计、助手 `ForumAdapter` 与 `adminops` 已围绕 `status='published'` 建立；新增枚举会破坏旧镜像回退兼容并扩大 SQL 改造面。
2. **引入外部全文搜索引擎 vs PostgreSQL `strpos` + `game.aliases`（AC3）**：选择 PostgreSQL 原生查询。单机 2 vCPU / 2 GiB ECS 内存受限，社区数据量小，直接关联 `game` 表 `name`/`slug`/`aliases`（含 `community_post_channel` 游戏频道）零额外容器开销且自动惠及助手 `ForumAdapter`。
3. **仅靠 `window.scrollTo` vs `.page-stage` 容器 ref + 窗口兜底（AC1）**：实查 `styles.css#L160-L166` 与 `#L563-L567`，全断点滚动容器均为 `.page-stage`，仅调 `window.scrollTo` 在壳层内无效；因此优先操作 `.page-stage` 并在独立挂载时兜底 `window`。
4. **后台新页面一并开放正文/频道/置顶精华/`review_note`（I9 否决）**：依据 U6 与范围复核结论，严守「查看待审/已发布、修改标题/摘要/话题/转载来源、一键发布或隐藏」最小边界，不引入未确认字段与跨权改写风险。

## 按验收拆分的详细设计

### AC1：窄屏排版、长标题约束与滚动/焦点状态机

- **滚动容器与状态管理**（`CommunityPage.tsx`）：
  - 在 `<section ref={stageRef} className="page-stage community-stage">` 上绑定 `stageRef`。
  - 使用 `feedScrollRef` 保存 `{ scrollTop: number; postId: string } | null`。
  - **列表点击 `openPost(id)`**：先读取当前 `stageRef.current?.scrollTop ?? window.scrollY` 与 `id` 存入 `feedScrollRef`；切换至详情后在布局同步阶段立即将 `stageRef.current.scrollTop = 0`（并兜底 `window.scrollTo(0, 0)`），把焦点移至详情顶部「返回社区」按钮（`focus({ preventScroll: true })`）。
  - **`initialPost` 直达**（游戏库->游戏详情或发帖完成跳转）：清空 `feedScrollRef.current = null`，进入详情同样重置 `.page-stage.scrollTop = 0`（兜底 `window.scrollTo(0, 0)`）。
  - **返回社区 `closePost(options?: { restoreScroll?: boolean })`**：
    - 当 `options?.restoreScroll === false`（详情内点击分区 `selectChannel` 或话题 `handleSelectTopic`）**或** `feedScrollRef.current == null`（含经 `initialPost` 打开长帖向下滚动后点「返回社区」，或账号切换后）时，清空 `feedScrollRef.current = null` 并**显式重置** `stageRef.current.scrollTop = 0`（兜底 `window.scrollTo(0, 0)`），杜绝详情滚动量反向串回列表。
    - 当 `restoreScroll !== false` 且 `feedScrollRef.current` 非空时，列表渲染后恢复 `stageRef.current.scrollTop = saved.scrollTop`（完整保留 `active`、`sortMode`、`selectedTopic`、`searchQuery`、`featured`、`bookmarkedOnly` 与已加载 `posts`），消费快照，并查找 `button[data-post-card-id="${saved.postId}"]` 调用 `focus({ preventScroll: true })`（避免浏览器自动滚动冲掉刚恢复的 `scrollTop`）；若该帖已被删除（如 `removePost()` 后）或不在当前列表，安全跳过焦点设置不抛错。
  - **账号切换与并发竞态**：`changedViewer` 触发列表重置时同步清空 `feedScrollRef.current = null`；快速连续点击打开/返回时由 `detailRequest`/`detailGeneration` 丢弃过期异步回调，确保不重开已关闭详情。
- **响应式作者栏、转载栏与卡片布局**（`styles.css`、`community-v3.css`）：
  - 详情页 `.xlh-post-author-bar` 将头像与 `.xlh-post-author-meta` 包裹为独立 `.xlh-post-author-identity` 组（`display: flex; align-items: center; gap: 10px; min-width: min(220px, 100%); flex: 1 1 220px;`），分区标签放入独立 `.xlh-post-channel-pills` 容器（`display: flex; flex-wrap: wrap; gap: 6px; max-width: 100%;`）。在空间不足或 `max-width: 640px` 下，身份组独占首行（`flex-basis: 100%`），分区标签整组折至第二行，转载来源栏与外链自动换行不溢屏，确保 320/375/390/639/641/768/1440px 视口零横向溢出（`scrollWidth <= innerWidth`）且作者/日期与分区按钮零矩形相交。
  - 列表卡片 `.xlh-post-card-main h2` 限制最多 3 行省略（`display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden;`），避免长标题在窄屏下拉长或挤压元信息。

### AC2：卡片安全摘要、Markdown 渲染与结构化转载署名

- **纯文本摘要剥离**（新增纯函数 `formatPostExcerpt(post)`，零 `innerHTML`）：
  - 若 `post.summary?.trim()` 非空，直接展示 `post.summary.trim()`。
  - 否则对 `post.content` 逐行剥离 Markdown 语法：移除围栏代码标记 ```` ``` ````、水平分隔线行（`---`/`***`/`___`）、行首 `#` 标题符、引用前缀 `>`、列表前缀 `- ` / `* ` / `1. `，将 `[text](https://...)` 链接语法转为纯文本 `text`，剥离粗斜体/行内代码包裹符（`**`、`__`、`*`、`` ` ``），合并连续空白后以纯 React 文本节点输出（原始 HTML 标签仅按纯文本转义不执行）。
- **`SafeMarkdown` 扩展**（`frontend/xiaolanhe-web/src/lib/markdown.tsx`）：
  - 块级新增水平分隔线识别：`^\s*(?:---+|\*\*\*+|___+)\s*$` -> `<hr key={...} className="xlh-md-hr" />`（段落循环遇分隔线亦终止）。
  - 行内匹配优先级：**行内代码 `` `[^`]+` `` 最先匹配**（确保代码片段内 URL 保持纯文本不转为链接），其后依次匹配加粗 `**...**`、Markdown 链接 `[label](https://...)`、裸 URL 与斜体 `*...*`。
  - 协议安全校验 `toSafeHttpUrl(raw)`：使用 `new URL(raw)` 严格校验 `protocol === 'http:' || protocol === 'https:'` 且非协议相对 `//`，拒绝 `javascript:`、`data:`、`vbscript:`、`file:` 等全部危险协议（非法链接降级为普通纯文本，不渲染 `<a>`）。
  - 裸 URL 仅匹配 ASCII 合法 URL 字符集 `https?://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`（避免紧跟其后的中文字符如 `详见https://...点击` 被吞入 `href`），再剥离尾部非 URL 闭合标点（`）`、`)`、`】`、`]`、`》`、`>`、`。`、`、`、`；`、`，`、`.`、`,`、`!`、`?`、`"`、`'`）并作为紧随文本保留；合法链接渲染 `<a href={safe} target="_blank" rel="noopener noreferrer" className="xlh-md-link">`。
- **结构化转载署名展示**（`CommunityPage.tsx`）：
  - `contentOrigin === 'original'` 或旧接口缺省 `contentOrigin`：维持既有作者头像 + `author.displayName` + `createdAt` 样式。
  - `contentOrigin === 'repost'`（显示类型标签「转载」）或 `'official_notice'`（显示类型标签「游戏方公告」，避免「官方公告」引起平台官方或授权歧义）：
    - 列表卡片头部展示结构化来源名（`post.sourceName` 或回退「转载内容」/「游戏方公告」）；日期处若有 `post.sourcePublishedAt` 显示 `原发于 YYYY-MM-DD`，否则显示 `整理于 <createdAt>`（绝不把入库日标作原发日）；副信息标注 `整理：<author.displayName>`。
    - 详情页头部及来源栏展示来源类型标签、来源名、`原发于 YYYY-MM-DD`（或 `整理于 ...`）、`站内整理：<author.displayName>`；**仅当** `post.sourceUrl` 通过严格 `https://` 校验（`toSafeHttpsUrl`，拒绝 `http://` 与 `javascript:`）时，展示可点击链接「查看原文 ↗」（`target="_blank" rel="noopener noreferrer"`）。页面绝不渲染「已获转载许可」「官方授权」等文案。

### AC3：社区中文游戏别名搜索、主命中优先与通配符安全

- **统一搜索谓词**（`internal/community/repository/postgres` 内部复用 `primarySearchMatchSQL` 与 `bodySearchMatchSQL`）：
  - 取代 `store.go#L72` 的双字段 `strpos` 与 `recommend.go#L71,#L112,#L134` 的未转义 `LIKE`：
    - **高优先主命中** `primarySearchMatchSQL(qParam)`：
      - `strpos(lower(p.title), lower($q)) > 0`
      - OR `g.id is not null and (strpos(lower(g.name), lower($q)) > 0 or strpos(lower(g.slug), lower($q)) > 0 or exists(select 1 from jsonb_array_elements_text(coalesce(g.aliases, '[]'::jsonb)) a where strpos(lower(a), lower($q)) > 0))`
      - OR `exists(select 1 from community_post_channel m join game cg on cg.id = m.game_id where m.post_id = p.id and (strpos(lower(cg.name), lower($q)) > 0 or strpos(lower(cg.slug), lower($q)) > 0 or exists(select 1 from jsonb_array_elements_text(coalesce(cg.aliases, '[]'::jsonb)) a where strpos(lower(a), lower($q)) > 0)))`
    - **次优先摘要/正文命中** `bodySearchMatchSQL(qParam)`：`strpos(lower(p.summary), lower($q)) > 0 or strpos(lower(p.content), lower($q)) > 0`。
    - 整体匹配：`($q = '' or (<primarySearchMatchSQL> or <bodySearchMatchSQL>))`，全部使用 `strpos`，`%` 与 `_` 按字面字符匹配。
- **全排序路径主命中优先与分页一致性**：
  - **标准排序（`latest`/`hot`/`featured`/`bookmarked`，`service.go` + `store.go`）**：
    - 当 `query != ""` 时，`useOffset = true`（`store.go` 同步将 `useCursor` 条件更新为 `!filter.Bookmarked && filter.Sort != entity.SortHot && filter.Sort != entity.SortFeatured && filter.Query == ""`），在 `ORDER BY` 中位于 `p.is_pinned DESC` 之后加入 `(CASE WHEN <primarySearchMatchSQL> THEN 0 ELSE 1 END) ASC`，再接原排序（`hot_score`/`created_at`/`id`）。
    - 当 `query == ""` 时，完全保留原有键集/偏移分页行为；同步将 `service_test.go` 的 `TestServiceListPosts` 拆分为无 `Query` 键集游标测试与带 `Query` 偏移分页测试，保留回归覆盖。畸形游标或把无 `Query` 时间游标传给有 `Query` 偏移模式（及反向）均返回 `ErrInvalidInput`（HTTP 400）。
  - **推荐排序（`sort=recommend`，`recommend.go` 仓储 + `usecase/recommend.go`）**：
    - `RecallSemanticPosts`/`RecallAffinityPosts`/`RecallExplorePosts` 全部换用同一 `searchMatchSQL`，且在 `filter.Query != ""` 时：
      1. SQL `ORDER BY` 将 `(CASE WHEN <primarySearchMatchSQL> THEN 0 ELSE 1 END) ASC` 置于原有排序列之前再 `LIMIT`，确保正文偶提不会占满 40 条召回配额挤掉目标游戏帖；
      2. 仓储返回候选中附带 `PrimaryMatch bool`（由同一 SQL 布尔表达式计算，零规则分叉）；
      3. `RankAndRerank` 对非置顶候选按 `PrimaryMatch` 拆分为 `primary` 与 `secondary` 两层，**在各自层内独立执行打分排序与多样性窗口重排**，最终拼接顺序为 `pinned -> primary -> secondary`，彻底杜绝高热正文偶提或 `DiversityWindow = 3` 把非目标游戏正文偶提插到目标游戏主命中之前；既有 `r.<sentIDs>` 已发 ID 游标天然保证跨页零重复零漏行。
  - **助手口碑检索（`ForumAdapter.SearchForum`）**：继续调用公开 `community.Service.ListPosts`，自动继承中文别名命中、游戏/标题主命中优先与 `hidden` 隔离。

### AC4：Steam 采集与清洗修复

- **`internal/ingestion/steam/cleaner.go`**：
  1. 预处理剥离 `{STEAM_CLAN_IMAGE}/[^\s\]"']+`、`{STEAM_CLAN_LOC_IMAGE}/[^\s\]"']+` 以及裸 `{STEAM_CLAN_IMAGE}`/`{STEAM_CLAN_LOC_IMAGE}` 占位符。
  2. **仅对纯媒体标签执行连内容剥离**：成对 `[img...]...[/img]`、`[previewyoutube...]...[/previewyoutube]`、`[video...]...[/video]` 及其孤立开闭标签。
  3. **容器标签仅剥离外壳、保留内部正文**：`[expand...]`/`[/expand]`、`[carousel...]`/`[/carousel]`（内部 `[img]` 已由步骤 2 剥离）、`[dynamiclink...]`/`[/dynamiclink]`、`[doclink...]`/`[/doclink]`、`[og...]`/`[/og]`——绝不删除 `[expand]` 折叠区内的更新日志正文。
  4. **块级 BBCode 转换**：
     - `[h1-3]...[/h1-3]` -> `\n\n### ...\n`；`[*]` -> `\n- `；
     - **成对 `[p]...[/p]`**（使用线性成对替换函数，要求存在匹配开闭标签 `[p]` 与 `[/p]`）-> `\n\n...\n\n`，孤立的按键提示 `[P]`（如 `按[P]暂停`）**原样保留**；
     - `[br]`/`[br/]` -> `\n`；`[hr]`/`[/hr]` -> `\n\n---\n\n`；`[quote]`/`[quote=...]`/`[/quote]` -> `\n\n`；`[list]`/`[/list]`/`[olist]`/`[/olist]`/`[table]`/`[/table]`/`[tr]`/`[/tr]` -> `\n`。
  5. **URL 标签**：`[url="..."]text[/url]` / `[url='...']text[/url]` / `[url=...]text[/url]` 剥离 URL 两侧引号输出 `text (url)`；`[url]...[/url]` 剥离外层引号输出 `url`。
  6. **单字母行内格式标签（`b`/`i`/`u`/`s`）严格要求成对闭合**（线性成对替换 `[b]...[/b]` 等），孤立的 `[W]`、`[A]`、`[S]`、`[D]`、`[I]`、`[B]`、`[U]`、`[P]`、`[T]` **100% 原样保留**。
  7. **已知多字母 BBCode 标签清理**：仅匹配显式白名单标签名（`strike|spoiler|noparse|code|quote|list|olist|url|img|h[1-6]|br|hr|table|tr|th|td|previewyoutube|video|carousel|dynamiclink|expand|doclink|og|\*`），且属性部分**仅允许** `=值` 或 `key=value` 形式（如 `(?:\s+[a-z][a-z0-9_-]*=(?:"[^"]*"|'[^']*'|[^\s\]]+))+`），绝不匹配任意空格后的自然语言词组——因此 `[i want a refund]`、`[code of conduct]`、`[list of mods]`、`[s to sprint]`、`[game name]`、`[Ctrl+C]` 全部原样保留。
  8. 4 条既有共用路径（游戏目录 `ShortDescription`/`AboutTheGame`、硬件配置 `parseRequirements`、知识库公告 `fetchPatchNoteDrafts` + `knowledgeentity.NormalizeDraft`、社区导入）全量回归验证。
- **`internal/ingestion/steam/community.go`**：
  - `reSteamHours` 改为 `(\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?)`，提取后去除逗号（`"1,283.9"` -> `"1283.9"`）。
  - `ParseSteamCommunityReviewsHTML` 新增提取 `SourceURL`（匹配卡片 `data-modal-content-url` 或 `https://steamcommunity.com/(?:profiles|id)/[^"'<>\s]+/recommended/\d+/?`，严格校验 `https://`；非 `https://` 丢弃不填）和 `SourcePublishedAt`（仅解析含明确四位年份的日期为 `YYYY-MM-DD`，无年份日期如「12 月 5 日」留空不猜测年份）。
  - 稳定 `SourceRef`：若存在合法 `https://` Steam 原评直链，规范化为 `steam:review:<appId>:profiles:<id>` 或 `steam:review:<appId>:id:<vanity>`；若缺失或非 `https://`，用 `sha256("<appId>|<date>|<normalizedFirst200Runes>")` 前 16 位十六进制构造 `steam:review:<appId>:hash:<hex16>`，彻底取代顺位键 `idx+1`。
  - `fetchRawNews` 请求参数改为 `maxlength=0`；清洗后超过 `maxNewsBodyRune` 时按段落（`\n\n`）或换行边界截断，避免英文单词中途截断。
  - 取消机械话题打标：评测统一 `[]string{"游戏评测"}`，公告统一 `[]string{"游戏资讯"}`。
  - 标题防书名号套娃（若游戏名已含外层 `《》` 不再重复包裹）。种子结构体补齐 `ContentOrigin`（`repost`/`official_notice`）、`SourceName`（`Steam 玩家原评`/`Steam 游戏方公告`）、`SourceURL`、`SourcePublishedAt`。
- **`cmd/ingest-community/main.go`**：
  - 新增 `--status` 参数，默认 `"hidden"`，仅允许 `"hidden"` 或 `"published"`，其他值报错并以退出码 `2` 退出（零数据库写入）。
  - 导入去重通过 `community.ImportStore` 读取目标游戏全部非删除帖（`published` + `hidden`）的 `source_ref` 集合与 `(game_id, lower(title))` 集合：
    - `source_ref` 非空且已存在（无论 `published` 或 `hidden`）-> 跳过；
    - 否则按非删除态 `(game_id, lower(title))` 兜底跳过（兼容线上未回填 `source_ref` 的存量帖）；`deleted` 帖不阻塞重导。
  - 并发导入同一 `source_ref` 时，PostgreSQL `uk_community_post_source_ref` 返回 `23505` 唯一冲突，事务原子回滚（无残余频道行），仓储映射为 `community.ErrConflict`，导入器计入 `stats.Skipped`（非 `stats.Failed`）。

### AC5：迁移 `009`、领域契约、隔离修补与管理接口

- **数据库迁移 `migrations/postgres/009_community_governance.sql`**：
  - 首行设置 `SET LOCAL lock_timeout = '5s';`（与 `004`/`005` 一致）。
  - `ALTER TABLE community_post ADD COLUMN IF NOT EXISTS` 新增 6 列（均带安全默认值，PostgreSQL 17 O(1) 元数据加列，零存量行改写）：
    - `content_origin VARCHAR(24) NOT NULL DEFAULT 'original'`
    - `source_name VARCHAR(80) NOT NULL DEFAULT ''`
    - `source_url TEXT NOT NULL DEFAULT ''`
    - `source_published_at DATE`
    - `summary VARCHAR(300) NOT NULL DEFAULT ''`
    - `source_ref VARCHAR(160) NOT NULL DEFAULT ''`
  - **6 条 `CHECK` 约束各自独立封装在单独的 `DO $$ BEGIN ALTER TABLE ... EXCEPTION WHEN duplicate_object THEN NULL; END $$;` 块中**（互不短路，严格幂等）：
    - `ck_community_post_origin`：`content_origin IN ('original', 'repost', 'official_notice')`
    - `ck_community_post_source_name`：`CHAR_LENGTH(source_name) <= 80`
    - `ck_community_post_source_url`：`source_url = '' OR (CHAR_LENGTH(source_url) <= 2048 AND source_url ~* '^https://')`
    - `ck_community_post_summary`：`CHAR_LENGTH(summary) <= 300`
    - `ck_community_post_source_ref`：`CHAR_LENGTH(source_ref) <= 160`
    - `ck_community_post_source_consistency`：`(content_origin = 'original' AND source_name = '' AND source_url = '' AND source_published_at IS NULL) OR (content_origin <> 'original' AND BTRIM(source_name) <> '')`
  - 索引：
    - `CREATE UNIQUE INDEX IF NOT EXISTS uk_community_post_source_ref ON community_post(source_ref) WHERE source_ref <> '' AND status <> 'deleted';`（允许多条空 `source_ref` 的普通帖与存量帖共存）
    - `CREATE INDEX IF NOT EXISTS idx_community_post_admin_status ON community_post(status, created_at DESC, id DESC) WHERE status <> 'deleted';`
- **Entity 校验**（`internal/community/entity/community.go`）：
  - `Post` 新增 `Summary`、`ContentOrigin`、`SourceName`、`SourceURL`、`SourcePublishedAt *string`（`YYYY-MM-DD`）。
  - `PostAttribution.Normalize()`：
    - `ContentOrigin` 空串归一为 `original`，仅允许 `original`/`repost`/`official_notice`；
    - `SourcePublishedAt` 指针为 `nil` 或 trim 后为空串 `""` 均统一归一为 `nil`；
    - `original` 时要求 `SourceName == ""`、`SourceURL == ""` 且 `SourcePublishedAt == nil`，否则返回 `ErrInvalid`；
    - `repost`/`official_notice` 时要求 `SourceName` trim 后 1–80 字无控制字符；`SourceURL` 可空，非空须 `<=2048` 字节、无反斜杠/控制字符/userinfo、`url.Parse` 后 `Scheme == "https"` 且 `Hostname() != ""`；`SourcePublishedAt` 非空须严格通过 `time.Parse(time.DateOnly, v)`。
  - `AdminPostUpdate.Normalize()`：仅含 `Title`（1–160）、`Summary`（0–300，换行归一为空格、无控制字符）、`Topics`（`<=5` 且去重）、`Attribution.Normalize()`、`Status`（`published`/`hidden`），类型层面不含 `Content`/`ChannelKeys`/`IsPinned`/`IsFeatured`/`SourceRef`/`ReviewNote`。
- **隔离修补与存储边界**（`internal/community/repository/postgres/store.go`）：
  - **`ListReplies` 修复**：先执行存在性与可见性校验 `select 1 from community_post p join community_comment r on r.id=$2 and r.post_id=p.id where p.id=$1 and p.status='published' and r.status='published' and r.root_id is null`（不满足返回 `community.ErrNotFound` -> HTTP 404），再查该根评论下 `status='published'` 的 L2 回复；同时覆盖母帖 `hidden`、根评论 `hidden` 及跨帖错配 `postID`+`rootID` 三类反例。
  - **`AdminStore` 与 `ImportStore` 扩展接口**（遵循既有 `V2Store`/`RecommendStore` 模式，不破坏既有单测桩）：
    - `AdminListPosts(ctx, AdminPostFilter)`：查 `p.status <> 'deleted'`，支持 `Status`（`""`/`all`/`published`/`hidden`）、`ContentOrigin`（`""`/`original`/`repost`/`official_notice`）、`ChannelKey`、`Query`（支持 `#ID` 或纯正整数精确匹配 `p.id` 并置顶优先，以及标题/摘要/正文/游戏名/slug/别名/`source_name` `strpos` 匹配），无 `Query` 时按 `p.created_at DESC, p.id DESC` 键集分页，有 `Query` 时按 `id_exact -> primaryMatch -> created_at DESC, id DESC` 偏移分页。
    - `AdminUpdatePost(ctx, id, update)`：单条原子 `UPDATE community_post SET title=$2, summary=$3, topics=$4::jsonb, content_origin=$5, source_name=$6, source_url=$7, source_published_at=$8, status=$9, updated_at=now() WHERE id=$1 AND status<>'deleted'`，不存在或已删除返回 `community.ErrNotFound`，严格不动 `author_id`/`created_at`/`content`/`game_id`/`community_post_channel`/`is_pinned`/`is_featured`/`source_ref`。
  - **单帖向量入队规则**（`internal/community/usecase/service.go`）：
    - `ModeratePost` 仅在 `status == StatusPublished && s.enqueuer != nil` 时调用 `s.enqueuer.Enqueue(post.ID)`；
    - `AdminUpdatePost` 仅在更新后 `post.Status == StatusPublished && s.enqueuer != nil` 时调用 `s.enqueuer.Enqueue(post.ID)`；
    - `hidden -> hidden` 与 `published -> hidden` 均不入队，`enqueuer == nil` 安全空操作，绝不批量回刷存量帖。
- **HTTP 接口与安全头**（`internal/community/entry/http.go`、`presenter/http.go`）：
  - `/api/admin/community` 拆为两个子组，均在鉴权与 Origin 中间件**之前**挂载 `noStoreMiddleware()`（`c.Header("Cache-Control", "no-store")`），覆盖 200/400/401/403/404/504：
    - `adminRead`（`noStoreMiddleware`, `httpauth.RequireRole(h.auth, auth.RoleAdmin)`）：`GET /posts`、`GET /posts/:id`。
    - `adminWrite`（`noStoreMiddleware`, `httpauth.RequireOrigin(h.origin)`, `httpauth.RequireRole(h.auth, auth.RoleAdmin)`）：新增 `PUT /posts/:id`（复用 `httpx.DecodeJSON`，已启用 `DisallowUnknownFields()` 显式拒绝 `content`/`channelKeys`/`isPinned`/`isFeatured`/`reviewNote`/`sourceRef` 等未知字段并返回 400 且零写库），保留既有 `POST /channels`、`PUT /channels/:id`、`PUT /topic-presets`、`PUT /posts/:id/status`、`PUT /posts/:id/flags`、`PUT /comments/:id/status`。
  - `GET /api/community/channels` 在 handler 入口检测到 `view == "manage"` 时立即设置 `Cache-Control: no-store`（覆盖 200/401/403）。
  - `PostResponse` 仅新增向后兼容字段：`summary`（`omitempty`）、`contentOrigin`、`sourceName`（`omitempty`）、`sourceUrl`（`omitempty`）、`sourcePublishedAt`（`omitempty`）；**绝不序列化** `sourceRef` 或 `reviewNote`。

### AC6：管理后台 `/admin/posts`「内容管理」页

- **路由与工作区集成**：
  - `frontend/xiaolanhe-web/src/lib/adminRoute.ts`：`adminTools` 新增第 7 项 `{ key: 'posts', title: '内容管理', description: '查看待审与已发布帖子，维护标题、摘要、话题与转载来源并切换公开状态' }`；同步更新 `AdminWorkspace.tsx`（`ICONS.posts`）、`AdminTools.tsx`（懒加载 `AdminCommunityPostsPage`）与 `AdminWorkspace.test.tsx`。
  - 所有 `/api/admin/community/posts*` 请求自动受 `api.ts` `watchAdminDenials` 与 `AdminGate` 保护：匿名直开 `/admin/posts` 经「前往登录」登录后自动返回 `/admin/posts`；登出或降权时立即阻断并卸载清空已加载的待审列表与编辑态。
- **页面交互、同步与失败恢复契约**（`AdminCommunityPostsPage.tsx` + `AdminCommunityPostsPage.css`）：
  - **筛选栏**：状态 Tab（`全部` / `已发布` / `待审（已隐藏）`）、来源筛选（`全部来源` / `原创` / `转载` / `游戏方公告`）、关键词搜索（支持 `#ID`、纯数字 ID、中文游戏别名与来源名）与重置/刷新按钮；快速切换筛选或切帖时用 `AbortController` + 请求序号丢弃过期响应，杜绝旧回包覆盖新态。
  - **帖子列表与单帖快捷切换**：每行展示 `#ID`、状态徽标、标题、分区、来源标签与原发日期、话题、`编辑` 按钮及一键切换按钮（`转待审隐藏` / `一键发布`）。单帖维护 `busyPostIds` 互斥锁防止连点与同帖保存/快捷切换并发竞争。
  - **状态变更同步规则**：
    - 在单状态筛选（`已发布` 或 `待审（已隐藏）`）下切状态或保存状态变更后，不再匹配当前筛选的条目从当前列表移除，并在 `role="status"` 中提示新状态及前往对应状态筛选查看/恢复的指引；
    - 若目标帖正打开于编辑面板，快捷切换成功后立即同步更新编辑面板的 `status` 及基线快照，防止后续保存静默覆盖状态。
  - **单帖编辑面板**：
    - 打开编辑时调用 `GET /api/admin/community/posts/:id` 拉取最新详情，在有界可滚动的只读区展示 `#ID`、原发布/导入账号名、入库时间、所属分区与**完整只读正文**（确保待审 `hidden` 帖在后台可完整核阅且不可编辑正文或频道）。
    - 表单严格仅含 U6 允许字段：`标题`、`卡片摘要`（0/300 计数）、`话题`（<=5，每项 1–24 字）、`来源类型`（原创 / 转载 / 游戏方公告）、`来源名称`（非原创必填）、`原文链接`（选填，严格 `https://`）、`原发日期`（选填 `YYYY-MM-DD`）、`发布状态`（已发布 / 待审隐藏）。**绝不渲染**正文编辑器、频道选择器、置顶/精华按钮、待审备注或批量勾选框。
    - 表单草稿与防误触：有未保存改动时切换其他帖子或关闭面板需经 `window.confirm` 确认；将 `来源类型` 切至 `原创` 时隐藏来源输入但在未保存前保留内存草稿（切回 `转载`/`游戏方公告` 可恢复），点击保存时按 `original` 提交空来源与 `null` 日期。
    - 空态与错误恢复：0 条筛选空态（含上线首日「待审（已隐藏）」0 条态）展示明确说明及「重置筛选」按钮；列表加载失败、单帖 404/加载失败展示 `role="alert"` 与重试按钮；快捷切状态或保存失败保留原状态/未提交表单草稿并给出错误提示。
    - 响应式与无障碍：375px 与 `<=900px` 抽屉/堆叠布局零横向溢出，全部筛选、列表操作与表单控件支持键盘 `Tab`/`Enter` 到达。

## 风险、并发、可观测性与回退（AC7）

- **权限与信任边界**：管理员身份始终由服务端 `httpauth.RequireRole(h.auth, auth.RoleAdmin)` 从受信任会话解析，绝不信任前端参数；跨站写请求由 `RequireOrigin` 拦截；`no-store` 覆盖 200/400/401/403/404/504 防止代理或浏览器缓存待审隐藏帖。
- **数据完整性与并发**：`PUT /api/admin/community/posts/:id` 与 `PUT /posts/:id/status` 均为单行原子 SQL 更新；`uk_community_post_source_ref` 部分唯一索引在并发导入同一稳定 `source_ref` 时由 PostgreSQL 最终兜底且自动回滚事务；`ListReplies` 联表校验杜绝隐藏帖与隐藏根评论泄漏。
- **外部依赖与降级**：异步向量 Worker（`enqueuer`）在未配置或队列满时沿用既有非阻塞降级语义，绝不阻断管理员发布或编辑成功返回；`adminops` 首页 `stock.publishedPosts` 沿用既有 30s 进程内缓存，公开社区与助手 `ForumAdapter` 实时读取 PostgreSQL 且 `ReplyCache` 已排除 `SourceForum`（R42），隐藏立即生效。
- **可观测性与隐私**：新增管理接口沿用既有 `slog` 结构化错误日志（仅记录 `operation`、`resource_id`、`error`，不打印帖子全文、会话凭据或 Cookie）与低基数 HTTP 指标（仅新增 `/api/admin/community/posts` 与 `/api/admin/community/posts/:id` 2 条固定归一化路由，总路由数远低于 128 上限）。
- **发布、兼容与回退**：
  - `009_community_governance.sql` 仅追加带安全默认值的列与索引，带 `lock_timeout = '5s'`，不更新任何存量行，线上 125 篇帖状态与内容保持原样。
  - 发布前固定记录上一版阿里云 ACR 镜像摘要与 tag 作为回退锚点；若生产上线后需紧急回退，直接切回上一版旧镜像，旧二进制仅读写 `001`–`008` 既有列，新增默认值与 `ck_community_post_source_consistency` 完全兼容旧写入与查询。
  - 保留债务：线上 125 篇存量帖的逐篇转载许可核实与状态切换留待上线后管理员对照清单人工执行（U5）；三篇原创冷启动稿另案推进（U7）；`adminops` 的 `stock.publishedComments` 不联查母帖状态及 30s 缓存延用既有口径（R22/R43）；`CleanMarkup` 在实网 Steam 全部长尾游戏公告中的极少数非标准标签保留按样本渐进补充策略（I8）。
