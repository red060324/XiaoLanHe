# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|对齐 `README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md` 与 `.env.example`，清除已退役 MySQL 8.4 / Volcengine Ark 主配置说明并补齐 PG17 + 5 容器 + Tavily/SearXNG + 管理后台现状|
|T2|PRE_MERGE|AC2|V2|从 `adminRoute.ts`、`AdminWorkspace.tsx`、`AdminTools.tsx`、`App.tsx` 移除 `/admin` 秒杀模块入口与懒加载挂载，同步更新 `AdminWorkspace.test.tsx` 等前端单测|
|T3|PRE_MERGE|AC1 AC2|V1 V2 V3|运行全量 Vitest、`make web-build`、`make pr-check BASE_REF=origin/master` 与 `make spec-check`，核验构建产物与门禁全绿|
|T4|ROLLOUT|AC2|V4|用户批准合并 PR 并触发 ECS 自动部署后，只读验证生产 `/admin` 与前端构建产物无 `FlashSaleAdmin` 入口且 `/healthz`/`/readyz` 正常|

顺序与依赖：`T1` 与 `T2` 互不冲突可并行实施；`T3` 依赖 `T1` 与 `T2` 完成；`T4` 依赖用户显式批准合并 PR。后续工作（AI 助手时效检索修复、管理后台评测工作台）按独立规格另行立项。
