# 设计与边界

## 总体架构与 Clean Architecture 依赖方向（AC2 / AC3 / AC4 / AC5）

严格遵守 `ARCHITECTURE.md` 与 `.hooks/check-architecture.sh` 依赖规则：`Entry -> Presenter -> UseCase -> Entity -> Repository -> External System`。
- PG SQL 与驱动类型严格收口在 `internal/knowledge/repository/postgres`（由 `internal/storage.Bundle` 装配并暴露窄接口 `KnowledgeTruthStore`，`cmd/*` 绝不直接导入 `adapter/postgres` 或 `repository/postgres`）；
- Graphiti HTTP 协议、Markdown 语义切片器与双通道编排封装在 `internal/knowledge/repository/graphiti`；
- 不向 `entity`、`usecase`、`assistant`、`admineval` 泄漏任何 Graphiti、FalkorDB 或 pgx 类型。

```text
HTTP / SSE (internal/knowledge/entry/http.go)
  ├── Assistant SearchAdapter (internal/assistant/repository/lightrag/search.go)
  ├── AdminEval (internal/admineval)
  └── CLI (cmd/xiaolanhe, cmd/eval-live, cmd/ingest-knowledge-wiki, cmd/ingest-steam)
        │
        ▼
  internal/knowledge/usecase.Service (Provider + GraphProvider + 可选 ScopedGraphProvider)
        │
        ├── XLH_KNOWLEDGE_PROVIDER=lightrag (过渡期零改动保留)
        │     └── internal/knowledge/repository/lightrag -> LightRAG 1.5.7
        │
        └── XLH_KNOWLEDGE_PROVIDER=graphiti (本规格新增)
              └── internal/knowledge/repository/graphiti (Composite Provider)
                    ├── KnowledgeTruthStore (internal/storage.Bundle -> internal/knowledge/repository/postgres)
                    │     • PG17 `xiaolanhe` 库: knowledge_documents + knowledge_document_episodes
                    │     • 文档 CRUD / 去重 / 断点续传状态机 / 原始章节 + 2-gram/词元数组 GIN 精确词召回
                    └── Graphiti Sidecar HTTP Client (Bearer Auth + Context Cancel + Timeout)
                          └── deploy/graphiti (FastAPI + graphiti-core 1.0.1, 初始 256m)
                                ├── DashScope LLM (qwen3.8-flash, enable_thinking=False, json_schema + 重试)
                                ├── DashScopeEmbedder (qwen3.7-text-embedding-flash, 1024d, batch<=10)
                                ├── AliyunCrossEncoderClient (qwen3-rerank, fail-open to RRF)
                                └── FalkorDB Server-only (falkordb/falkordb-server 固定 tag, 初始 200m, RDB+AOF)
```

---

## 各 AC 的详细设计与边界

### AC1：LightRAG 评测与运行基线归档
- 归档文件：`docs/reference/lightrag-eval-baseline.md`（与 `specs/20261225-graphiti-falkordb-knowledge/evidence/lightrag-eval-baseline.md` 字节同步），包含全部 39 次历史 `eval_run`、`bilingual-v2` 44 题逐题表（18 KB + 16 E2E + 4 Web + 6 Pref）、语料规模与 ECS 内存基线及定量替换对照线。
- 后续验收报告统一引用该基线文件，不做口头重算。

### AC2：Graphiti 1.0 + FalkorDB 物理分图、单一 Go 切片与双时态设计
1. **`group_id` 确定性映射**：复用 `entity.NormalizeDraft` 的 `GameCode`（正则 `^[a-z0-9][a-z0-9_-]{0,63}$`），映射函数 `GroupIDForGame(gameCode)` 将 `-` 替换为 `_`（例：`slay-the-spire -> slay_the_spire`，`apex-legends -> apex_legends`），空 `GameCode` 落入 `global`。规避 FalkorDB RediSearch 连字符语法陷阱，由 FalkorDB 为每个 `group_id` 自动建立独立物理图。
2. **单一语义切片归属（仅在 Go 侧切片）**：
   - Markdown 语义切片仅由 Go `internal/knowledge/repository/graphiti` 执行：按 `## / ###` 标题把文档切分为 `600–1,200` 字符的章节（超长段按段落/句边界二次切分，保留标题面包屑），事务写入 `knowledge_document_episodes`，**保证 1 输入章节 = 1 行 PG 章节记录 = 1 个 `episode_uuid`**，消除 Go/Sidecar 重复切片错位风险。
   - Sidecar 不再二次切片，仅接收已切分好的 episode 列表并逐章返回 `(seq_index, episode_uuid, error)` 供 Go 逐章持久化。
