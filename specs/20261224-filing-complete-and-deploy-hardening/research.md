# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|我们备案完成了|2026-12-23 用户首轮输入|
|U2|接入域名 + Caddy HTTPS + 开启 Secure Cookie 与反代配置；先梳理上线操作清单（DNS、安全组、ECS 切换步骤），暂不改代码|2026-12-23 用户首次选项确认|
|U3|新域名是redverse.top，你看一下怎么接？注意我们之前聊过的，kira和小蓝盒共享这个；两个用的是一个，我只有一个|2026-12-23 用户域名与单 ECS 确认|
|U4|线上共享现状已完成（ICP 备案号 皖ICP备2026048849号-1，bluebox.redverse.top -> 127.0.0.1:8088，kira.redverse.top -> 127.0.0.1:8080，redverse.top 导航页，/opt/gateway/ Caddy 证书生效，ECS ecs-2g.env 已切 HTTPS 与 XLH_COOKIE_SECURE=true，安全组公网 8088 已关，24 个旧镜像已清释放 7.56 GB）；由小蓝盒工作区接手：① 备案与 HTTPS 仓库侧收尾（前端全局页脚加备案号外链、Compose 支持 XLH_HTTP_BIND 默认回环、同步 env 示例与部署文档）；② 参考 KiraStream 优化开发与部署流程（重点解决 deploy-ecs.yml 每次拉 xiaolanhe:<sha> 未清旧镜像导致 8 天攒 24 个镜像）；严禁修改 /opt/gateway/ 或 KiraStream 仓库/8080 端口|2026-12-24 跨工作区任务交接摘要|
|U5|确认本次范围：备案收尾 + 部署流水线加固（digest/镜像清理/日志/路径过滤）+ 本地分支工具（make task-start/branch-check/branch-clean），GitHub App 自动交付留作后续 Spec；前端 ICP 页脚范围：常规滚动页面（社区/发现/账号登录）底部展示，沉浸式助手页与发帖页保持干净不遮挡输入框|2026-12-24 用户范围与页脚选项确认|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|deploy/docker-compose.ecs-2g.yml#L140-L157|`xiaolanhe` 服务当前镜像默认 `xiaolanhe:local`，带有 `build:` 段（`L142-L144`），端口映射为 `"${XLH_HTTP_PORT:-80}:8088"`（绑定全部网卡 `0.0.0.0`），缺少 `XLH_HTTP_BIND` 回环控制|仅反映仓库模板现状，不含 ECS 私有 `ecs-2g.env`|
|R2|git|.github/workflows/deploy-ecs.yml#L48-L134|`verify` 计算基线并跑 `make pr-check`（`L48-L59`）；任意 `master` 推送均无条件触发 `build-and-push` 与 `deploy-ecs`；`deploy-ecs` 以 `${{ secrets.ECS_USER }}` 登录并拉取 `:${{ github.sha }}` 具名 tag，使用 `up -d --no-build xiaolanhe`（`L123`），不校验运行容器镜像 ID，不持久化 `XLH_APP_IMAGE`，失败不打容器日志；`docker image prune -f --filter "until=72h"` 只清 dangling 镜像，无法删除带 tag 的旧 `xiaolanhe:<sha>` 镜像，是 8 天攒 24 个镜像占 7.56 GB 的直接根因|GitHub Actions 远端执行效果需合并后验证，路径判定与 shell 安全脚本可本地单测|
|R3|git|deploy/ecs-2g.env.example#L1-L8|环境模板仍为备案前配置（`XLH_HTTP_PORT=8088`、`http://YOUR_ECS_PUBLIC_IP:8088`、`XLH_COOKIE_SECURE=false`），未包含 `XLH_HTTP_BIND` 与 `bluebox.redverse.top` HTTPS 示例|示例文件不直接作用于线上私有 `ecs-2g.env`|
|R4|git|docs/guidance/public-deployment.md#L48-L90|部署文档仍描述备案前 IP 访问及 `:80` 直出模式，未记录共享 ECS 上 `/opt/gateway/` 独立 Caddy 网关、`bluebox.redverse.top` 与回环 `127.0.0.1:8088` 拓扑|仅文档状态，线上 `/opt/gateway/` 已生效且本次禁止修改|
|R5|git|frontend/xiaolanhe-web/src/App.tsx#L813-L838|`<AdminWorkspace>`（`L813-L832`）在 `if (admin)` 中提前返回（至 `L836`），主壳 `return (` 始于 `L838`，管理后台与主站视图天然隔离|与主内容区 `<main>`（`R11`）共同决定页脚挂载边界|
|R6|git|frontend/xiaolanhe-web/src/styles.css#L160-L166|`.main-stage` 在 `.gpt-shell`（`height: 100dvh`，`L39-L43`）下采用 `grid-template-rows: minmax(0, 1fr) auto; overflow: hidden;`，常规视图的 `.page-stage`（`padding: 26px 24px 72px`，`L2214-L2217`）在第 1 行内部纵向滚动，第 2 行 `auto` 属于视口底栏位置，在非助手页空闲|视口底栏在内容滚动时常驻底部，需控制单行高度并核实窄屏与安全区不折行不遮挡|
|R7|git|frontend/xiaolanhe-web/src/styles.css#L3388-L3396|悬浮助手入口 `.copilot-fab` 为 `position: fixed; right: 24px; bottom: 24px; z-index: 40;`，若底部增加紧凑页脚且不协调 `bottom`/安全区与单行宽度约束，窄屏下可能遮挡底部页脚链接或挤占 `.page-stage` 底部内边距|需在桌面与窄屏（如 `375px`）实际检查 DOM 布局与相对位置|
|R8|git|Makefile#L40-L47|小蓝盒 `pr-check` 统一调用 `fmt-check vet hooks architecture spec-drift workflow-test test web-test`，且 `workflow-test`（`L153-L154`）自动运行 `.agents/tests` 下全部 unittest，但当前缺少 `task-start`、`branch-check`、`branch-clean` 本地分支工具|同时参照 `Makefile#L140-L154` 确认 `workflow-test` 定义位置|
|R9|file|evidence/kirastream-reference.md|KiraStream（`3b84c95dc49532ceec76176c8074d85791287e5c`）提供 digest 拉取 + 容器 `.Image` 核对 + 原子 env 写回 + 镜像清理 + 失败打日志，以及 `branches.py` 严格分支清理；适配小蓝盒需规避 `grep -v` 吞错误码误清空凭据与丢失 `--no-build` 风险，切换 `master` 主干与 `red060324/XiaoLanHe`，并文档化非标准分支（如 `red060324/*`）及多 worktree 限制|仅可作为设计参考，GitHub App 自动交付（`push-delivery`）明确延后|
|R10|git|Dockerfile#L1-L32|镜像构建实际依赖 `frontend/xiaolanhe-web/`、`go.mod`、`go.sum`、`cmd/`、`internal/`、`migrations/`（经 `internal/storage/storage.go#L32` `migrations/postgres` 嵌入）、`prompts/`（`L28` 拷贝）、`Dockerfile` 与 `.dockerignore`|定义 `should_deploy` 路径白名单的直接代码依据，避免遗漏 `prompts/` 或 `migrations/`|
|R11|git|frontend/xiaolanhe-web/src/App.tsx#L986-L1235|`<main className="main-stage">` 起始于 `L986`，承载 `discover`/`community`/`create-post`/`account` 与 `assistant` 视图且当前无 ICP 页脚；`L1177-L1180` 与 `L1230` 在 `editingCommunityPost === true`（社区帖子行内编辑态）主动隐藏 `assistantDrawer`，与 `create-post` 同属输入编辑态|帖子详情页与社区列表共用 `view === 'community'`，进入编辑态时应同步隐藏页脚避免干扰编辑区|

