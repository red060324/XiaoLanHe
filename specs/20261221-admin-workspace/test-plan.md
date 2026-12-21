# P1 验证计划

环境与真实入口：通过 Hertz 真实 HTTP 入口（registerWeb 与 PathNotFound 托管前端构建产物）联调，使用本地独立 PG、Redis 与 LightRAG 桩；权限与错误校验覆盖真实注册路径与方法（/api/me、PUT /api/admin/community/topic-presets、/api/admin/flash-sales、/api/admin/knowledge/documents、/api/admin/knowledge/tracks/:trackId、/api/knowledge/graph/labels、/api/knowledge/graph、POST /api/knowledge/documents），结合错误注入与桌面 1280px / 窄屏 375px 双宽度核验。

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|桌面1280px；独立PG/Redis/LightRAG桩；Hertz真实入口|游客、普通用户、管理员分别登录查看顶栏与头像菜单，管理员进入个人设置并抓取网络请求|顶栏无图谱；管理员头像菜单分流个人中心与后台，游客/普通不变；个人设置仅保留非管理项且零知识文档预取|
|V2|PRE_MERGE|S2|桌面1280px与窄屏375px；独立PG/Redis/LightRAG桩|访问 /admin 核对导航布局，依次进入五个子页观察请求时机|直显五个同层入口且无 P2/P3 占位；桌面侧栏与窄屏抽屉可用；仅进入对应子页触发该模块请求|
|V3|PRE_MERGE|S3|桌面1280px与窄屏375px；Hertz真实入口|浏览器直达 /admin 和五个 /admin 子页、刷新、前进后退，并访问 /admin/unknown|直达与刷新恢复原路径，History 前进后退一致，未知路径展示返回后台入口|
|V4|PRE_MERGE|S4|桌面1280px；独立PG/Redis/LightRAG桩|在后台导航同级切换 /admin/knowledge 与 /admin/graph，并在图谱执行 P0 搜索|图谱与知识文档同级可达，空框无标签请求，联想项可点选、能定位和返回全局|
|V5|PRE_MERGE|S5|独立PG/Redis；Hertz真实入口与HTTP客户端|游客与普通用户访问 /admin；直接请求上述真实管理读写路径及使用管理员会话分别发送显式不受信任的跨站 Origin 及无 Origin 写请求|前端拦截管理视图；合法来源的游客 401、普通用户 403、跨站 Origin 403。缺省 Origin 继续角色校验，合法管理员有效请求按原业务处理。拒绝请求无写入，未知 API 404|
|V6|PRE_MERGE|S6|桌面1280px；错误注入（/api/me延迟与断网、401/403、旧请求慢返回）|模拟登录中、网络失败、退出切号、降权触发 401/403 及旧账号迟到响应|各状态提示清晰分离；401/403 先隔离旧视图再经 getMe 复核；按账号与请求代次丢弃迟到数据，无越权残留。管理员复核仍为 admin 时不循环请求，手工重试可恢复；登录只回本地已知子路径|
|V7|PRE_MERGE|S7|桌面1280px；独立PG/Redis/LightRAG桩；错误注入（坏slug）|从游戏详情进 /admin/graph?game=slug 后测试返回、后退、刷新再返回；访问坏 slug；触发图谱问助手|replaceState 存本地来源（无外链 returnUrl），getGame 带入名称并恢复游戏详情；坏 slug 安全回退；问助手正常|
|V8|PRE_MERGE|S8|桌面1280px；独立PG/Redis|管理员在帖子详情执行置顶/加精，前台操作分区选择器筛选，往返后台后复核|就地置顶加精成功，前台分区筛选正常|
|V9|PRE_MERGE|S9|桌面1280px；独立PG/Redis|分别访问 /admin/channels 与 /admin/topics，编辑分区和推荐话题保存后刷新|共用表单独立定位至目标区块，保存与刷新恢复正确；模拟保存失败保留输入，可重试且不改另一项|
|V10|PRE_MERGE|S10|桌面1280px；独立PG/Redis；错误注入（列表404与500/503）|隔离环境以受控 API 夹具跑启用态草稿/编辑/激活/取消；分别注入 404 与 500/503|启用态全流程通过；404 显示未启用提示，500/503 报接口故障不混淆|
|V11|PRE_MERGE|S11|桌面1280px；独立PG/Redis/LightRAG桩|在 /admin/knowledge 执行创建、状态追踪、分页、删除，并在请求未完成时切换离页|增删追踪分页正常；离页清理或丢弃过期响应，无状态串扰|
|V12|ROLLOUT|S3|实际部署环境（按实际 ECS 访问路径）|管理员直达并刷新 /admin、/admin/channels、/admin/graph 与 /admin/unknown|反代与 Hertz 正确回退 index.html 无 404，子页与未知路径提示正常|

验证命令与退出条件：合并前计划执行 `make pr-check BASE_REF=origin/master`、`make verify`、前端构建及基于 Hertz 真实入口的自动化/浏览器回归（覆盖 V1-V11）；所有 PRE_MERGE 用例通过且提供真实执行日志方可合并，部署后完成 V12 方可收口。

补测导航实际断点两侧，检查焦点、Esc、实际点击目标及横向溢出。记录真实服务与模拟边界。仅在隔离库运行写入测试，拒绝、超时和迟到响应需有反例。前端先跑受影响的 Vitest，用 npm --prefix frontend/xiaolanhe-web run build 验证静态资源。P1 不修改数据模型、服务端协议或模型决策，不做数据库迁移及真实付费模型调用。发布只做只读验证；无法安全进入管理员会话时如实标记受阻，不用首页 HTTP 200 替代。
