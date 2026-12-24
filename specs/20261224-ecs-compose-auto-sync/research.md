# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|可选宿主机补同步提示 啥玩意？？你这讲的啥；你确定这个操作是合理的吗？|2026-12-24 用户对 PR #28 合并后人工补同步提示的质疑|
|U2|你补上；ECS 上 /opt/xiaolanhe 是纯部署目录，还是你平时也会在上面手动跑 git 命令的仓库。这个问题你不因该问我，你分析一下这里算什么？应该是什么|2026-12-24 用户明确要求补齐自动同步并明确部署目录定位|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|scripts/check-deploy-needed.sh#L25-L37|`deploy/docker-compose.ecs-2g.yml` 已在触发自动部署的路径白名单中，改动 Compose 会触发 `build-and-push` 与 `deploy-ecs`|仅负责判定触发，不负责文件下发|
|R2|git|.github/workflows/deploy-ecs.yml#L114-L178|`deploy-ecs` 作业目前仅包含 1 个 `appleboy/ssh-action@v1.2.2` 步骤，既没有 `actions/checkout@v4` 检出仓库，也没有向 ECS 同步 `deploy/docker-compose.ecs-2g.yml`；因此改动 Compose 合并后虽触发了部署，但 ECS 仍沿用宿主机旧版 Compose 文件，造成仓库与线上配置漂移|真实 ECS 传输、校验与端口收敛结果需合并后在 Actions 与线上核验|
|R3|git|deploy/docker-compose.ecs-2g.yml#L140-L157|仓库中 `xiaolanhe` 已改为 `"${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088"` 回环默认绑定，但因未自动同步，ECS 上实际生效的仍是旧 Compose 映射|依赖宿主机 `deploy/ecs-2g.env` 保持只读且未显式覆盖 `XLH_HTTP_BIND=0.0.0.0`|
|R4|git|deploy/release_workflow_test.go#L261-L270|`TestDeployECSInlineScriptBehavior` 当前断言 `len(deploy.Steps) != 1`（`L264`）并假设 `deploy.Steps[0]`（`L267`）是 SSH 步骤；新增 checkout 与 scp 步骤后必须同步更新该测试以校验全部 3 步顺序、目标与安全红线|离线 Go 测试可验证 YAML 契约与真实 SSH 脚本行为，无法替代真实 SCP 网络传输|
|R5|git|docs/guidance/public-deployment.md#L55-L95|部署文档仍将 Compose 端口同步写成手工运维命令，未体现 CI/CD 自动下发 `deploy/docker-compose.ecs-2g.yml` 且 `/opt/xiaolanhe` 作为生产运行时部署目录的定位|文档需与流水线实际行为严格一致|
|R6|file|evidence/kirastream-compose-sync.md|KiraStream（`3b84c95dc49532ceec76176c8074d85791287e5c`，`deploy-backend.yml#L97-L105`）在部署前通过 `appleboy/scp-action@v0.1.7`（`strip_components: 1`）自动同步单个 Compose 文件至 ECS（其后续 SSH 会改写 `.env`，而小蓝盒全程保持 `ecs-2g.env` 严格只读）；小蓝盒 `deploy-ecs` 须先加 `actions/checkout@v4`（`persist-credentials: false`）并避免在含密钥目录直接解包或未经校验覆盖旧 Compose|参考模式，权限沿用 `${{ secrets.ECS_USER }}` 且严禁触碰 `/opt/gateway/` 与 KiraStream|

## 根因分析、目录定位与反例边界

1. **生产目录定位（`/opt/xiaolanhe` 算什么？应该是什么？）**：
   - `/opt/xiaolanhe` 在生产 ECS 上**不是开发工作区**，而是**运行态部署目录（Deployment Runtime Directory）**。
   - 镜像已由 GitHub Actions 单向构建推送并下发至 ECS，与其强绑定的运行时编排文件 `deploy/docker-compose.ecs-2g.yml` 属于发布制品的一部分，应由同一条 CI/CD 流水线以 Git 为单一事实来源自动下发；宿主机仅独立保管私有凭据 `deploy/ecs-2g.env` 与持久化 Docker 卷。
   - 此前以“担心破坏宿主机潜在 git 状态”为由拒绝自动同步并要求人工 SSH `git pull`，属于把生产部署目录错当开发工作区的反模式。
