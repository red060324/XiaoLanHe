# 公网 AI 成本控制与社区冷启动调研

## 原始要求和时间次序

|U|原话|出处|
|---|---|---|
|U1|我们是不是也可以加一下回复的缓存？节省一下调用模型的次数？|先前缓存讨论，解释节省调用的动机，已另案交付|
|U2|你再梳理下我们的项目的任务进展|本次盘点请求，先于 P0 清单|
|U3|知识库不用扩充了先，我们先整另外几个p0|2026-12-29 盘点后最新指令，以此为准|

上一条答复的 P0 清单节选及匿名观测见 [基线](evidence/baseline.md)。用户选中的是余下三个任务。没有授予发布、修改生产环境、计费调用或代发社区消息的权限。旧版公网防护草稿缺少本轮成本统计、日配额及社区目标，其注册、交易等条目不自动并入。

## 证据索引

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/baseline.md|盘点四项中只有知识扩容暂缓。社区存在两处空分区，125 篇公开帖子无可见互动。浏览器核实导航、发帖入口和匿名后台拦截|一次公开样本不推断站点活跃用户数或内容优劣|
|R2|git|specs/20260831-public-rollout-hardening/report.md#L1-L17|早期公网防护仍是未实施草稿|不能照搬旧默认值或扩大到所有写操作|
|R3|git|internal/entry/http.go#L70-L97|message、stream、feedback、title 在生产使用可选鉴权，公开 Web 搜索按依赖注册，未挂可选鉴权，当前公共链上有请求体限制和遥测|不说明网关有没有额外限流|
|R4|git|internal/platform/httpauth/middleware.go#L23-L46|无 Cookie 或失效身份可匿名继续，认证依赖异常中断，成功才存 Principal|鉴权可访问存储，不能承诺拒绝前零数据库读取|
|R5|git|internal/presenter/chat.go#L12-L52|聊天正文和 UUIDv4 已有校验，允许无会话 ID，识别深搜与缓存绕过|会话号能变化，不等同服务端身份|
|R6|git|internal/entry/http.go#L441-L559|先校验再调 GenerateTitle、Run 或 PrepareStream，SSE 在准备后写会话头并建 writer|已有业务错误及流中错误语义需保留|
|R7|git|internal/usecase/chat.go#L414-L434|prepare 查建会话、读取上下文并保存用户消息|在 Assistant 内才拒绝会留下孤立问题|
|R8|git|internal/usecase/chat.go#L134-L153|生成标题调用结构化模型，失败可回退本地规则，还会尝试更新会话标题|标题模型独立于回答，单看回答命中会低估首轮开销|
|R9|git|internal/usecase/search.go#L76-L120|公开 Web 查询在服务内校验再用供应方或返回未配置说明|需要区分空白和超过 100 字，内部工具也复用此服务|
|R10|git|internal/knowledge/entry/http.go#L124-L178|公开检索校验 mode、query、limit、过滤项及 bypass 后才申请专用容量|内部检索不走该 HTTP 入口|
|R11|git|internal/knowledge/entry/search_capacity.go#L12-L86|已有单实例全局每秒补 1、突发 5、并发 4，非排队，释放幂等|未按用户或 IP 区分，也没有跨接口日配额|
|R12|git|internal/knowledge/entry/search_capacity_test.go#L101-L173|已有请求头变化不解限、未通过校验不花令牌、并发拒绝不触达 provider 的断言|旧错误码 capacity_exceeded 及 Retry-After 有客户端兼容约束|
|R13|git|internal/account/repository/redis/limiter.go#L24-L107|账号防护独立使用 Redis，部分读失败放行|与有偿 AI 请求故障成本不同，不改变账号流程|
|R14|git|docs/guidance/public-deployment.md#L120-L137|单机共用 Caddy，转到宿主回环端口，要求保持其他服务和独立指标凭证边界|网关实际对端及链上代理未从生产配置核实|
|R15|git|deploy/docker-compose.ecs-2g.yml#L36-L59|Redis 使用 64mb allkeys-lru|孤立依赖 Redis 键无法保证硬性日限额|
|R16|git|deploy/docker-compose.ecs-2g.yml#L132-L186|主进程上限 192m，已有 PG、Redis、两模型、搜索、缓存和监控装配|模板不等于生产费率或线上实际可用内存|
|R17|git|cmd/xiaolanhe/main.go#L153-L189|回答与结构化模型分别构造，快模型空值回退主模型，都通过 ObserveChatModel|当前观测没有显式分开角色|
|R18|git|internal/adapter/eino/metrics_model.go#L31-L97|Generate、Stream、WithTools 经同一适配层，流保存最后有用量的帧并在退出时归集，负数被归零|当前观察仅含 operation、outcome、usage，不能用现成总数倒推出逐条成本，异常原值要在归零前区分|
|R19|git|internal/platform/metrics/registry.go#L184-L216|已有缓存事件、静态拒答、模型调用和五类 Token 计数，单项有截断|供应方缓存输入属于输入子集，推理属于输出子集，均不可重复求和|
|R20|git|internal/platform/metrics/observability_p3.go#L448-L496|回复和检索缓存有 hit、miss、bypass、error，模型仅汇总次数、错误及输入、输出、总量|进程快照不能当作当日持久账单|
|R21|git|internal/assistant/usecase/unified.go#L523-L590|回复查缓存先过中性画像、首轮及非时效条件，命中直接返回，版本失败或数据坏有独立 error|非准入及 bypass 不能当未命中。读错误和写错误也不是同一批请求|
|R22|git|internal/assistant/usecase/reply_cache.go#L220-L278|V1 键已含主快模型、提示摘要和知识版本，值含正文、路由、档位、引用，不含原始 Token|既存条目不可能精确还原生成开销，不宜因统计失去原缓存|
|R23|git|internal/assistant/usecase/unified.go#L1879-L1906|advancedStream 仅未取消且收到下游 EOF 时尝试写入，传的是外层 ctx。该 EOF 不保证上游正常结束|若仅在内部 runCtx 上采集，在这里读外层上下文会丢失统计|
|R24|git|internal/knowledge/repository/graphiti/client.go#L671-L800|检索命中跳过侧车，miss 计于合并并发查询之前，leader 使用独立超时|5 次 miss 可只发 1 个侧车请求。一次命中不证明固定节省两笔模型费，请求并发也不等于所有后台任务并发|
|R25|git|cmd/xiaolanhe/main.go#L406-L442|标题、摘要和偏好共享结构化模型，异步记忆单独调度，公共聊天和知识接口分别注册|HTTP 次数不能换算为模型调用次数|
|R26|git|cmd/xiaolanhe/main.go#L520-L541|管理评测复用助手、检索、网页提取、偏好和 Judge 模型|只有拦截聊天路径不足以区分评测和用户成本|
|R27|git|internal/admineval/repository/runtime/runners.go#L32-L58|离线 runner 使用抑制遥测的上下文跑回放|付费在线评测与独立 CLI 需区分，不能假定所有评测都开了抑制|
|R28|git|internal/adminobs/entry/http.go#L33-L62|管理员只读 overview 使用 no-store，拒绝未登录与非管理员|可复用该入口，公开指标不是后台依赖|
|R29|git|frontend/xiaolanhe-web/src/lib/api.ts#L1130-L1169|前端概览类型已有模型总数和 Token，缺两个缓存的事件和计价字段|新增字段须兼容旧后端、无样本和缺价|
|R30|git|frontend/xiaolanhe-web/src/components/AdminObservabilityPage.tsx#L473-L508|系统观测概览的助手卡片当前展示运行、首字时间、降级和总 Token|真实登录态需在隔离环境联调|
|R31|git|frontend/xiaolanhe-web/src/App.tsx#L438-L504|发送时先乐观插入问题及空回答并清空输入，首轮以本地 ID 作为会话|遇拒绝时需恢复草稿，不能误改切换后的另一会话|
|R32|git|frontend/xiaolanhe-web/src/App.tsx#L570-L629|首轮成功后自动请求标题，标题失败保持简题，通用失败用「生成失败」占位|普通开新会话可产生两次公网请求。不能让超限的标题抹掉已成功回答|
|R33|git|frontend/xiaolanhe-web/src/lib/api.ts#L855-L901|REST 和流式非成功 HTTP 当前转成普通 Error|无法直接从当前异常拿到 Retry-After|
|R34|git|internal/community/entity/community.go#L86-L145|标题 1–160 字符、正文 1–10000、话题不超过 5 个且每个不超过 24 字，去重|内容格式有效不保证有真实交流|
|R35|git|internal/community/usecase/service.go#L225-L247|登录后发布，经领域校验并存帖，可能排入向量生成任务|不能将线上发帖视为无成本只读操作|
|R36|git|internal/community/repository/embedding/client.go#L164-L208|后台工作者从队列读取帖子并调用 Embed，队列满或服务异常可丢弃|帖数不等于精准向量调用或金额|
|R37|git|cmd/ingest-community/main.go#L248-L351|现有导入器创建演示作者并依赖游戏映射，用存储直接写入|不适合作为真实玩家互动来源，无法直接承担纯官方分区编辑发帖|
|R38|git|internal/community/repository/postgres/channels.go#L134-L141|设置全局推荐话题会锁表、清空并重建|给帖子挂话题不需覆盖全站配置|
|R39|git|frontend/xiaolanhe-web/src/components/PostComposerPage.tsx#L160-L228|现有创作中心支持话题、选择分区、登录及失效分区反馈|草稿审核与公开发布是两步|
|R40|git|internal/community/repository/postgres/channels.go#L20-L52|计数按分区成员关系取已发布帖子及评论|双分区重复、运营回复和测试互动不能冒充新玩家反馈|
|R41|git|deploy/ecs-2g.env.example#L33-L48|示例使用百炼兼容接口，主快模型示例同名，侧车可另设生成、向量及重排模型|实际地域、优惠、价表与模型可能不同|
|R42|git|internal/assistant/usecase/async_memory.go#L141-L170|异步记忆任务从背景上下文重新派生并调用刷新、偏好后处理|不继承聊天请求上下文，不能把它计入那条缓存回放的节省|
|R43|git|internal/platform/httpx/http.go#L23-L70|已有统一错误体和请求 ID，支持返回字段|请求 ID 可能来自客户端，不可用作配额身份或计费去重|
|R44|git|internal/assistant/agent/eino/deep_search_react.go#L354-L414|ReAct 绑定工具后可能多次调用模型|装饰器若在 WithTools 丢标记会使成本分类错误|
|R45|git|internal/assistant/usecase/unified.go#L1133-L1157|在 T2 研究分支，只有健康、有证据、无缺失维度和排除目录及社区等执行单元后才允许写共享回复|不得为增加统计样本而放宽内容与隐私限制|
|R46|git|internal/storage/storage.go#L40-L91|统一工厂创建 PG 存储并提供模块边界|新持久化方案需要迁移和存储接入，不能从入口直接写数据库|
|R47|git|internal/adapter/eino/metrics_model.go#L45-L76|流转发器遇上游非 EOF 错误仅记录终态后关闭管道，未把该错误发给下游|结合 R1 的 Eino 依赖核验，可见下游仍可能读到 EOF|
|R48|git|internal/adapter/eino/direct.go#L29-L70|直接回答流按收到的 EOF 收尾，已有部分正文时可能不再补空兜底|下游可读文本和用量都不能证明完整回答|
|R49|git|internal/assistant/usecase/reply_cache_test.go#L455-L479|已有中断测试直接模拟 AnswerStream 的错误及 Close|没有覆盖 R47–R48 的真实中间转发链路|
|R50|git|internal/adapter/postgres/migrate.go#L37-L104|迁移器加锁、逐个核对随程序嵌入的迁移文件并在事务记录版本|旧镜像只认识旧文件。新增表不依赖删除旧数据，仍需隔离升级及回退验证|
|R51|git|internal/config/config.go#L470-L511|深搜默认总时限 75s、模型 12 次、工具 20 次|可由环境覆盖，HTTP 次数不能换算成固定 Token|
|R52|git|internal/config/config.go#L684-L706|普通助手默认总时限 30s、模型 6 次、工具 8 次|与每个用户的跨请求使用量不同|
|R53|git|internal/assistant/usecase/unified.go#L744-L767|T0 直答或澄清也可生成可写计划，需有前置缓存键、无降级且非 guardrail_refusal|不能遗漏这一类样本|
|R54|git|internal/knowledge/entry/http.go#L46-L51|知识公开检索未挂可选鉴权|同 R3 的 Web 搜索，不能假设已有登录身份|
|R55|git|internal/adminobs/presenter/http.go#L73-L100|概览 JSON 已含回复及检索两套缓存 hit、miss、bypass、error|可复用，不需要再创建一套缓存计数|
|R56|git|internal/community/usecase/service.go#L267-L276|编辑成功也可能向向量队列投递|发出后修改同样需要考虑权限与成本|
|R57|git|specs/20261228-assistant-and-kb-cache/spec.md#L28-L30|已归档的缓存行为限定为流式干净终止才可写入|R1 追加的本地上游故障对照已验证基线存在偏差，仅涉及本轮复用的缓存写入条件|
|R58|git|internal/platform/telemetry/log_ring.go#L12-L16|默认日志缓存 1 MiB，可通过既有 SetMaxBytes 调整|新增长驻统计不能直接假定有免费余量|
|R59|git|internal/platform/telemetry/trace_ring.go#L22-L27|现有追踪上限 3 MiB，与日志合计 4 MiB|须给新增固定状态留出预算|

