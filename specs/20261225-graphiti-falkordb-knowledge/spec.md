# 用 Graphiti 1.0 + FalkorDB 替换 LightRAG 知识库引擎

- Format: 2
- Status: READY
- Mode: FULL
- Risk: high
- Branch: feat/graphiti-falkordb-knowledge
- Base: 746b72bacbe71dbfcfbce39dd618221ffce584c0
- Owner: XiaoLanHe

## 背景与限制

- **现状与痛点**：生产知识库运行 LightRAG 1.5.7（单进程单 `workspace` + PG17/pgvector/Apache AGE），存在跨游戏同名实体合并（10/1,601 处碰撞）、无双时态版本失效能力、查询期强依赖 LLM 抽关键词（`bilingual-v2` 18 题均延迟 `2,625.9 ms`、`cap-kb-01` 失败、`cap-kb-01/03/04/06` Judge 偏低 `2.67–3.33`）与 Apache AGE 维护成本（详见 [research.md](research.md) 与 [lightrag-eval-baseline.md](../../docs/reference/lightrag-eval-baseline.md)）。
- **用户目标**：用 Graphiti 1.0 + FalkorDB 替换 LightRAG 知识库引擎，保留图谱能力、根治跨游戏串扰并获得双时态补丁与低延迟检索；采用“FalkorDB（图+向量）+ PG 章节原文精确词补位 → `qwen3-rerank` 精排”双通道；完整留档历史 LightRAG 评测基线供替换前后同口径对比。
- **明确不做（Non-Goals）**：
  1. 本阶段**不删除**现有 LightRAG / Apache AGE 代码、容器与 `lightrag` 库（保留 `XLH_KNOWLEDGE_PROVIDER` 双实现开关，待 28 篇全量重建与 `eval-live` 验收全面优于基线后，由后续独立清理 PR 移除）；
  2. 本阶段**不迁移**玩家个人对话 L3 记忆到 Graphiti，保持现有 PG/Redis L3 机制不变；
  3. **不升配** 4G 或拆分多机集群，严格满足单机 2 vCPU / 2 GiB ECS 内存约束；
  4. **不新增**攻略爬虫、写操作能力、未经确认的第三方搜索引擎或无关前端重构。
- **格式说明**：遵循 [Format 2](../../docs/reference/spec-quality.md) 与 [研究记录](research.md)。

## 最小范围

