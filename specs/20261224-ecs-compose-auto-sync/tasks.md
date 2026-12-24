# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|在 `.github/workflows/deploy-ecs.yml` 的 `deploy-ecs` 作业增加 `actions/checkout@v4`（`persist-credentials: false`）、`appleboy/scp-action@v0.1.7` 单文件隔离暂存同步与 `ssh-action` 内先校验正则再注册 `EXIT trap`、`docker compose config --quiet` 预检 + 原子替换 + 无密同步/端口日志输出；同步更新 `deploy/release_workflow_test.go`（含 `verify` 禁词 `scp-action`、YAML 接线严格一致及真实脚本正反例实跑）并跑通 `make pr-check BASE_REF=origin/master` 与 `make spec-check`|
|T2|PRE_MERGE|AC2|V2|更新 `docs/guidance/public-deployment.md`，明确 `/opt/xiaolanhe` 生产运行态部署目录定位、CI 自动同步 `deploy/docker-compose.ecs-2g.yml` 流程与 `--no-deps xiaolanhe` 不自动重启有状态服务边界，并跑通 `make hooks`|
|T3|ROLLOUT|AC3|V3|经用户批准合并 PR 至 `master` 后，核验 GitHub Actions 日志中的 `synced deploy/docker-compose.ecs-2g.yml`、`xiaolanhe is healthy (sha256:...)!` 与 `port xiaolanhe 8088` 回环绑定输出，并实测 `bluebox.redverse.top`、`redverse.top` 与 `kira.redverse.top/healthz` 均返回 HTTP 200|
