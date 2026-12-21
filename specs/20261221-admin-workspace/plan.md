# 管理员工作区与知识图谱入口迁移实现方案（待人审草案）

基线：63504638fefa4a9618bd8daec7a0be5bf44874a5 | 分支：codex/admin-workspace | 状态：DRAFT（仅 P1，P2/P3 不占位、无虚假指标）

## 1. 现状替代与源码依赖

采用同 SPA 子路径方案：不引入新路由框架，避免仅改内存 View 导致无法直达与刷新，也避免拆独立工程带来构建与会话割裂。

组合根仍在 frontend/xiaolanhe-web/src/App.tsx，继续负责登录态与前台原有 View 切换：移除顶栏「知识图谱」入口，管理员头像菜单二选一分流「个人中心」与「管理后台」，游客与普通用户菜单不变（AC1）。新建轻量路由映射模块 adminRoute.ts 与壳层组件 AdminWorkspace.tsx，统一承接 /admin 导航与权限门禁。

改造 frontend/xiaolanhe-web/src/components/AccountSettings.tsx，彻底移除社区管理、秒杀管理、知识文档卡片及初始化 refreshDocuments 预取（AC1）。各子页按需挂载并复用现有业务组件：ChannelPicker.tsx 中的 CommunityAdmin 保持分区与推荐话题共用表单，通过路由参数独立定位聚焦而不重做业务，前台分区筛选器原样保留；复用 FlashSaleAdmin.tsx、KnowledgeGraphPage.tsx 与既有文档管理逻辑（AC2、AC4、AC5）。

## 2. History、返回路径与响应式布局

/admin 直接展示五个同层工具入口：/admin/channels、/admin/topics、/admin/flash-sales、/admin/knowledge、/admin/graph；未知 /admin/* 路径显示清晰提示与「返回管理后台」按钮（AC1、AC2）。

通过 pushState 与 popstate 同步 /admin/* 路径，支持直达、刷新及浏览器前进后退；离开 /admin 回到前台时沿用既有 View 状态。游戏详情快捷进图谱前，先用 replaceState 在当前历史项写入本地同源来源标识（含 game slug），再 pushState 至 /admin/graph?game=<slug>，禁止读取外部 returnUrl 参数。图谱页复用 getGame(slug) 解析并带入游戏名称，坏 slug 回退为空查询并提示；点击返回或浏览器后退，刷新后仍可依本地状态恢复来源游戏详情，保留 P0 搜索与图谱问助手（AC2、AC4）。

布局上桌面端固定左侧导航栏，窄屏切换为抽屉导航，选择子页后自动收起抽屉（AC1）。

## 3. 权限状态机、并发隔离与写失败恢复

后台门禁采用七态状态机：checking（登录确认中）、guest（未登录）、forbidden（普通用户）、unauthenticated（会话失效）、demoted（管理员降权）、network_error（网络异常）与 ready（管理员就绪）。状态判定复用 getMe（/api/me 返回 401 映射为 null，网络失败单独区分）（AC3）。

仅 ready 态挂载业务子页；其余状态拦截视图并清空上一身份缓存数据。不承诺跨端即时撤权或服务端实时推送；当子页任一管理接口返回 401 或 403 时，先立即隔离并卸载旧视图再调用 getMe 复核：返回 null 判为 unauthenticated，角色非 admin 判为 demoted，仍为 admin 则归类为该接口权限或来源校验拒绝，不误把所有 403 当作会话失效（AC3）。

缓存与并发以 userId 叠加递增 requestEpoch 及 AbortController 隔离：子页仅在进入时按需请求；退出、切号、降权或离页时递增代次并中止在途请求，迟到响应一律丢弃（AC1、AC3、AC5）。

写失败恢复：分区与话题各自保留用户输入并展示失败原因以便原地重试；秒杀列表 404 展示「当前部署未启用秒杀管理功能」，其余 HTTP/网络故障单独报错不混淆；知识文档保留创建、进度轮询追踪、分页与删除，离页或切号立即清理轮询定时器（AC5）。

## 4. 服务端边界、协议与不变项

服务端零逻辑改动，严格维持 Clean Architecture 边界：Entry 层（internal/entry/http.go 的 registerWeb/PathNotFound）继续对非 API 路径回退 index.html、对未知 API 返回 404；internal/community/entry/http.go、internal/flashsale/entry/http.go、internal/knowledge/entry/http.go 保持 RequireRole(RoleAdmin) 及写接口 RequireOrigin；Presenter、UseCase、Entity、Repository 均不修改（AC3）。

协议复用既有接口：/api/me、/api/admin/community、/api/admin/flash-sales、/api/knowledge/graph/labels、/api/knowledge/graph、/api/admin/knowledge/tracks/:trackId、/api/admin/knowledge/documents、POST /api/knowledge/documents 及游戏详情接口。无数据库存储变更、无新配置或功能开关、无 Agent/UnifiedAssistant 变更。

## 5. 兼容、可观测性、发布与回退

兼容：游客与普通用户交互不变，保留帖子详情就地置顶加精、前台分区选择器、P0 图谱与问助手（AC3、AC4）。可观测性沿用现有服务端日志与前端显式状态提示，不新增监控接入。发布随单进程静态产物一体交付，上线前核验目标环境外部反代对 /admin/* 刷新回退 index.html 且不拦截 API 404；因仅涉前端入口与壳层迁移，异常可按单次合并提交整体回退。

## 6. 导航、会话与请求细节

- AC1、AC5 分区和话题沿用表单内的业务逻辑。按当前子页显示对应区块，拆开原 AdminForm.useEffect 串行请求。分区保留游标分页，话题保留官方顺序。知识文档抽为独立组件，保留追踪清理和请求代次。离页不自动重发写入，结果不明先重读状态再手工重试。不会把取消前端请求当作撤销服务端写入。
- AC2、AC4 仅匹配 /admin 和 /admin/ 下白名单路径。前台来源只记录本地视图和游戏 slug，不保存私密内容。图谱历史项也保存来源标记，用于显式返回；浏览器后退按来源项恢复，直达无来源则返回前台社区。无效游戏和查询失败不影响全局浏览。抽屉支持 Esc 和焦点返回。图谱内调用原问助手回调，离开管理页收起相关浮层。
- AC3 首次进入、重新进入、浏览器恢复及管理子页切换时复核身份，未成功前不加载受保护组件。游客引导登录，登录成功只允许回到本地已知路径；普通用户可返回社区。退出后清除待返回的管理路径。子页使用统一的管理员请求错误回调，在各模块原有错误处理前识别当代 APIError 的 401/403。复核仍为管理员时展示拒绝页，不自动重挂子页造成循环。无权限、超时、登录失败和网络错误均有返回或主动重试入口。未支持 signal 的旧 API 用代次丢弃结果。沿用原有限制，不新增轮询，并保留现有分页与错误语义。
- AC3 来源校验沿用 internal/platform/httpauth/middleware.go 第 74 至 90 行。缺少 Origin 时继续走角色校验，显式不受信任的跨站 Origin 才由该中间件拒绝。无服务端策略变更。
- 已在 P0 上线后匿名读取当前站点，/、/admin、/admin/graph 均为 200 且 HTML 摘要一致，未注册的 /api/admin/nonexistent 为 404。仅能证实外层回退，P1 仍需单独核对页面和身份处理。
