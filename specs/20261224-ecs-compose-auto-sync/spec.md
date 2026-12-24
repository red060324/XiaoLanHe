# ECS 部署自动同步 docker-compose.ecs-2g.yml

- Format: 2
- Status: READY
- Mode: FULL
- Risk: high
- Branch: feat/ecs-compose-auto-sync
- Base: 38e2fbe9e7920d90d9d3caa2fd08b965e322b4ad
- Owner: Antigravity

## 目标与边界

确立 `/opt/xiaolanhe` 在生产 ECS 上作为**单向接收 CI 发布制品的运行态部署目录**（而非人工 `git pull` 的开发工作区）的工程定位，并补齐 `.github/workflows/deploy-ecs.yml` 缺失的 `deploy/docker-compose.ecs-2g.yml` 自动同步环节，消除“改动 Compose 触发发布却未落盘生效、需人工登 ECS 补同步”的配置漂移。

**明确不做**：严禁触碰 ECS `/opt/gateway/`、KiraStream 仓库及 `8080` 端口；保持宿主机 `deploy/ecs-2g.env` 在 CI 中严格只读（零覆盖、零写回）；不同步除 `deploy/docker-compose.ecs-2g.yml` 之外的任何文件或整仓；不修改 `scripts/check-deploy-needed.sh` 触发白名单或镜像构建逻辑；不自动重启有状态容器（`postgres`/`redis`/`lightrag`/`searxng` 仍由 `--no-deps xiaolanhe` 保护）；不改动任何 Go 业务代码或前端代码。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2|在 `.github/workflows/deploy-ecs.yml` 的 `deploy-ecs` 作业中增加 `actions/checkout@v4`（`persist-credentials: false`）与 `appleboy/scp-action@v0.1.7`（仅同步单一字面文件 `deploy/docker-compose.ecs-2g.yml` 至独立暂存目录，严禁 `rm: true`），并在随后 `ssh-action` 中先基于宿主机真实 `deploy/ecs-2g.env` 执行 `docker compose config --quiet` 预检、通过后再原子替换 `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml`（失败则清理暂存并保留原文件无损），随后按既有逻辑执行 `pull`、`up -d --no-build --no-deps xiaolanhe`、健康与 `.Image` 核对及旧镜像清理；同步更新 `deploy/release_workflow_test.go` 离线验证上述全部步骤与正反例|改动 Compose 合并后线上仍运行旧版编排文件，持续配置漂移并迫使人工 SSH 补同步|单文件暂存传输 + 既有 SSH 内预检原子替换，零依赖生产机 Git、零改写 `ecs-2g.env`|-|
|I2|USER|U1 U2|更新 `docs/guidance/public-deployment.md`：明确 `/opt/xiaolanhe` 作为生产运行态部署目录的定位、CI/CD 自动校验并同步 `deploy/docker-compose.ecs-2g.yml` 的流程（移除“人工补同步 Compose 端口”指引），并显式声明有状态服务（`postgres`/`redis`/`lightrag`/`searxng`）不随 `--no-deps xiaolanhe` 自动重启的边界|部署文档仍引导运维手工同步 Compose，与实际 CI/CD 行为及目录定位矛盾|仅更新既有部署文档相关段落，不新增多余文档|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|`.github/workflows/deploy-ecs.yml` 的 `deploy-ecs` 作业按严格顺序执行 3 步：① `actions/checkout@v4`（`persist-credentials: false`）；② `appleboy/scp-action@v0.1.7` 将单一字面路径 `deploy/docker-compose.ecs-2g.yml`（`strip_components: 1`，严禁 `rm: true`）传输至按 `github.run_id` + `github.run_attempt` 隔离的独立暂存目录 `/tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}`；③ `appleboy/ssh-action@v1.2.2` 通过 `env.COMPOSE_STAGE_DIR`（与 `scp-action` `target` 严格一致）接收暂存路径，先校验 `COMPOSE_STAGE_DIR` 路径正则再注册 `EXIT` `trap` 清理暂存目录与 `.next`，复制到 `deploy/.docker-compose.ecs-2g.yml.next` 并以宿主机真实 `deploy/ecs-2g.env` 执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet`；校验通过后原子 `mv -f` 替换 `deploy/docker-compose.ecs-2g.yml` 并输出无密日志 `synced deploy/docker-compose.ecs-2g.yml`，随后继续既有 digest 拉取、`--no-build --no-deps xiaolanhe`、健康与 `.Image` 核对、输出无密端口映射 `docker compose ... port xiaolanhe 8088` 及定向旧镜像清理；校验失败立即非零退出并完整保留原 `deploy/docker-compose.ecs-2g.yml`、`0400` 只读 `deploy/ecs-2g.env` 及任何非白名单路径；`deploy/release_workflow_test.go`（含 `verify` 禁词增加 `scp-action`）、`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿|
|AC2|I2|`docs/guidance/public-deployment.md` 明确写清 `/opt/xiaolanhe` 是生产运行态部署目录（非开发 Git 工作区）、CI/CD 自动校验并下发 `deploy/docker-compose.ecs-2g.yml`（无需手工同步 Compose 或 `git pull`）、宿主机仅独立保管 `deploy/ecs-2g.env` 与持久化卷，以及 `--no-deps xiaolanhe` 不自动重启 4 个有状态服务的边界；`make hooks` 文档链接校验全绿|
|AC3|I1 I2|经用户批准合入 `master` 后，GitHub Actions 实跑完成 `deploy/docker-compose.ecs-2g.yml` 暂存同步、宿主机 `config --quiet` 预检、原子落盘与 `xiaolanhe` 重建，Actions 日志可观测 `synced deploy/docker-compose.ecs-2g.yml`、`xiaolanhe is healthy (sha256:...)!` 与 `127.0.0.1:8088` 端口绑定（前提为宿主机 `ecs-2g.env` 未显式覆盖 `XLH_HTTP_BIND`），且执行路径仅限 `/tmp/xlh-compose-sync-*` 与 `/opt/xiaolanhe`；`https://bluebox.redverse.top/healthz`、`/readyz`、`https://redverse.top` 与 `https://kira.redverse.top/healthz` 均返回 HTTP 200|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|离线 Go 测试（`deploy/release_workflow_test.go`，`gopkg.in/yaml.v3`）+ `bash -n` + 全仓 `make pr-check` 与 `make spec-check`|解析 `.github/workflows/deploy-ecs.yml` 校验 `verify` 禁词（含 `scp-action`）与 `deploy-ecs` 3 步契约（含 `scp-action` `target` 与 `ssh-action` `env.COMPOSE_STAGE_DIR` 严格一致）；提取真实 SSH 脚本做 `bash -n`，并以桩 `docker`/`curl`、`0400` 只读 `deploy/ecs-2g.env`、旧版 `deploy/docker-compose.ecs-2g.yml` 及暂存新版 Compose 实跑成功与失败反例（非法 `COMPOSE_STAGE_DIR` 指向真实非白名单目录、缺失暂存文件、`config --quiet` 失败）|契约与 `bash -n` 全绿；成功时 `STUB_LOG` 在 `pull`/`up` 前精确记录 `.next` 的 `config --quiet`、`deploy/docker-compose.ecs-2g.yml` 更新为新版内容、输出 `synced` 与端口映射、暂存目录与 `.next` 被清理、`ecs-2g.env` 零修改且权限保持 `0400`；三类失败反例均非零退出、原 Compose 字节不变、非白名单目录及其文件完好保留、不执行 `pull`/`up`/`rmi`/`prune` 且不遗留 `.next`；`make pr-check` 与 `make spec-check` 退出码 0|
|S2|AC2|仓库文档检查环境|核对 `docs/guidance/public-deployment.md` 变更并执行 `make hooks`|文档准确反映运行态目录定位、CI 自动下发 Compose、无人工补同步指引与有状态服务边界；`make hooks` 退出码 0|
|S3|AC3|PR 获用户明确批准合入 `master` 并触发杭州 ECS 自动部署|观察 GitHub Actions `verify`/`build-and-push`/`deploy-ecs`（含 `scp-action` 与 `ssh-action`）日志中的 `synced`、健康核对与 `port xiaolanhe 8088` 输出，实测 `bluebox.redverse.top`、`redverse.top` 与 `kira.redverse.top/healthz` 端点|Actions 三作业全绿并输出 `synced deploy/docker-compose.ecs-2g.yml`、`xiaolanhe is healthy (sha256:...)!` 及 `127.0.0.1:8088`（或如实记录 `ecs-2g.env` 显式覆盖值），操作仅限 `/tmp/xlh-compose-sync-*` 与 `/opt/xiaolanhe`；线上四端点均返回 HTTP 200|
