# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|2|已更新 `.github/workflows/deploy-ecs.yml`（`deploy-ecs` 增加 `actions/checkout@v4`、`appleboy/scp-action@v0.1.7` 隔离暂存传输、`ssh-action` 前置正则校验 + `EXIT trap` + `docker compose config --quiet` 预检 + 原子替换 + 无密同步/端口日志）并同步更新 `deploy/release_workflow_test.go`|
|E2|V1|PASS|9|`go test -count=1 -v ./deploy` 通过（`TestWorkflowSeparatesChecksFromRelease` 含 `scp-action` 禁词与 `TestDeployECSInlineScriptBehavior` 全部 8 项正反例，覆盖 YAML 接线严格一致、真实脚本 `bash -n`、`STUB_LOG` 顺序、原 Compose 原子替换、`0400` 只读 `ecs-2g.env` 零修改及非白名单目录防误删）；`make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿|
|E3|T2|DONE|1|已更新 `docs/guidance/public-deployment.md`，明确 `/opt/xiaolanhe` 运行态部署目录定位、CI 自动下发 Compose（移除手工补同步指引）及 `--no-deps xiaolanhe` 不自动重启 4 个有状态服务边界|
|E4|V2|PASS|1|核对 `docs/guidance/public-deployment.md` 4 项核心内容到位，且 `make hooks`（含全仓文档断链检查）退出码 0|
|E5|T3|TODO|0|待用户批准合并 PR 至 `master` 后观察杭州 ECS 自动同步与发布结果|
|E6|V3|TODO|0|待合并触发 Actions 后核验 `synced`、`.Image`、`127.0.0.1:8088` 与四条 HTTPS 端点 HTTP 200|

## 变更与验证

- 基线提交：`38e2fbe9e7920d90d9d3caa2fd08b965e322b4ad`（`origin/master`）
- 开发分支：`feat/ecs-compose-auto-sync`
- 实际文件映射：
  - `AC1`：`.github/workflows/deploy-ecs.yml`、`deploy/release_workflow_test.go`
  - `AC2`：`docs/guidance/public-deployment.md`
  - 规格：`specs/20261224-ecs-compose-auto-sync/`
- 已执行验证：`go test -count=1 -v ./deploy`、`make hooks`、`make spec-review-check STAGE=final`、`make spec-check`、`make pr-check BASE_REF=origin/master` 全部通过。
- 未执行/延后项：真实 ECS SCP 传输与宿主机 `config --quiet` / `127.0.0.1:8088` 监听核验在获批合并后的 `T3`/`V3`（`ROLLOUT`）实证。

## 发布与风险

- 严守 `deploy/ecs-2g.env` 严格只读、`/opt/gateway/` 与 KiraStream/`8080` 零触碰、不改动业务代码或前端代码、不自动重启 4 个有状态容器。
- 回退方案：预检失败自动保留旧 Compose 零重启；合并后异常可通过 `git revert` PR 自动回滚 Compose 与镜像，或按 `docs/guidance/public-deployment.md` 指定旧镜像回滚。
