# 2026-12-29 基线快照

所有日期均按北京时间。只记录聚合、公开功能和版本信息，未采集账号字段、帖子原文、对话内容和 IP。

## 本轮指代的原始上下文

此前进度表有以下四个条目。这是上一轮的任务名和建议原文，用于解释「另外几个p0」。表内数字、优先级和做法不等于用户批准的配置或发布动作。

|任务|此前状态|此前建议|
|---|---|---|
|公网 AI 防刷限流|有早期草案，尚未实施|增加用户/IP 频控、并发上限、每日配额|
|AI 成本统计|后端已有部分指标|后台展示模型调用量、Token、缓存命中率、预估节省费用|
|知识库扩至 45 款|按之前约定暂缓|恢复后分批导入剩余 19 款并逐款验收|
|社区冷启动|125 篇初始内容，零评论|增加优质讨论、攻略、热门话题及真实用户反馈|

## 线上公开样本

上一轮 11:55–11:59 与本轮 12:06–12:08 经 HTTPS 只读检查 `bluebox.redverse.top`。按 `/api/games?limit=50` 和 `/api/community/channels?limit=50` 读取至无下一页，分别为 45 个不同游戏、49 个分区。45 个游戏分区均有帖。官方分区 PC 游戏 45 帖、Steam 80 帖、蓝盒茶馆 0 帖、数码硬件 0 帖，四个官方分区公开回复均为 0。12:08 复核 `/api/community/topics?limit=50` 有游戏推荐、攻略心得、求助问答、游戏杂谈等 10 个名称。用户侧出现的候选与全量管理员配置有区别。

上一轮 `/api/community/posts?sort=latest&limit=50` 依次跟随 nextCursor 三页，按帖子 ID 去重 125 篇，全部创建于 12 月 23 日同一次约一秒的时间段。扫描来源标记为 80 篇 Steam 玩家评测和 45 篇 Steam 公告。对应评论、收藏、表态字段加总均为 0。分区允许多选，不能相加作为全站独立帖数。样本无法说明登录用户数、阅读意愿、未公开互动或零互动原因。

本轮 Orca 浏览器匿名探查，从社区「发布新帖」进入创作中心，看到帖子标题和正文编辑入口。从主导航「游戏助手」看到新建对话、问题输入、深度搜索和发送。直达 `/admin/observability` 出现「请先登录后访问管理后台」及前往登录、返回小蓝盒。375×812 手机模拟下社区首页 innerWidth 与 scrollWidth 均为 375，主导航存在。没有提交表单、点开帖子、发送模型请求或取得管理员登录态。不能用此证明登录后、改动后或真机验收结果。

## 同版代码和依赖

基线 `610a5ae4b186ff7e52ce4db76c7d07ad8d648eeb`。下述只读命令在项目根目录定位 go.mod 锁定版本，行号相对相应依赖模块。未读取本机密钥或生产配置。

- `go list -f '{{.Dir}}' github.com/cloudwego/hertz/pkg/app` 定位 Hertz v0.10.6。`context.go` 第 84–120、147–171、530–539、1302–1310 行显示默认信任范围涵盖 IPv4 和 IPv6 全段，默认 ClientIP 选项可取转发头。RemoteAddr 从连接取得对端，缺连接可返回零地址。当前应用创建 Hertz 实例处未设置专用可信代理策略。不能凭 Compose 端口绑定推断容器内看到的确切对端。
- `go list -f '{{.Dir}}' github.com/cloudwego/eino-ext/libs/acl/openai` 定位 v0.1.17。`chat_model.go` 第 773、849、902–904、1202–1242、1306–1326 行显示非流式传入 usage 值的地址，流式请求设置 IncludeUsage，可能有独立的用量帧。内部 token 结构的缓存明细缺省为 0。因此非空 Usage 指针不充分证明服务商提供了有效数据，尤其是全零样本。零缓存数也无法区分未上报缓存明细和确实没有命中。
- `go list -f '{{.Dir}}' github.com/cloudwego/eino/schema` 定位 Eino v0.9.13。`stream.go` 第 139–141、400–408、428–430 行中 `StreamWriter.Close` 关闭发送管道。读尽已有帧后接收方得到 `io.EOF`，即便上游曾有未送入管道的错误。只读代码对照，未在生产触发。
- `go test -race -count=1 -json ./internal/knowledge/entry ./internal/adapter/eino ./internal/adminobs/entry ./internal/entry ./internal/platform/httpauth ./internal/community/entity ./internal/community/usecase -run '^Test((Knowledge)?SearchCapacity.*|ObservedChatModel.*|UnifiedCacheMetricsOverviewIsolationAndLowCardinality|ChatHTTPBypassCacheAndValidation|ChatStreamStaticGuardrailRefusalEndToEndSSEAndPersistence|HTTPDeepSearch.*|Optional|RequireRole|PostDraftNormalize|ServiceCreatePost)$'` 通过。共 7 个包、19 个顶层用例（依次 8、2、1、4、2、1、1），含子项共 30 PASS，0 FAIL，0 SKIP。仅复核已有行为。
- 上一轮在同一版本执行 `make eval`，8 个夹具及 70 个离线回放通过。未跑本次新功能测试和付费评测。

