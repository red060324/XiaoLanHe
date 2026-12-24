# 备案合规收尾、ECS 部署加固与本地分支生命周期工具

- Format: 2
- Status: READY
- Mode: FULL
- Risk: high
- Branch: red060324/feat-filing-complete
- Base: fd4f0448f60c6daa86305c8b582651d1d921b401
- Owner: Antigravity

## 目标与边界

基于已生效的线上共享基础设施现状（`redverse.top` 导航页、`bluebox.redverse.top -> 127.0.0.1:8088`、`kira.redverse.top -> 127.0.0.1:8080`、`/opt/gateway/` Caddy 证书与 `皖ICP备2026048849号-1`）和用户确认范围（`U1`–`U5`、`research.md`），完成以下三项仓库侧交付：
1. **备案合规与 HTTPS 仓库收尾**：前端常规滚动视图展示 ICP 备案号外链；ECS Compose 默认回环绑定 `XLH_HTTP_BIND` 并对齐 `ecs-2g.env.example` 与 `public-deployment.md`。
2. **ECS 部署流水线加固**：参考 KiraStream 实践并保持对 `deploy/ecs-2g.env` 严格只读与 `--no-build --no-deps` 安全约束，为 `.github/workflows/deploy-ecs.yml` 补齐 `should_deploy` 路径过滤、`@sha256` digest 不可变部署与运行容器镜像 ID 核对、失败日志输出以及定向旧镜像自动清理。
3. **本地分支生命周期工具**：引入适配 `red060324/XiaoLanHe` 与 `master` 主干的 `.agents/scripts/branches.py`、`Makefile` 目标（`task-start`、`branch-check`、`branch-clean`）与离线单元测试 `.agents/tests/test_branches.py`。

