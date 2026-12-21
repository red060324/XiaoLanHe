# P2 任务拆解

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC3|V4|扩展 `MessageMetadata`（显式 `*bool` `degraded` 与受控 8 值低基数 `degradeReasons`）、`saveAssistantMessage` `hasMeta` 条件、`Answer` 与 `DegradationStream`，并在 `UnifiedAssistant`（含本地全失败后联网补搜、联网补搜失败、Replan 预算/报错及 T0/T1 提前返回）、`ReActDeepSearchAgent`（含 `reactRunState` 来源错、零工具非游戏拒答排除、全出口回退合并与中断/零证据）与 `DeepSearchExecutor` 补齐同步与流式全路径降级透传及单测|
|T2|PRE_MERGE|AC4|V6 V7|新增向后兼容事务迁移 `005_admin_ops_indexes.sql`（含 `SET LOCAL lock_timeout='5s'` 与 4 个轻量时间索引），实现 `internal/adminops/{entity,usecase,repository/postgres}` 单连接 `READ ONLY REPEATABLE READ` 事务 3s 超时（映射 PG `57014`）、按 `window` 定容 `<= 3` 项的 30s 短缓存（双检北京时间日期并返回副本）与 `(window, 北京时间日期)` 单飞收敛，并经 `internal/storage.Bundle` 装配|
|T3|PRE_MERGE|AC2 AC3 AC5|V3 V5 V8|实现 `internal/adminops/{presenter,entry}` 的 `GET /api/admin/ops/overview`（`RequireRole(RoleAdmin)`、窗口白名单、`Cache-Control: no-store`、504/503 超时与故障映射、北京时间历史创建口径、窗口去重独立发帖人数、全站 `published` 存量、升序零填充 `days` 及助手四态覆盖计算），在 `cmd/xiaolanhe/main.go` 注册路由并完成后端隔离 PG 与 HTTP 契约验证|
|T4|PRE_MERGE|AC1 AC2 AC3 AC5 AC6|V1 V2 V9 V10 V11 V12|在前端新增 `getAdminOpsOverview` 与轻量 `AdminOpsPanel` 组件并仅在 `/admin` 首页上方按需挂载（默认 `7d`、表格最新日期在前、全站发布态存量与 `partial` 分母文案、`data.window === activeWindow` 切窗隔离与 `AbortError` 静默、500/503/504 局部报错重试不阻塞 5 工具入口、401/403 经 `AdminGate` 降权复核、桌面 1280px 与 375px 窄屏限高滚动与稳定骨架占位），完成 Vitest、真实入口浏览器回归与全仓门禁|
|T5|ROLLOUT|AC1 AC4 AC6|V13|经人工批准合并发布至杭州 2G 共享 ECS 后，执行只读线上验收（镜像版本、零重启、零 OOM、容器内存上限、迁移 `005` 已应用、健康就绪、`/admin` 回退与 `/api/admin/ops/overview` 未登录 401 鉴权）|

依赖与执行顺序：先实施 T1（助手降级持久化）与 T2（迁移 `005` + `adminops` 核心与仓储），再实施 T3（HTTP 入口与后端契约验证），最后实施 T4（前端首页按需接入、前端 Vitest 与双视口联调回归）；每项先补失败测试并完成本项全套断言后再推进下一项。T5 仅在用户明确批准合并并触发部署后执行。合并前退出条件：T1–T4 全部 `DONE`，V1–V12 全部 `PASS` 且在 `report.md` 记录真实执行命令与非零执行数（隔离 PG 跳过数必须为 0）；发布完成条件：T5 与 V13 `PASS`。
