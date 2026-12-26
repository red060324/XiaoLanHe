# 同步 Graphiti Sidecar 上线修正并扩容至 20 款游戏与语料补缺

- Format: 2
- Status: READY
- Mode: LITE
- Risk: normal
- Branch: feat/graphiti-sidecar-and-20game-expansion
- Base: e0a9fdcf880a9083519af3fb39895fb2ed0a9595
- Owner: XiaoLanHe

## 背景与限制

- **现状**：PR #34 已在杭州 2G ECS 完成 Graphiti 1.0 + FalkorDB 替换 LightRAG 上线（8 款游戏 / 28 篇 / 183 章，`deploy-falkordb-1` 76.5 MiB / 200m，`deploy-graphiti-1` 140.4 MiB / 256m，7.5 小时运行零重启无 OOM）。上线实测期间暴露并在线修复了 4 项 Sidecar 问题（`graphiti-core 1.0.1` 默认依赖 `OPENAI_API_KEY` 的 `OpenAIRerankerClient`、短连接新建 TLS、候选 >50 触发两次串行 `qwen3-rerank`、精排后未做分数门控跨文档均衡配额）；同时 8 款游戏覆盖偏少，且 `cap-kb-01`（`晦月魔君`/`紫云山`/`百眼魔君` 在 28 篇语料中出现 0 次）与 `cap-kb-03`（缺少操作系统槽位互斥详情）存在明确语料缺口。
- **用户目标**：将上线验证通过的 Sidecar 修复回流 `master` 保持代码与线上一致；同步将 `DefaultPageSpecs()` 从 8 款扩展至 **20 款热门游戏**（新增 12 款平台目录内游戏，各 3 篇），并补齐《黑神话：悟空》第四回隐·紫云山/晦月魔君/绣花针与《赛博朋克 2077》义体槽位/属性专长 4 篇语料缺口；随后在 2G ECS 完成 40 篇新攻略导出、中文标准化与增量入库，并复测 `kb_recall` 与内存水位。
- **明确不做**：本次不调整 `falkordb 200m` 限额、不扩齐全部 45 款游戏、不改动 PG 表结构迁移、不修改 LightRAG 遗留代码或删除回退资产。
- **格式说明**：遵循 [Format 2](../../docs/reference/spec-quality.md)。

