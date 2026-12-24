# KiraStream Compose 自动同步参考（脱敏）

- 参考仓库：`red060324/kirastream`
- 基线提交：`3b84c95dc49532ceec76176c8074d85791287e5c`
- 文件位置：`.github/workflows/deploy-backend.yml#L97-L105`

## 核心模式

在 ECS SSH 重建容器之前，CI 通过 `appleboy/scp-action@v0.1.7` 将 Git 仓库中受控的单个生产编排文件同步到宿主机部署目录（`strip_components: 1`），`scp-action` 步骤仅传输编排文件本身，不触碰宿主机私有 `.env` 凭据文件与持久化卷：

- `source: "deploy/docker-compose.ecs.yml"`
- `target: "/opt/kirastream"`
- `strip_components: 1`

> 注：KiraStream 的后续 `ssh-action` 步骤（`deploy-backend.yml#L124-L131`）会改写 `/opt/kirastream/.env` 持久化镜像引用；而小蓝盒按既定安全红线，全程保持宿主机 `deploy/ecs-2g.env` 严格只读，绝不改写。

## XiaoLanHe 适配点

- XiaoLanHe 的 `deploy-ecs` 为独立 job（运行在全新 `ubuntu-latest` runner），因此必须在 `scp-action` 之前显式执行 `actions/checkout@v4`（`persist-credentials: false`）以在 runner 本地检出 `deploy/docker-compose.ecs-2g.yml`。
- `appleboy/scp-action@v0.1.7` 底层以 tar 传输并在远端 `target` 解包：
  - 严禁设置 `rm: true`，`source` 必须为单一字面文件路径 `"deploy/docker-compose.ecs-2g.yml"`（禁止通配符）；
  - 传输到独立暂存目录（如 `/tmp/xlh-compose-sync`，避免 `scp-action` 直接在含 `deploy/ecs-2g.env` 的目录解包），随后在 `ssh-action` 中先对暂存文件执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f ... config --quiet` 校验（含宿主机真实必填变量），校验通过后再原子替换 `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml`；
  - 沿用 `${{ secrets.ECS_USER }}`，严格不触碰 `deploy/ecs-2g.env`、`deploy/searxng/settings.yml`、`/opt/gateway/` 及 KiraStream。
