# 仓库文档对齐现状与管理后台移除秒杀入口

- Format: 2
- Status: READY
- Mode: LITE
- Risk: normal
- Branch: feat/docs-align-remove-admin-flashsale
- Base: 579a6c1fa741b262baf2ff3d59b70a6fe7c171b6
- Owner: Antigravity

## 背景与限制

小蓝盒已完成 PostgreSQL 17 统一存储迁移、Tavily + SearXNG 联网检索、以及 P0–P3 四阶段管理后台（`/admin` 独立工作区、PG 运营看板、`/admin/observability` 技术观测），并运行于杭州 2G ECS 的 5 容器编排（`postgres`、`redis`、`lightrag`、`searxng`、`xiaolanhe`）。但仓库面向 GitHub 读者与部署者的核心文档和 `.env.example` 仍残留已退役的 MySQL 8.4 / Volcengine Ark / 旧 4 容器描述；同时管理后台 `/admin` 仍保留了前台已下线电商能力对应的「秒杀管理（`/admin/flash-sales`）」入口。

- **做**：
  1. 对齐仓库文档与示例配置：`README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md`、`.env.example`，清除已退役的 MySQL 8.4 与 Volcengine Ark 过时示例，补全 PostgreSQL 17 + LightRAG PG 后端 + Redis 7.4 + SearXNG 5 容器架构、Tavily + SearXNG 搜索配置与 `adminops`/`adminobs` 管理后台模块说明（保留可选的本地 Milvus / RocketMQ 集成档案准确说明，不破坏 `deploy/` 静态检查）。
  2. 从 `/admin` 管理后台彻底移除「秒杀管理」模块入口：从 `adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx`、`App.tsx` 移除 `flash-sales` 导航项、首页卡片、路由分支、图标与 `FlashSaleAdmin` 懒加载引用，更新首页副标题文案；访问 `/admin/flash-sales` 落入既有的 `unknown`（页面不存在 + 返回管理后台首页）态。
- **不做**：不删除后端 `internal/flashsale` API、数据库表或历史迁移；不修改 `deploy/docker-compose.*.yml` 编排和容器配额；不做图片上传；不在本期改动 AI 助手检索逻辑或新增评测页面（留待独立规格）。

|U|原话|出处|
|---|---|---|
|U1|我们先不做图片上传，没有这个服务；我们github上的文档啥的你修一下对其一下；还有我们的后台，不需要「秒杀」模块|2026-12-23 用户需求|
|U2|就先把前两个做了|2026-12-23 用户确认优先级|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|README.md#L15-L35|README 仍写着 `.env.example` 含旧 MySQL 示例且本地引导偏 Milvus 优先，未涵盖 P2/P3 管理后台接口|须保留 `AGENTS.md` 链接以免破坏 `.agents/tests/test_workflow.py`|
|R2|git|ARCHITECTURE.md#L160-L176|模块清单缺少 `adminops`/`adminobs`，末尾仍写作 `4-container stack`（实际含 `searxng` 为 5 容器）|仅对齐当前已上线代码事实，不新增未实现架构承诺|
|R3|git|docs/guidance/public-deployment.md#L1-L35|公网部署指南顶部存储归属、Render 示例与运维章节仍以已退役的 MySQL 8.4/InnoDB 为主库|如实反映 PostgreSQL 17 主库 + 杭州 2G ECS 现网拓扑，并注明 Milvus/RocketMQ 仅为可选集成配置|
|R4|git|.env.example#L1-L45|环境变量示例仍使用 MySQL DSN 与 Volcengine Ark 搜索/抓取变量，未对齐 `internal/config/config.go` 中的 PostgreSQL、Tavily 与 OTel 变量|变量名须逐项与 `internal/config/config.go` 一致，不含真实凭据|
|R5|git|frontend/xiaolanhe-web/src/lib/adminRoute.ts#L1-L35|`adminTools` 仍包含 `flash-sales`（秒杀管理），使侧栏、抽屉、首页卡片和 `/admin/flash-sales` 路由对外可见|移除后 `adminTools` 保留其余 5 个工具（`channels`、`topics`、`knowledge`、`graph`、`observability`）|
|R6|git|frontend/xiaolanhe-web/src/components/AdminTools.tsx#L1-L49|`AdminTools` 懒加载 `FlashSaleAdmin` 并接收仅秒杀页使用的 `ownerId` 属性；`AdminWorkspace.tsx#L183` 首页副标题含「秒杀活动」|同时清理 `AdminWorkspace.tsx` 图标/文案与 `App.tsx` 多余的 `ownerId` 传递，保留后端 `internal/flashsale` 与 `FlashSaleAdmin.tsx` 既有组件单测以免扩大破坏面|