|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U6|完整归档 LightRAG 历史 39 轮评测、18 题 KB 与 16 题 E2E 逐题指标、语料统计及 ECS 内存基线至 `docs/reference/lightrag-eval-baseline.md`（同步 `evidence/`）|替换后缺少同口径基线文档无法量化对比|仅口头汇总均值不留逐题明细|-|
|I2|USER|U1 U2 U3 U5|新增 Graphiti 1.0 + FalkorDB（server-only）知识库引擎与 Go `internal/knowledge/repository/graphiti` 适配器，按 `game_code` 物理分图隔离、保留图谱实体与关系并支持双时态补丁失效|无法根治跨游戏同名实体碰撞，退化为纯向量或失去补丁自动失效能力|继续在 LightRAG 单图上维护人工消歧映射表|-|
|I3|PROPOSAL|R2|落地双通道检索链路：FalkorDB（1024d 向量 + 图关系/邻域，默认过滤现行有效边 `invalid_at IS NULL`）与 PG 原始章节精确词召回（兼顾 2 字高频中文词与长词）融合后经 `qwen3-rerank` 精排|FalkorDB 中文 BM25 失效且易漏长列表数值细节，无提示多跳质量不达标|写入前对全文插空格污染实体名与展示事实|U6|
|I4|PROPOSAL|R3 R6 R7|在组合根与 CLI 保留 `XLH_KNOWLEDGE_PROVIDER=lightrag｜graphiti` 双实现开关，过渡期保留现有 LightRAG/AGE 实现与数据不提前删除，待全量验收达标后由后续独立清理 PR 移除|切换期线上验收不达标时无法一键回退，存在线上不可用风险|一步硬切并立即删除 LightRAG 与 AGE|U6|
|I5|REQUIRED|I2 I3 R3 R4 R5 R8|建立 PG 文档与章节真值表（`knowledge_documents` / `knowledge_document_episodes`）承接文档 CRUD、异步追踪、断点续传与基于 `remove_episode` 的级联删除，并保持现有 8 个 HTTP 端点与 Assistant/Eval 证据契约兼容（图谱浏览新增可选 `gameCode` 选图）|丧失文档管理与精确删除能力、导入中断需重头开始、破坏现有管理后台与评测链路|仅实现检索接口放弃管理与重建能力|-|
|I6|REQUIRED|I2 R2 R7|满足 2G ECS 部署与运行稳定性：`falkordb/falkordb-server`（200m + RDB/AOF 持久化卷 + RSS 监控）与轻量 FastAPI `graphiti` Sidecar（256m + `Bearer` 鉴权 + `enable_thinking=False` + `json_schema` + 校验重试 + `DashScopeEmbedder` 批≤10）|2G 宿主机 OOM、`qwen3.8-flash` 超时或 Schema 回吐崩溃、容器重启丢图谱数据|直接跑含 Browser UI 完整镜像与默认 OpenAI 客户端|-|
|I7|EXISTING|R1 R5 R6 R9|保持现有离线 70 题套件、44 题 `eval-live` 用例口径、Assistant 只读安全边界、Evidence/Citation 格式兼容及玩家个人 L3 记忆现状不变|破坏线上既有功能与替换前后评测同口径可比性|顺带改动 L3 记忆或评测题面|-|
|I8|USER|U4 U5 U6|在 2G ECS 完成 28 篇攻略向 Graphiti+FalkorDB 全量重建入库，运行离线 70 题与 44 题 `eval-live` 与 `docs/reference/lightrag-eval-baseline.md` 同口径对比验收，达标后再切默认流量|缺少 28 篇全量实测与线上对比证据，无法证明新引擎整体优于基线|仅凭 2 篇 POC 样本直接全量切流|-|

## 验收

