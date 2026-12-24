# 交付记录

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|3|已更新 `frontend/xiaolanhe-web/src/App.tsx`、`styles.css`、`App.test.tsx`，实现常规视图单行 ICP 页脚、`enterAdmin`/`restoreFront` 编辑态重置及 `.has-site-footer` 底部留白与 `.copilot-fab` 偏移|
|E2|V1|PASS|166|Vitest 16 文件 158/158 通过（含常规页/编辑态/进出 `/admin` 恢复页脚断言）；`web-build` 通过且入口包 `304,025 / 512,000 bytes`；无头 Chrome 在 `1280x800` 与 `375x812` 双视口实测 8 项视图状态均达标（页脚高 `32px`、`linkRects=1`、`footerOverflowX=false`、`fabBottom <= footerTop` 余量 `24px`、滚底末项按钮底边距 `.copilot-fab` 顶边余量 `40px`、`assistant` 无页脚）|
|E3|T2|DONE|3|已更新 `deploy/docker-compose.ecs-2g.yml` 默认回环端口 `${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088`，同步 `deploy/ecs-2g.env.example` 与 `docs/guidance/public-deployment.md` 对齐 `bluebox.redverse.top`、`/opt/gateway/` 独立网关及 `-p deploy --no-build --no-deps` 运维/回滚规范|
|E4|V2|PASS|3|`docker-compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config` 默认渲染 `host_ip: 127.0.0.1` / `published: "8088"` / `target: 8088`，`XLH_HTTP_BIND=0.0.0.0` 覆盖生效；`TestECSComposeLoopbackBindingAndBudget` 确认 5 容器与 `mem_limit` 未变；`make hooks` 退出码 0（全仓文档无断链）|
|E5|T3|DONE|3|已新增 `scripts/check-deploy-needed.sh`、加固 `.github/workflows/deploy-ecs.yml` 并同步更新 `deploy/release_workflow_test.go`（零漂移直接提取真实内联远程脚本实跑）|
|E6|V3|PASS|8|`bash -n scripts/check-deploy-needed.sh` 与内联远程脚本 `bash -n` 通过；`go test -count=1 -v ./deploy` 全部通过（含 `TestWorkflowSeparatesChecksFromRelease`、`TestECSComposeLoopbackBindingAndBudget`、`TestCheckDeployNeededScript` 及 `TestDeployECSInlineScriptBehavior` 5 项正反例子测试，证实 `0400` 只读 `ecs-2g.env` 零修改、仅定向删除旧 `xiaolanhe` tag 保留 6 类其他镜像、非法 digest/超时/`.Image` 不匹配均打印 50 行日志并跳过清理）|
|E7|T4|DONE|4|已新增 `.agents/scripts/branches.py`、`.agents/tests/test_branches.py`，在 `Makefile` 末尾追加 `task-start`/`branch-check`/`branch-clean`（`python3 -IB`），并在 `docs/guidance/development-lifecycle.md` 补充用法与多 worktree/`red060324/*`/`gh` 限制说明|
|E8|V4|PASS|32|`python3 -IB .agents/tests/test_branches.py -v` 8/8 通过（含 `gh` 超时、中途 ref 变化、并发锁冲突、多 worktree/`red060324/*`/`master` 保护与 `Makefile` 接线）；`make workflow-test` 32/32 通过；全仓 `make pr-check BASE_REF=origin/master` 与 `make spec-check` 全绿|
|E9|T5|TODO|0|待用户批准合并 PR 至 `master` 后在杭州 ECS 核验线上发布|
|E10|V5|TODO|0|待合并触发 GitHub Actions 发布后核验线上 `bluebox.redverse.top`、`kira.redverse.top` 与 ECS 状态|

## 变更与验证

### 基线与变更映射
- 基线提交：`fd4f0448f60c6daa86305c8b582651d1d921b401`（`origin/master`）
- 开发分支：`red060324/feat-filing-complete`
- 实际变更文件与 AC 映射：
  - `AC1`：`frontend/xiaolanhe-web/src/App.tsx`、`frontend/xiaolanhe-web/src/styles.css`、`frontend/xiaolanhe-web/src/App.test.tsx`
  - `AC2`：`deploy/docker-compose.ecs-2g.yml`、`deploy/ecs-2g.env.example`、`docs/guidance/public-deployment.md`
  - `AC3`：`.github/workflows/deploy-ecs.yml`、`scripts/check-deploy-needed.sh`、`deploy/release_workflow_test.go`
  - `AC4`：`.agents/scripts/branches.py`、`Makefile`、`.agents/tests/test_branches.py`、`docs/guidance/development-lifecycle.md`
  - 规格与证据：`specs/20261224-filing-complete-and-deploy-hardening/`

