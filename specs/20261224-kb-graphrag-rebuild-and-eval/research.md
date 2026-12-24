# 现象与证据

|U|原话|出处|
|---|---|---|
|U1|我早就说了呀，检索到的站内的所有依据都不用弄|用户提醒站内依据（catalog/forum/lightrag）严禁纳入内联引用 2026-12-24|
|U2|针对我们的知识库/图谱，是不是可以重新找些数据构建一下？？你来做吧，先找些数据源，模拟现在新增文档/网页的流程，看看最终效果怎么样，有没有哪里可以优化的，这里可以查一下有的评测集/评测标准之类的啊开源的/公开的应该有，看看效果|用户发起知识库/图谱重建调研与评测请求 2026-12-24|
|U3|A|用户确认全套落地（方案 1）：入库/URL 抓取预览/游戏隔离/LightRAG 1.5.7 本体配置 + 8 款核心游戏重建 + RAGAS/GraphRAG 专项评测与重建前后对比 2026-12-24|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|file|evidence/ecs-and-sources-audit.md|现网 ECS `lightrag` 仅 36 份 Steam 商店配置与周边公告（566 实体 / 664 关系），硬件配置/周边/URL 成为图谱超级枢纽且中英实体割裂；LightRAG 1.5.7 废弃 `ENTITY_TYPES`，需通过 `ENTITY_TYPE_PROMPT_FILE` 三键 YAML 定制游戏本体；15 个公开源实测 `bg3.wiki`/`*.wiki.gg`/`*.fandom.com/api.php` 的 MediaWiki `action=parse` 稳定 HTTP 200，而 Fandom HTML 403、`wiki.gg` HTML 含 30.6% 噪声、BWIKI 567、HuijiWiki 403|重建需清理旧硬件/周边噪声并统一中英规范主名；使用 `ENTITY_TYPE_PROMPT_FILE` + `CHUNK_SIZE=800`/`CHUNK_OVERLAP_SIZE=80`；URL 预览与离线抓取均采用 MediaWiki 优先 + 通用 `ChainFetcher` 兜底 + SSRF fail-closed|
|R2|git|deploy/docker-compose.ecs-2g.yml#L73-L125|现网 `lightrag` 容器固定 `mem_limit: 512m`、`MAX_PARALLEL_INSERT: "1"`，未配置领域实体引导与切片大小；`deploy/observability_config_test.go#L65-L118` 强校验精确 5 服务与原 `mem_limit`|新增 `deploy/lightrag/entity_types_game.yaml` 挂载并配置 `ENTITY_TYPE_PROMPT_FILE`/`CHUNK_SIZE`/`CHUNK_OVERLAP_SIZE`，严禁增删容器、改动 `mem_limit` 或使用废弃 `ENTITY_TYPES`|
|R3|git|internal/knowledge/entity/knowledge.go#L135-L195|当前 `managedSourcePattern` 仅允许 `xlh-<64hex>.txt` 与 `xlh-legacy-<id>.txt`，且 `NormalizeDraft` 将 `Source-URL:` 写入送入 LightRAG 的信封正文，导致 URL 被抽成实体、且 `file_path` 不含 `GameCode`|向后兼容扩展 `managedSourcePattern` 支持 `xlh-g-<gameCode>-<64hex>.txt` 与 `ExtractSourceGameCode`，从信封正文移除 `Source-URL:`（仍保留 URL 校验与去重哈希）|
|R4|git|internal/knowledge/usecase/service.go#L72-L120|`filterEvidenceByGameCode` 当前仅能通过同批返回 chunk 的信封头推断 `SourceKey` 归属，`global` 模式下无伴随 chunk 的跨游戏 `entity`/`relationship` 仍会漏出（`baseline-v2` `golden-kb-04` 实证）|`filterEvidenceByGameCode` 优先按 `ExtractSourceGameCode(ev.SourceKey)` 过滤，再回退信封头二阶段逻辑，实现 `chunk`/`entity`/`relationship` 零跨游戏泄露|
|R5|git|internal/knowledge/repository/lightrag/client.go#L1550-L1620|`rawDocument` 未解析 LightRAG 上游 `content_summary`，`entity.Document` 与后台列表仅展示 SHA256 `sourceKey`|向 `rawDocument` 增补可选 `content_summary` 并在 `managedDocuments` 解析可选 `Title`/`GameCode`，完全向后兼容既有契约与单测|
|R6|git|frontend/xiaolanhe-web/src/components/KnowledgeAdmin.tsx#L1-L321|后台知识管理页仅支持手工填表，缺少「从网页/Wiki URL 抓取预览填充」交互，列表仅显示不透明 `sourceKey` 哈希|新增只读无副作用 `POST /api/admin/knowledge/fetch-url`（管理员鉴权 + `RequireOrigin` + SSRF fail-closed），前端仅填充草稿不自动提交，并在列表展示可读标题与 `gameCode` 标签|
|R7|git|internal/admineval/usecase/service.go#L696-L795|`golden-e2e-10` 在 `baseline-v2` 中 Judge 满分 `5/5/5`（命中 `catalog:6` 守住预算），却因 `web:6` 存在而回答仅依赖站内目录未输出 `[1]` 被 `citationValid` 误判 `FAIL`；现有 `kb_recall` 仅产出 `hitCount`/`keywordCoverage`，缺 RAGAS `Context Entity Recall` 与跨游戏污染率量化|严守 `U1` 不修改 `internal/assistant/` 站内引用禁令，仅在 `admineval` 对 `T3_PLANNING && catalog>0` 免除空外网引用误判；零 DB Schema 迁移扩展 `kb_recall` 指标与 12 题单跳/多跳/抗串台评测集，完整保留 `baseline-v1`/`baseline-v2` 全部历史|

## 架构与边界核对

1. Clean Architecture：`internal/knowledge/usecase` 仅声明窄端口 `URLFetcher`，具体抓取实现放在 `internal/knowledge/repository/webfetch`，满足 `.hooks/check-architecture.sh`。
2. 零 PostgreSQL 应用表 Schema 迁移、精确保持 `deploy/docker-compose.ecs-2g.yml` 5 容器及既有 `mem_limit`、严守站内依据不引用红线（`internal/assistant/` 零改动）、永久保留 `baseline-v1`（`runId=1..7`）与 `baseline-v2`（`runId=8..14`）。