|U|原话|出处|
|---|---|---|
|U1|游戏能扩展多一些吗？现在太少了|用户追问|
|U2|验收通过后立即扩容，现在模型我充上钱了|用户确认|
|U3|(Recommended) 先扩第二批 +12 款热门游戏至 20 款（适配当前 FalkorDB 200m 限额），同时补齐悟空第四回/赛博朋克槽位语料缺口|用户选择|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|deploy/graphiti/app.py#L120-L150|`graphiti-core 1.0.1` 在未传 `cross_encoder` 时默认构造 `OpenAIRerankerClient()` 强读 `OPENAI_API_KEY` 导致启动失败|注入 `_NoopCrossEncoder(CrossEncoderClient)` 即可消除无用密钥依赖且不影响外置 `AliyunReranker`|
|R2|git|deploy/graphiti/adapters.py#L173-L220|`AliyunReranker` 每次新建 `httpx.AsyncClient` 且 `engine.py` 未限流候选数（>50 分两批串行精排）导致延迟升高|复用持久客户端、截断精排文本至 800 字并将入池上限压至 36 条，温热检索降至 616–641 ms|
|R3|git|deploy/graphiti/engine.py#L250-L335|精排后直接截断 Top-K 易让短关系挤掉 PG 章节，无门槛轮询文档又会把低分无关文档拉进聚焦题|使用分数门控（`max(top*0.35, 0.20)`）跨文档分散 + 4c/2g 均衡配额，兼顾多主题题与聚焦题|
|R4|git|internal/knowledge/wiki/sources.go#L1-L162|当前 `DefaultPageSpecs()` 仅覆盖 8 款游戏 24 篇，缺少悟空第四回 `晦月魔君`/`绣花针` 细化词条与其余 12 款平台热门游戏|实测 12 款新增游戏与 Bilibili Wiki 悟空/赛博朋克词条 MediaWiki API 均返回 200 OK 且内容充实|
|R5|git|internal/knowledge/repository/postgres/store.go#L420-L445|`buildExactSearchSQL` 按纯 `score DESC` 排序，在单游戏文档增多时易由单篇文档占满 PG 候选池|保留现有 GIN 与游戏隔离过滤，按 `ROW_NUMBER() OVER (PARTITION BY d.id ...)` 优先保障多文档覆盖|

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1 U2 U3|在 `internal/knowledge/wiki/sources.go` 扩展第二批 12 款平台目录内热门游戏（各 3 篇，累计 20 款）并补齐悟空第四回/赛博朋克 2077 槽位 4 篇语料缺口（总计 64 篇 `DefaultPageSpecs`），同步增强 PG 精确词检索多文档多样性|无法按标准 CLI 导出并增量入库 20 款游戏与补齐 `cap-kb-01`/`cap-kb-03` 语料缺口|手工拼装一次性临时脚本不沉淀进仓库|-|
|I2|REQUIRED|I1 R1 R2 R3|将线上已验证的 4 项 Graphiti Sidecar 修复（显式 `_NoopCrossEncoder`、持久 `httpx` 客户端、<=36 单批精排上限、分数门控跨文档均衡配额）及单测合入主干|仓库代码与 ECS 线上行为漂移，后续重建镜像会重新触发启动崩溃与检索回退|不合入仅留 ECS 临时文件|-|
|I3|USER|U2 U3|合并发布后在杭州 2G ECS 导出并中文标准化新增 40 篇语料（12 新游戏 36 篇 + 2 老游戏补缺 4 篇），增量入库 Graphiti+FalkorDB 并复测 18 题 `kb_recall` 与 2G 内存水位|新游戏与补缺攻略未实际进入线上知识库，无法验证扩容效果与 200m 内存安全|只改代码不执行线上增量入库与复测|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I2|`deploy/graphiti/` 显式注入 `_NoopCrossEncoder`、复用持久 `httpx.AsyncClient`、将 `qwen3-rerank` 单批输入压至 <=36 条，并通过分数门控跨文档分散与均衡配额兼顾多主题与聚焦查询；`make graphiti-static` 全部通过且零跳过|
|AC2|I1|`wiki.DefaultPageSpecs()` 覆盖 20 款平台目录游戏共 64 篇（原 8 款 24 篇 + 悟空/赛博朋克补缺 4 篇 + 新增 12 款 36 篇），所有 `GameCode` 与平台游戏目录一致、无重复页面；PG `buildExactSearchSQL` 按文档分散排序并保持 `game_code` 严格隔离；全仓 `make pr-check` 通过|
|AC3|I3|杭州 2G ECS 完成新增 40 篇增量入库（累计 20 款游戏物理分图、0 失败），`deploy-falkordb-1`（<=200m）与 `deploy-graphiti-1`（<=256m）零 OOM 零重启；复测 `kb_recall` 验证 `cap-kb-01` 转 PASS 且跨游戏泄露为 0|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|无 `OPENAI_API_KEY` 环境与多文档/聚焦模拟候选|运行 `make graphiti-static` 离线单测（含多主题与低分噪声反例）|确认 `app.py` 显式传 `cross_encoder=`、精排单批 <=36、多主题覆盖 3 篇高分文档、聚焦题排除低分无关文档|
|S2|AC2|仓库加载 `DefaultPageSpecs()` 与 PG SQL 构建器|运行 `go test -count=1 ./internal/knowledge/wiki ./cmd/ingest-knowledge-wiki ./internal/knowledge/repository/postgres` 与 `make pr-check`|覆盖 20 款游戏 64 篇无重复且均命中有效参数；PG 查询保留 `d.game_code` 隔离并按文档窗口排序；全仓门禁通过|
|S3|AC3|PR 合入并部署后在杭州 2G ECS|导出并中文标准化新增 40 篇语料，调用 `./ingest-knowledge-wiki --import -` 增量入库并复测 18 题 `kb_recall` 与 `/readyz`|累计 20 个物理分图均非空、新增文档全部 `PROCESSED`、`cap-kb-01` 命中 `绣花针` 与 `晦月魔君` 转 PASS、所有容器 0 OOM 0 重启|