**明确不做与范围取代声明**：严禁修改 ECS `/opt/gateway/`、KiraStream 仓库或 `8080` 端口；`deploy-ecs.yml` 对宿主机含密钥的 `deploy/ecs-2g.env` **保持严格只读**（注：`research.md#L31-L33,#L46` 与 `evidence/kirastream-reference.md#L16` 中记录的 `ecs-2g.env` 写回候选方案已在盲审 `J3`/`J4` 中正式撤回并由严格只读方案取代，`ROLLOUT` 不存在任何 `ecs-2g.env` 写入或更新项）；不引入 GitHub App 无人值守签名交付（`push-delivery` 与 GitHub Environments 迁移留作后续独立 Spec）；不改动任何 Go 生产业务代码（`cmd/`、`internal/`、`migrations/`）、数据库 Schema、认证逻辑或 2G ECS 5 容器拓扑；沉浸式助手页、发帖页、帖子行内编辑态与 `/admin/*` 管理后台不渲染 ICP 页脚。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U4 U5|在前端常规滚动视图（`community` 非行内编辑态、`discover`、`account`）底部统一渲染紧凑单行 ICP 备案页脚，展示 `皖ICP备2026048849号-1` 并外链 `https://beian.miit.gov.cn/`（新窗口安全打开）；在 `assistant`、`create-post`、帖子行内编辑态与 `/admin/*` 不展示，并协调 `.copilot-fab` 与安全区避免遮挡|域名上线后缺少合规备案号展示，或误在助手/发帖页遮挡输入区|单一页脚组件挂载于 `.main-stage` 第 2 行，零侵入业务子组件|-|
|I2|USER|U4 U5|更新 `deploy/docker-compose.ecs-2g.yml` 为 `xiaolanhe` 端口增加 `${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}:8088` 默认回环绑定；同步更新 `deploy/ecs-2g.env.example` 与 `docs/guidance/public-deployment.md` 对齐 `bluebox.redverse.top`、`XLH_COOKIE_SECURE=true`、`/opt/gateway/` 独立共享网关现状及宿主机手动维护时显式镜像说明（不改动线上 `/opt/gateway/` 或 KiraStream）|仓库模板与生产现状漂移，直接按模板部署会暴露公网端口绕过共享网关|保留 `XLH_HTTP_PORT` 与默认回环值，完全向后兼容既有 `ecs-2g.env` 与 CI 探活|-|
|I3|USER|U4 U5|加固 `.github/workflows/deploy-ecs.yml`：在 `verify` 作业计算 `should_deploy` 路径过滤（`workflow_dispatch` 强制部署、`PUSH_BASE` 无效时 fail-open、仅入镜像与部署相关路径变更触发构建部署，纯文档或 Spec 只跑 `verify`）；构建输出不可变 `@sha256` digest 并由 `deploy-ecs` 校验格式、同步本机 `:latest` 标签、保持对 `deploy/ecs-2g.env` 只读与 `up -d --no-build --no-deps xiaolanhe` 并核对运行容器 `.Image == expected`；失败打印最近 50 行容器日志；健康与镜像核对通过后仅定向清理 `${ACR_VPC_REGISTRY}/${ACR_REPO}` 非当前运行镜像旧 tag 并执行 `docker image prune -f`（严禁 `prune -a`）|纯文档提交仍重启线上服务，且每次发版继续堆积带 tag 旧镜像占满磁盘、失败无日志|单工作流内基于 `git diff` 判定与定向清理，不改写线上密钥文件，零新增外部服务或 GitHub App 依赖|-|
|I4|USER|U4 U5|引入适配 `red060324/XiaoLanHe` 与 `master` 主干的本地分支生命周期脚本 `.agents/scripts/branches.py`、Makefile 目标（`task-start`、`branch-check`、`branch-clean`）及离线临时 Git 仓库单元测试 `.agents/tests/test_branches.py`（纳入 `make workflow-test` 与 `make pr-check`），并更新文档；严格保留标准任务分支白名单防误删（永不自动删除 `master`、`red060324/*` 或未验证与占用中分支）|缺少安全自动化的本地分支创建与已合入旧分支回收工具，易残留旧分支或误删未合入分支|复用 KiraStream 防误删状态机并仅适配 `master` 与仓库标识，不引入 GitHub App 自动交付|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|前端在 `community`（列表与帖子详情，且 `editingCommunityPost === false`）、`discover`、`account` 视图底部统一展示紧凑单行 ICP 备案页脚，文案为 `皖ICP备2026048849号-1`，链接为 `https://beian.miit.gov.cn/`（`target="_blank"` 且 `rel="noopener noreferrer"`）；在 `assistant`、`create-post`、`editingCommunityPost === true` 与 `/admin/*` 不渲染该页脚（且从帖子行内编辑态进入 `/admin/*` 再退出返回社区时重置编辑态并恢复页脚）；桌面端（`1280x800`）与窄屏（`375x812`）下页脚单行不折行、与 `.copilot-fab` 及滚到底部后的页面内容/底部操作区互不遮挡，前端单测、生产构建与入口包预算（`<= 500 KiB` / `512,000 bytes`，由 `scripts/check-entry-size.mjs` 强制）全部通过|
|AC2|I2|`deploy/docker-compose.ecs-2g.yml` 中 `xiaolanhe` 端口默认为 `127.0.0.1:8088:8088`（支持 `XLH_HTTP_BIND` 与 `XLH_HTTP_PORT` 覆盖），5 容器定义、`mem_limit`、卷与健康检查保持不变；`deploy/ecs-2g.env.example` 与 `docs/guidance/public-deployment.md` 对齐 `bluebox.redverse.top`、`XLH_COOKIE_SECURE=true`、宿主机独立 `/opt/gateway/` 网关以及统一带 `-p deploy`、`--no-build --no-deps` 与显式 `XLH_APP_IMAGE` 的宿主机手动维护/回滚指南；Compose 配置解析与仓库文档链接检查全绿|
|AC3|I3|`.github/workflows/deploy-ecs.yml` 对所有 PR 与 `master` 推送保持 `verify` 作业必跑且不触碰凭据/部署动作，并通过 `scripts/check-deploy-needed.sh` 输出 `should_deploy`（入镜像/部署路径白名单变动触发部署，纯文档/Spec 推送跳过 `build-and-push` 与 `deploy-ecs`，`workflow_dispatch` 强制触发，`PUSH_BASE` 全 0 或不可达 fail-open 触发）；`build-and-push` 输出 `@sha256` digest；`deploy-ecs` 校验 digest 与镜像引用格式、对 `deploy/ecs-2g.env` 严格只读、以 `up -d --no-build --no-deps xiaolanhe` 重建并更新本机 `:latest`、健康检查后核对运行中容器 `.Image == expected`、任一失败打印最近 50 行容器日志并以非零退出（跳过旧镜像清理）、全部校验通过后仅定向删除 `${ACR_VPC_REGISTRY}/${ACR_REPO}` 非当前运行镜像旧 tag 并执行普通 `docker image prune -f`（不含 `prune -a`）；同步更新 `deploy/release_workflow_test.go` 并完成零漂移离线实跑验证|
|AC4|I4|`.agents/scripts/branches.py` 与 `Makefile`（文件末尾追加 `task-start`、`branch-check`、`branch-clean`，以 `python3 -IB` 调用且保持默认目标不变）完整适配 `red060324/XiaoLanHe` 与 `master`/`origin/master`（含 macOS/Linux 路径规范化与 `xiaolanhe-task-start.lock` 非阻塞互斥锁），各类安全拒绝均输出清晰原因与可执行恢复指引，并在 `docs/guidance/development-lifecycle.md` 记录用法、多 worktree 限制、`red060324/*` 个人分支手动清理及 `gh` 鉴权前提；`task-start` 仅自动回收严格满足 `auto_proof` 的空闲标准任务分支（`feat/`、`fix/`、`chore/`、`docs/`、`refactor/`），永不自动删除 `master`、`red060324/*`、未合入、`head.sha` 不匹配、多 PR/跨仓 PR、开放 PR、远端仍存在、工作树占用或异常工作树下的分支；`branch-check` 只读预览；`branch-clean` 默认预览且仅在干净 `master` 主工作树指定完整 40 位 `TIP` 与 `APPLY=1` 时 compare-and-delete；`.agents/tests/test_branches.py`、`make workflow-test` 与 `make pr-check BASE_REF=origin/master` 全绿|
|AC5|I1 I2 I3|合入 `master` 并完成杭州 ECS 发布后：`https://bluebox.redverse.top` 常规页（社区/发现/账号）可见单行 `皖ICP备2026048849号-1` 并外链 `https://beian.miit.gov.cn/`、`assistant`/`create-post` 无页脚；`/healthz` 与 `/readyz` 返回 HTTP 200；ECS 运行容器 `.Image == expected` 且 `docker images` 无历史 `xiaolanhe:<sha>` 残留；同步更新 ECS Compose 后 `ss -tulpn` 确认 `127.0.0.1:8088` 与 `127.0.0.1:8080` 监听正常；`https://kira.redverse.top` 返回 HTTP 200 且 `/opt/gateway/` 文件未被本次发布修改|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|前端 Vitest（jsdom + mock API）、Vite 生产构建与本地真实浏览器（`1280x800` 与 `375x812`）|先在 Vitest 覆盖社区列表/帖子详情/行内编辑态/行内编辑态进出 `/admin` 返回社区/游戏库/账号页/助手页/发帖页/`/admin` 显隐与外链属性；再在本地 Vite 服务下用真实浏览器检查 `1280x800` 与 `375x812` 盒模型及滚到底部后的内容/按钮位置|Vitest 全部通过（含 `/admin` 退出恢复页脚）；真实浏览器下页脚单行不折行（`height > 0 && <= 40px`、`getClientRects().length === 1`、`scrollWidth <= clientWidth`）、`.copilot-fab` 底边在页脚顶边之上、滚到底部后末项内容/操作不被 `.copilot-fab` 或页脚遮挡；`web-build` 与 `<= 500 KiB` 预算通过|
|S2|AC2|本机 Compose CLI（`docker-compose` / `docker compose`）、Go `deploy` 静态测试与 `make hooks`|离线执行 Compose 配置渲染（默认与 `XLH_HTTP_BIND=0.0.0.0` 覆盖对照）、Go YAML 结构校验及 `make hooks` 全仓文档链接检查|默认渲染 `xiaolanhe.ports` 为 `host_ip: 127.0.0.1`、`published: "8088"`、`target: 8088`，覆盖值生效，5 服务清单与 `mem_limit` 未变；文档与示例对齐线上规范且 `make hooks` 退出码 0|
|S3|AC3|离线 Go 测试（`deploy/release_workflow_test.go`，基于 `gopkg.in/yaml.v3`）与 `bash -n`|解析 `.github/workflows/deploy-ecs.yml` 校验全部作业/输出/禁词契约；直接提取真实 `deploy-ecs` `with.script` 进行 `bash -n` 并注入桩 `docker`/`curl` 与 `0400` 只读 `deploy/ecs-2g.env` 执行正反例；在临时 Git 仓库实跑 `scripts/check-deploy-needed.sh` 全部正反例|YAML 契约与 `bash -n` 全绿；路径判定正反例全准；真实远程脚本在成功场景更新 `:latest`、校验 `.Image`、仅删旧 `xiaolanhe` tag（保留 6 类无关镜像与当前镜像）、无旧 tag 安全跳过、不改写 `ecs-2g.env`；非法 digest/健康超时/`.Image` 不匹配均打印 50 行日志、非零退出且跳过清理|
|S4|AC4|隔离临时裸远端 + 多 worktree Git 仓库（桩 `gh` CLI）与全仓门禁|运行 `.agents/tests/test_branches.py`（覆盖 `task-start`、`branch-check`、`branch-clean` 正常与全部保护反例、并发锁冲突及 `Makefile` 三目标接线）、`make workflow-test`、`make pr-check BASE_REF=origin/master` 与 `make spec-check`|所有正反例断言通过（测试数 > 0），拒绝分支保留现场且输出恢复指引；`make workflow-test`、`make pr-check` 与 `make spec-check` 全绿|
|S5|AC5|PR 经用户批准合入 `master` 并触发杭州 ECS 自动部署（及显式同步 ECS Compose）|核对 GitHub Actions 日志、访问 `https://bluebox.redverse.top` 与 `/healthz`/`/readyz`、在 ECS 抽查 `.Image`/`docker images`/`ss -tulpn` 及 `https://kira.redverse.top` 与 `/opt/gateway/` 状态|Actions 全绿且容器 `.Image == expected`、无历史 `xiaolanhe:<sha>` 残留；`bluebox.redverse.top` 常规页单行页脚可见外链有效、`assistant`/`create-post` 无页脚、`/healthz` 与 `/readyz` 返回 200；`127.0.0.1:8088` 与 `127.0.0.1:8080` 监听正常；`kira.redverse.top` 返回 200 且 `/opt/gateway/` 未被改动|