## 外部依据摘记

2026-12-29 查阅以下原始资料。网页可能后续更新，本文固定此次核对范围。

- [RFC 6585 第 4 节](https://www.rfc-editor.org/rfc/rfc6585.txt) 和 [RFC 9110 第 10.2.3 节](https://www.rfc-editor.org/rfc/rfc9110.txt) 支持以 429 表达请求过多、禁止缓存该响应和用整数秒提供 Retry-After。具体配额数值不来自 RFC。
- [Caddy reverse_proxy 默认头规则](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#defaults) 描述默认对上游的转发头处理。用户网关若还有上游代理或自定义头规则，实际行为需在发布前核实。
- [Redis 淘汰策略](https://redis.io/docs/latest/develop/reference/eviction/) 说明 allkeys-lru 可回收任意较少使用的键，含带过期时间的键。该策略不提供日配额持久性保证。
- [阿里云百炼 Qwen3.8 Flash 模型页](https://help.aliyun.com/zh/model-studio/qwen3-8-flash) 的华北 2 北京标准在线文本输入、命中输入缓存、输出每百万 Token 参考价分别为人民币 0.8、0.1、2.7 元。[百炼上下文缓存说明](https://help.aliyun.com/zh/model-studio/context-cache) 将命中输入与其余输入分开，模型间折扣不同。只作为带日期、模型和地域前提的复算样本，非项目账户账单、折扣或未来承诺。模型页面没有证明当前生产实例的配置。

## 12:23 对照复现及稿件预检

在同一基线用临时 `go test -overlay` 提供纯本地测试夹具，未更改仓库源码和已有测试，关闭 overlay 文件的 vet，不访问真实模型、Redis 或社区。测试夹具随运行清理。下面是复现步骤与观察值，供复核或写正式回归使用。

- `TestConfirmBaselineStreamTermination`，包 `./internal/assistant/usecase`，`-count=1 -race -vet=off`。沿用现有 `countingTriage` 的 T0_DIRECT / generic_qa 与 `newInMemoryReplyCache`、空画像和固定知识版本。使用 `ObservedChatModel → ModelNodes → UnifiedAssistant.Stream` 真转发链，假模型从 `schema.Pipe(2)` 发 7 字节非空正文、P=90/O=10/Total=100。对照只 Close，异常组在 Close 前另发非 EOF 错误。读到终态再关闭，检查独立 Registry 和写入次数。初始 14s 夹具不符合既有 skill 预算而中止，改用仓库测试的 45s 后正常执行。两组都读到 EOF 和 7 字节，缓存分别写入 1、1 次，模型指标却分别记录 ok 和 error。断言证实反例，错误组预期安全行为应为 0 次写入。仅说明该构造下的可复现风险，不推断线上发生频率。没有模拟供应方静默截断。
- `TestProposedEditorialCopy`，包 `./internal/community/entity`，`-count=1 -vet=off`。将当前三稿标题、正文及话题逐个送入现有 `PostDraft.Normalize`，用空库迁移的三个官方分区 key 作本地夹具。三稿均无字段损失，GameID 均为 0，正文 193、356、213 字。只验证格式，不证明真实发帖或参与情况。
