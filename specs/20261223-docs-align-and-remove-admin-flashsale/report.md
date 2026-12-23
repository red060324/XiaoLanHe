# 交付报告

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|4|已对齐 `README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md`、`.env.example`，清除已退役 MySQL 8.4 / Volcengine Ark / 旧 4 容器描述并补全 PG17 + LightRAG PG + 5 容器 ECS + Tavily/SearXNG + 管理后台现状|
|E2|T2|DONE|5|已从 `adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx`、`App.tsx` 移除 `flash-sales` 入口、副标题文案与懒加载挂载，并更新 `AdminWorkspace.test.tsx` 断言 5 工具列表及 `/admin/flash-sales` 落入 `unknown`|
|E3|T3|DONE|1|执行 `make web-build`、`make postgres-static`、`make milvus-static`、`make pr-check BASE_REF=origin/master`、`make spec-check` 全部通过（退出码 0）|
|E4|T4|TODO|0|待用户显式批准合并 PR 并触发 ECS 自动部署后执行只读线上验收|
|E5|V1|PASS|3|核对 4 份文档与 `internal/config/config.go` 变量一致，无过时主库/主搜索说明；`make workflow-test`（24/24）、`make postgres-static`、`make milvus-static` 全部通过|
|E6|V2|PASS|152|Vitest 15 files / 152 tests 全绿；`make web-build` 退出码 0，入口包 `assets/index-B3nhZ_bl.js` 为 `301692/512000` bytes，`dist/assets/` 确认不含 `FlashSaleAdmin` chunk（`NO_FLASHSALE_CHUNK_OK`）|
|E7|V3|PASS|1|`make pr-check BASE_REF=origin/master`（含 `fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test`、Go 全量单测、Web 全量单测）与 `make spec-check`（`warnings: []`）全部退出码 0|
|E8|V4|TODO|0|待合并部署至杭州 2G ECS 后执行只读验收|

## 交付说明

- **保留债务**：按既定边界保留后端 `internal/flashsale` API 与 `FlashSaleAdmin.tsx` / `FlashSaleAdmin.test.tsx` 单测，不扩大破坏面；前端生产打包已不再引用或产出 `FlashSaleAdmin` chunk。
- **独立 Code Diff Review 复核**：由独立只读 `Code Diff Reviewer` 子 agent 审阅全量 diff，首轮定位 3 处文档事实细节偏差（`.env.example` 移除未使用的 `XLH_LIGHTRAG_EMBEDDING_ASYMMETRIC`、`README.md` 修正聊天与社区/知识库管理路由、`public-deployment.md` 修正 `Dockerfile.ecs` 路径与端口/回环暴露表述），已全部修正并重跑门禁。
- **排除测试**：本次不涉及后端 Go 业务或 PostgreSQL Schema 变更，未运行 `make postgres-live`。
- **发布与回退**：合并 PR 触发自动构建部署，零数据库变更且不修改容器配额；如遇异常可直接回滚前序镜像版本。
