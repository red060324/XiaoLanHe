# 验证计划

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|本地 Go 单元测试（`deploy/release_workflow_test.go`）+ `bash -n` + 全仓 `make pr-check` 与 `make spec-check`|运行 `go test -count=1 -v ./deploy`、`make pr-check BASE_REF=origin/master` 与 `make spec-check`|YAML 校验确认 `verify` 禁词含 `scp-action`、`deploy-ecs` 为 checkout(`persist-credentials: false`) + scp-action(`source: deploy/docker-compose.ecs-2g.yml`, `strip_components: 1`, `target: /tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}`, 无 `rm: true`) + ssh-action（`env.COMPOSE_STAGE_DIR` 与 `scp-action` `target` 严格相等且 `envs` 含 `COMPOSE_STAGE_DIR`）；真实脚本 `bash -n` 通过；实跑成功场景确认 `STUB_LOG` 在 `pull`/`up` 前精确出现 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet`、输出含 `synced deploy/docker-compose.ecs-2g.yml` 与端口输出、原 Compose 被原子替换为新版、暂存目录与 `.next` 清理、`0400` 只读 `ecs-2g.env` 字节与权限均不变且既有 digest 与清理断言全过；非法 `COMPOSE_STAGE_DIR`（传入真实非白名单目录与哨兵文件）非零退出且该目录与哨兵文件完好保留；缺失暂存文件与 `config --quiet` 失败均非零退出、原 Compose 字节不变、不执行 `pull`/`up`/`rmi`/`prune` 且清理 `.next`；`make pr-check` 与 `make spec-check` 退出码 0|
|V2|PRE_MERGE|S2|本地文档检查环境|核对 `docs/guidance/public-deployment.md` 并执行 `make hooks`|文档写明运行态部署目录定位、CI 自动下发 Compose、移除人工补同步指引与有状态服务边界；`make hooks` 退出码 0|
|V3|ROLLOUT|S3|GitHub Actions + 杭州 ECS 线上端点（合并批准后）|观察 Actions Run 中 `verify`、`build-and-push`、`deploy-ecs`（含 `scp-action` 与 `ssh-action`）执行日志，并请求 `https://bluebox.redverse.top/healthz`、`/readyz`、`https://redverse.top` 与 `https://kira.redverse.top/healthz`|Actions 三作业全绿，日志明确输出 `synced deploy/docker-compose.ecs-2g.yml`、`xiaolanhe is healthy (sha256:...)!` 与 `port xiaolanhe 8088` 为 `127.0.0.1:8088`（或如实记录 `ecs-2g.env` 显式覆盖值），且执行路径仅限 `/tmp/xlh-compose-sync-*` 与 `/opt/xiaolanhe`；四条公网 HTTPS 端点均返回 HTTP 200|

## 明确排除的测试及原因

- **前端单测与 Go 生产业务层新增单测**：本次零改动 `cmd/`、`internal/`、`migrations/` 与 `frontend/`，由 `make pr-check` 内既有全量 `go test` 与 `web-test` 验证零回归。
- **合并前真实 SSH/SCP 写入杭州 ECS**：严禁合并前写入生产机，真实 SCP 与宿主机 `config --quiet` / 权限 / 实际监听端口在获批合并后的 `V3`（`ROLLOUT`）由 Actions 日志直接实证。