## 复核路径与替代解释

1. 对照 R3、R10–R13。只看注册限流会误判所有接口已受保护，只看聊天又会误判知识检索完全没有保护。R1 的 8 个既有容量用例验证后者。若网关已经做全站限速，仍需核对其是否理解登录用户、跨入口配额与 SSE 生命周期。未进行任何线上压力探测。
2. 对照 R5–R8、R31–R33。请求被业务层拒绝之前，程序可能已经将问题写入 PostgreSQL。现有 HTTP 门前可以识别校验失败和取消。反例是已通过准入后服务自身判断会话不可访问，这类请求与 HTTP 语法失败的配额语义需分开写清。
3. 对照 R17–R27。供应商可能漏报用量，多个调用共享一次请求，返回的缓存命中输入也可能已优惠。总 Token 乘单价、命中数乘全站均价和把检索命中折算为固定两次付费都会失真。用可验证的原回复模型用量可减少偏差，代价是少量元数据和兼容旧缓存。进程累计成本开销最低，日账本需持久化、幂等、追溯价表与故障补记，不能从旧快照还原。
4. 对照 R14–R16、R46 及依赖核验。进程内计数最便宜，重启会重置。共享 Redis 可跨应用重启，但受内存淘汰影响。PG 原子日计数能承受应用重启和缓存淘汰，代价是额外持久写入和清理。生产规模无真实流量基线，不推断付费额度或设定真实人数。
5. 对照 R1、R34–R40。再导入大量转载可以增加篇数，不能证明玩家愿意互动。可以利用空分区、原创话题、现有创作中心和评论串，区分发稿、收到真实回复、提炼反馈三种结果。可观察到 0 条回复也可能是曝光少，不能据此断言推荐算法有缺陷。
6. 对照 R18、R23、R47–R49。若可缓存首轮已接收到一段正文和非零用量帧，随后上游读失败而本地上下文仍有效，模型观察可记失败，下游却可能收到 EOF 并将片段当作成功。已用真转发器配假供应方复现，正常与异常两个样本均写入 1 次，操作及前置错误见 R1 末节。现有单测只覆盖后段。原生成的模型调用尝试、可计价用量和健康回复命中的节省估算必须分开。记为既有链路债务，不能将通用 SSE 重写视作已批准工作。
