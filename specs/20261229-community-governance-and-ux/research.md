# 社区内容治理与展示修复调研

## 原始要求和时间次序

|U|原话|出处|
|---|---|---|
|U1|那你把这三篇再打磨一下，写得像真实玩家分享的，别太有AI味了|2026-12-29 社区冷启动三篇初稿审阅反馈（后由 U7 明确暂缓纳入本轮）|
|U2|还有我们的社区里你之前爬过的帖子，感觉很多都有问题，包括但不限于帖子本身的质量，还有线上展示出来的时候的问题|2026-12-29 同轮提出存量导入帖质量与线上展示问题|
|U3|精选保留，标清转载来源，问题帖先列入待审|2026-12-29 确认存量 Steam 导入帖治理方向|
|U4|可以，那就按你说的，先把社区内容治理和展示问题解决了|2026-12-29 审阅 125 篇核查报告后确认推进本轮|
|U5|本轮只上线修复与治理工具，先不批量改动线上 125 篇，上线后由你在后台对照清单操作（避免空社区或未经确认下架）|2026-12-29 规格前确认存量 125 篇上线处置边界|
|U6|新增后台内容管理页：支持查看待审/已发布帖子、修改标题/摘要/话题/转载来源并一键发布或隐藏|2026-12-29 规格前确认管理后台内容管理页范围|
|U7|暂不纳入本轮，先专注内容治理与展示修复；三篇原稿等你审阅后另行发布|2026-12-29 规格前确认三篇原创稿暂缓范围|

U4 与 U5 的上下文指代节选见 [基线](evidence/baseline.md)。用户后续纠正（U5、U6、U7）优先于早期宽泛表述：本轮上线时不自动批量修改线上 125 篇存量帖，不纳入三篇原创稿；合并、部署和任何线上数据操作均需另行明确授权。