## 根因分析、反证与方案对比

1. **旧镜像磁盘堆积根因与防误删对照**：
   - **现象**：线上 8 天内累积 24 个 `xiaolanhe:<sha>` 镜像及 BuildKit 缓存，占用 7.56 GB。
   - **调用链**：`.github/workflows/deploy-ecs.yml` 推送 `:<sha>` -> ECS 拉取 `:<sha>` -> 下次部署换新 `:<sha2>` -> 旧 `:<sha>` 仍带有具名 repository tag，不属于 dangling 镜像 -> `docker image prune -f --filter "until=72h"` 既受 72h 窗口限制，又完全跳过带 tag 镜像。
   - **反证（为何不用 `docker image prune -af`）**：单台共享 ECS 同时运行小蓝盒 5 容器、`/opt/gateway` Caddy 与 KiraStream 栈，全局 `-a` 可能误删暂时停止的其他业务镜像。最小安全方案：按 `@sha256:<digest>` 拉取并仅维持 `${ACR_VPC_REGISTRY}/${ACR_REPO}:latest`，健康检查与容器 `.Image == "$expected"` 核对通过后，**仅**对 `${ACR_VPC_REGISTRY}/${ACR_REPO}` 下 `ID != $expected` 的旧具名 tag 执行定向 `docker rmi`（无旧 tag 时安全跳过），再执行普通 `docker image prune -f`。