### 执行记录与关键数据
1. `go test -count=1 -v ./deploy`：全部通过（含新增 `TestECSComposeLoopbackBindingAndBudget`、`TestCheckDeployNeededScript`、`TestDeployECSInlineScriptBehavior` 5 子测试及更新后的 `TestWorkflowSeparatesChecksFromRelease`）。
2. `npm --prefix frontend/xiaolanhe-web test`：16/16 测试文件、158/158 用例通过（首次运行修复了 jsdom `hidePopover?.()` 及 `App.test.tsx` `AdminOpsOverview` mock 完整结构后全绿）。
3. `npm --prefix frontend/xiaolanhe-web run build`：`tsc -b && vite build && node scripts/check-entry-size.mjs` 通过，主入口包 `assets/index-CoFJYzui.js 304025/512000 bytes`。
4. 真实无头 Chrome 双视口盒模型实测（`vite preview` 产物，记录实际 `window.innerWidth`）：
   - `1280x800`：`community`/`discover`/`account` 页脚高 `32px`（`top=768, bottom=800`）、`linkRects=1`、`footerOverflowX=false`、`.copilot-fab`（`top=700, bottom=744`，距页脚 `24px`）、滚到底部探针按钮 `bottom=660`（距 `.copilot-fab` 顶边 `40px`）；`assistant` 无页脚。
   - `375x812`：`community`/`discover`/`account` 页脚高 `32px`（`top=780, bottom=812`）、`linkRects=1`、`footerOverflowX=false`、`.copilot-fab`（`top=712, bottom=756`，距页脚 `24px`）、滚到底部探针按钮 `bottom=672`（距 `.copilot-fab` 顶边 `40px`）；`assistant` 无页脚。
5. `docker-compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config`（默认与 `XLH_HTTP_BIND=0.0.0.0` 对照）及 `make hooks`：全部退出码 0。
6. `python3 -IB .agents/tests/test_branches.py -v`：8/8 通过（首次运行修复了 `Makefile` `WEB_DIR :=` 解析逻辑并补齐 `gh` 超时与中途 ref 变更用例后全绿）。
7. `make pr-check BASE_REF=origin/master` & `make spec-check` & `make spec-review-check STAGE=final`：全仓 `fmt-check`、`vet`、`hooks`、`architecture`、`spec-drift`、`workflow-test`（32 tests）、全量 Go `test` 与 `web-test`（158 tests）全部退出码 0。

### 明确未跑/延后项
- `make docker-build`：未改 `Dockerfile` 且本机无运行中 Docker daemon，镜像构建将在获批合并后的 Actions `build-and-push`（`V5`）实证。
- 真机移动端物理安全区（`safe-area-inset-bottom`）：本机已在真实 Chrome 实测 `375x812` 模拟移动视口，物理真机安全区在上线后抽检。
- `T5`/`V5`（`ROLLOUT`）：需待用户批准合并 PR 至 `master` 后执行。

## 发布与风险

- **架构与红线核对**：零改动 Go 生产业务层（`cmd/`、`internal/`、`migrations/`），Clean Architecture、只读 AI 助手、2C2G 5 容器 `mem_limit`、`/opt/gateway/`、KiraStream 及 `8080` 端口均未受影响，`deploy/ecs-2g.env` 在 CI 中保持严格只读。
- **保留债务与后续**：GitHub App 无人值守签名交付（`push-delivery` 与 GitHub Environments 迁移）留作后续独立 Spec；合并后如宿主机 Compose 尚未同步，需按 `docs/guidance/public-deployment.md` 使用 `-p deploy --no-build --no-deps` 与显式 `XLH_APP_IMAGE` 同步回环绑定。
- **回退方案**：`git revert` 本 PR，或在 ECS 按 `public-deployment.md` 显式指定上一版本镜像 digest 以 `-p deploy --no-build --no-deps` 重建 `xiaolanhe`。
