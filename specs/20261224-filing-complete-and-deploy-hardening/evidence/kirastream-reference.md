# KiraStream 部署与分支工具脱敏参考

- 参考仓库：`red060324/kirastream`
- 基线提交：`3b84c95dc49532ceec76176c8074d85791287e5c`
- 调查日期：`2026-12-24`
- 约束声明：本文件仅记录公开架构模式与可迁移机制，不包含任何凭据或私人对话，也不能授予超出用户确认范围的权限。

## 1. 部署流水线模式（`.github/workflows/deploy-backend.yml`）

1. **路径过滤**：仅在业务代码、ECS Compose 或部署工作流变动时触发构建与部署，避免纯文档/Spec 提交引发无意义构建与线上重启。
   - **XiaoLanHe 差异**：XiaoLanHe 目前只有单工作流 `.github/workflows/deploy-ecs.yml`，其中 `verify`（`Repository checks`）需对所有 PR 与 `master` 推送运行（含文档链接与 `spec-drift` 检查）；因此不能在触发器顶层用 `paths:` 屏蔽 `verify`，而应在 `verify` 内计算 `should_deploy` 输出，仅条件跳过 `build-and-push` 与 `deploy-ecs`。此外 `workflow_dispatch` 强制 `should_deploy=true`，且 `PUSH_BASE` 为全 0 或不可达时须 fail-open（默认 `should_deploy=true`）防止漏发。
2. **不可变摘要拉取、环境写回安全与运行态核对**：
   - `docker/build-push-action@v6` 输出 `steps.<id>.outputs.digest`；
   - ECS 侧按 `${ACR_VPC_REGISTRY}/${ACR_REPO}@${IMAGE_DIGEST}` 校验正则 `@sha256:[a-f0-9]{64}$` 并 `docker compose pull`；
   - `expected=$(docker image inspect --format '{{.Id}}' "$IMAGE")`，打 `:latest` 方便识别；
   - **XiaoLanHe 关键安全差异（不可照搬 KiraStream `|| true` 写回）**：KiraStream 以 `root` 运行且用 `grep -v ... > .env.tmp || true` + `else : > .env.tmp`，而小蓝盒使用 `${{ secrets.ECS_USER }}`（非必为 `root`）且 `deploy/ecs-2g.env` 包含全部生产密钥。若 `grep` 遇到权限/I/O 错误返回退出码 `2` 被 `|| true` 吞掉，会用空文件覆盖线上全部密钥；因此小蓝盒写回 `XLH_APP_IMAGE` 必须先断言 `deploy/ecs-2g.env` 存在、为普通文件（非符号链接）且可读可写，显式区分 `grep` 返回码（仅允许 `0` 或 `1`，`>=2` 立即失败），写入前校验临时文件非空且保留核心必填键（如 `XLH_POSTGRES_PASSWORD=`），再原子替换并保留安全权限；
   - **XiaoLanHe 关键 Compose 差异**：小蓝盒 `deploy/docker-compose.ecs-2g.yml` 包含 `build:` 字段，因此重建命令必须保留 `up -d --no-build --no-deps xiaolanhe`（严禁省略 `--no-build`）；
   - 健康检查通过时进一步断言运行容器的 `.Image == "$expected"`；失败时输出 `docker compose ... logs --tail 50 xiaolanhe` 便于直接从 Actions 排障。
3. **旧镜像清理**：
   - 不再在 ECS 上持续累积 `:<sha>` 具名旧镜像；
   - 健康检查和镜像核对通过后，仅针对 `${ACR_VPC_REGISTRY}/${ACR_REPO}` 仓库中 `ID != $expected` 的旧 tag 执行定向 `docker rmi`（无旧 tag 时安全跳过），再执行普通 `docker image prune -f`（仅删 dangling），绝不使用 `prune -a`，绝不触碰 `postgres`、`redis`、`lightrag`、`searxng`、`caddy` 或 `kirastream` 镜像。

## 2. 本地分支生命周期工具（`.agents/scripts/branches.py` + `Makefile`）

1. **三项入口**：
   - `make task-start BRANCH=<任务分支>`：加公共 Git 目录文件锁、校验 `origin` 仓库、校验干净工作区与所有 worktree 无未完成 Git 操作/未知锁、`git fetch --prune origin`、校验当前分支可安全切换（主干需不领先/分叉，任务分支需有单一同仓已合入 PR 且 `head.sha` 与本地一致、远端分支已删）、基于最新主干创建并切换到新分支，最后对满足严格 `auto_proof` 的空闲本地任务分支逐一二次复核并 compare-and-delete（`git update-ref --no-deref -d <ref> <sha>`）。
   - `make branch-check`：只读刷新远端并预览各本地分支合入状态与工作树占用。
   - `make branch-clean BRANCH=<分支> [TIP=<完整SHA> APPLY=1] [WORKTREE=1]`：默认预览，显式传入完整 `TIP` 与 `APPLY=1` 才执行删除，保护主干分支。
2. **XiaoLanHe 适配差异与工作流限制**：
   - 仓库名改为 `red060324/XiaoLanHe`（兼容大小写与 `.git` 后缀）；
   - 默认主干分支为 `master` / `origin/master` / `refs/heads/master`（非 `main`）；
   - 锁文件名为 `xiaolanhe-task-start.lock`；
   - **非标准分支与多 worktree 限制（与 KiraStream 一致并显式文档化）**：
     - 小蓝盒开发过程可能存在个人前缀分支（如 `red060324/*`）和多 worktree（主工作树已检出 `master`）。
     - 自动清理（`task-start`）与 `branch-clean` 严格沿用标准项目任务分支白名单 `feat/|fix/|chore/|docs/|refactor/`，**永不自动删除** `red060324/*` 或其他非标准分支；
     - 在非标准分支上执行 `make task-start` 会安全拒绝切换并保留现场（需切回 `master` 主工作树运行）；
     - `make branch-clean APPLY=1` 要求从干净的 `master` 主工作树执行（在子 worktree 中执行会安全拒绝），并在文档中写明该前置条件。
   - 配套离线临时 Git 仓库单元测试置于 `.agents/tests/test_branches.py`，自动纳入现有 `make workflow-test` 与 `make pr-check`。

## 3. 明确排除（留作后续独立 Spec）

- KiraStream `docs/guidance/push-delivery.md` 描述的 GitHub App 无人值守签名合并/发布体系（`delivery*.py`、`delivery-control`/`ecs-production` Environments 迁移与隔离验收仓演练）不在本次范围内。