2. **`deploy/ecs-2g.env` 写回与重建命令安全边界**：
   - **反例（为何不能直接照搬 KiraStream `grep -v ... || true` 与 `up -d --no-deps`）**：① 小蓝盒使用 `${{ secrets.ECS_USER }}`（非必 `root`），若 `grep -v` 因权限/I/O 错误返回退出码 `2` 被 `|| true` 吞掉，或文件不存在时走 `else : > .tmp`，会生成仅含 `XLH_APP_IMAGE` 的残缺文件并覆盖线上全部数据库/Redis/API 凭据；② 小蓝盒 `docker-compose.ecs-2g.yml` 带有 `build:` 字段，若省略 `--no-build` 可能在 2G ECS 上意外触发本地编译。
   - **安全方案**：写回脚本先断言 `deploy/ecs-2g.env` 存在、为普通文件（非符号链接）且可读可写；显式捕获 `grep` 退出码（仅允许 `0`/`1`，`>=2` 立即失败退出）；写入临时文件后核验非空且保留既有必填键（如 `XLH_POSTGRES_PASSWORD=`）及新 `XLH_APP_IMAGE=`，按原权限/安全权限替换；重建命令严格保持 `up -d --no-build --no-deps xiaolanhe`。
3. **路径过滤反证与 `PUSH_BASE` 边界**：
   - **反证（为何不在顶层加 `paths:`）**：小蓝盒为单工作流文件，顶层 `paths:` 会让纯文档/Spec PR 跳过 `Repository checks`（`make pr-check`），破坏文档链接检查、`spec-drift` 与主干保护。
   - **完整路径白名单与边界**：由 `R10` 与 `R1`/`R2` 推导，入镜像及部署相关路径集合为 `cmd/`、`internal/`、`migrations/`、`prompts/`、`frontend/xiaolanhe-web/`、`go.mod`、`go.sum`、`Dockerfile`、`.dockerignore`、`deploy/docker-compose.ecs-2g.yml`、`.github/workflows/deploy-ecs.yml`。在 `verify` 内判定并输出 `should_deploy`：`workflow_dispatch` 强制 `true`；`push` 到 `master` 若 `PUSH_BASE` 为全 0 或本地 git 历史不可达则 fail-open 为 `true`，仅当 diff 可达且全部变更均不在上述白名单时才为 `false`。
4. **Compose 同步边界**：
   - 无法从本机确认 ECS `/opt/xiaolanhe` 是否为 git 工作区，盲目 `scp` 可能制造本地冲突且本次严禁改动 `/opt/gateway/`；`deploy-ecs.yml` 保持不盲目覆盖宿主机文件，ECS Compose 同步列为显式 `ROLLOUT` 步骤；`XLH_HTTP_BIND` 默认 `127.0.0.1` 向后兼容既有 `ecs-2g.env`。
5. **前端页脚布局、编辑态与窄屏约束**：
   - 利用 `.main-stage` 既有的 `grid-template-rows: minmax(0, 1fr) auto` 第 2 行，在 `App.tsx` 统一渲染单一 `<footer className="site-icp-footer">`（视口紧凑底栏），仅在 `view === 'community' && !editingCommunityPost`、`view === 'discover'`、`view === 'account'` 下渲染；在 `assistant`、`create-post`、帖子行内编辑态（`editingCommunityPost === true`）与 `/admin/*`（`AdminWorkspace`）均不渲染。
   - 页脚文案保持极简紧凑单行（`皖ICP备2026048849号-1`，`white-space: nowrap`），适配 `env(safe-area-inset-bottom, 0px)`；需通过样式与窄屏（`375px`）及桌面端实测调整 `.copilot-fab` 偏移与 `.page-stage` 底部留白，确保互不遮挡而非凭估算下结论。
6. **本地分支工具适配与工作流边界**：
   - 适配 `red060324/XiaoLanHe` 与 `master`/`origin/master`，锁文件 `xiaolanhe-task-start.lock`。
   - 沿用严格标准任务分支白名单（`feat/|fix/|chore/|docs/|refactor/`）：永不自动删除个人前缀分支（如 `red060324/*`）；在非标准分支调用 `make task-start` 或在子 worktree 调用 `make branch-clean APPLY=1` 时安全拒绝并保留现场，并在文档中明确需从干净的 `master` 主工作树执行。
7. **待上线后核实的未知项**：
   - GitHub Actions 合并后在杭州 ECS 上的首次 `@sha256` 拉取、容器 `.Image` 校验、`ecs-2g.env` 原子更新与旧镜像定向清理，需在合并后的 `ROLLOUT` 阶段通过真实运行日志核实。