## 证据索引

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/baseline.md|125 篇线上公开导入帖（80 评测、45 公告）只读核查与 375/390/1440px 离线回放结果：确认时长截断、按键误删、公告单行与占位符、详情作者栏压字、滚动串位、原始 Markdown 露出、外链不可点及中文游戏别名搜不到|单次公开访客快照和隔离模拟视口测量，不替代真机测试，不授予转载许可或线上改动权限|
|R2|git|internal/ingestion/steam/community.go#L28-L36|`reSteamHours` 正则仅匹配 `(\d+(?:\.\d+)?)`，遇到英文千分位逗号立即停止，导致 `1,283.9` 被截成 `1`|仅针对 apphub 评论卡片 HTML 中的小时文本，不涉及 Steam 数值 API|
|R3|git|internal/ingestion/steam/community.go#L95-L157|`ParseSteamCommunityReviewsHTML` 提取推荐结论、小时数、发布日期和清洗后正文，未提取 Steam 原评链接或卡片 `data-modal-content-url`，也未输出标准日期格式|依赖 Steam apphub 公开 HTML 卡片结构，页面改版需依赖夹具单测覆盖|
|R4|git|internal/ingestion/steam/community.go#L196-L246|评测种子把正文前 42 字拼入标题、将来源拼进 Markdown 页脚、把所有 `>=180` 字推荐评测打标 `攻略心得`，且第 236 行将 `SourceRef` 设为顺位键 `steam:review:<appId>:<idx+1>` 而非稳定原评标识|该逻辑仅用于后续 `--export` 导出，不改变已入库的历史帖子；顺位键会随 Steam 榜单排序变化|
|R5|git|internal/ingestion/steam/community.go#L248-L323|`fetchRawNews` 请求 `GetNewsForApp/v2/` 时传入 `maxlength=6000`；公告 `SourceRef` 使用稳定的 Steam `GID`（第 276 行）；公告链接以纯文本拼入页脚，且全量机械打标 `版本更新`|Steam 公告原文常为英文，是否含分段依赖 `maxlength` 参数与原始 BBCode/HTML 清洗行为|
|R6|git|internal/ingestion/steam/client.go#L397-L445|同一客户端的知识库公告抓取 `fetchPatchNoteDrafts` 使用 `maxlength=0` 调用 `GetNewsForApp/v2/`，再经 `CleanMarkup` 生成正文|此处仅说明同仓另处调用未传正数 `maxlength`，不直接等价于实网响应验证|
|R7|git|internal/ingestion/steam/cleaner.go#L14-L81|`CleanMarkup` 仅转换 HTML 块标签与 BBCode `[h1-3]`/`[*]`，未将 BBCode `[p]`/`[br]`/`[hr]`/`[quote]` 转为换行，未剥离 `[url="..."]` 引号，宽泛 `reBBTag` 误删 `[T]` 等非 BBCode 方括号正文，且未清理 `{STEAM_CLAN_IMAGE}`/`{STEAM_CLAN_LOC_IMAGE}`|`CleanMarkup` 被目录简介、硬件配置、知识库公告与社区导入四条路径共同复用|
|R8|git|cmd/ingest-community/main.go#L25-L38|`cmd/ingest-community` 定义 6 个演示账号，导入直接落库为 `published` 且无结构化来源字段、无待审状态开关|仅描述现有导入命令现状，不自动触发线上数据写入|
|R9|git|cmd/ingest-community/main.go#L279-L388|`importCommunityBundle` 仅调用公开 `ListPosts`（仅返回 `published`）做 `(game_id, title)` 去重；帖子转 `hidden` 或改拟题后不再出现在该集合中|现有存量 125 篇在 U5 约束下不自动回填结构化来源键，历史行仍缺少 `source_ref`|
|R10|git|migrations/postgres/001_initial_schema.sql#L165-L185|`community_post` 已有 `status IN ('published','hidden','deleted')` 约束和 `status='published'` 部分索引，标题 1–160、正文 1–10000，无结构化来源、摘要、审核备注与来源引用键列|现有表结构未对 `hidden` 区分审核子状态|
|R11|git|migrations/postgres/002_community_v2_upgrade.sql#L7-L56|`community_post` v2 拥有互动计数、置顶、精华、`embedding vector(1024)`；其中 `hot`/`featured` 为 `status='published'` 部分索引，trigram GIN 与 HNSW 向量索引为全表索引（由查询 `WHERE status='published'` 过滤）|索引存在不替代查询层的 `status='published'` 过滤检查|
|R12|git|migrations/postgres/004_community_channels.sql#L42-L54|`community_channel` 视图已组合 `game.aliases` 与 `slug` 数组，`community_post_channel` 记录每帖最多 2 个分区归属|仅应用于频道检索视图，尚未在帖子搜索查询中被引用|
|R13|git|internal/ingestion/steam/roster.go#L12-L62|`DefaultRoster` 已为 45 款游戏配置中文常用别名（如 `星露谷物语`、`杀戮尖塔`、`泰拉瑞亚`）并同步至 `game.aliases`|未在 `roster.go` 中的自建游戏依赖 `game.name`、`slug` 或人工维护的 `aliases`|
|R14|git|internal/community/entity/community.go#L15-L148|领域层已定义 `Post`、`Status`、`PostDraft.Normalize()` 和 `ParseModerationStatus`（仅允许 `published`/`hidden`），尚未建模结构化转载来源、摘要及审核备注|校验范围仅覆盖现有标题、正文、话题与频道字段|
|R15|git|internal/community/usecase/service.go#L120-L320|`Service` 仅有公开 `ListPosts`/`GetPost(includeNonPublic=false)`、作者本人 `UpdatePost`/`DeletePost` 及管理员 `ModeratePost`/`SetPostFlags`；缺少管理员列表、单帖含非公开读取与内容治理编辑用例|现有 `UpdatePost` 按 `current.Author.ID != principal.UserID` 拒绝非作者（含管理员）|
|R16|git|internal/community/entry/http.go#L39-L67|`/api/admin/community` 组挂有 `RequireOrigin` 与 `RequireRole(RoleAdmin)`，注册了频道保存、推荐话题、帖子状态、帖子置顶/精华及评论状态路由（L66），未设 `Cache-Control: no-store` 且无管理帖子读/改路由；`GET /api/community/channels?view=manage` 挂在 `public` 组（用例层验管理员）且未设 `no-store`|当前路由未覆盖后台帖子列表、详情和编辑操作|
|R17|git|internal/community/presenter/http.go#L11-L120|`PostResponse` 当前只输出基础帖子字段，不含来源类型、来源名、原文链接、原发日期、摘要和审核备注|现有客户端按这些既有字段反序列化，无版本协商头|
|R18|git|internal/community/repository/postgres/store.go#L51-L97|`ListPosts` 限定 `p.status='published'`，搜索条件仅对 `p.title` 与 `p.content` 使用 `strpos`，未关联 `game.name`/`slug`/`aliases` 或 `community_post_channel` 对应游戏；`GetPost` 已有 `includeNonPublic` 参数|该搜索逻辑同时服务标准排序（最新/最热/精华/收藏）与助手口碑检索|
|R19|git|internal/community/repository/postgres/recommend.go#L53-L140|`RecallSemanticPosts`/`RecallAffinityPosts`/`RecallExplorePosts` 均限定 `p.status='published'`，但搜索词 `Query` 未匹配游戏名与别名，且使用未转义 `LIKE` 拼接前后 `%`，导致 `%` 和 `_` 成为 SQL 通配符|仅在 `sort=recommend` 且非收藏列表路径生效|
|R20|git|internal/community/repository/postgres/channels.go#L25-L66|分区活跃统计和话题计数均严格限定 `p.status='published'`|统计直接查数据库实时聚合，无独立缓存表|
|R21|git|internal/assistant/agent/eino/retrievers.go#L25-L90|助手 `ForumAdapter.SearchForum` 直接调用公开 `community.Service.ListPosts`|受公开 `ListPosts` 的 `status='published'` 与搜索匹配规则直接制约|
|R22|git|internal/adminops/repository/postgres/store.go#L96-L196|运营概览 `stock.publishedPosts` 仅统计 `community_post.status='published'`，`stock.publishedComments` 仅按 `community_comment.status='published'` 计数（不联查母帖状态），历史趋势按 `created_at` 统计|仅反映数据库快照口径，受上层缓存 TTL 影响（见 R43）|
|R23|git|internal/adapter/postgres/migrate.go#L36-L106|迁移器按文件名顺序在事务内执行嵌入式 SQL 并校验 SHA-256，校验和变化会拒绝启动；仓库现有迁移为 `001`–`008`|嵌入式迁移仅支持向前追加新文件，不提供自动 `.down.sql` 回退|
|R24|git|frontend/xiaolanhe-web/src/components/CommunityPage.tsx#L167-L202|`openPost` 未保存列表滚动量与触发卡片焦点，也未将详情滚至顶部；`closePost`（`L413-L427`）未恢复列表滚动位置与焦点；详情内点击分区（`L394-L400`）和话题（`L572`）也会先调 `closePost()` 再重载新筛选列表|只读代码走查确认，未测真机 Safari 回弹差异|
|R25|git|frontend/xiaolanhe-web/src/components/CommunityPage.tsx#L540-L600|详情页与列表页（`L737`）均渲染同类型根节点 `<section className="page-stage community-stage">`，React 复用同一 DOM 元素导致列表 `scrollTop` 串入详情；作者栏将头像、作者日期与分区按钮放在同一 Flex 行且无转载来源区|仅涉及 `CommunityPage` 视图切换，不影响其他顶层导航页|
|R26|git|frontend/xiaolanhe-web/src/components/CommunityPage.tsx#L825-L855|列表卡片直接渲染 `<p>{post.content}</p>`，使 `**`、`>`、`---` 原始 Markdown 符号外露；头部仅展示 `author.displayName` 与 `createdAt`，未区分转载来源或原发日期|现有卡片受 CSS 两行截断（`-webkit-line-clamp: 2`）限制|
|R27|git|frontend/xiaolanhe-web/src/lib/markdown.tsx#L1-L156|`SafeMarkdown` 以纯 React 节点渲染（无 `innerHTML`），支持代码块、标题、引用、列表、粗斜体与行内代码，不支持 `---` 水平分隔线、Markdown 链接 `[text](https://...)` 与裸 URL|`SafeMarkdown` 被 `CommunityPage` 和 `PostComposerPage` 共用，聊天页另用 `Streamdown`|
|R28|git|frontend/xiaolanhe-web/src/styles.css#L2601-L2625|详情页 `.xlh-post-author-meta` 在 `.xlh-post-author-bar` 内使用 `flex: 1; min-width: 0`，缺少最小宽度约束；配合 `.community-game-pill { flex-shrink: 0 }`（`L2492-L2503`），长分区标签在窄屏下把作者/日期压成极窄竖排|桌面 1,440px 下宽度充裕未触发，仅在窄屏（375/390px）与长游戏名并存时复现|
|R29|git|frontend/xiaolanhe-web/src/components/community-v3.css#L84-L97|`community-v3.css` 为 `.xlh-post-author-bar` 设了 `flex-wrap: wrap`，但仅在 `max-width: 560px`（`L349-L363`）为列表卡片 `.xlh-post-author` 设置 `flex-basis: 100%`，未覆盖详情页 `.xlh-post-author-bar`|列表卡片长标题当前无行数上限限制|
|R30|git|frontend/xiaolanhe-web/src/styles.css#L563-L567|`.page-stage` 设 `overflow-y: auto`，外层 `.main-stage` 设 `overflow: hidden`（`L160-L166`），`.gpt-shell` 固定视口高度，全断点下均由 `.page-stage` 承担滚动容器|独立挂载测试或脱离 `.gpt-shell` 时可能回退到 `window` 滚动|
|R31|git|frontend/xiaolanhe-web/src/lib/adminRoute.ts#L1-L80|`adminTools` 目前固定导出 6 个管理工具（`channels`/`topics`/`knowledge`/`graph`/`observability`/`eval`），无社区帖子管理路由；`AdminWorkspace.tsx`、`AdminTools.tsx` 与 `AdminWorkspace.test.tsx` 均绑定该列表|既有单测严格断言工具数量与顺序，并校验未知 `/admin/*` 归入 `unknown` 且忽略 `returnUrl`|
|R32|git|frontend/xiaolanhe-web/src/lib/api.ts#L284-L300|`request()` 已对所有匹配 `/api/admin/` 前缀的请求挂载 `watchAdminDenials`，401/403 自动触发管理员会话重检|仅在 `AdminGate` 挂载期间生效|
|R33|git|frontend/xiaolanhe-web/src/components/AdminGate.tsx#L19-L68|`AdminGate` 通过 `/api/me` 验证 `role==='admin'`，在登出、过期或降权时阻断后台子页面渲染|未对子页面内部异步态做自动清理，子页面卸载时需自行中止请求|
|R34|git|internal/entry/http.go#L350-L367|`registerWeb` 对非 `/api/*` 路径统一返回前端 `index.html`|仅适用于前端 SPA 路由，`/api/*` 未命中仍返回 404 JSON|
|R35|git|internal/adminobs/entry/http.go#L30-L47|既有系统观测后台路由在 `RequireRole` 之前挂载 `Cache-Control: no-store` 中间件，使 200/401/403 响应均不可缓存|仅当前已应用于 `adminobs` 与 `admineval`，`community` 后台路由尚未应用|
|R36|git|internal/community/usecase/service.go#L225-L303|`CreatePost` 同时调用 `enqueuer.Enqueue` 与 `cache.InvalidateUserProfile`；`UpdatePost` 仅调用 `enqueuer.Enqueue`（未失效画像缓存）；`ModeratePost` 两者均未调用；`cmd/ingest-community` 直接调仓储绕过 `Service` 导致导入帖初始 `embedding IS NULL`|仅当配置了异步向量 Worker 时 `enqueuer` 非空，否则语义召回不参与|
|R37|git|internal/community/repository/postgres/store.go#L130-L180|现有 `UpdatePost` SQL 条件强绑定 `author_id=$2`，仅允许原作者修改自己的帖子，频道未变时跳过重写入以防重入已停用频道|无法被管理员直接用于编辑他人帖或导入帖|
|R38|git|internal/platform/httpauth/middleware.go#L68-L83|`RequireOrigin` 允许空 `Origin`（如非浏览器或同源无头请求），拒绝不匹配 `allowedOrigin` 且不同 Host 的跨站 `Origin`|与 `internal/community/entry/http_test.go#L162-L195` 的现有单测契约一致|
|R39|git|frontend/xiaolanhe-web/src/components/CommunityPage.tsx#L132-L141|从游戏详情页或发布页经 `initialPost` 直达社区详情时直接设置 `selectedPost`，不经过列表点击 `openPost`|仅当 `initialPost` 非空时触发，此时无对应列表滚动快照|
|R40|git|internal/ingestion/steam/client_test.go#L51-L67|知识库公告单测使用带显式 `\n` 与 `[h2]`/`[*]` 的本地 mock 负载，未覆盖 Steam 实网 `maxlength=0` 公告中常见 `[p]`/`[br]`/`[carousel]`/`[url="..."]` 标签组合|仅证明 `CleanMarkup` 保留已有换行，不能替代真实 `maxlength=0` 响应的标签覆盖|
|R41|git|internal/community/repository/postgres/store.go#L380-L403|`ListReplies` 仅按 `c.post_id=$1 and c.root_id=$2 and c.status='published'` 查询楼中楼回复，未联查 `community_post.status='published'`，也未校验根评论本身为 `published`|带 `rootId` 调用公开 `GET /api/community/posts/:id/comments?rootId=...` 时可绕过母帖 `hidden` 状态读出楼中楼回复|
|R42|git|internal/assistant/usecase/unified.go#L1149-L1163|助手回复缓存 `ReplyCache` 明确排除包含 `SourceForum` 执行单元或 `"forum"` 证据的回答，不写入共享回复缓存|社区帖改为 `hidden` 后不会被 `ReplyCache` 延迟暴露（仅受常规实时查询影响）|
|R43|git|internal/adminops/usecase/service.go#L12-L16|运营概览存在进程内 `DefaultCacheTTL = 30s` 缓存|管理后台隐藏/发布帖子后，`/admin` 首页 `stock.publishedPosts` 存在最多 30 秒缓存延迟|