3. **领域 Schema、双语抽取与双时态分流**：
   - 在 `deploy/graphiti/schema.py` 定义游戏领域 `entity_types`（`Game`、`Character`、`Skill`、`Item`、`Mechanic`、`Quest`、`Patch`）及 `custom_extraction_instructions`，强制保留“中文主名 + 括号英文原名（如 `催化剂(Catalyst)`）”，不同游戏天然物理隔离不再拼接游戏后缀。
   - **`patch_note` / 增量单条更新**：严格走单条 `graphiti.add_episode(reference_time=...)`，确保 Graphiti 1.0 的 `EdgeDuplicate` 与冲突旧边 `invalid_at` 判定完整执行。`reference_time` 默认取入库 UTC 时间，若文档信封头或可选字段携带 RFC3339 生效时间（如 `Patch-Time:`）则优先采用。
   - **静态 `wiki_guide` 批量导入**：按每批 `<= 3` 章送 Sidecar（全局信号量 `max_coroutines <= 4`，防 256m 容器并发尖峰 OOM），Sidecar 逐章捕获异常并按章返回 `(seq_index, episode_uuid, error)`，单章失败不影响同批已完成章节的 `episode_uuid` 回写与后续断点续传。

### AC3：单次 RTT 双通道检索、受管 `SourceKey` 回填与确定性降级
1. **确定性单次 RTT 检索 DAG（Go `repository/graphiti` 编排，全程透传 `ctx` 取消）**：
   - **步骤 1（PG 精确词章节召回，< 5ms）**：
     - 入库与查询共用 Go 确定性分词函数 `ExtractSearchTokens(text string) []string`：提取所有连续中文片段的 **2-gram + 3-gram** 与小写英文/数字词元（去重并受长度上限约束），写入 `search_tokens text[]` 并建 **GIN 索引**；兼顾“中毒”“劈棍”“骨钉”“义体”等 2 字高频中文词与长词/英文词（如 `Sandevistan`）。
     - 有 `GameCode` 时硬过滤 `game_code = $1`；无 `GameCode` 时按 `search_tokens && $tokens` + 重叠词数排序提取 Top-3 命中游戏 `game_code`，与 `global` 组成目标 `group_ids`（上限 4 图），避免遍历全部游戏图线性放大延迟。
     - 取出 Top `limit*2` 原始章节作为 PG 候选（携带 `document_id`、`episode_uuid`、`source_key`、`patch_version`、`content`）。
   - **步骤 2（单次调用 Sidecar `/v1/search`，FalkorDB + 统一 `qwen3-rerank`）**：
     - 将 `query`、`group_ids`、`include_historical` 及步骤 1 拿到的 PG 章节候选（含 `episode_uuid`）一次传入 Sidecar `/v1/search`（避免两次跨容器网络 RTT）。
     - Sidecar 在目标物理图执行 `scope=["edges", "nodes"]`、`search_methods=["cosine_similarity", "bm25"]`（1024d 向量为主、英文词受益于 BM25）+ Top 节点 1-hop 邻域边补充。
     - **双通道统一时态过滤（防止 PG 过期章节泄露）**：默认 `include_historical=false`，Sidecar 同时对 FalkorDB 边与传入的 PG 章节执行按查询维度的时态过滤——① 仅保留 `edge.invalid_at is None` 的现行有效边；② 收集本次查询命中的失效边（`edge.invalid_at is not None`）所关联的来源 `episode_uuid`（当同实体/主题存在更替它的现行有效边时），在本次检索中剔除对应过期 PG 章节候选（不硬删整章，避免误伤同章其他未改动条目）。仅当问句包含历史/改动关键词（`以前｜改版前｜改版之前｜旧版｜旧版本｜改动前｜削弱前｜加强前｜历史版本｜之前版本｜previous patch｜before nerf｜before buff｜before rework｜old version｜patch history｜used to`）或显式传 `includeHistorical=true` 时放开失效边与对应 PG 章节，并统一标记 `temporal_status="historical"` 与 `valid_at`/`invalid_at`。
     - Sidecar 将图谱候选（`relationship`/`entity`，携带来源 `episode_uuid`）与外部 PG 章节候选（`chunk`）合并后统一调用 `AliyunCrossEncoderClient (qwen3-rerank)` 精排并返回排序结果。
   - **步骤 3（Go 侧回填受管 `SourceKey` 防截断）**：
     - Go 根据 Sidecar 返回的 `episode_uuid` 批量查 PG `knowledge_document_episodes JOIN knowledge_documents`，为每条 `relationship`/`entity` 证据回填受管 `xlh-g-<slug>-<64hex>.txt` 格式的 `SourceKey` 及 `patch_version`，确保 `knowledge/usecase/service.go` 的 `filterEvidenceByGameCode` 将其识别为 `matched`（绝不被归入 `neutral` 挤掉）并保证 `Citation` 引用真实文档来源。
