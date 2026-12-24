# 评审记录

## 原始范围判断

|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|bff379cd3f93f07cd6ff66e463f700ce5942a889629f78b75d402efd7f9520bb|Blind Scope Reader (`9cea0deb-dc11-492b-bb65-259408049737`)|最小必要范围涵盖 4 项解耦改动：① 知识库 `sourceKey` 向后兼容支持 `xlh-g-<gameCode>-<64hex>.txt` 供 `filterEvidenceByGameCode` 精准隔离跨游戏实体/关系、`NormalizeDraft` 去除正文 `Source-URL:` 消除 URL 实体污染、`List` 透传可读 `title`/`gameCode` 并新增只读管理员预览接口 `POST /api/admin/knowledge/fetch-url`（MediaWiki 优先 + `ChainFetcher` 兜底 + SSRF fail-closed）与 `KnowledgeAdmin.tsx` 预览填充交互；② 新增 `deploy/lightrag/entity_types_game.yaml`（含 1.5.7 必填三键）并在 `docker-compose.ecs-2g.yml` 启用 `ENTITY_TYPE_PROMPT_FILE` 与 `CHUNK_SIZE=800`/`CHUNK_OVERLAP_SIZE=80`（精确维持 5 容器及原 `mem_limit`）；③ 提供可复现的 8 款核心游戏语料抓取/清洗/中文化与官方 API 串行限速重建 CLI；④ 不碰 `internal/assistant/` 站内引用禁令，仅在 `admineval` 修正 `T3_PLANNING && catalog>0` 豁免空外网引用误判、零 Schema 迁移增补 RAGAS `entityRecall`/跨游戏污染率/图谱信号指标并扩充 12 题 `kb_recall`（单跳+多跳+抗串台），重建前后同题量化对比并完整保留 `baseline-v1`/`baseline-v2` 历史记录。|

## 分阶段意见

