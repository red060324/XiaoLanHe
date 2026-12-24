# 设计与边界

## 1. 需求映射与方案选型

### AC1：前端常规视图紧凑单行 ICP 备案页脚
- **所有权**：`frontend/xiaolanhe-web/src/App.tsx`、`frontend/xiaolanhe-web/src/styles.css`、`frontend/xiaolanhe-web/src/App.test.tsx`。
- **选定方案**：
  - 复用 `.main-stage` 既有 `grid-template-rows: minmax(0, 1fr) auto` 第 2 行，在 `App.tsx` 统一计算 `showSiteFooter = (view === 'community' && !editingCommunityPost) || view === 'discover' || view === 'account'`。
  - **状态恢复防漏**：在 `App.tsx` 的 `enterAdmin` 与 `restoreFront` 中同步重置 `setEditingCommunityPost(false)`，避免管理员从帖子行内编辑态跳转 `/admin/*` 后退出返回社区列表时 `editingCommunityPost` 残留 `true` 导致页脚与 `.copilot-fab` 消失。
  - 当 `showSiteFooter === true` 时：在 `<div className="gpt-shell ...">` 附加 `has-site-footer` 类，并在 `<main className="main-stage">` 末尾渲染单一 `<footer className="site-icp-footer" aria-label="网站备案信息">`；内容为极简紧凑单行 `<a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">皖ICP备2026048849号-1</a>`。
  - **样式与防遮挡硬约束**：
    - `.site-icp-footer` 强制单行不折行（`white-space: nowrap`）、低干扰弱边界底栏、底部内边距兼容 `env(safe-area-inset-bottom, 0px)`、层级严格低于 `.copilot-drawer`（不设 `>= 45` 的 `z-index`）；
    - `.gpt-shell.has-site-footer .copilot-fab`（选择器优先级 `(0,3,0)` 高于既有 `.copilot-fab` `(0,1,0)`）将悬浮助手入口 `bottom` 抬升至 `calc(56px + env(safe-area-inset-bottom, 0px))`；
    - `.gpt-shell.has-site-footer .page-stage`（同步覆盖桌面端 `styles.css#L2216` 的 `72px` 与移动端 `@media (max-width: 960px)` `styles.css#L1460` 的 `20px`）设置 `padding-bottom: calc(108px + env(safe-area-inset-bottom, 0px))`，确保桌面端（`1280x800`）与窄屏（`375x812`）滚到底部时帖子评论/回复表单、加载更多与个人中心底部操作均不被抬升后的 `.copilot-fab`（`height: 44px`）或页脚遮挡。
  - `assistant`、`create-post`、`editingCommunityPost === true` 与 `/admin/*`（`AdminWorkspace` 独立提前返回分支）均不渲染该页脚。
- **拒绝的替代方案**：拒绝在 `CommunityPage`（列表/详情两处 return）、`discover`、`account` 重复拷贝 4 份页脚（维护分散且长列表下需滚到底部才可见）；拒绝在助手页或发帖页渲染（违背 `U5` 且挤占输入区）。

### AC2：ECS Compose 回环绑定、Env 模板与部署文档对齐
- **所有权**：`deploy/docker-compose.ecs-2g.yml`、`deploy/ecs-2g.env.example`、`docs/guidance/public-deployment.md`。
- **选定方案**：
  - 将 `deploy/docker-compose.ecs-2g.yml` 中 `xiaolanhe` 端口改为 `"${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088"`，默认仅监听宿主机回环 `127.0.0.1:8088`（零公网旁路、兼容 CI `http://127.0.0.1:8088/healthz`、不与 `/opt/gateway/` 的 `:80/:443` 冲突），5 容器定义、`mem_limit`、卷与健康检查保持不变。
  - 更新 `deploy/ecs-2g.env.example` 为 `XLH_HTTP_BIND=127.0.0.1`、`XLH_HTTP_PORT=8088`、`XLH_PUBLIC_ORIGIN=https://bluebox.redverse.top`、`XLH_COOKIE_SECURE=true`，并修正顶部运维注释，明确生产宿主机维护须带 `-p deploy`、显式 `XLH_APP_IMAGE` 与 `--no-build --no-deps`，避免在 2 GiB ECS 误触本地编译或创建重复项目容器。
  - 更新 `docs/guidance/public-deployment.md` 对齐 `redverse.top` 共享单 ECS + `/opt/gateway/` 独立 Caddy 网关 + `bluebox.redverse.top` 架构，统一规范宿主机手动维护、Compose 同步与回滚命令：必须包含 `-p deploy`、`--no-build --no-deps` 与显式 `XLH_APP_IMAGE=...`（回滚先从 VPC ACR `pull` 历史 commit-SHA/digest 再重建）。