2. **降级策略（显式可观测、无静默假装）**：
   - `qwen3-rerank` 超时（`<= 2.5s`）或 5xx → Sidecar **fail-open** 退化为确定性 RRF 融合排序，响应体标记 `rerank_degraded=true`，Go 记录 `graphiti.rerank.fallback` 结构化日志与指标；
   - Graphiti Sidecar / FalkorDB 检索超时或 5xx → Go 在线检索立即返回步骤 1 已拿到的 PG 章节精确词候选，标记 `Provider="graphiti_degraded_pg"` 并记错计数，**但 `Health()` / `/readyz` 严格 fail-closed 报错**，绝不掩盖图引擎故障；
   - PG 查询失败 → 直接返回错误（PG 为系统真值库）。

### AC4：双实现切换开关、条件校验与统一工厂
- 新增配置项 `XLH_KNOWLEDGE_PROVIDER`（允许值：`lightrag`｜`graphiti`，默认 `lightrag`；非法值启动即 fail-fast 报错）以及 `XLH_GRAPHITI_BASE_URL`、`XLH_GRAPHITI_API_KEY`、`XLH_GRAPHITI_TIMEOUT`（默认 `20s`）、`XLH_GRAPHITI_QUERY_TIMEOUT`（默认 `6s`，ECS `15s`）、`XLH_GRAPHITI_ALLOW_INSECURE`。
- `internal/config/config.go` 按活跃 provider 执行条件校验：`lightrag` 模式沿用既有 `XLH_LIGHTRAG_*` 强校验；`graphiti` 模式强校验 `XLH_GRAPHITI_BASE_URL` 与 `XLH_GRAPHITI_API_KEY`（`>= 32` 字符）而不强制要求 `XLH_LIGHTRAG_API_KEY`。
- 抽出共享工厂 `internal/knowledge/providerfactory` 供 `cmd/xiaolanhe`、`cmd/eval-live`、`cmd/ingest-knowledge-wiki`、`cmd/ingest-steam` 统一使用；并将活跃 provider 的 `QueryTimeout` 统一注入 `ParallelRetrievalConfig.LightRAGTimeout`。
- `cmd/ingest-knowledge-wiki` 在 `graphiti` 模式下通过 `internal/storage.Open` 打开 PG、执行 `Migrate`，提交文档后等待完成并在退出时调用 `Shutdown(ctx)` 优雅 drain worker。
- `internal/knowledge/repository/lightrag/*`、`deploy/lightrag/*`、`cmd/import-knowledge`、`cmd/normalize-knowledge-graph` 及 PG `lightrag` 库在本阶段**一字不删**，清理留待 `T9 (FOLLOW_UP)` 独立 PR。