## 复现路径、反证与方案对比

1. **Steam 时长截断、方括号误删与稳定 `source_ref`（对照 R1–R4、R7、R9、R40）**
   - 现象：在线样本 `#28`（只狼）显示 `1h`，原评当前 `1,283.9` 小时；`#121`（缺氧）丢失 `[T]`；评测 `SourceRef` 实际为顺位号 `steam:review:<appId>:<idx+1>`。
   - 调用链：`ParseSteamCommunityReviewsHTML` 用 `reSteamHours = (\d+(?:\.\d+)?)` 遇 `,` 即止；正文经 `CleanMarkup` 的宽泛 `reBBTag` 删除非 BBCode 方括号内容 `[T]`；`FetchCommunityBundle` 未提取原评直链而用榜单下标拼 `SourceRef`。
   - 反例对照：
     - 若假设「Steam 页面本来就返回 1 小时」，反例是 9 篇千小时原评全部被截为千位数字 `1/2/3` 且全站无任何 `>=1000` 小时记录；正则在 `"总时数 1,283.9 小时"` 上确定性输出 `"1"`。
     - 若按现有顺位 `SourceRef` 做导入唯一键，反例是榜单排位变动或首条转 `hidden` 后，新评测占 `:1` 被误跳过、旧评测掉到 `:2` 被重复插入；且按 U5 不自动回写线上 125 篇，这 125 篇在迁移后 `source_ref` 仍为空。
   - 方案对比：保留现状会持续引入错误数据与错乱去重。最小修复方案：（a）解析千分位逗号（如 `1,283.9` -> `1283.9`）；（b）从 apphub 卡片提取原评直链（`data-modal-content-url` 或 `/profiles/.../recommended/...` / `/id/.../recommended/...`）生成稳定 `source_url` 与规范化 `source_ref`，若卡片缺失直链则基于 `(appId, 规范化日期, 正文摘要哈希)` 生成确定性降级 `source_ref`；（c）`cmd/ingest-community` 导入去重同时检查非删除态的 `source_ref`（对新导入强幂等）与非删除态 `(game_id, title)`（对未回填 `source_ref` 的存量帖兜底，明确若人工改拟题且未填 `source_ref` 需通过管理后台维护），并支持默认以 `hidden` 待审态导入，避免未来新导入直接污染公开流。