**作者反例核验（LITE normal）**：
1. *反例 1（误删 `AGENTS.md` 链接或破坏 workflow 测试）*：`.agents/tests/test_workflow.py:83` 断言 `README.md` 必须引用 `AGENTS.md`；修改 `README.md` 时保留该入口并在 `PRE_MERGE` 运行 `make workflow-test` 验证。
2. *反例 2（误动 `deploy/docker-compose.lightrag.yml` 引发 `milvus-static` 失败）*：`deploy/check-lightrag-compose.sh` 与 `deploy/ci_workflow_test.go` 校验 Milvus 集成编排变量；本期不触碰任何 `deploy/docker-compose*.yml` 或 `deploy/lightrag/*`，仅更新文档说明与 `.env.example`。
3. *反例 3（残留 `/admin/flash-sales` 路由或打包进独立 chunk）*：若只隐藏卡片而保留 `adminTools` 或 `AdminTools.tsx` 的 `lazy(() => import('./FlashSaleAdmin'))`，直达 URL 仍可打开且构建产物仍产出 `FlashSaleAdmin-*.js`。通过将 `flash-sales` 从 `adminTools`、`AdminWorkspace`、`AdminTools` 彻底移除，可确保 `/admin/flash-sales` 明确返回 `unknown` 页面不存在态且生产打包不再包含 `FlashSaleAdmin` chunk。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2 R1 R2 R3 R4|更新 `README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md` 与 `.env.example`，清除已退役 MySQL 8.4 / Volcengine Ark 过时示例，准确对齐当前 PostgreSQL 17 + LightRAG PG + Redis 7.4 + SearXNG 5 容器架构、Tavily + SearXNG 搜索及管理后台能力|GitHub 访客与开发者按文档配置会直接踩到已删除的 MySQL/Ark 变量与错误拓扑|仅改 README 不改部署指南与 `.env.example`（仍留明显矛盾）|-|
|I2|USER|U1 U2 R5 R6|从 `/admin` 工作区彻底移除「秒杀管理」入口（`adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx`、`App.tsx` 及对应单测），保留其余 5 个管理工具，直达 `/admin/flash-sales` 进入 `unknown`（页面不存在）态且构建产物不再打包 `FlashSaleAdmin` chunk|后台持续展示已废弃的秒杀卡片、侧栏项与不可用提示页|仅隐藏卡片不移除路由（直达链接仍暴露）|-|
|I3|EXISTING|R1 R5 R6|保留后端 `internal/flashsale` API 与 `FlashSaleAdmin.test.tsx` 单测、`README.md` 的 `AGENTS.md` 引导、以及 `/admin` 其余 5 个工具（分区、推荐话题、知识文档、知识图谱、系统观测）与 P2 运营看板行为不变|扩大改动面导致既有单测或后台其他功能回归|无更小替代（保持现状不变）|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1 I3|`README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md` 与 `.env.example` 不再以已退役的 MySQL 8.4 或 Volcengine Ark 作为主存储/主搜索示例，准确反映 PostgreSQL 17 统一存储、LightRAG PG 后端、5 容器 ECS 架构、Tavily + SearXNG 搜索、`adminops`/`adminobs` 及 P3 观测能力，且通过 `make pr-check BASE_REF=origin/master`。|
|AC2|I2 I3|`adminTools` 仅包含 5 个工具（`channels`、`topics`、`knowledge`、`graph`、`observability`），`/admin` 首页卡片、侧栏/抽屉导航与首页副标题均不出现「秒杀」字样；访问 `/admin/flash-sales` 解析为 `unknown`（显示「页面不存在」及返回首页入口）；前端生产构建 `dist/assets/` 不再包含 `FlashSaleAdmin` chunk，且其余 5 个后台子页与所有前端单测通过。|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|仓库文档与 `.env.example` 已更新。|检查 4 份文件的 MySQL/Ark/4-container 过时表述，核对环境变量名与 `internal/config/config.go` 一致性，并运行 `make pr-check BASE_REF=origin/master`。|无过时主库/主搜索说明，保留 `AGENTS.md` 引导，`make pr-check`（含 `workflow-test`、`architecture`、`spec-drift`、Go/Web 测试）全绿。|
|S2|AC2|管理员进入 `/admin` 首页或直达 `/admin/flash-sales`。|运行 `AdminWorkspace.test.tsx`、`App.test.tsx` 与全量 Vitest，并执行 `make web-build` 检查构建产物。|后台展示 5 个工具且无「秒杀」入口，`/admin/flash-sales` 返回 `unknown` 态，生产 `dist/assets/` 无 `FlashSaleAdmin-*.js` 且入口包大小在 512 KB 预算内。|
