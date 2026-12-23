# 验证计划

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|本地仓库|核查 `README.md`、`ARCHITECTURE.md`、`docs/guidance/public-deployment.md`、`.env.example` 与 `internal/config/config.go` 变量对齐，并运行 `make workflow-test`、`make postgres-static`、`make milvus-static`|无过时 MySQL 主库/Volcengine Ark 搜索/4-container 描述，所有静态与工作流单测退出码 0|
|V2|PRE_MERGE|S2|Vitest + Vite build|运行 `npm --prefix frontend/xiaolanhe-web test` 与 `make web-build`，检查 `dist/assets/` 文件列表|15 个前端测试文件全绿，`adminTools` 仅 5 项且 `/admin/flash-sales` 解析为 `unknown`，`dist/assets/` 不含 `FlashSaleAdmin` chunk 且入口包 `<= 512000` 字节|
|V3|PRE_MERGE|S1 S2|本地仓库全门禁|运行 `make pr-check BASE_REF=origin/master` 与 `make spec-check`|`fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test`、`test`、`web-test`、`spec-check` 全部通过（退出码 0）|
|V4|ROLLOUT|S2|杭州 2G ECS 只读验证|合入部署后只读检查 `docker ps`、`docker stats`、`/healthz`、`/readyz` 与生产前端入口 js 资源|容器运行镜像与合并 SHA 一致、`restarts=0`、`oom=false`、健康探针 200、生产入口 js 不再引用 `FlashSaleAdmin` chunk|

明确排除项：本次不触碰后端 Go 业务逻辑或 PostgreSQL Schema，因此无需运行 `make postgres-live` 或数据库迁移测试；生产验证严格只读且不读取任何 `.env` 或登录生产管理员账号。