### AC5：PG 单文件前向迁移、文档/Worker 生命周期与契约兼容
1. **PG 单文件前向迁移（`migrations/postgres/007_knowledge_graphiti_store.sql`）**：
   - 严格遵循 `migrations/postgres/` `001`–`006` 的 3 位单文件前向幂等规范（**绝不在 `migrations/postgres/` 放置 `.down.sql`**，避免 `//go:embed *.sql` 字典序乱排并自动执行 `DROP TABLE`）。
   - `knowledge_documents`：`id TEXT PRIMARY KEY`（`doc-<sha256[:32]>`）、`source_key TEXT UNIQUE NOT NULL`、`game_code VARCHAR(64) NOT NULL DEFAULT ''`、`group_id VARCHAR(64) NOT NULL`、`source_type VARCHAR(32) NOT NULL`、`title VARCHAR(512) NOT NULL`、`source_url TEXT NOT NULL DEFAULT ''`（沿用现有 `NormalizeDraft` 透传或为空，不改 `sourceKey` 哈希规则）、`region_code VARCHAR(32) NOT NULL DEFAULT ''`、`patch_version VARCHAR(64) NOT NULL DEFAULT ''`、`content_sha256 CHAR(64) NOT NULL`、`content_text TEXT NOT NULL`、`content_length INT NOT NULL`、`chunks_count INT NOT NULL DEFAULT 0`、`status VARCHAR(24) NOT NULL`（统一大写：`PENDING｜PROCESSING｜PROCESSED｜FAILED`）、`track_id VARCHAR(64) NOT NULL`、`failure_code VARCHAR(64) NOT NULL DEFAULT ''`、`created_at`、`updated_at`。
   - `knowledge_document_episodes`：`id BIGSERIAL PRIMARY KEY`、`document_id TEXT NOT NULL REFERENCES knowledge_documents(id) ON DELETE CASCADE`、`seq_index INT NOT NULL`、`heading_path VARCHAR(512) NOT NULL DEFAULT ''`、`content TEXT NOT NULL`、`search_tokens TEXT[] NOT NULL DEFAULT '{}'`、`episode_uuid VARCHAR(64) NOT NULL DEFAULT ''`、`status VARCHAR(24) NOT NULL`（统一大写：`PENDING｜PROCESSED｜FAILED`）、`error_message TEXT NOT NULL DEFAULT ''`、`created_at`、`updated_at`；索引：`UNIQUE(document_id, seq_index)`、`GIN(search_tokens)`、`(document_id, status)`、`INDEX(episode_uuid) WHERE episode_uuid <> ''`。
   - **状态大小写契约**：PG 落库、`Document.Status`、`Track.StatusCounts` 键与 `List` 状态筛选统一使用大写 `PENDING｜PROCESSING｜PROCESSED｜FAILED`，与 `usecase.Service.List`、管理后台前端 `KnowledgeAdmin.tsx` 及导入工具 100% 兼容。
2. **幂等去重、在途重提、并发删除防护与崩溃恢复**：
   - 启动期调用 `RecoverStaleProcessing(ctx)`：将进程异常退出遗留的 `status='PROCESSING'` 文档与章节重置为 `FAILED`（`failure_code='interrupted_on_restart'`），允许管理员或导入工具按相同 `sourceKey` 直接续传。
   - `Create(sourceKey, envelope)`：命中 `PROCESSED` 或在途 `PENDING`/`PROCESSING` 时均返回既有 `TrackID` 与 `Replayed=true`（不重复入队、不触发 `source_key UNIQUE` 报错）；命中 `FAILED` 时跳过已 `PROCESSED` 章节仅续传未完成章节；新文档事务落库主表与章节后入单并发异步 worker 队列；进程退出时 `Shutdown(ctx)` 优雅 drain。
   - `Delete(documentID)`：若文档处于 `PENDING` 或 `PROCESSING` 状态，严格返回 `entity.ErrConflict`（映射既有 HTTP `409`），防止与后台 worker 竞态产生永久 FalkorDB 孤儿 episode；仅对 `PROCESSED` 或 `FAILED` 状态文档读取非空 `episode_uuid` 逐条调 Sidecar `DELETE /v1/episodes/{episode_uuid}?group_id=...`（404 视为已清理幂等，5xx 立即中止并保留 PG 记录以供重试），全部清理后删除 `knowledge_documents` 主记录（`ON DELETE CASCADE` 清理子表）。