2. **Steam 公告压平换行、BBCode 块标签清洗与话题误标（对照 R1、R5–R7、R40）**
   - 现象：45 篇公告全无换行、10 篇残留 `{STEAM_CLAN_IMAGE}` 占位符、45 篇全标 `版本更新`、44 篇长评测全标 `攻略心得`。
   - 调用链：`fetchRawNews` 传 `maxlength=6000` 触发 Steam API 服务端纯文本压平截断；即便改为 `maxlength=0`，`CleanMarkup` 当前既不把 Steam 新版公告常见的 `[p]`/`[/p]`/`[br]`/`[hr]`/`[quote]`/`[carousel]` 转为分段或清理，也不剥离 `[url="https://..."]` 引号与 `{STEAM_CLAN_IMAGE}`/`{STEAM_CLAN_LOC_IMAGE}` 占位符。
   - 反例对照：若仅把 `maxlength=6000` 改为 `0` 并按窄白名单删除标签但不把 `[p]`/`[/p]` 转为换行，输入 `[p]第一段[/p][p]第二段[url="https://store.steampowered.com"]公告[/url][/p]` 仍会粘连成一行或残留字面 `[p]` 与双引号；同时 `CleanMarkup` 被目录简介、硬件配置、知识库公告共用，修改须通过 `cleaner_test.go` 与 `client_test.go` 全部回归并新增块级 BBCode 与方括号保留用例。
   - 最小方案：`fetchRawNews` 改用 `maxlength=0`；`CleanMarkup` 改为显式 Steam BBCode 规则集——块级标签（`[p]`/`[/p]`/`[br]`/`[hr]`/`[quote]`/`[/quote]`/`[h1-3]`/`[*]`/`[list]`/`[olist]`/`[table]`/`[tr]`）正确转为换行/标题/列表/分隔线，媒体与容器标签（`[img]`/`[previewyoutube]`/`[video]`/`[carousel]`/`[dynamiclink]`/`[expand]`）及 `{STEAM_CLAN_IMAGE}`/`{STEAM_CLAN_LOC_IMAGE}` 占位符安全剥离，`[url="..."]` 剥离外层引号，其余已知行内 BBCode（`b/i/u/s/strike/spoiler/noparse/code/th/td`）清理标签保留正文，非白名单方括号（如 `[T]`、`[Ctrl+C]`、`[game name]`）原样保留。取消机械附加 `攻略心得`/`版本更新` 话题，仅保留基础话题（评测用 `游戏评测`，公告用 `游戏资讯`）。

