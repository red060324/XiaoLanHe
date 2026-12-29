# 交付记录

用户已批准 T1–T7，见 [评审和审批记录](review.md)。表中数量按每行所列组别或断言计，不作跨行加总。T8 已另获合并、部署、启用与受控实测批准。文中区分隔离验证和生产实测，社区公开试发未获授权。

|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|T1|DONE|3|AC1、AC7 的身份、时窗与持久计数通过 V1–V3 核验。新增 `internal/aiquota/{entity,usecase,repository/postgres}`、`008_ai_quota.sql` 和 storage 装配。|
|E2|T2|DONE|3|AC1、AC2 五个 HTTP 入口使用同一准入服务，知识检索保留令牌桶与并发保护。见 V4–V6。|
|E3|T3|DONE|2|AC3 实现两种模型角色、四类来源及定点估价。见 V7、V8。|
|E4|T4|DONE|3|AC4、AC5 保留 V1 缓存键，限制失败写入，回复与知识检索分开统计。见 V9–V11。|
|E5|T5|DONE|3|AC2、AC5 扩展管理员概览和现有聊天入口。见 V12–V14。|
|E6|T6|DONE|3|AC6 三篇原稿在隔离环境逐篇校验。见 V15、V16，真实试发另批。|
|E7|T7|DONE|3|AC7 装配、隔离回退、全仓和远端检查通过，见 V17–V19。生产验证另列 T8。|
|E8|T8|DONE|2|V20、V21 均通过。应用已发布，配额已启用，生产后台的人工核验结果与受控请求记录一致。|
|E9|T9|TODO|0|运营试发观察需另批|
|E10|V1|PASS|7|`TestClientAddress`、`TestIdentityWindowAndLimits`、`TestQuotaRejectionBeforeSideEffects` 及 7 组 TCP 对端用例。轮换身份、会话和请求号，失效凭证按游客处理。认证异常不预扣，重复或列表式转发头退回对端。|
|E11|V2|PASS|6|`TestQuotaReservationIntegration` 六种组与身份各两池 32 争一，均 1 成功、31 日满。`TestSequentialLimitsAndDayBoundaryIntegration` 串行 6/12、30/120。`TestRetryBoundaryAndMinuteReservations` 验证组 60 与回拨。|
|E12|V3|PASS|3|`TestQuotaCleanupAndLockIntegration`、`TestSequentialLimitsAndDayBoundaryIntegration` 与镜像升级。00:00 保留昨日已满行，放开行锁判定仍日满。00:01 起 1001 行两批删除，保留当日行。非法键和计数受约束。|
|E13|V4|PASS|5|五个本地真实 HTTP 路由，7 类非法入参无副作用。逐次对照 PG 分钟、日、后台放行数，见下文。|
|E14|V5|PASS|4|真实 SSE 保持游客 1、账号 2 及进程 4 席。`TestOverlappingClaimsAndCancelledCommit`、`TestConcurrentSlotsCancelAndUnwind`、旧检索并发和令牌测试、断连与未准入退款均通过。|
|E15|V6|PASS|5|各入口实测分钟、日拒绝，各组并发和容量。PG 锁约 508 ms 返回 503，释放后成功。临时 `TestMissingReceiptOverWire` 在真实 PG 上模拟两种未知回执，均无业务写入或重试。|
|E16|V7|PASS|4|`TestUsageAttributionAndTerminalFrames`、`TestCancelledProviderEOFIsNotEstimated`、`TestLiveEvaluationOverridesChatUsageSource` 与 `TestDetachedMemoryDoesNotInheritChatAccounting` 覆盖来源、工具绑定、终态和抑制。|
|E17|V8|PASS|3|`TestPricingBoundaries`、`TestMixedUsageOnlyPricesKnownSuccessfulCalls`、`TestUsageOverviewPermissionsAndAmounts` 覆盖整数、溢出、定价和不可估分支。单次 930000 纳元，双次 1860000 纳元。|
|E18|V9|PASS|4|隔离应用配本机假模型，直答和有引用研究各做双向 REST 与 SSE 读写。冷问各 2 次生成共 1860000 纳元，健康热读各 0 调用、估算节省 1 次。覆盖损坏、旧键及 32 KiB 边界。|
|E19|V10|PASS|4|`TestMeasuredStreamEarlyExitDoesNotPopulateReply` 和真实模型适配管线。正常、上游错误、下游关闭、父取消四类结果与 R47 基线对照见下。|
|E20|V11|PASS|3|`TestReplyCoverageSnapshotIsAtomic`、`TestUsageOverviewPermissionsAndAmounts` 和 `TestGraphitiSingleflightLeaderCancelWaiterCancelAndConcurrentBypass`。回复 40%、检索 75%、可估命中 1/2，检索五个 miss 合并为一次。|
|E21|V12|PASS|4|两种视口各走整页和抽屉。真实限额与锁超时，首轮和续问各手动重发成功，无自动重发、假回答或草稿丢失。补充 Vitest 对照。|
|E22|V13|PASS|3|匿名、普通账号和管理员访问分别 401、403、200。实联刷新、切换、键盘展开、旧版、故障重试及定点复算见下。|
|E23|V14|PASS|33|本机 Chromium 对整页、抽屉、管理端各核对 11 种净宽，目标宽度与页面滚动宽度一致。|
|E24|V15|PASS|3|三篇候选稿 `PostDraft.Normalize` 和完整创作链路逐篇通过。仅写入隔离库，三条各一次，预置话题无变化。|
|E25|V16|PASS|5|五组脱敏反馈夹具核对去重、排除运营、零反馈、未观测、缺页。四个停发条件全部阻断。|
|E26|V17|PASS|3|隔离 Compose 配置和新旧镜像完成 007 到 008、重复启动、关闭及旧版回退，三种非法配置安全失败。|
|E27|V18|PASS|14|专项 14 包 45 个顶层、含子项 88 项和另 15 项真实中间件测试零跳过。`make eval`、`make verify`、`make ci`、`make pr-check`、前端和镜像构建通过。内存、开销和异常复跑见下。|
|E28|V19|PASS|1|[PR #41](https://github.com/red060324/XiaoLanHe/pull/41) 的功能提交 `a13364f5` 通过 [GitHub Actions 52454939780](https://github.com/red060324/XiaoLanHe/actions/runs/52454939780)，合并前逐项核对 63 个文件与本地一致。|
|E29|V20|PASS|9|版本、备份、配置、迁移、健康、相邻服务、匿名权限和日志均已复核。用户在生产管理员概览确认配额已启用，对话放行 6 次、分钟限制 1 次。|
|E30|V21|PASS|7|两种自有来源在网关后可区分。14:13 同一自然分钟 6 次 200、1 次 429，前六次模型及工具调用均为 0，下一分钟只读复查。|
|E31|V22|TODO|0|运营试发观察需另批|

## 变更与验证

基线 `610a5ae4b186ff7e52ce4db76c7d07ad8d648eeb`，分支 `feat/p0-ai-cost-and-community`。版本范围见 [任务](tasks.md)、[测试计划](test-plan.md) 与 [调研基线](evidence/baseline.md)。新增测试先跑失败断言。以下分开记录仓库自动测试、临时实验和仍需批准的现场动作。

### AC1、AC2　入口及持久化

- `internal/aiquota` 管理配额和身份，`internal/entry/http.go`、`internal/knowledge/entry/http.go`、`internal/usecase/search.go` 在语法校验后准入。`internal/storage/storage.go` 复用连接池，`migrations/postgres/008_ai_quota.sql` 仅建日计数表。认证后按账号，游客按可信地址。HMAC 日键不保留原始主体。三组分别累计，进程合用四个并发名额。
- 在隔离 PostgreSQL 17.12、Redis 7.4.12 上验证。`go test -race -count=1 -json` 对配额仓库 3 个顶层、含子项 9 项全部通过。每个组和身份用两池直接争最后一次，核对最终计数 30 或 120。分钟回拨、过期待发语句与跨日锁均有确定时钟对照。12:34:56.2 的分钟、日、并发等待为 4、41104、1 秒，23:59:59.7 日满等待 1 秒。
- 本机真实监听端口测试。拒绝非法 JSON、会话 ID、过长消息、空标题、101 字 Web 查询和非法知识参数等共 7 组，配额、消息和上游增量均为 0。获准后对照数据库分钟、日及管理员放行计数，每次只在对应组各增 1。切换深搜、绕过和两种消息入口不能再获一次额度。第 7 次拒绝，标题耗尽不影响提问，Web 与知识搜索共用一组。旧知识容量先判断，`TestKnowledgeQuotaRefundsOnlyProvisionalCapacity` 验证未准入令牌归还。

|本机请求|所属组|模型替身尝试|其他观测|
|---|---|---:|---|
|首轮 REST 冷问|对话|2|产生完整回复|
|相同问题 SSE 命中|对话|0|新增命中 1|
|静态拒答、会话归属 403|对话|各 0|均已获准|
|模型失败|对话|2|不补扣|
|内部检索|对话|2|Web 替身 1 次，检索组不扣|
|自动标题|标题|1|只扣标题|
|4 路 SSE 加恢复后的静态拒答|对话|8|共放行 5 次，含中途断开，额外的第 5 个并发未获准|

- 五个入口各实测分钟和日拒绝，三组各实测并发拒绝与释放。429 和 503 均核对错误码、重试秒数、请求号、禁止缓存、无会话头和流事件。行锁争用约 507.8 ms 返回 503，500 ms 为存储上下文预算，另有调度及 HTTP 开销。锁释放后请求正常。
- 临时测试 `TestMissingReceiptOverWire` 使用 `go test -race -count=1 -overlay`、Hertz 与临时 PG 表，模拟写入前故障、已提交丢回执、手动恢复。三次响应为 503、503、200，累计 PG 计数为 0、1、2，累计放行为 0、0、1。前两次均无业务调用或自动重试。临时虚拟文件测试单独关闭 vet，仓库完整代码另跑 `go vet ./...`。

### AC3–AC5　模型计量、缓存与管理端

- `internal/adapter/eino/metrics_model.go`、`internal/platform/{aiusage,metrics,telemetry}`、`internal/admineval/usecase/service.go` 分开记录两种模型角色与四种来源。仅使用最后一帧可见的用量，不累计重复帧。后台任务、真实评测入口替身、工具绑定、失败、取消和遥测抑制分别验证。已结束调用作为估价分母。缓存收益另算，检索只报命中率。
- `internal/adminobs` 和 `frontend/xiaolanhe-web/src/components/AIUsagePanel.tsx` 通过管理员概览展示进程窗口、覆盖和价格。已估用量按 `(P−C)×800+C×100+O×2700` 纳元复算，推理 Token 已包含在输出内。两组 P=1000、O=100、C 各为 0 和 500，交换失败项，覆盖均为 1/2，金额分别为 1070000、720000。仅计 [已批准的参考价和适用条件](plan.md#ac3-模型计量与估价)，无价或缺用量不展示虚假零值。计量与配额开关独立。
- `internal/assistant/usecase/{reply_cache,unified}.go` 保留原 V1 键。临时 `go build -overlay` 只给测试组合根注入已知价格，模型、Web、检索和向量服务仍指向本机替身。真实 PG 和 Redis 下做 T0 多块正文与 T2 联网引用，分别同步写流读、流写同步读，正文及引用匹配，TTL 为 1800、600 秒。旧版、缺字段、异价表、数组扩展可读且不估价。含元数据 32768 字节可写，多 1 字节回退到 32648 字节无扩展正文，正文自身 33000 字节跳过。
- `TestReplyUsageRealModelAdapter` 复核 R47。旧版本在真实 `ObservedChatModel → ModelNodes → UnifiedAssistant` 链路上收到正文和用量后上游报错，下游仍为 EOF，错误地写入了 1 次。改后正常完整样本写 1 次，健康漏报或缺价也写 1 次但节省未知，上游明确失败、提前关闭和父取消均写 0 次。原转发层仍可能把上游错误显示为 EOF，未修改通用流协议或历史键。
- 命中率按 hit / (hit + miss)。回复 2/5，检索 3/4，旁列错误及绕过。并发读取时核对可估与未知命中之和。`TestReplyCoverageSnapshotIsAtomic` 在 8002 次命中后加入金额溢出对照，8006 次的覆盖数保持相等，溢出金额隐藏。检索单飞 5 个 miss、1 次侧车，不增加聊天模型用量。
- `App.tsx`、`components/AssistantDrawer.tsx`、`lib/api.ts` 共用拒绝恢复逻辑。实联桌面和窄屏各跑两种入口，发送状态均为 429、503、200、503、429、200，手动重发一次只发一条。标题单独限额不丢失回答。Vitest 覆盖等待秒数均为 1 的四类原因、非法值、其他错误、重命名、输入变化、切换、停止及推荐问题。
- `AdminObservabilityPage.tsx` 走真实账号登录与权限校验，隔离库仅给测试账号管理员角色。社区 → 账户 → 管理后台 → 系统观测，自动标题后刷新计数增 1，键盘展开计价明细后可返回。未注入价表的本机端点显示缺价。超长数字和 503 恢复另用接口拦截验证。旧响应晚到、缺字段和切账号用 Vitest 回归。

### AC5、AC6　浏览器和社区演练

实联使用本机无头 Chromium、真实 Web 产物、Go 端口、PG 与 Redis。视口为 1440×900 和 375×812，另核对下表各宽度。全部 `innerWidth = scrollWidth = 设定宽度`，未见横向溢出、长数字遮挡、焦点丢失或不可点。窄屏为浏览器模拟，未用物理手机。

|界面|额外宽度（CSS px）|主旅程|
|---|---|---|
|整页、助手抽屉|399/400/401、639/640/641、959/960/961|社区入口，键盘及点击发送，告警、输入焦点、历史与重发|
|系统观测|519/520/521、599/600/601、899/900/901|刷新、展开、重试、返回、长金额|
|创作中心|559/560/561、759/760/761、959/960/961|稿 B 覆盖断点，预览、发布与详情回读|

[三篇审核稿与反馈表](plan.md#ac6-社区冷启动试稿) 逐篇经 `PostDraft.Normalize` 临时 Go 测试和浏览器登录、预览、提交、列表及详情刷新核对。A 蓝盒茶馆 18/193 字，B 数码硬件 22/356 字，C PC 游戏 21/213 字，前者为标题长度。A 用桌面，B、C 用窄屏。准确写入 3 篇，话题逐一匹配，无额外游戏、评论或反应，10 个预置话题不变，向量替身处理 3 次。提交中禁止重复点击，模拟请求超时和分区失效均不追加写入。

反馈夹具中 A 排除运营、演示和重复后 3 条、2 个账号、2 条有效建议。B 为确已发布且无评论，C 为未观测，读取失败为未观测，缺页标不完整。未获授权、费用未定、重复和无效分区均停发。真实 A、B、C 全部未发布，反馈均未观测。

### AC7　装配、升级与运行成本

- `internal/config/ai_quota.go`、`cmd/xiaolanhe/main.go`、`deploy/docker-compose.ecs-2g.yml`、`deploy/ecs-2g.env.example` 采用独立开关。`docker compose --env-file <隔离文件> -f deploy/docker-compose.ecs-2g.yml config` 对照基线，仍为 12 项必填，默认关闭。PG、Redis、FalkorDB、Graphiti、SearXNG、应用的限额分别为 420、96、320、256、256、192 MiB。非法开关、启用但无密钥、将网段当对端三组均启动失败，错误不回显测试凭据。
- `make docker-build` 通过。用 192 MiB 隔离容器从主干旧应用与 007 数据升级，一份测试账户、两条消息和旧 V1 缓存未损。仅新增一次 008，读旧键只扣 1 次配额、0 次模型调用。再次启动和删除本地缓存后日满仍有效，关闭后获准请求不再扣数，回退旧应用后仍可用 008 数据库并可读新 V1 键。无 DROP。
- `TestHandlerReleaseAfterPanic` 临时 Go overlay 在会话初始化处主动中断，同一游客交替执行 REST、SSE 各 3 次，6 次均在展开时释放。旧日志的默认结果字段不能单独作为异常结束证据，实验按捕获的中断和后续实际准入核对。
- 本机相同依赖、两轮各 50 个独立主体、静态拒答不调模型。开关两态各 100 次放行，均无失败或超时。下表为端到端样本，包含 HTTP 和会话写入，不能由小样本推断生产性能或加速幅度。

|限额|中位 ms|P95 ms|最大 ms|新增日表行|
|---|---:|---:|---:|---:|
|关|4.538|10.034|19.969|0|
|开|4.541|7.259|14.244|100|

- `cmd/xiaolanhe/ai_budget_test.go` 测到日志 971138/983040 字节、追踪 3142208/3145728 字节，均发生淘汰。用量聚合 2120 字节，含四个已占槽的服务 240 字节，配置及准入各保留一份最多 1024 个精确对端，实际数组容量合计 51816 字节。该地址上限是常驻预算的实现选择。含配置、入口与仓库定长结构共 54296 字节，叠加两环上限共 4183064 字节，小于 4194304 字节。这里只核算指定结构和环形缓冲区预算，未估整个进程 RSS。
- `TestAnonymousChurnAndCleanupStop` 轮换 10000 个匿名主体后在途槽全空，清理可退出。关限额时 8 个并发冷问，启用时 4 个并发冷问且第 5 个被拒，释放后模型在途均为 0。临时 `TestProbeCollectorLifetime` 经 `-race` 在阻塞检索期间取消请求，工作者仍引用的采集器峰值为 8/4 份，按 112 字节每份合计 896/448 字节。工作者完成后持有数均为 0，12 份均观测到回收回调，未写回复缓存。

### 合并前检查及复跑记录

- `go test -race -count=1 -json` 按修改包的目标函数及缓存、静态拒答、SSE 和知识专用容量回归筛选，14 包、45 个顶层、含子项 88 项，缺失 0、跳过 0。其内已含上述配额仓库 3 项。
- 另外使用独立测试库和临时前缀。`make postgres-live` 1/1、`make redis-live` 9/9。`go test -race -count=1 -json` 显式执行 `TestCountDocumentsByStatusIntegration`、`TestKnowledgeVersionIntegration`、`TestReplyCacheWithUnifiedAssistantIntegration`、`TestSearchCacheIntegration` 和 `TestGraphitiCacheAndHybridVersionIntegration` 各 1/1。合计另 15 项，跳过 0，未将秒杀 Redis 测试当成助手测试。
- `make eval` 通过 8 条 fixture 和 70 条 replay。`make verify`、`make ci BASE_REF=origin/master` 通过。103 个 Go 包中 78 个有测试，普通及全量竞态各通过 78 个，另 25 个无测试文件。PG 静态检查、9 个 Graphiti 静态测试、格式、vet、架构和 hooks 通过。`make web-test` 17 个文件 185 项通过，`make web-build` 入口 306060/512000 字节。jsdom 的 canvas 提示、Vite 的其他大块告警仍在。
- 首轮 Go 和前端反例在实现前因缺类型、缺字段或断言不成立而失败。修复了取消后正常 EOF 误计费用、旧扩展缺字段可被当作零值、金额溢出导致覆盖丢失、上游异常回复写入和点击拒绝后焦点滞留发送按钮。前端概览测试改为等待异步数据，避免只等静态提示。模型 SDK 字段名和全局容量优先级的初版测试预期已更正。浏览器脚本改为等待真实完成及正确入口，临时替身的分块和阻塞确认断言按实际协议修正，均已复跑。
- 首轮 `make pr-check BASE_REF=origin/master` 在 `CommercePage.test.tsx` 的旧订单错误回包用例失败一次，184/185。组件和该测试相对主干无改动，单独 `npm test -- src/components/CommercePage.test.tsx` 连续三轮各 19/19，另一次完整 CI 为 185/185。完整复跑 `make pr-check BASE_REF=origin/master` 通过，含 32 个工作流测试、9 个 Graphiti 静态测试、78 个 Go 测试包及 185 个前端断言用例。保留偶发时序风险，未调整交易代码。

## 交付核对和后续边界

|核对项|结论及证据|
|---|---|
|规格、评审与批准|[规格](spec.md)、[方案](plan.md)、[任务](tasks.md)、[测试](test-plan.md)、[评审](review.md) 与本报告齐备，最终评审摘要 `4e3beaab0a47f5cc8ac632346039eb3eb02e4de88fc17a56cc454613c79d8e31`|
|存储与契约|[AC1](plan.md#ac1-公网使用规则)、[AC2](plan.md#ac2-准入时序与可恢复失败) 和 [AC5](plan.md#ac5-管理端展示) 描述新增表、429/503 和可选概览对象。无额外数据库服务或新接口|
|架构与只读边界|`ARCHITECTURE.md` 补充业务模块。保持现有工具、模型及超时预算，未新增下单、改帖或付费工具，未扩充知识库|
|隔离及敏感数据|本机应用、假服务、PG 和两个 Redis 实例、升级回退容器已停止。专用 Colima 实例及数据已删除，Docker 默认上下文保持不变。测试密钥、截图、账号及数据库内容不入仓|
|验收范围|T1–T8 已完成，V1–V21 均通过。T9 和 V22 是独立后续事项，未获试发授权，保留待办|
|未运行|未调用真实付费模型，未执行真实社区发布、全量 live 评测、RocketMQ 秒杀及全站压测|

`make agent-check`、`make spec-check`、`make spec-review-check STAGE=final`、`make spec-diff`、`make spec-drift BASE_REF=origin/master`、暂存检查及 `git diff --check` 通过。按所属模块逐项核对 63 个文件，规格关联唯一，摘要一致，未发现临时文件或敏感凭据。

### PR 与合并前结论

[PR #41](https://github.com/red060324/XiaoLanHe/pull/41) 基于 `610a5ae4b186ff7e52ce4db76c7d07ad8d648eeb`。远端功能提交 [`a13364f5`](https://github.com/red060324/XiaoLanHe/commit/a13364f5c4ea2eacfb3fbaead39254cccbfe74f5) 与工作区一致，63 个文件无缺漏。[Run 52454939780](https://github.com/red060324/XiaoLanHe/actions/runs/52454939780) 的 `Repository checks` 通过，构建推送和 ECS 更新按 PR 规则跳过。追加的交付记录只修改本报告及规格状态。[最终提交检查](https://github.com/red060324/XiaoLanHe/actions/runs/52455326715) 通过。

功能提交后再跑 `go test -race -count=5 -json`，覆盖并发释放、回执取消、用量终态、取消后 EOF、适配器实链路、提前关闭和命中并发快照，7 个顶层各 5 次全部通过，零跳过。临时测试配置、浏览器产物、二进制及夹具已清除。

### 合并前的发布预案与持续风险

- 项目工程维护者负责核对新旧镜像、备份、迁移、代理对端与管理员权限。合并会自动部署，首版 `XLH_AI_QUOTA_ENABLED=false`。即使关闭配额，新表也随启动创建，清理任务继续回收过期行。启用前要确认网关覆盖转发头、对端可信且真实游客可区分，并设置独立的 `XLH_AI_QUOTA_SECRET`。不能证实时保持关闭。
- 共用出口的游客可能共用额度。PG 每次合法准入多一次短写，存储失败时暂拒。单实例理论最多新增 259200 行/日，需跟踪连接池、存储、429 和 503。密钥轮换会切换当日主体键。启用后如异常，按授权关闭开关并重建应用容器。业务异常可回退旧应用，保留新表和迁移记录。详见 [回退方案](plan.md#运行信号与恢复)。
- 统计随进程重置，参考价未考虑折扣。旧键、漏报和不支持的价表可能降低覆盖度。实际成本与互动仍需现场证据。运营负责人只在有指定账号、文稿和费用许可后试发 A，按 24 小时、7 天复盘，B 和 C 待定。

## 2026-12-29 生产发布记录

所有时间为北京时间。用户在合并审批时回复「批准」，授权合并、ECS 部署、配额配置启用及上线验收，并另行回复「允许本次受控实测」。本次只允许一次、同一自然分钟内最多 7 次静态拒答，最多新增 6 个匿名会话、12 条消息，无自动标题或收费模型调用。社区试发和知识库扩充继续暂缓。

### V20　版本、备份、默认关闭与管理端核验

- [PR #41](https://github.com/red060324/XiaoLanHe/pull/41) 的最终头为 `5f8e7f27a8213895d9d608f80526c729c17aecbd`。复核基线与检查后，用该提交作为预期头 squash 合入 [`3062b7a`](https://github.com/red060324/XiaoLanHe/commit/3062b7a6631e2163ca1a8f72029ad2fd05571dae)，合并结果的文件树与已审提交一致。主工作区 `master` 快进至同一提交，已合并的功能分支已清理。
- 发布前给旧应用保留独立回退标签，旧镜像摘要为 `sha256:e7127e954b2020f411206f1c9df235fcf29212e6306a62aeab4c3ebc4cf940a3`。新备份目录权限 0700，配置副本与备份文件权限 0600。PG 17 逻辑备份经目录和完整解码检查，随后在同机无网络、无持久卷的隔离容器中实际恢复，7 条迁移、17 个会话、49 条消息、125 篇社区帖、74 篇知识文档和 461 章均与生产快照一致，临时容器已移除。FalkorDB 在无重写、无待保存变更时核验 RDB 和 AOF，归档清单及校验和通过，未进行生产数据还原。
- [发布 Run 52461224256](https://github.com/red060324/XiaoLanHe/actions/runs/52461224256) 的仓库检查、镜像推送、ECS 发布全部成功。14:08:56 部署日志确认就绪。运行镜像摘要 `sha256:232a107f1f04e8a5995cab9adb95bdbdf61c0ddf551d8c9e10a06c2ecea6a305` 与构建输出一致，镜像 ID `sha256:29365df61bfe2d93088157cb02ce195a5cfbd63034a1086dca7a52d9b17fff33`。受控 Compose 文件与合并提交逐字节一致，公网入口切换为 `index-R13YN7Jp.js`。公网入口 JS、系统观测页 JS 和 CSS 分别为 306060、28559、10968 字节，与本地验收产物逐字节相同。
- 自动部署后先验证关闭态。原环境文件未改，`XLH_AI_QUOTA_ENABLED=false`，日表为空。`schema_migration` 从 7 增至 8，`008_ai_quota.sql` 仅 1 条，校验和与仓库一致，日表共 6 列。原会话、消息和社区帖子总数不变。启用后仍只记录一次迁移。
- 关闭和启用后分别核对 ECS 本机及公网 `/healthz`、`/readyz` 均为 200。小蓝盒应用重建后额外重启次数 0，其他 9 个容器的实例、状态和重启次数均未变化。知识库仍为 26 款、74 篇、461 章，FalkorDB 28 个图。启用及实测后的应用内存快照为 18.19 MiB / 192 MiB，当时未观察到 PG 锁等待。单次快照不代表长期上限。
- 公网匿名访问 `/api/admin/observability/overview` 在两态均为 401，带 `Cache-Control: no-store`，未暴露用量。线上已配置的两种模型角色均符合已审参考价前提。`XLH_METRICS_TOKEN` 仍未配置，未临时开放指标。对启动、配额与本次受控请求检查，未见错误、清理告警、新密钥或测试输入原文进入日志。
- 管理端权限的隔离验证中，管理员返回 200，普通账号返回 403。合并后本地再次执行 `go test -race -count=1 -json ./internal/adminobs/entry` 的 3 项定向测试和 `AdminObservabilityPage.test.tsx` 的 9 项测试，全部通过。发布时自动化浏览器无法连接，未伪造登录或变更账号权限。
- 14:24 收到用户对生产后台[系统观测](https://bluebox.redverse.top/admin/observability)中「AI 用量与预估费用」的人工核验反馈。配额已启用，对话放行 6 次、分钟限制 1 次，与 V21 的 6 次 HTTP 200 和 1 次分钟限额 429 一致。该读数核实了准入统计，未用于推算收费模型的实际账单。

### V21　启用与受控验证

1. 发布前、默认关闭时及启用后，分别用两条自有来源请求同一个正式 HTTPS 健康端点。每条来源各测正常请求和携带测试转发头的请求。只核对带随机标识的自发健康请求。每轮 4 次均 200，应用看到的直接对端一致，单值转发来源可区分，客户自报的转发头被覆盖。共享网关配置未改动。
2. 在 ECS 现场生成独立随机密钥，可信对端仅 1 个精确地址。先核对候选 Compose 渲染结果，确认只改动三个配额字段，再原子更新权限为 0600 的环境文件。使用与发布相同的不可变镜像，仅重建 `xiaolanhe`。再次比对容器、渲染配置与原文件，原有项未变，配额已开启，两层缓存均保持开启。
3. 14:13:08–14:13:11，经正式域名、TLS 与生产网关使用服务器自有回环来源，未携带身份、来源头或登录凭据。开始前该主体没有当日配额行，串行请求 `POST /api/chat/message`，每次检查请求号、正文、日志、数据库和同一分钟条件。前 6 次均为 200，正文与静态拒答完全一致。第 7 次返回 429、`ai_rate_limited`、`reason=minute`、`Retry-After: 49`、`Cache-Control: no-store`，请求号匹配且无会话头。未重试。
4. 新增 1 条配额行，核对自有来源日键、分钟和日使用量均精确命中预期。前六次从 1 递增至 6，第七次仍为 6。新增 6 个匿名会话、12 条消息，社区帖仍为 125。六条静态拒答均对应 0 次模型、0 次工具调用，另 1 次在准入阶段被拒绝。未触发标题、外部检索或收费模型。
5. 14:14 只读核对确认已跨分钟，上一分钟的 6 次仍保留，日余额 24 次。按规则下一分钟可再次准入。严格遵守 7 次上限，未用第 8 次请求测试重新放行。未执行真实用户压测、付费计价验证、线上回退或社区试发。

### 回退和责任

工程维护者保留旧镜像、原配置和发布前快照。若代理地址变化、游客意外共桶或存储异常，先按授权关停配额并使用指定摘要重建应用，核对健康和相邻容器。应用故障可回退旧镜像并保留兼容新增表。不要通过删除配额或回滚数据库处理普通应用回退。运营试发需另批。