3. **HTTP 契约、可选 `ScopedGraphProvider` 与 Assistant 历史标记兼容**：
   - 保留 `internal/knowledge/entry/http.go` 全部 8 个路由与既有 400/401/403/404/409/429/502/503/504 错误码语义。
   - **不修改 `usecase.GraphProvider` 原签名**（保证 `repository/lightrag` 零改动），在 `usecase` 新增可选扩展接口 `ScopedGraphProvider`（支持 `gameCode` 与 `includeHistorical`）；`GET /api/knowledge/graph/labels` 与 `GET /api/knowledge/graph` 增加可选参数 `gameCode`、`includeHistorical`（仅接受空/`true`/`false`，非法布尔值返回 `400`，默认 `false`）：传 `gameCode` 时查对应物理图（`resolveNormalizedGraphLabel` 回退亦复用单图 `ScopedGraphProvider` 标签），省略时汇总非空游戏图（排除 `default_db`）并按 `limit`/`maxNodes` 截断，保持现有 Admin 图谱页向后兼容。
   - `internal/assistant/repository/lightrag/search.go` 保持 `legacy.Evidence.Source = "lightrag"`（保证离线 70 题与观测指标白名单兼容），同时在 `annotateEvidenceContent` 中新增读取 `Attributes["temporal_status"] == "historical"` 并渲染 `[historical valid:... invalid:...]` 标记，使 `S3` 端到端闭环。

### AC6：2G ECS 部署、自动发布兼容与持久化/RSS 监控
1. **Sidecar 工程（`deploy/graphiti/`）**：
   - `Dockerfile.ecs`：基于 `python:3.12-slim`，锁定 `graphiti-core==1.0.1`、`falkordb==1.8.2`、`fastapi`、`uvicorn`、`httpx`，`WORKERS=1`。
   - 鉴权：除内网 `/health` 外所有 `/v1/*` 端点强校验 `Authorization: Bearer <XLH_GRAPHITI_API_KEY>`（缺/错返回 401）；Sidecar 启动期若 `XLH_GRAPHITI_API_KEY` 为空或 `< 32` 字符直接 fail-fast 退出。
   - 端点：`GET /health`（校验 FalkorDB `PING` 并报告 `used_memory_rss`、图列表与版本）、`POST /v1/episodes/ingest`、`DELETE /v1/episodes/{episode_uuid}`、`POST /v1/search`、`GET /v1/graph/labels`、`GET /v1/graph/snapshot`。
   - LLM/Embedder 硬化：`enable_thinking=False`、`structured_output_mode="json_schema"`，对 `pydantic.ValidationError` / JSON 解码异常执行最多 2 次退避重试（超上限显式抛错不静默返回空）；`DashScopeEmbedder` 显式传 `dimensions=1024` 且批量上限 `10`。
   - 离线测试隔离：`deploy/graphiti/tests/test_*.py` 使用 Python 标准库 `unittest` + 轻量 stub 隔离第三方依赖，确保在无 `fastapi`/`graphiti-core` 的本地及 GitHub Actions Runner 上稳定执行且零跳过，并接入 `Makefile` `pr-check`。
