# 设计与边界

## 1. 需求映射与方案选型

### AC1：`deploy-ecs` 作业自动校验并原子同步 `deploy/docker-compose.ecs-2g.yml`
- **所有权**：`.github/workflows/deploy-ecs.yml`、`deploy/release_workflow_test.go`。
- **选定方案**：
  1. **Step 1（检出）**：在 `deploy-ecs` 作业首步增加 `actions/checkout@v4`（`with: persist-credentials: false`），复用顶层 `permissions: contents: read`，确保 runner 磁盘不残留 `GITHUB_TOKEN`。
  2. **Step 2（单文件隔离暂存传输）**：使用 `appleboy/scp-action@v0.1.7`（与 KiraStream 同版本）：
     - `host: ${{ secrets.ECS_HOST }}`
     - `username: ${{ secrets.ECS_USER }}`
     - `key: ${{ secrets.ECS_SSH_KEY }}`
     - `source: "deploy/docker-compose.ecs-2g.yml"`（单一字面路径，禁止通配符）
     - `target: "/tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}"`（按 run_id + run_attempt 隔离，永不与 `/opt/xiaolanhe/deploy/ecs-2g.env` 同目录解包，也永不因旧残留文件触发覆盖冲突）
     - `strip_components: 1`
     - 严禁配置 `rm: true`。
  3. **Step 3（SSH 预检 + 原子替换 + 既有发布）**：
     - 通过 `env` 与 `envs` 将 `COMPOSE_STAGE_DIR: /tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}`（与 Step 2 `target` 严格同值）传入 `appleboy/ssh-action@v1.2.2`。
     - 在 `docker login` 之前先校验 `IMAGE_DIGEST`、`XLH_APP_IMAGE` 与 `COMPOSE_STAGE_DIR` 正则，再注册 `EXIT trap`（确保即便 `docker login` 失败也自动清理暂存目录，且正则不通过时绝不触发 `rm -rf`）：
       ```bash
       if [[ ! "$COMPOSE_STAGE_DIR" =~ ^/tmp/xlh-compose-sync-[A-Za-z0-9._-]+$ ]]; then
         echo "ERROR: invalid COMPOSE_STAGE_DIR: ${COMPOSE_STAGE_DIR}" >&2
         exit 1
       fi
       deploy_dir="${XLH_DEPLOY_DIR:-/opt/xiaolanhe}"
       staged_compose="${COMPOSE_STAGE_DIR}/docker-compose.ecs-2g.yml"
       next_compose="${deploy_dir}/deploy/.docker-compose.ecs-2g.yml.next"
       trap 'rm -rf "$COMPOSE_STAGE_DIR" "$next_compose"' EXIT
       ```
     - 进入 `cd "$deploy_dir"` 后，在 `pull`/`up` 之前校验暂存文件并原子替换：
       ```bash
       if [ ! -f "$staged_compose" ]; then
         echo "ERROR: staged compose file missing: ${staged_compose}" >&2
         exit 1
       fi
       cp "$staged_compose" deploy/.docker-compose.ecs-2g.yml.next
       if ! docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet; then
         echo "ERROR: staged docker-compose.ecs-2g.yml failed config validation; existing compose left untouched" >&2
         exit 1
       fi
       mv -f deploy/.docker-compose.ecs-2g.yml.next deploy/docker-compose.ecs-2g.yml
       echo "synced deploy/docker-compose.ecs-2g.yml"
       ```
     - 保持 `deploy/ecs-2g.env` 严格只读，后续 `pull`、`tag :latest`、`up -d --no-build --no-deps xiaolanhe`、20s 健康 + `.Image == expected` 核对、失败 50 行日志保持不变；健康核对通过后打印无密端口绑定 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml port xiaolanhe 8088 || true` 供 Actions 日志直接核验回环绑定，再执行双保险旧镜像清理。
  4. **测试覆盖**：更新 `deploy/release_workflow_test.go`：
     - `verify` 禁词红线追加 `"scp-action"`；
     - 断言 `deploy-ecs` 精确包含 3 步：`actions/checkout@v4`（`persist-credentials: "false"`）、`appleboy/scp-action@v0.1.7`（`source: "deploy/docker-compose.ecs-2g.yml"`、`strip_components: "1"`、`target: "/tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}"`、无 `rm: "true"`）、`appleboy/ssh-action@v1.2.2`（`env.COMPOSE_STAGE_DIR` 与 `scp-action` `target` 严格相等且 `envs` 含 `COMPOSE_STAGE_DIR`）；
     - 提取真实 SSH 脚本实跑正反例（有效暂存目录在测试中通过 `os.MkdirTemp("/tmp", "xlh-compose-sync-test-")` + `t.Cleanup` 构造以兼容 macOS）：
       - 成功场景：断言 `STUB_LOG` 在 `pull`/`up` 之前精确出现 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet`；断言输出包含 `synced deploy/docker-compose.ecs-2g.yml` 与端口输出；断言 `deploy/docker-compose.ecs-2g.yml` 被原子替换为新版、暂存目录与 `.next` 被清理、`0400` 只读 `ecs-2g.env` 字节与权限均不变；
       - 非法 `COMPOSE_STAGE_DIR` 反例：传入真实存在的非白名单目录及哨兵文件，断言非零退出且该目录与哨兵文件未被 `trap` 删除、原 Compose 字节不变、零调用 `pull`/`up`/`rmi`/`prune`；
       - 缺失暂存文件与 `config --quiet` 失败反例：均非零退出、原 Compose 字节不变、无 `.next` 残留、零调用 `pull`/`up`/`rmi`/`prune`。
