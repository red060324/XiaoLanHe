# 技术方案与边界

## 取舍和依赖

保留 Go 单体、PostgreSQL 17 与既有 Redis。游戏分区用稳定键 game:<gameId>，官方分区用 official:<id>。两类键由服务端解析和验证，以字符串传输。游戏分区可从目录直接查到，无首次浏览写入、无名称图标副本。相比为每款游戏预建分区，这样能避免额外同步。话题继续使用现有 JSONB 和规范名，官方推荐由配置表维护，暂缓独立话题关系表。按实际数据量评估聚合开销。

| 行为 | 归属 | 验收 |
|---|---|---|
| 双栏、发现、收藏和搜索状态 | frontend/xiaolanhe-web/src 的 App、CommunityPage、lib/api | AC1、AC2、AC6 |
| 游戏资料与分区、关注、管理 | catalog、community、现有账号管理区 | AC2、AC3 |
| 共用创作编辑器、独立话题 | PostComposerPage、帖子编辑、community/entity | AC4、AC5 |
| 多分区查询、推荐、迁移和降级 | community/usecase、repository/postgres、migrations/postgres | AC6、AC7 |

Hertz Entry 取登录态、Origin、上下文及取消信号。Presenter 解析查询、映射字符串 ID 和错误。Community UseCase 校验作者、角色和分区可用性，Entity 校验数量、去重和规范名。Catalog 提供游戏身份资料，跨表列表投影沿用现有 PostgreSQL 只读关联。Repository 负责参数化查询、批量取数和事务。通过 internal/storage 与 cmd/xiaolanhe/main.go 装配。领域层不引入 Hertz、pgx、Redis SDK。助手继续只读。

## HTTP 契约草案

- GET /api/community/channels 传 view=hot|all|following、query、cursor、limit。搜索覆盖全目录。返回 items 和 nextCursor，每项含 key、kind、name、iconUrl、postCount、replyCount、followed。游客不返回私人数据。热门默认近 7 日按公开发帖和回复的独立参与人数降序，数量相同按最近活动和键排序。无活动切换到全部入口。搜索按精确名称及别名、前缀、包含、长词近似匹配，稳定键打破平局。查询长度上限 100，默认 10 条，最多 50。
- PUT / DELETE /api/community/channels/{key}/follow 幂等，登录且校验 Origin。GET /api/community/topics 支持 query、channelKey 和 limit，返回官方推荐与范围内已发布帖的话题及计数。前端输入防抖 250ms，取消旧请求并核对序号，保留加载失败重试入口。无匹配仍可自定义。
- POST /api/admin/community/channels 和 PUT /api/admin/community/channels/{id} 仅管理官方项，名称必填、规范名唯一、图标用受信静态资源或 HTTPS 地址，服务端不代抓。管理员可在账号管理区配置。官方话题通过受管理员保护的 PUT /api/admin/community/topic-presets 调整有序名单。普通用户无配置入口。复用登录、管理员角色、RequireOrigin 与请求大小限制。
- POST / PUT 帖子增加 channelKeys，例 `{"title":"双排","content":"test #test","channelKeys":["game:12","official:3"],"topics":["排位心得"]}`。仅 topics 决定话题。去首尾空白和前后 #、＃，拒绝空名及控制字符，以大小写无关规范名匹配，保留显示名。输入限制与旧版兼容。GET 返回 channels 数组及旧 game 投影。列表支持 channelKey、topic、featuredOnly 和既有参数。旧 gameId 解析为游戏分区，冲突输入返回 400。未登录 401，无权限 403，资源不存在 404，旧客户端修改多分区归属冲突 409，依赖失败沿用现有 5xx。
- 新建缺省仅兼容旧 gameId，均缺省时无归属。更新缺省保留当前关联，显式空数组清空。旧客户端不变更第一游戏时保留全部分区，若变更将覆盖多分区或官方归属则拒绝并提示刷新。

## 数据、一致性与兼容

新增 004 迁移，不改 001–003。official_channel 保存配置与状态，community_topic_preset 保存规范名、显示名及顺序。community_post_channel 以 post_id 和 position 为主键，position 仅 1、2。community_channel_follow 包含 user_id、created_at。两张关系表用 game_id 与 official_channel_id 两个可空外键，恰有一个非空，分别按所属帖子或用户加部分唯一索引与反向索引。基于分区键表达式及 post_id 创建 post_channel_scope，避免冷门分区按时间逐帖扫描。按原 game_id 回填位置 1，空值不补。原 topics 保留，不重写用户正文。软删保留关联，硬删父记录级联清理，停用分区保留历史，禁止新关联。

写帖在同一事务锁定帖子并校验目标，替换关系与 topics，兼容列双写第一个游戏或 NULL。提交后触发现有异步向量化。关注使用唯一约束和冲突忽略。旧客户端与新客户端同时经升级后的服务写入。列表用 EXISTS 限定范围后分页，批量加载分区，按 post_id 聚合，避免笛卡尔积。推荐三路统一过滤，合并后去重，关注作为同好召回信号，保留未分区帖子参与语义和热门召回。话题查询、统计和推荐共用规范化逻辑。保留原有打分权重，关注变化清理相关画像缓存。热门及搜索统计排除隐藏内容，公开统计不受私人收藏影响。

## 故障与发布

数据库为权威源。Redis 或向量异常沿用推荐降级，分区和话题查询仍可用。请求取消传到 SQL，不自动重试创作，提交期间防双击，失败保留草稿。恢复旧 gameId 草稿映射为一个游戏分区，按用户隔离。记录路由、请求 ID、耗时、失败类别及降级次数，不记录正文、搜索词或凭证。迁移失败、5xx 连续升高、查询延迟异常需排查。无新服务或密钥。

合并前在隔离库演练，核对旧帖数、空归属与关联数。主干工作流通过检查后自动替换 ECS 应用容器，未提供独立的停写操作。新进程在 HTTP 监听前调用 stores.Migrate，当前每份 SQL 和版本记录共用一个事务。迁移锁只串行化迁移，不阻止普通写入。

发布前核对是否有其他进程在迁移后仍以旧逻辑写帖。若旧实例已退出且不存在其他写入方，沿用现有启动迁移流程，004 在事务内回填并逐帖核对，失败时回滚。隔离库测试覆盖并发写入、锁等待和启动耗时。若实际检测到并发旧写入风险，再根据演练结果评估兼容处理或短暂维护窗口。没有预设停写要求，未授权执行线上停写。

社区版本合并与上线另行确认。如发生异常，先判断是否存在数据不一致。若确需回退，协调写入保护，保留 004 与备份、回退应用镜像。旧版只展示第一个游戏，无法完整编辑新归属，恢复双写或完成差异修复前保持社区写保护。禁止为回退删除关系表。

## 创作状态与助手（AC8）

App 根据当前页面和社区帖子编辑状态控制 AssistantDrawer 的挂载。进入创作时收起已打开的抽屉，取消、保存和离开页面后清除编辑状态。移除依赖屏幕宽度的悬浮按钮隐藏样式。
