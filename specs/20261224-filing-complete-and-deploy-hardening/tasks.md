# 任务

|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|在 `frontend/xiaolanhe-web/src/App.tsx` 与 `styles.css` 实现常规滚动视图紧凑单行 ICP 备案页脚（`皖ICP备2026048849号-1` -> `https://beian.miit.gov.cn/`），在 `enterAdmin`/`restoreFront` 重置 `editingCommunityPost`，排除 `assistant`/`create-post`/`editingCommunityPost`/`/admin/*`，在 `.has-site-footer` 下抬升 `.copilot-fab` 并调整桌面及移动端 `.page-stage` 底部内边距（`>= 108px`），补齐 `App.test.tsx` 单测与真实浏览器双视口（`1280x800`、`375x812`）实测|
|T2|PRE_MERGE|AC2|V2|更新 `deploy/docker-compose.ecs-2g.yml` 支持 `${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088` 回环默认绑定，同步更新 `deploy/ecs-2g.env.example` 与 `docs/guidance/public-deployment.md` 对齐 `bluebox.redverse.top`、`/opt/gateway/` 独立网关及带 `-p deploy --no-build --no-deps` 与显式 `XLH_APP_IMAGE` 的手动维护/回滚指南|
|T3|PRE_MERGE|AC3|V3|加固 `.github/workflows/deploy-ecs.yml`（内联远程校验与双保险定向旧镜像清理、`healthy=0` 失败日志保护、`ecs-2g.env` 严格只读、`--no-build --no-deps`），新增只读路径判定脚本 `scripts/check-deploy-needed.sh`，并同步更新 `deploy/release_workflow_test.go`（`gopkg.in/yaml.v3` 契约校验 + 提取真实远程脚本做 `bash -n` 与桩 `docker`/`curl` 正反例实跑 + `check-deploy-needed.sh` 临时 Git 仓库实跑）|
|T4|PRE_MERGE|AC4|V4|新增适配 `red060324/XiaoLanHe` 与 `master` 的 `.agents/scripts/branches.py`（统一 `Path.resolve()`、非阻塞互斥锁 `xiaolanhe-task-start.lock`、可执行恢复提示）、`Makefile` 末尾三目标（`task-start`、`branch-check`、`branch-clean`，以 `python3 -IB` 调用）、离线临时 Git 仓库测试 `.agents/tests/test_branches.py` 与 `docs/guidance/development-lifecycle.md` 使用及限制说明，并跑通 `make workflow-test` 与 `make pr-check BASE_REF=origin/master`|
|T5|ROLLOUT|AC5|V5|经用户批准合并 PR 至 `master` 后，核验 GitHub Actions 自动部署日志、杭州 ECS 线上 `https://bluebox.redverse.top` 页脚与 `/healthz`/`/readyz`、容器运行 `.Image == expected` 与无旧 `xiaolanhe:<sha>` 残留、按规范同步 ECS Compose 使 `127.0.0.1:8088` 生效，并复核 `127.0.0.1:8080`、`https://kira.redverse.top` HTTP 200 与 `/opt/gateway/` 零改动|

## 执行顺序与依赖

1. `T1`、`T2`、`T3`、`T4` 均属 `PRE_MERGE`，彼此文件边界解耦，可顺序或并行实施；最后统一执行全仓 `make pr-check BASE_REF=origin/master`、`make web-build` 与 `make spec-check`。
2. `T5` 属 `ROLLOUT`，严格依赖全部 `PRE_MERGE` 任务完成并获用户明确合并批准后执行。
3. **FOLLOW_UP（明确排除）**：GitHub App 无人值守签名交付（`push-delivery`、`delivery-control`/`ecs-production` Environments 迁移与隔离验收仓演练）由用户后续单独立项启动。