- **拒绝的替代方案**：
  - 拒绝保留人工 SSH `git pull` 补同步（配置漂移、错误把运行态部署目录当开发工作区）；
  - 拒绝直接用 `scp-action` 覆盖 `/opt/xiaolanhe/deploy`（缺少预检会破坏坏配置时的旧 Compose 与回滚命令，且与密钥文件同目录解包增加误删风险）。

### AC2：`docs/guidance/public-deployment.md` 对齐目录定位与自动同步流程
- **所有权**：`docs/guidance/public-deployment.md`。
- **选定方案**：明确 `/opt/xiaolanhe` 是单向消费 CI 制品的运行态部署目录（宿主机仅独立保管 `deploy/ecs-2g.env` 与数据卷）；更新 `Automated CI/CD Release Gate` 记录自动校验并同步 `deploy/docker-compose.ecs-2g.yml` 步骤；移除手工同步 Compose 端口的旧指引；显式说明 `--no-deps xiaolanhe` 刻意不自动重启 4 个有状态服务（变更 PG/Redis/LightRAG/SearXNG 配置仍需受控运维窗口执行）。

### AC3：合并后线上自动同步与零干扰验收
- **所有权**：GitHub Actions + 杭州 ECS `/opt/xiaolanhe`（严禁触碰 `/opt/gateway/` 及 KiraStream）。
- **选定方案**：经用户批准合入 `master` 后，监控 Actions `verify` -> `build-and-push` -> `deploy-ecs`，直接从 Actions 日志核验 `synced deploy/docker-compose.ecs-2g.yml`、`xiaolanhe is healthy (sha256:...)!`、`port xiaolanhe 8088`（预期 `127.0.0.1:8088`）及变更路径仅限 `/tmp/xlh-compose-sync-*` 与 `/opt/xiaolanhe`，并实测 `bluebox.redverse.top`（`/healthz`、`/readyz`）、`redverse.top` 与 `kira.redverse.top/healthz` 均返回 HTTP 200。

## 2. 风险、权限与回退

- **权限与安全边界**：仅复用既有 `ECS_HOST`/`ECS_USER`/`ECS_SSH_KEY` 与 `contents: read`，不新增凭据；`COMPOSE_STAGE_DIR` 严格白名单正则先于 `trap` 执行，防 `rm -rf` 误伤；`deploy/ecs-2g.env` 严格只读。
- **失败与回退**：若 `config --quiet` 失败，旧 `deploy/docker-compose.ecs-2g.yml` 保持原样且不重启容器；若新版容器健康检查失败，直接 `git revert` PR 合并即可自动把上一版 Compose 与镜像同步回 ECS，或按 `public-deployment.md` 手动指定上一版镜像回滚。
- **Clean Architecture 与资源预算**：零改动 Go 生产业务代码、前端代码与 5 容器内存预算。