|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
|J1|scope|06e12282c9cf1b0b6c442909dc5aacdaf51b6e5d33e7efb57f47f30a92b5e421|Blind Scope Reader (`9cea0deb-dc11-492b-bb65-259408049737`)|RESOLVED|Round 1 范围通过，后续因采纳 `Product`/`Technical`/`Test` 评审修订（`KnowledgeGraphPage` 11 键对齐、`--prune-legacy` 防误删与 `busy` 重试、`requireStrictOrigin`、`KBSearchItem.Attributes`、`cmd/ingest-steam` 默认 `--with-knowledge=false`、`AdminEvalPage` 上限 50 与 `S7`/`S8` 拆分）更新规格，待 `J5` 复核。|
|J2|product|c3bba6a715ec4f07b3b99781314918fe6b7402e6437f165d9ca2bf48aa0302c8|Product Spec Reviewer (`a09e9a99-f899-4ffd-871a-79591a4f620d`)|RESOLVED|Round 1 指出 3 项阻断（`--prune-legacy` 顺序/保护与防误删无 `gameCode` 通用指南、`KnowledgeGraphPage` 11 实体键图例割裂、`kb-graph-v1` 遗漏前置 `--sync-golden` 与 `kb-01/04` 硬件配置问词矛盾）及 3 项建议（`fetchingUrl`/覆盖确认/`suggestedGameCode`、`ingest-steam` 防回灌与术语表、`AdminEvalPage` 上限 50）；已在 Round 2 全部闭环，待 `J6` 复核。|
|J3|technical|c3bba6a715ec4f07b3b99781314918fe6b7402e6437f165d9ca2bf48aa0302c8|Technical Spec Reviewer (`e690fdfa-ccbd-41e9-9411-692576ce6076`)|RESOLVED|Round 1 指出 4 项阻断（`fetch-url` 严格同源 `requireStrictOrigin` 与 `NewSafeHTTPClient` SSRF、`entity_types_game.yaml` 1.5.7 占位符/JSON 契约校验、`--prune-legacy` 异步 `busy(ErrConflict)` 重试与先清后导、`KBSearchItem.Attributes` 透传实体名/关系端点）；已在 Round 2 全部闭环，待 `J7` 复核。|
|J4|test|c3bba6a715ec4f07b3b99781314918fe6b7402e6437f165d9ca2bf48aa0302c8|Test Spec Reviewer (`41f1f77f-272a-42ce-9162-7fa546eb2bfd`)|RESOLVED|Round 1 指出 4 项阻断（`V3` 本机无 `PyYAML` 改用 Go `gopkg.in/yaml.v3` + 负例单测、`fetch-url` Origin 契约与 `make web-build` 补齐、`V7` 前置 `--sync-golden`、`S7` 拆分覆盖 `V6` 与 `V7`）及 `<SEP>` 多文档 `file_path`/空边界建议；已在 Round 2 全部闭环，待 `J8` 复核。|
|J5|scope|3a547f4a31af2a850a68ca86d5612a6d94f87b29ed2b30c0144b98dc54f6cc00|Blind Scope Reader (`9cea0deb-dc11-492b-bb65-259408049737`)|PASS|Round 2 增量均为围绕 `B1` 最小范围的必要性安全/正确性/历史保真收口（复用 11 标准实体键零改图谱页、`<SEP>` 与 `Attributes` 透传修复图谱归属与 `entityRecall`、严格同源与安全客户端加固 `fetch-url`、`--prune-legacy` 特征精准清理与 `ingest-steam` 默认防回灌、`AdminEvalPage` 1 行上限调整至 `50` 保全 4 组历史、`S7`/`S8` 门禁与上线拆分），严格遵守 `U1`–`U3` 及全部架构/部署红线，无越界扩张与漏项。|
|J6|product|653598ce7352ff445cb61c96de7077976e7b1d0e9596479f01ad347937ba5ca8|Product Spec Reviewer (`a09e9a99-f899-4ffd-871a-79591a4f620d`)|PASS|Round 1 全部 3 项阻断（`--prune-legacy` 精准特征与 `busy` 重试、复用 `KnowledgeGraphPage` 11 键、`--sync-golden` 前置与 `kb-01/04` 去配置词）与 3 项建议（独立 `fetchingUrl`/覆盖确认/`suggestedGameCode`、`ingest-steam` 防回灌与术语表、`AdminEvalPage` 上限 `50`）全部闭环，严格守住 `U1` 站内不引用红线。|
|J7|technical|653598ce7352ff445cb61c96de7077976e7b1d0e9596479f01ad347937ba5ca8|Technical Spec Reviewer (`e690fdfa-ccbd-41e9-9411-692576ce6076`)|PASS|Round 1 全部 4 项技术阻断（`fetch-url` `RequireRole` -> `requireStrictOrigin` 与 `NewSafeHTTPClient` SSRF、`entity_types_game.yaml` 1.5.7 三键+占位符+JSON 契约校验、`--prune-legacy` `busy` 退避重试与先清后导、`KBSearchItem.Attributes` 透传）及 5 项非阻塞建议全部闭环，架构与契约无隐患。|
|J8|test|653598ce7352ff445cb61c96de7077976e7b1d0e9596479f01ad347937ba5ca8|Test Spec Reviewer (`41f1f77f-272a-42ce-9162-7fa546eb2bfd`)|PASS|Round 1 全部 4 项测试阻断（`V3` 改 Go `gopkg.in/yaml.v3` + 负例单测、`fetch-url` 严格同源与 `make web-build`、`V7` 前置 `--sync-golden` 零读 `.env`、`S7`/`S8` 拆分）及 5 项建议全部落盘，`I1`–`I5` → `AC1`–`AC7` → `S1`–`S8` → `V1`–`V7` / `T1`–`T7` 全量双向闭合。|

- Approval: 653598ce7352ff445cb61c96de7077976e7b1d0e9596479f01ad347937ba5ca8 user 2026-12-24 ok
