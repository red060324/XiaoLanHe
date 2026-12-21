# P2 验证计划

环境与真实入口：后端与存储集成在本地隔离 PostgreSQL 17 实例上执行（含空库与 `001`–`004` 升级态，强制传入 `XLH_POSTGRES_TEST_DSN` 且要求已执行数 `> 0`、`SKIP == 0`），HTTP 契约与前端回归通过 Hertz 真实 HTTP 入口（`registerWeb` 与真实 `/api/admin/ops/overview` 路由）联调，覆盖桌面 1280px 与窄屏 375px 双宽度；助手降级链路使用确定性假模型与假工具并叠加 `-race` 竞态检测，不调用付费外部模型。

|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|桌面1280px；Hertz真实入口与Vitest|管理员登录后分别进入 `/admin` 首页与直达五个管理子页，抓取网络请求并核对路由清单|`/admin` 首页上方展示看板、下方保留 5 个工具卡片且 `adminRoute` 无新增子路由；仅首页请求 `/api/admin/ops/overview`，直达其余五子页零看板请求|
|V2|PRE_MERGE|S2|桌面1280px；Vitest与错误注入（500/503/504/超时/AbortError）|注入首屏 500/503/504 与超时、先成功加载 `7d` 再切 `30d` 失败、以及主动快速切窗触发取消；故障态点击下方工具卡片；恢复后点重试|首屏与切窗失败仅在看板局部展示错误与重试按钮，切窗失败不残留旧窗 `7d` 数字，主动切窗 `AbortError` 静默不报错，下方 5 个工具入口始终可点击，恢复后点重试成功|
|V3|PRE_MERGE|S3|隔离PostgreSQL 17（`XLH_POSTGRES_TEST_DSN`）+ Hertz真实入口|预置跨北京时间午夜（UTC 15:59/16:01）用户（含后续改角色/禁用）、同作者跨 2 日各发 1 帖、随后实际执行软删/隐藏操作与评论软删/隐藏，依次请求 `window=today`/`7d`/`30d`|北京时间 00:00–07:59 归入当日；软删/隐藏前后历史日创建数不变而 `stock.publishedPosts`/`publishedComments` 同步减少；同作者跨日发帖单日各 1 且 `7d` 汇总 `uniquePostAuthors == 1`；`days` 升序连续返回 1/7/30 行并准确零填充|
|V4|PRE_MERGE|S4|Go 确定性单测 + `go test -race`|构造正/负矩阵分别跑同步 `Chat.Run` 与流式 `Chat.Stream`：非降级组（T0 直答、guardrail 拒答、T1、T2 精读退回摘要、ReAct 带证据正常收束、ReAct 零工具非游戏拒答）、降级组（全部 8 枚举，含本地全失败+联网补搜成功、联网补搜失败、Replan 预算耗尽/重试错、ReAct 部分源错/全出口回退合并含 `model==nil`/中途 `model_error`/超时/预算/零证据、DeepSearchExecutor 部分与全源失败及 T0/T1 `triage_fallback`）、上游失败与历史 `{}` 读上下文|非降级组落库 JSON 字面含 `"degraded":false` 且 `degradeReasons` 为空；降级组含 `"degraded":true` 并命中精确低基数枚举且无 PII；历史 `{}` 读取上下文正常；上游失败/流中断不写不完整助手消息；`-race` 零竞态|
|V5|PRE_MERGE|S5|隔离PostgreSQL 17（`XLH_POSTGRES_TEST_DSN`）+ Hertz真实入口|通过真实 `SaveMessageWithMetadata` 落库与历史 `{}` 构造四组窗口样本（全空、仅旧 `{}`、新旧混存含纯历史单日、全量新标含降级与正常）并调用 `/api/admin/ops/overview`|验证真实落库被 `metadata ? 'degraded'` 识别；全空 `coverage=no_samples`/`degradedRate=null`；全旧 `{}` `coverage=uncollected`/`degradedRate=null`（非 0）；混存窗口按已采集样本算率并返回精确 `untrackedAnswers`，其中纯历史单日行返回 `uncollected`/`null`；全量新标 `complete` 且比率精确|
|V6|PRE_MERGE|S6|隔离PostgreSQL 17（`XLH_POSTGRES_TEST_DSN`，空库与 `001`–`004` 升级库）|重复运行迁移 `005`；插入 `>= 10,000` 行跨越 `> 30` 天样本并执行 `ANALYZE` 与 `EXPLAIN (ANALYZE, BUFFERS)`；以 `pgxpool` `MaxConns=1` 执行 `OverviewStore` 查询（校验 `READ ONLY REPEATABLE READ`）；注入真实 PG 超时触发 `statement_timeout`（`57014`）并复测后续查询|迁移 `005` 在单事务含 `lock_timeout='5s'` 幂等成功；4 张表窗口聚合命中 4 个新建索引并记录冷查（目标 `< 200ms`）/热查（`< 5ms`）代理耗时；`MaxConns=1` 正常返回证伪多连接扇出；真实 PG `57014` 映射为 `context.DeadlineExceeded` 且唯一连接释放后可继续服务|
|V7|PRE_MERGE|S7|Go 并发单测 + `go test -race`（可控时钟与慢查询桩）|同窗口并发多路查询；预取消上下文调用；中途取消单路调用方；30s 内重复查询并修改返回切片；推进时钟跨过 2 个北京时间午夜|并发合并为 1 次底层调用；预取消上下文短路不触库；单路取消不中断同伴；缓存 map 键数恒 `<= 3`、返回 `Days` 副本无共享竞态；跨午夜即按新日期键重建缓存；`-race` 零竞态|
|V8|PRE_MERGE|S8|Hertz真实入口 + `make architecture`|以游客、普通用户、管理员请求 `GET /api/admin/ops/overview`（含合法/非法 `window` 与注入 `DeadlineExceeded`/仓储故障）；运行 `make architecture`|游客 401、普通用户 403、非法 `window` 400、超时 `504 deadline_exceeded`、依赖错 `503 dependency_unavailable`、合法管理员 200 且带 `Cache-Control: no-store`；`make architecture` 零违规|
|V9|PRE_MERGE|S9|桌面1280px与窄屏375px真实浏览器回归 + 全仓门禁|从真实入口登录进入 `/admin` 首页切换三窗、开关窄屏抽屉并验焦点回归、进出五个 P1 子页、从游戏详情跳图谱并测前进后退；执行 `make pr-check BASE_REF=origin/master`、`make verify`、`make test-race`、`make web-build`|记录请求视口与实际 `innerWidth`，双视口均满足 `document.documentElement.scrollWidth <= window.innerWidth`、关键按钮可点无遮挡、无 P3 占位，P1 全路径回归通过；全仓静态、单测、竞态、架构、spec-drift 与构建全部通过|
|V10|PRE_MERGE|S3|Vitest（前端 `AdminOpsPanel` 组件测试）|挂载 `AdminOpsPanel` 验证默认初始窗口、依次切换 `today`/`7d`/`30d` 渲染 KPI 卡片与明细表|默认选中并请求 `7d`；展示新增用户、发帖数（含全站当前发布态存量）、独立发帖人数、评论量（含全站当前发布态存量）、助手降级率及顶口径说明；明细表按最新日期倒序呈现 1/7/30 行|
|V11|PRE_MERGE|S5|Vitest（前端 `AdminOpsPanel` 四态覆盖渲染测试）|分别向组件喂入 `no_samples`、`uncollected`、`partial`、`complete` 四组 API 载荷（含混存窗口中的 `uncollected` 单日行）|全空渲染「无样本」；全历史渲染「未采集」且不出现 `0%`；混存渲染百分比并明示已采集基数与未采集条数，纯历史单日行标「未采集」；完整态渲染精确百分比与口径说明|
|V12|PRE_MERGE|S8|Vitest（前端 `AdminOpsPanel` + `AdminGate` 竞态与降权测试）|在 `/admin` 首页快速切窗使旧窗口慢响应迟到返回；向 `/api/admin/ops/overview` 注入 401 与 403 响应|过期窗口迟到响应被 `reqSeq` 与 `data.window === activeWindow` 丢弃不覆盖当前窗口；401/403 立即触发 `watchAdminDenials` 交 `AdminGate` 隔离旧视图并复核 `getMe`|
|V13|ROLLOUT|S10|杭州 2G 共享 ECS 生产环境（只读验收）|合并部署后通过只读命令检查容器镜像 tag、`RestartCount`/`OOMKilled`、`docker stats --no-stream`、启动日志或只读查询确认 `005_admin_ops_indexes.sql` 已应用、`/healthz`/`/readyz`、`/admin` SPA 回退与未登录 `/api/admin/ops/overview`|镜像 tag 匹配合并提交、`RestartCount=0`、`OOMKilled=false`、`xiaolanhe < 192MiB`、`postgres < 420MiB`、`005` 迁移已应用、`/healthz` 与 `/readyz` 返回 200、`/admin` 回退新版前端包且未登录 `/api/admin/ops/overview` 返回 401|

验证命令与退出条件：
1. Go 受影响单测与竞态：`go test -race -count=1 ./internal/adminops/... ./internal/usecase/... ./internal/assistant/... ./internal/storage/... ./migrations/postgres/...`
2. 隔离 PostgreSQL 17 实测（强制带 DSN，报告中必须记录已执行用例数 `> 0` 且 `SKIP == 0`；无隔离 PG 时如实标 `ENVIRONMENT BLOCKED`，绝不以 `t.Skip` 充当通过）：
   - `XLH_POSTGRES_TEST_DSN=<isolated_dsn> make postgres-live`
   - `XLH_POSTGRES_TEST_DSN=<isolated_dsn> go test -count=1 -v ./internal/adminops/repository/postgres/...`
3. 前端与全仓门禁：`make web-test`、`make web-build`、`make pr-check BASE_REF=origin/master`、`make verify`、`make test-race`，以及基于 Hertz 真实入口的 1280px/375px 双视口浏览器回归。
4. 不适用项说明：本期不涉及 RocketMQ/Milvus/LightRAG 写入改动及付费真模型调用，故不运行 `rocketmq-live`、`milvus-live`、`lightrag-lifecycle` 与真模型冒烟（将在 `report.md` 如实标注）。