|AC|范围|结果|
|---|---|---|
|AC1|I1|仓库内 `docs/reference/lightrag-eval-baseline.md` 与本规格 `evidence/lightrag-eval-baseline.md` 字节一致，完整留存 LightRAG 39 轮历史批次、`bilingual-v2` 44 题逐题指标（含 18 `kb_recall`、16 `assistant_e2e`、4 `web_extract`、6 `preference_extract`）、语料统计、ECS 内存水位与定量替换对照线|
|AC2|I2|Graphiti 1.0 + FalkorDB 按 `group_id`（`game_code` 连字符转下划线，空值落 `global`）物理分图存储，支持中文主名+括号英文原名实体/关系抽取与双时态补丁自动失效（冲突旧边写 `invalid_at`，未受影响边保持 `invalid_at IS NULL`）|
|AC3|I3|双通道检索融合 FalkorDB（1024d 向量 + 图关系/邻域，默认过滤 `invalid_at IS NULL`，历史问句显式放开并打标）与 PG 原始章节精确词召回（支持 2 字高频中文词与长词/英文词）并经 `qwen3-rerank` 精排；单通道或精排超时/故障时按确定性降级契约返回且不隐瞒错误指标|
|AC4|I4|通过 `XLH_KNOWLEDGE_PROVIDER=lightrag｜graphiti` 在主服务与 CLI 间无损切换实现；过渡期完整保留 LightRAG 代码、配置与 `lightrag` PG 数据不提前删除，支持按 2G ECS 错峰冷切流程一键回退|
|AC5|I5|PG 真值表（`knowledge_documents`、`knowledge_document_episodes`）完整承接文档创建去重、语义切片、断点续传追踪、分页列表与基于 `remove_episode` 的级联删除；8 个既有 HTTP 端点与 Assistant/Eval 证据契约保持兼容，图谱浏览新增向后兼容的可选 `gameCode` 与 `includeHistorical` 参数|
|AC6|I6|新增 2G ECS Graphiti 部署配置：`falkordb/falkordb-server`（初始限额 200m、RDB+AOF 持久化卷、RSS 健康检查）与轻量 FastAPI `graphiti` Sidecar（初始限额 256m、`Bearer` 鉴权、`enable_thinking=False`、`json_schema` 含校验重试、`DashScopeEmbedder` 批≤10）；静态攻略批量导入与补丁单条导入分流|
|AC7|I7|既有离线 70 题套件、`eval-live` 44 题口径、Assistant 只读护栏、Citation 编号、Evidence 来源兼容及玩家个人对话 L3 记忆机制零回归|
|AC8|I8|在 2G ECS 错峰冷切完成 28 篇攻略全量入库，实测通过离线 70/70 与 `eval-live` 44 题定量验收红线（KB 18/18 攻克 `cap-kb-01`、`crossGameLeakCount==0`、KB Judge `>= 4.26` 且 `cap-kb-01/03/04/06` 各自高于基线 `2.67/2.67/3.33/2.67` 且四题均值 `>= 3.67`、KB 均延迟 `< 800 ms`、E2E `>= 15/16` 且 Judge 均分 `>= 4.80`、Web 4/4、Pref 6/6，两新容器零 OOM 零重启），并无条件确认 LightRAG 回退就绪后再切换线上默认流量|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|当前分支 `feat/graphiti-falkordb-knowledge` 已归档基线|比对两份基线文件并抽查 Runs #32–#39 逐题数据|两份文件字节一致，涵盖 39 轮与 44 题逐题指标，明确标出 `cap-kb-01` FAIL、`cap-kb-04` PASS/Judge 3.33 与 `golden-e2e-07` deadline|
|S2|AC2|分别导入含同名实体 `催化剂(Catalyst)` 的 `slay-the-spire` 与 `apex-legends` 文档|分别检查 FalkorDB 物理图与按 `gameCode` 检索|物理图 `slay_the_spire` 与 `apex_legends` 互相隔离，双方检索均命中各自 `催化剂` 且跨游戏泄露为 0|
|S3|AC2 AC3|已入库 `slay-the-spire` 初始攻略（有毒烟雾施加 2 层中毒），随后写入次日生效的 `patch_note`（调整为 3 层中毒）|分别以普通查询与历史查询检索 `有毒烟雾`|旧边自动写入 `invalid_at`、新边 `invalid_at IS NULL`；普通查询仅返回 3 层现行规则，历史查询经 `SearchAdapter` 输出带 `[historical ...]` 标记的旧规则|
|S4|AC3|PG 章节表已索引含 2 字中文词（如 `中毒`、`劈棍`、`骨钉`）与英文词（如 `Sandevistan`）的攻略|模拟 FalkorDB BM25 返回 0 命中，执行中文 2 字词与多跳查询|PG 精确词通道命中对应原始章节，与回填受管 `SourceKey` 后的 FalkorDB 向量/图事实合并经 `qwen3-rerank` 排至前列，经 `knowledge.Service` 返回混合 `chunk` + `relationship`/`entity` 证据不被截断|
|S5|AC3|在线查询期间 `qwen3-rerank` 返回 500 或超时，或 FalkorDB 暂时不可达|发起 `/api/knowledge/search` 与 `/readyz`|`qwen3-rerank` 失败时 fail-open 回落 RRF 融合返回有效结果；FalkorDB 不可达时检索降级返回 PG 章节并记录降级遥测，而 `/readyz` 严格返回未就绪|
|S6|AC4|配置 `XLH_KNOWLEDGE_PROVIDER=lightrag` 与 `graphiti` 两套环境|分别启动主服务与 `cmd/eval-live` / `cmd/ingest-knowledge-wiki`|`lightrag` 模式完整走既有 LightRAG 适配器且所有现有测试全过；`graphiti` 模式走新适配器且不触碰 LightRAG 数据；非法配置值或 `graphiti` 缺密钥启动即 fail-fast 报错|
|S7|AC5|管理员已登录且具备写权限|调用 `POST /api/knowledge/documents`（重复提交与新提交）、`GET /api/admin/knowledge/tracks/:trackId`、`GET /api/admin/knowledge/documents`、`DELETE /api/admin/knowledge/documents/:documentId`|相同内容重复提交命中幂等去重；Go 侧唯一切片落库追踪逐章进度；失败或崩溃遗留 `processing` 章节支持恢复续传不重跑已完成章节；删除触发 `remove_episode` 级联清理并移除 PG 文档记录|
|S8|AC5|FalkorDB 已存在多款游戏物理图|管理员调用 `GET /api/knowledge/graph/labels` 与 `GET /api/knowledge/graph`（分别带 `gameCode=slay-the-spire` 与省略 `gameCode`）|带 `gameCode` 时仅返回该游戏图节点与边；省略 `gameCode` 时返回跨游戏汇总截断快照，向后兼容现有 Admin 图谱页且不改动 `repository/lightrag`；非法/越权请求返回既有 400/401/403 语义|
|S9|AC6|启动本地/测试 Sidecar 容器与 FalkorDB 配置检查|发送无 Token / 错误 Token 请求；验证 LLM 请求体、首轮重试恢复与超上限报错；验证 Embedder 批量入参；校验 Compose 持久化卷、固定版本镜像、自动部署配置校验与内存限额|无/错 Token 返回 401；LLM 强制含 `enable_thinking=false` 与 `json_schema`，首轮 Schema 回吐重试成功、超上限显式报错；Embedder 批≤10 且 `dimensions=1024`；Compose 含 RDB+AOF（`REDIS_ARGS`）、200m/256m 限额且无 `XLH_GRAPHITI_API_KEY` 时默认 `config --quiet` 不失败|
|S10|AC7|切换 `XLH_KNOWLEDGE_PROVIDER=graphiti` 运行离线测试、并发竞态测试与助手联调测试|执行 `make pr-check`、`go test -race`、`cmd/eval-assistant` 及 `repository/graphiti -> SearchAdapter` 联调单测|70/70 全过；`-race` 零竞态；Assistant 只读护栏、Citation 编号、`Source=="lightrag"`、`patchVerificationTag`、`[historical ...]` 及 L3 个人记忆测试零回归|
|S11|AC6 AC8|2G ECS 按错峰冷切流程停止 `lightrag` 容器后拉起 `falkordb`（200m）+ `graphiti`（256m）|执行 PG 迁移 `007_knowledge_graphiti_store.sql` 验证与 28 篇攻略全量重建导入|真库 PG17 迁移连续两次幂等、2 字中文 GIN 检索与级联删除验证通过；28/28 文档 `processed`、失败 0；两新容器及所有生产容器 `restarts=0`、`oom=false`，RSS 处于 2G 安全水位内|
|S12|AC2 AC3 AC8|28 篇已在 Graphiti+FalkorDB 就绪|运行完整 `cmd/eval-live`（44 题）、离线 70 题与真实双时态补丁验证，与 `docs/reference/lightrag-eval-baseline.md` 逐项比对|离线 70/70；KB 18/18（`cap-kb-01` 转 PASS）、`crossGameLeakCount==0`、KB Judge `>= 4.26` 且 `cap-kb-01/03/04/06` 均高于基线且均值 `>= 3.67`、KB 均延迟 `< 800 ms`；E2E `>= 15/16` 且 Judge `>= 4.80`；Web 4/4；Pref 6/6；补丁自动失效旧边验证通过|
|S13|AC4 AC8|2G ECS 切换默认流量前（无条件核验）及任一指标未达标时|无条件核验 PG `lightrag` 库 28 篇数据、`xlh-lightrag-data` 卷与 `lightrag` profile Compose 完好；若指标不达标则执行切回 `XLH_KNOWLEDGE_PROVIDER=lightrag`、停 Graphiti/FalkorDB、重启 LightRAG|回退资产 100% 完好可随时恢复；触发回退时 2 分钟内恢复原 LightRAG 1.5.7 基线且 28 篇数据与历史 `eval_run` 零损失|

