# 管理入口现状与迁移风险

|U|原话|出处|
|---|---|---|
|U1|关于管理员，我感觉是不是应该单独加一个页面/子目录来管理，而不是把所有东西都放在个人主页。。。还有知识图谱可视化也应该和其他的配置放在一个层级吧？？还有关键的业务/技术监控/日志观测；你看看；|管理员初次反馈第 2 项|
|U2|ok我觉得可以，那就按这个方向来，能交给哈基米的都让他来|调研讨论后接受方向|
|U3|ok，直接合入吧，观察后续部署流程，没问题就开始 P1，能交给哈基米的都让他来|P0 验收后指定先后顺序|

已确认的四阶段调研方向（是U2所指上下文，不是新用户原话）：P0图谱修复已上线且健康。P1在同一React Web应用独立/admin子目录及导航，头像菜单含个人中心和管理后台，管理员不再在个人中心操作管理项；社区分区、推荐话题、秒杀、知识文档、知识图谱独立可达，图谱与文档同级，从前台顶栏移除图谱但保留游戏详情快捷查看图谱与返回、帖子详情置顶加精。直达刷新、前进后退、移动端、退出切号降权。P2业务看板，P3技术监控与日志追踪，本期无占位和虚假指标。保留现有授权和功能开关，不做新接口、数据库、角色模型、监控接入、登录重写、全站路由重构。

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|frontend/xiaolanhe-web/src/App.tsx#L728-L730|顶栏仅对 `user?.role === 'admin'` 显示「知识图谱」入口，当前通过本地 `View` 状态切换页面（`frontend/xiaolanhe-web/src/App.tsx#L60`、`#L102`、`#L147`、`#L161`），尚未建立独立 `/admin` 路由壳层。|另见 R11。|
|R2|git|frontend/xiaolanhe-web/src/components/AccountSettings.tsx#L374-L376|社区管理（`CommunityAdmin`）、秒杀活动管理（`FlashSaleAdmin`）与 LightRAG 知识文档管理当前全部内嵌于账户设置页，通过 `user.role === 'admin'` 条件渲染。|仅覆盖挂载入口与三块管理视图位置，未展开 `AccountSettings` 非管理设置项。|
|R3|git|frontend/xiaolanhe-web/src/components/AccountSettings.tsx#L98|账户设置页在初始化副作用中对管理员直接调用 `refreshDocuments(1, current)`（`#L175`、`#L185`、`#L192`、`#L197`）预取知识文档列表，存在账户页与知识管理的数据预取耦合；`CommunityAdmin` 展开后独立触发自身副作用（`frontend/xiaolanhe-web/src/components/ChannelPicker.tsx#L324`、`#L331`、`#L335`、`#L342`）。|迁移至 `/admin` 后须同步移除账户页中的文档预取，避免管理员打开个人设置触发管理端请求。|
|R4|git|frontend/xiaolanhe-web/src/App.tsx#L952-L953|游戏详情页在管理员态（`frontend/xiaolanhe-web/src/App.tsx#L947`）通过 `setPendingGraphLabel(selectedGame.name)` 与 `navigate('graph')` 将游戏名带入懒加载的 `KnowledgeGraphPage`（`frontend/xiaolanhe-web/src/App.tsx#L51`、`#L1030-L1035`），消费后清空；非管理员落入鉴权引导（`#L1042-L1043`）。|P1 将图谱迁入 `/admin` 且与文档同级时，须保留该游戏详情快捷入口及 `initialLabel` 透传链路。|
|R5|git|frontend/xiaolanhe-web/src/components/FlashSaleAdmin.tsx#L292-L294|`FlashSaleAdmin` 已内置未启用降级分支：当 `available === false` 时展示「当前部署未启用秒杀管理功能」提示，避免阻断页面；启用态支持草稿创建、编辑、激活与取消（`#L170`、`#L244-L245`、`#L278-L279`）。|另见 R12。|
|R6|git|internal/entry/http.go#L285-L304|Hertz 通过 `registerWeb`（`internal/entry/http.go#L96`）托管前端静态资源，在 `PathNotFound`（`#L293`）中对非 API 缺失路径回退返回 `index.html`，API 缺失路径返回 404。|已具备同 SPA 直接访问与刷新 `/admin` 路径的服务端基础，但未核对外部反向代理配置。|
|R7|git|internal/community/entry/http.go#L60-L66|社区管理写接口挂载于 `/api/admin/community`，统一施加 `RequireOrigin` 与 `RequireRole(RoleAdmin)`，涵盖频道保存、话题预设以及帖子/评论状态与标记管理。|仅核对路由层中间件；帖内管理操作在 P1 需保留现有前台入口，不强行迁离帖子上下文。|
|R8|git|internal/flashsale/entry/http.go#L40-L47|秒杀管理接口挂载于 `/api/admin/flash-sales`，读接口（列表/详情，`#L83`、`#L90`、`#L103`、`#L110`）校验 `RequireRole(RoleAdmin)`，写接口（创建/更新/激活/取消）叠加 `RequireOrigin` 与 `RequireRole(RoleAdmin)`。|仅核对 HTTP 入口权限边界，未见 `writeError` 对未启用状态的错误码映射。|
|R9|git|internal/knowledge/entry/http.go#L47-L54|知识管理读接口（`/api/knowledge/graph/labels`、`/api/knowledge/graph`、`/api/admin/knowledge/tracks/:trackId`、`/api/admin/knowledge/documents`）统一校验 `RequireRole(RoleAdmin)`，新增与删除接口叠加 `RequireOrigin`。|写入路径是 POST /api/knowledge/documents，并非所有管理接口都以 /api/admin 开头。|
|R10|git|frontend/xiaolanhe-web/src/components/CommunityPage.tsx#L596-L609|帖子详情提供置顶、精华等就地操作|仍需用新导航回归|
|R11|git|frontend/xiaolanhe-web/src/App.tsx#L147-L162|navigate 改变内存视图并清理来源状态，未同步 History|只改菜单不能恢复刷新位置|
|R12|git|frontend/xiaolanhe-web/src/components/FlashSaleAdmin.tsx#L174-L184|活动列表返回 404 时显示未启用，其他错误单独处理|不能把所有错误当作未启用|
|R13|git|frontend/xiaolanhe-web/src/components/ChannelPicker.tsx#L324-L449|分区与推荐话题共用一个管理表单|分区发现选择器仍在前台保留|

## 核对方法与边界

桌面和窄屏 Web 均从管理员登录后进入个人设置，核对三块管理卡片和文档请求，再从顶栏及游戏详情分别进入图谱。上述为基线代码推演。P0 的本地浏览器已走通过游戏详情带入。本次未实测 P1。保留模块业务规则和服务端保护，拆开账户预取和管理页面。此前社区与图谱规格继续约束各自业务，本期仅迁移入口和页面归属。

仅增加本地 View 可减少改动，但无法满足直达和刷新。拆独立工程会增加构建和会话整合成本。同 SPA 子路径依赖部署层转发，外部代理规则未知。若刷新子路径返回 404 或账户页仍请求文档，即推翻“只迁移导航即可”的假设。验证拒绝权限必须使用真实注册的路径和方法，并区分未知 API 返回的 404。仅隐藏前端按钮无法证明权限边界。