3. **列表滚动串位、窄屏作者栏压字与 Markdown/卡片摘要渲染（对照 R1、R24–R30、R39）**
   - 现象：列表向下滚动后打开详情停在半截，返回失位；375/390px 下详情作者/日期被挤成竖排与分区按钮相交；卡片直接显示 `**` 等原始 Markdown；详情 `---` 渲染为纯文字、URL 不可点。
   - 反例对照：
     - 若仅调用 `window.scrollTo(0, 0)`，在 `.gpt-shell` 壳层内（全断点滚动容器均为 `.page-stage`）完全无效。
     - 若在 `closePost()` 中无条件恢复列表滚动位置，则在详情页点击游戏分区按钮或话题标签跳回列表时，新筛选结果会被错滚到旧偏移量。
   - 最小方案：
     - 绑定 `.page-stage` 容器 ref（同时兼顾脱离壳层时的 `window` 兜底）；仅在从列表点击 `openPost` 时记录列表 `scrollTop` 与触发卡片 ID；进入详情（含 `openPost` 与 `initialPost`）立即滚至顶部；点击「返回社区」恢复列表滚动位与来源卡片焦点并保留筛选/排序/搜索/已加载页；详情内切分区或切话题则清空快照并从新列表顶部展示。
     - CSS 将详情 `.xlh-post-author-bar` 拆分为作者身份组与分区标签组（或赋予 `.xlh-post-author-meta` 合理最小宽度并让标签在窄屏自动换行到独立行），确保 320/375/390/768/1440px 零重叠；列表卡片限制标题最多 3 行省略并保持元信息不挤压。
     - 卡片正文预览优先展示结构化 `summary`，缺省时纯文本剥离常见 Markdown 标记（标题 `#`、粗斜体 `**`/`*`、引用 `>`、分隔线 `---`、链接语法）且不使用 `innerHTML`。
     - `SafeMarkdown` 新增 `---`/`***`/`___` 水平分隔线 `<hr />`，以及严格白名单协议（仅 `https://` 与 `http://`，禁用 `javascript:`/`data:` 等）的 `[text](https://...)` 与裸 URL 链接渲染（`target="_blank" rel="noopener noreferrer"`）。