- **拒绝的替代方案**：拒绝在 `docker-compose.ecs-2g.yml` 内嵌 Caddy（会与宿主机 `/opt/gateway/` 抢占 80/443 并耦合 KiraStream）；拒绝 CI 自动 `scp` 覆盖 ECS 目录（避免破坏宿主机 git 状态或越权改动）。

### AC3：`.github/workflows/deploy-ecs.yml` 部署加固与旧镜像定向清理
- **所有权**：`.github/workflows/deploy-ecs.yml`、`scripts/check-deploy-needed.sh`、`deploy/release_workflow_test.go`。
- **取代声明（口径统一）**：`research.md#L31-L33,#L46` 与 `evidence/kirastream-reference.md#L16` 记录的历史候选“CI 写回 `deploy/ecs-2g.env`”已在盲审 `J3`/`J4` 中正式撤回并由本节「`deploy/ecs-2g.env` 严格只读」方案取代，`ROLLOUT` 不存在任何 `ecs-2g.env` 改写步骤。
- **选定方案**：
  1. **`verify` 路径判定（`should_deploy`）**：保持 `verify`（`Repository checks` / `make pr-check`）对全部 PR、`master` 推送与 `workflow_dispatch` 必跑，并严格遵守 `deploy/release_workflow_test.go#L68` 对 `verify` 的禁词红线（不含 `secrets.`/`docker/`/`ssh-action`/`integration-live`/`continue-on-error`）；调用 `scripts/check-deploy-needed.sh` 输出 `should_deploy`：
     - `workflow_dispatch` 强制输出 `true`；
     - 非 `push`（如 `pull_request`）输出 `false`；
     - `PUSH_BASE` 为空、全 `0`（`0000000000000000000000000000000000000000`）或 `git cat-file -e "$before^{commit}"` 不可达时 **fail-open 输出 `true`**；
     - 其余情况使用 `git -c core.quotePath=false diff --name-only "$before" "$head"` 检查是否命中入镜像/部署白名单：`^cmd/`、`^internal/`、`^migrations/`、`^prompts/`、`^frontend/xiaolanhe-web/`、`^(go\.mod|go\.sum|Dockerfile|\.dockerignore)$`、`^deploy/docker-compose\.ecs-2g\.yml$`、`^\.github/workflows/deploy-ecs\.yml$`、`^scripts/check-deploy-needed\.sh$`。
  2. **不可变 `@sha256` 构建与部署校验（全部逻辑内联在 `deploy-ecs` `with.script`，杜绝远程缺失脚本与测试漂移）**：
     - `build-and-push` 仅在 `github.ref == 'refs/heads/master' && (github.event_name == 'workflow_dispatch' || (github.event_name == 'push' && needs.verify.outputs.should_deploy == 'true'))` 时运行，推送 `:latest` 与 `:${{ github.sha }}` 并通过 job outputs 暴露 `digest: ${{ steps.build.outputs.digest }}`。
     - `deploy-ecs` 严格校验 `[[ "$IMAGE_DIGEST" =~ ^sha256:[a-f0-9]{64}$ ]]`，构造并 `export XLH_APP_IMAGE="${ACR_VPC_REGISTRY}/${ACR_REPO}@${IMAGE_DIGEST}"`，再次校验 `[[ "$XLH_APP_IMAGE" =~ ^[^[:space:]]+@sha256:[a-f0-9]{64}$ ]]` 后执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml pull xiaolanhe`。
     - 记录 `expected=$(docker image inspect --format '{{.Id}}' "$XLH_APP_IMAGE")`，同步更新本机 `${ACR_VPC_REGISTRY}/${ACR_REPO}:latest` 标签；**保持 `/opt/xiaolanhe/deploy/ecs-2g.env` 严格只读（零重定向、零写回）**；执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe`。
     - 健康检查与镜像一致性采用显式 `healthy=0` 标志位（避免 `set -e` 提前终止吞掉失败日志）：循环最多 20 秒校验 `curl -fsS http://127.0.0.1:8088/healthz`，随后获取 `container=$(docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml ps --status running -q xiaolanhe)` 并核对 `test -n "$container"` 与 `test "$(docker inspect --format '{{.Image}}' "$container")" = "$expected"`；任一条件未满足时打印 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml logs --tail 50 xiaolanhe || true` 并 `exit 1`（且绝不执行后续清理）。
  3. **健康后双保险定向旧镜像清理**：
     - 仅在 `healthy == 1` 且 `.Image == "$expected"` 通过后执行：
       ```bash
       while IFS= read -r img; do
         [ -n "$img" ] && docker rmi "$img" >/dev/null 2>&1 || true
       done < <(
         docker images "${ACR_VPC_REGISTRY}/${ACR_REPO}" --no-trunc --format '{{.Repository}}:{{.Tag}} {{.ID}}' \
           | awk -v repo="${ACR_VPC_REGISTRY}/${ACR_REPO}" -v cur="$expected" \
               'index($1, repo ":") == 1 && $1 != repo ":<none>" && $2 != cur { print $1 }'
       )
       docker image prune -f >/dev/null 2>&1 || true
       ```
     - 避免 `grep` 空结果在 `pipefail` 下误报与 GNU `xargs -r` 差异，双重过滤保证仅删除 `${ACR_VPC_REGISTRY}/${ACR_REPO}` 非当前运行镜像的具名旧 tag，随后执行普通 `docker image prune -f`（严禁 `-a` / `--all`）。
  4. **零漂移测试与既有门禁同步**：同步更新 `deploy/release_workflow_test.go`（沿用既有 `gopkg.in/yaml.v3`）：更新 `build.If` 断言并补齐 `verify.outputs.should_deploy` / `build-and-push.outputs.digest` 契约校验；直接从解析后的 YAML AST 提取 `deploy-ecs` 真实 `with.script` 执行 `bash -n` 并注入桩 `docker`/`curl` 与 `0400` 只读 `deploy/ecs-2g.env` 实跑正反例；同时在临时 Git 仓库实跑 `scripts/check-deploy-needed.sh`。
- **拒绝的替代方案**：
  - 拒绝顶层 `paths:` 过滤（会跳过纯文档 PR 的 `Repository checks`）；
  - 拒绝 `docker image prune -af`（共享 ECS 上会误删其他业务栈镜像）；
  - 拒绝由 CI 改写宿主机 `deploy/ecs-2g.env`（扩大密钥文件写权限面且可能因属主/权限阻断自动发布）；
  - 拒绝省略 `--no-build`（Compose 含 `build:` 段，2G ECS 禁止意外本地编译）；
  - 拒绝新建未部署到 ECS 的独立清理脚本（避免测试与线上内联脚本漂移）。

### AC4：适配小蓝盒的本地分支生命周期工具
- **所有权**：`.agents/scripts/branches.py`、`Makefile`、`.agents/tests/test_branches.py`、`docs/guidance/development-lifecycle.md`。
- **选定方案**：
  - 复用 KiraStream `.agents/scripts/branches.py`（`3b84c95dc49532ceec76176c8074d85791287e5c`）的核心防误删状态机并精确适配小蓝盒：
    - `REPO = "red060324/XiaoLanHe"`（大小写无关校验 `origin` HTTPS/SSH URL 与 `.git` 后缀）；
    - 默认主干分支切换为 `master`、`origin/master`、`refs/heads/master`、`refs/remotes/origin/master`；
    - 跨平台与锁健壮性：所有 worktree 路径、`cwd` 与 `git-common-dir`（兼容主工作树相对路径 `.git` 与 macOS `/var` -> `/private/var`）统一 `Path.resolve()`；互斥锁文件为 `xiaolanhe-task-start.lock`，采用非阻塞 `fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)` 并发冲突时快速失败，且未知锁文件检查显式排除 `xiaolanhe-task-start.lock`；
    - 严格保留标准任务分支白名单 `feat/|fix/|chore/|docs/|refactor/`，永不自动删除 `master`、`red060324/*` 或其他非标准分支；
    - 非交互环境变量（`GIT_TERMINAL_PROMPT=0`、`GH_PROMPT_DISABLED=1`）、PR 严格 `auto_proof`、二次 `ls-remote` 复核与 compare-and-delete（`git update-ref --no-deref -d <ref> <sha>`）；
    - **可执行恢复提示**：各类安全拒绝（非标准分支执行 `task-start`、子 worktree 执行 `branch-clean APPLY=1`、锁冲突、`gh` 缺失/未登录、脏工作区）均输出明确原因与下一步恢复命令提示。
  - 在 `Makefile` **文件末尾**（`workflow-test` 之后，严禁改变顶部默认目标 `fmt-check`）追加 `task-start`、`branch-check`、`branch-clean` 三个 PHONY 目标，统一以 `python3 -IB .agents/scripts/branches.py ...` 调用避免落盘 `.pyc` 污染工作区；`.agents/tests/test_branches.py` 自动纳入既有 `make workflow-test` 与 `make pr-check`。
  - 在 `docs/guidance/development-lifecycle.md` 补充本地分支工具用法，写明：① 常规任务分支流程；② 多 worktree 场景下需切回干净 `master` 主工作树运行 `task-start` / `branch-clean APPLY=1`；③ `red060324/*` 个人前缀分支用原生 `git branch -d` 手动清理；④ `gh` 登录鉴权前提。
- **拒绝的替代方案**：拒绝本次引入 KiraStream 整套 GitHub App `push-delivery` 自动合并与 GitHub Environments 迁移（列为后续独立 Spec）；拒绝放宽自动删除白名单到 `red060324/*`。

### AC5：合并后杭州 ECS 发布与双站零干扰验收
- **所有权**：GitHub Actions（`master` 合并自动触发）+ 杭州 ECS `/opt/xiaolanhe` 验收（严禁触碰 `/opt/gateway/` 与 `/opt/kirastream`）。
- **选定方案**：PR 获用户明确批准合并至 `master` 后，观察新 `deploy-ecs.yml` 自动完成构建与部署，核验 `https://bluebox.redverse.top` 页脚与健康接口、ECS 运行容器 `.Image == expected` 与无旧 `xiaolanhe:<sha>` 残留；按 `public-deployment.md` 规范显式同步 `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml` 并以 `-p deploy --no-build --no-deps` 使 `127.0.0.1:8088` 回环绑定落地，最后复核 `127.0.0.1:8080` 监听、`https://kira.redverse.top` HTTP 200 与 `/opt/gateway/` 未被修改。

## 2. 架构边界、依赖与安全核查

- **Clean Architecture 合规**：本次零改动 Go 生产业务代码（`cmd/`、`internal/`、`migrations/`），仅同步更新 `deploy/` 部署配置与工作流测试，Clean Architecture 依赖规则与只读 AI 助手约束完全不受影响。
- **2 vCPU / 2 GiB ECS 资源**：`deploy/docker-compose.ecs-2g.yml` 保持 5 容器及既有 `mem_limit`（`postgres` `420m`、`redis` `96m`、`lightrag` `512m`、`searxng` `256m`、`xiaolanhe` `192m`），零新增容器，旧镜像定向清理持续消除磁盘暴涨隐患。
- **前端包预算与安全**：页脚零外部依赖，入口包体积保持 `<= 500 KiB (512,000 bytes)`（由 `frontend/xiaolanhe-web/scripts/check-entry-size.mjs` 强制）；外链强制 `target="_blank" rel="noopener noreferrer"`。
- **权限与凭据边界**：`deploy-ecs.yml` 仅复用既有 `ACR_*` 与 `ECS_*` Secrets，不新增凭据，对 `deploy/ecs-2g.env` 严格只读，日志绝不打印环境变量或密钥。

## 3. 风险、回滚与保留债务

- **部署脚本首次线上运行风险**：合并前通过 `deploy/release_workflow_test.go` 直接提取并执行真实远程脚本（含 `bash -n` 与桩 `docker`/`curl` + `0400` 只读 `ecs-2g.env`）覆盖正反例；定向清理位于健康检查与 `.Image` 核对之后且 `|| true` 兜底不回滚健康容器；回退仅需 `git revert` PR 或在 ECS 按 `public-deployment.md` 拉取上一版本 digest 并以 `-p deploy --no-build --no-deps` 重建 `xiaolanhe`（DB/Redis/网关零影响）。
- **窄屏遮挡风险**：单行 `white-space: nowrap` + `safe-area-inset-bottom` 适配 + `.has-site-footer` 下抬升 `.copilot-fab` 与 `padding-bottom >= 108px`（同步覆盖移动端 `@media (max-width: 960px)`），交付前通过真实浏览器 `1280x800` 与 `375x812` 实测验证零重叠。
- **保留债务 / `FOLLOW_UP`**：① GitHub App 无人值守签名交付（`push-delivery` 与 `ecs-production` Environments 隔离）留作后续独立 Spec；② ECS 手动维护重建 `xiaolanhe` 时按 `public-deployment.md` 使用 `-p deploy --no-build --no-deps` 并显式传入 `XLH_APP_IMAGE`。