2. **FalkorDB 与 Compose 自动发布兼容（`deploy/docker-compose.ecs-2g.yml`）**：
   - 移除 `xiaolanhe` 对 `lightrag` 的强 `depends_on`（`xiaolanhe` 启动期已有 `knowledgeService.Ready` 探活，且 `.github/workflows/deploy-ecs.yml` 使用 `--no-deps`）。
   - `falkordb` 与 `graphiti` 挂 `profiles: ["graphiti"]`，`lightrag` 保留默认可用（或在 `T7` 人工冷切时 `docker compose stop lightrag` 后 `docker compose --profile graphiti up -d falkordb graphiti`），确保 PR 合入 `master` 时 `.github/workflows/deploy-ecs.yml` 执行默认 `docker compose --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml config --quiet` **在 `ecs-2g.env` 尚未添加 `XLH_GRAPHITI_API_KEY` 前 100% 通过**。
   - `xiaolanhe` 容器通过 `${XLH_KNOWLEDGE_PROVIDER:-lightrag}`、`${XLH_GRAPHITI_BASE_URL:-http://graphiti:9622}`、`${XLH_GRAPHITI_API_KEY:-}` 传参（无 `:?required` 阻断默认校验）。
   - `falkordb` 锁定 `falkordb/falkordb-server` 固定版本 tag（非 `:latest`），**不覆写 `command:`**（保留镜像内置 `--loadmodule`），改用 `REDIS_ARGS="--dir /var/lib/falkordb/data --appendonly yes --appendfsync everysec --save 900 1 --save 300 10"` 挂载持久化卷 `xlh-falkordb-data:/var/lib/falkordb/data`，初始内存上限 `200m`；`graphiti` 初始内存上限 `256m`，仅绑定 `127.0.0.1` 或内网不暴露公网。
   - 同步更新 `deploy/release_workflow_test.go` 的 `TestECSComposeLoopbackBindingAndBudget`，显式校验 7 个服务的内存限额、环回绑定、profile 隔离与无 `XLH_GRAPHITI_API_KEY` 时的配置合法性。
   - RSS 监控与灾备：健康检查采 `INFO memory` 的 `used_memory_rss`（非 `used_memory`），在 `T7` 实测期间重点观测 AOF/RDB `fork()` CoW 峰值；PG 保留完整文档与章节原文，任意时刻可离线一键重建 FalkorDB。

---

## 风险、Agent 预算、安全与回退策略

- **Agent 只读与预算护栏（AC7）**：`UnifiedAssistant` 继续保持严格只读，检索超时由活跃 provider 的 `QueryTimeout`（默认 `6s`，ECS `15s`）注入 `ParallelRetrievalConfig.LightRAGTimeout`，取消信号从 HTTP/SSE 透传至 Go Graphiti Client 与 PG Query；`TriageNode`/`AnswerNode`/`CorrectiveReplanNode` 节点分类与工具集合不变，L3 个人对话记忆不变。
- **并发与竞态安全**：Go 双通道检索、异步入库 worker、优雅关闭 `Shutdown(ctx)` 与取消路径全部经 `go test -race` 覆盖；Sidecar `max_coroutines <= 4`、Go 文档入库 worker 并发 `1`（按 `group_id` 串行写补丁）。
- **隐私与日志脱敏**：Sidecar 与 Go 适配器不打印 API Key、完整文档正文或用户问题原文，仅记录脱敏 `document_id`、`group_id`、`episode_count`、`latency_ms`、`outcome`、`error_class`。
- **2G ECS 错峰冷切与无损回退（AC4 / AC8）**：
  1. 切换前无条件核验 `lightrag` PG 库 28 篇记录与 `xlh-lightrag-data` 卷完好不删；
  2. 停 `deploy-lightrag-1` 容器 → 启用 `--profile graphiti` 拉起 `deploy-falkordb-1`（200m）+ `deploy-graphiti-1`（256m）；
  3. 执行 PG 迁移 `007_knowledge_graphiti_store.sql` 校验，以 `XLH_KNOWLEDGE_PROVIDER=graphiti` 跑 `cmd/ingest-knowledge-wiki` 导入 28 篇攻略并实时记录 `used_memory_rss` 与容器状态；
  4. 跑离线 70 题、完整 44 题 `cmd/eval-live` 与 1 条真实双时态补丁验证，对照 [lightrag-eval-baseline.md](../../docs/reference/lightrag-eval-baseline.md) 全部红线；
  5. 全部达标后更新 `ecs-2g.env` 为 `XLH_KNOWLEDGE_PROVIDER=graphiti` 并重启 `xiaolanhe` 验收 `/healthz` & `/readyz`；若任一红线未达标，立即将 `XLH_KNOWLEDGE_PROVIDER` 改回 `lightrag`、停 Graphiti/FalkorDB、重启 `deploy-lightrag-1`，2 分钟内无损回退。