4. **中文游戏别名搜索与通配符缺陷（对照 R1、R12、R13、R18、R19、R21）**
   - 现象：搜「星露谷物语」未命中《Stardew Valley》帖子，搜「杀戮尖塔」「泰拉瑞亚」返回空；且 `recommend.go` 的 `LIKE` 未转义 `%`/`_`。
   - 替代方案对比：引入外部搜索引擎超出单机 2G ECS 资源预算；最小方案是在 `store.go`（`ListPosts`）与 `recommend.go`（三路召回）统一抽出一致的关键词匹配谓词，使用 `strpos` 消除 `LIKE` 通配符缺陷，匹配范围覆盖 `p.title`、`p.summary`、`p.content` 以及帖子关联游戏/游戏频道的 `game.name`、`game.slug`、`game.aliases`（JSONB 元素小写 `strpos`），在 `ListPosts` 搜索时让标题/游戏名/别名命中优先于正文偶提命中（或保持分页游标兼容并优先匹配）。

5. **结构化转载署名、待审隔离漏洞修补与后台内容管理页（对照 U3、U5、U6、R10–R23、R31–R38、R41–R43）**
   - 数据建模对比：
     - 方案 A（推荐，最小可回滚）：复用 `community_post.status`（`published` / `hidden` / `deleted`）承担公开与待审隔离；新增向后兼容迁移 `009_community_governance.sql`，为 `community_post` 增加带安全默认值的列：`content_origin`（默认 `'original'`，允许 `'original'`｜`'repost'`｜`'official_notice'`）、`source_name`（默认 `''`，如 `Steam 玩家原评`/`Steam 游戏方公告`）、`source_url`（默认 `''`，严格 `https://` 校验）、`source_published_at`（`DATE` 可空，原发布日期）、`summary`（默认 `''`，卡片精选摘要，上限 300 字）、`review_note`（默认 `''`，后台待审/治理备注，上限 500 字，仅管理接口返回）、`source_ref`（默认 `''`，导入来源稳定引用键，非空部分唯一索引 `WHERE source_ref <> '' AND status <> 'deleted'`）。
     - 方案 B（新增独立 `pending_review` 状态值）：需改动既有状态约束和所有既有 SQL，旧镜像回退不兼容，否决。
   - 关键隔离与一致性补齐（针对 B3 复核发现）：
     - 修复 `store.go#L380-L403` (`ListReplies`)，联查 `community_post p` 与父级根评论，严格要求 `p.status='published'` 且根评论 `status='published'`，彻底堵住 `hidden` 帖子楼中楼回复公开泄漏漏洞。
     - 公开帖子卡片与详情页按 `content_origin` 区分展示：普通用户原创帖（`original`）维持现有作者+时间样式；转载/公告帖（`repost`/`official_notice`）显式展示来源标识（如 `Steam 玩家原评` / `Steam 游戏方公告`）、原发布日期（缺省时降级标注整理日期而非误导为原发日期）与可点击的原文链接（`target="_blank" rel="noopener noreferrer"`），并与站内整理账号区分；前端绝不自动标注「已获转载许可」。
     - 管理员接口（`/api/admin/community/...`）统一加 `Cache-Control: no-store`（置于 `RequireRole` 之前）并补齐 `GET /api/admin/community/posts`（支持按 `status`=`all`/`published`/`hidden`、`contentOrigin`、关键词 `q`、`channelKey` 分页筛选）、`GET /api/admin/community/posts/:id`（含 `hidden` 帖详情与 `reviewNote`）、`PUT /api/admin/community/posts/:id`（管理员治理编辑，保留原 `author_id` 与 `created_at`，可改标题/摘要/正文/话题/频道/转载来源/原发日期/审核备注/状态/置顶与精华）。当帖子状态为 `published`（含 `hidden -> published` 发布或已发布帖内容变更）时，触发 `enqueuer.Enqueue(postID)` 保持语义向量同步；改为 `hidden` 时不污染公开召回。同时说明 `adminops` 首页存量数受既有 30s 缓存影响，公开社区与助手 `ForumAdapter` 实时生效且不受 `ReplyCache` 延迟（R42）。
     - 管理后台新增 `/admin/posts`（「内容管理」页）：接入 `AdminWorkspace` / `AdminTools` / `adminRoute.ts` 第 7 项工具，支持按已发布/待审（隐藏）/全部及来源、关键词筛选，支持单帖在线编辑标题、摘要、话题、转载来源（来源类型/来源名/原文链接/原发日期/待审备注）与正文，以及一键发布/转待审（隐藏）与置顶/精华切换，登出或降权时由 `AdminGate` + `watchAdminDenials` 立即阻断并清空敏感状态。

## 未证实与明确暂缓项

- 线上 125 篇存量帖的逐篇转载许可核实与状态切换由用户在上线后于后台操作（U5），本轮不自动执行批量下架、隐藏或回写。
- 三篇原创冷启动稿暂不纳入本轮（U7）。
- 真机 iOS/Android 浏览器渲染与实网 Steam `maxlength=0` 公告返回体需在相应验证阶段单独实测；合并前不依赖线上真实数据或付费接口。
