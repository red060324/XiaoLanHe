# P1 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1 V2|从 AccountSettings 移除社区/秒杀/知识文档管理卡片及初始化文档预取；顶栏移除图谱入口，管理员头像菜单二选一（个人中心/管理后台），游客与普通用户不变；建立 /admin 独立壳层，直显五个同层入口（/admin/channels、/admin/topics、/admin/flash-sales、/admin/knowledge、/admin/graph），桌面侧栏、窄屏抽屉，无 P2/P3 占位，各子页按需挂载请求|
|T2|PRE_MERGE|AC2|V3 V4|在同 SPA 内新增小型路径映射与浏览器 History 同步（pushState/popstate），App.tsx 继续管理登录态与前台原有 View；支持 /admin 及五子页直达、刷新、前进后退恢复，未知 /admin/* 路径显示返回后台；图谱与知识文档同级并保留 P0 搜索|
|T3|PRE_MERGE|AC3|V5 V6|复用 getMe（/api/me 返回 401 视为 null），区分登录中、普通用户、会话失效、退出切号、降权与网络失败；管理态遇 401/403 先隔离旧视图再复核，不承诺实时推送；按账号与请求代次丢弃迟到响应；服务端权限与 Origin 校验保持不变|
|T4|PRE_MERGE|AC4|V7 V8|前台游戏详情进入 /admin/graph?game=slug 前用 replaceState 保存本地来源（禁用外链 returnUrl），复用 getGame(slug) 带入名称并处理坏 slug 回退，后退与刷新后返回恢复详情；保留图谱问助手、帖子详情置顶加精及前台分区选择器|
|T5|PRE_MERGE|AC5|V9 V10 V11|/admin/channels 与 /admin/topics 复用现有 CommunityAdmin 表单按路由独立定位，不重做业务；/admin/flash-sales 保留启用态操作并区分 404 未启用与其他接口故障；/admin/knowledge 承接文档创建、追踪、分页、删除与离页清理|
|T6|ROLLOUT|AC2|V12|发布上线后通过实际站点入口核验 /admin 深链直达、刷新及未知路径回退，确认不返回 404|

依赖与退出条件：T2 先建默认不挂载业务的路由边界，再做 T3 权限后接入 T1、T4、T5。每项先补失败测试；T6 依赖 T1-T5 合并发布。合并前退出条件：T1-T5 完成、V1-V11 全部通过且无未说明跳项；发布退出条件：T6 与 V12 通过。