2. **替代方案对比**：
   - **方案 A（保留手工补同步）**：**否定**——造成 `check-deploy-needed.sh` 与 `deploy-ecs` 行为割裂，仓库与线上配置长期漂移。
   - **方案 B（在 ECS 上由 CI 执行 `git pull`）**：**否定**——强依赖生产机持有 Git 仓库、读仓权限与干净工作树，并把无关源码暴露到生产机。
   - **方案 C（选定：CI `checkout` + `scp-action` 暂存传输 + SSH 预检校验后原子替换 `deploy/docker-compose.ecs-2g.yml`）**：零依赖生产机 Git 环境，仅同步单个 Compose 文件，保持 `deploy/ecs-2g.env`、`/opt/gateway/` 与 KiraStream 零触碰。
3. **高风险反例与硬边界**：
   - **反例 1（`scp-action@v0.1.7` tar 解包与同目录误删风险）**：`appleboy/scp-action@v0.1.7` 底层以 tar 在 `target` 解包。若直接以 `/opt/xiaolanhe/deploy` 为 `target` 且误配 `rm: true` 或通配符，会清空同目录下的 `deploy/ecs-2g.env` 与 `deploy/searxng/settings.yml`。红线：严禁 `rm: true`，`source` 必须为单一字面路径 `"deploy/docker-compose.ecs-2g.yml"`，且 `target` 指向独立暂存目录（如 `/tmp/xlh-compose-sync`），不与密钥同目录解包；同时确认目标文件属主/权限与 `ECS_USER` 匹配（否则替换失败并显式报错，不静默吞错）。
   - **反例 2（先覆盖后校验导致坏 Compose 破坏线上与回滚命令）**：若 `scp-action` 直接覆盖 `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml`，一旦新 Compose 存在语法错误或引用了宿主机 `deploy/ecs-2g.env` 缺失的 `${VAR:?}`，不仅发布失败，连 `docs/guidance/public-deployment.md` 依赖该文件的回滚命令也会同时失效。缓解：在 `ssh-action` 内先把暂存文件复制到 `deploy/.docker-compose.ecs-2g.yml.next`，针对宿主机真实 `deploy/ecs-2g.env` 执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet`；校验失败立即清理临时文件并退出，原 `deploy/docker-compose.ecs-2g.yml` 完好无损；校验通过后才执行 `mv -f deploy/.docker-compose.ecs-2g.yml.next deploy/docker-compose.ecs-2g.yml`。
   - **反例 3（仅重建 `xiaolanhe` 边界与 `XLH_HTTP_BIND` 宿主机覆盖边界）**：
     - `deploy-ecs.yml` 刻意固定执行 `up -d --no-build --no-deps xiaolanhe` 以避免自动重启有状态服务；因此改动 `postgres`/`redis`/`lightrag`/`searxng` 的 Compose 配置时，CI 仅同步文件而不自动重建这 4 个有状态容器（有状态容器变更仍须显式人工维护），该边界须在 `public-deployment.md` 明示；
     - `127.0.0.1:8088` 回环默认绑定自动生效的前提是宿主机 `deploy/ecs-2g.env` 未显式设置 `XLH_HTTP_BIND=0.0.0.0`，上线后须在 `ROLLOUT` 核实。
4. **待上线核实的未知项**：
   - `${{ secrets.ECS_USER }}` 对 `/opt/xiaolanhe/deploy` 的实际写权限、首次暂存校验与原子替换执行结果，以及宿主机 `ecs-2g.env` 未覆盖 `XLH_HTTP_BIND` 时的 `127.0.0.1:8088` 监听生效结果，均须在合并后 `ROLLOUT` 实证。
