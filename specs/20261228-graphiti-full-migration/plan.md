# 设计与边界

## 架构目标与选型结论

本方案将小蓝盒知识库与图谱架构彻底收敛为 **PostgreSQL 17（`xiaolanhe` 单库，`pgvector` + `pg_trgm`）+ Graphiti 1.0 FastAPI 侧车 + FalkorDB v4.24.1** 单一路径，补齐侧车 CI/CD 自动部署与自动回滚、可观测指标闭环与前端分游戏/历史关系图谱体验，同时彻底移除 LightRAG 1.5.7、Milvus、Rebuild Fence、Apache AGE 及旧迁移/合并 CLI；阶段 3 跨模块内部符号（`internal/assistant/repository/lightrag/`、`Source="lightrag"`、`adminobs`/Prometheus/Trace 名称、`wiki.LightRAGAdminAPI`、`cmd/ingest-steam` 既有等待标志）严格保持不变。

### 依赖流与模块所有权（Clean Architecture）

```text
HTTP / React SPA (AdminTools -> KnowledgeGraphPage / KnowledgeAdmin / AdminObservabilityPage / AdminEvalPage)
  -> Entry (internal/knowledge/entry/http.go)
  -> Presenter (internal/knowledge/presenter/)          [可选 validAt/invalidAt omitempty]
  -> UseCase (internal/knowledge/usecase/service.go)    [Provider / ScopedGraphProvider / TruthStore]
  -> Entity (internal/knowledge/entity/knowledge.go)    [GraphEdge 增可选 ValidAt/InvalidAt]
  -> Repository (internal/knowledge/repository/graphiti/ + repository/postgres/)
       -> PostgreSQL 17 (`xiaolanhe` DB, TruthStore: knowledge_documents & episodes)
       -> Graphiti 1.0 FastAPI Sidecar (:9622) -> FalkorDB v4.24.1 (per-game graphs)
       -> internal/platform/metrics (复用既有低基数知识引擎指标接口，无跨层泄漏)
```

- **组成根**：`cmd/xiaolanhe`、`cmd/eval-live`、`cmd/ingest-knowledge-wiki`、`cmd/ingest-steam` 统一经由 `internal/knowledge/providerfactory.Build` 装配 `graphiti.Client` 与 `stores.KnowledgeTruth`。
- **Clean Architecture 守卫**：`.hooks/check-architecture.sh` 移除已失效的 `cmd/import-knowledge/*` 豁免项，继续禁止领域/用例/展示层引入驱动或框架，并新增禁止 `internal/knowledge/repository/lightrag` / `internal/knowledge/importer` 回流规则。

---

## 按 AC 展开的设计与替代方案

### AC1：Graphiti 唯一默认引擎、配置 fail-closed 与侧车配置收敛
- **`internal/config/config.go`**：
  - 删除 `LightRAGConfig` 结构体与全部 `XLH_LIGHTRAG_*` 解析逻辑。
  - `AdvancedAIConfig.KnowledgeProvider` 默认 `"graphiti"`；`ActiveKnowledgeProvider()` 空值返回 `"graphiti"`；`ActiveKnowledgeQueryTimeout()` 与 `ActiveKnowledgeTimeout()` 直接返回 `c.Graphiti.QueryTimeout` 与 `c.Graphiti.Timeout`。
  - `loadAdvancedAI()` 仅接受 `""` 或 `"graphiti"`；显式传入 `"lightrag"` 返回明确迁移错误 `"XLH_KNOWLEDGE_PROVIDER=lightrag is no longer supported; migrate to graphiti"`，其他值返回 `"XLH_KNOWLEDGE_PROVIDER must be graphiti"`。
  - **Prod HTTPS fail-closed 修复（解决 `R2` `L660` 陷阱）**：`XLH_GRAPHITI_BASE_URL` 默认值改为 `"https://127.0.0.1:9622"`（在 Docker Compose 中通过 `XLH_GRAPHITI_BASE_URL=http://graphiti:9622` 与 `XLH_GRAPHITI_ALLOW_INSECURE=true` 显式配置），确保 `XLH_ENV=prod` 缺省不静默走明文 HTTP。
  - **超时预算校验迁移（`L756`）**：校验 `cfg.Graphiti.Timeout > cfg.OverallTimeout || cfg.Graphiti.QueryTimeout > cfg.OverallTimeout`（异步批处理 `IngestTimeout` 独立于单轮对话 `OverallTimeout` 之外）。
- **`internal/knowledge/providerfactory/factory.go`**：
  - 移除 `knowledgelightrag` 导入与 `"lightrag"` 分支；空值与 `"graphiti"` 构造 `knowledgegraphiti.NewClient`（`truthStore` 为 nil 时 fail-fast）；`"lightrag"` 与未知值返回明确迁移错误。
- **`cmd/ingest-knowledge-wiki/main.go` & `cmd/ingest-steam/main.go`**：
  - 默认 `XLH_KNOWLEDGE_PROVIDER=graphiti`，删除 `knowledgelightrag` 导入与 `buildLightRAGClient()` 分支；显式传 `"lightrag"` 或未知值时 fail-fast 报错；两 CLI 统一尊重 `XLH_GRAPHITI_INGEST_TIMEOUT` 与 `XLH_GRAPHITI_ALLOW_INSECURE`（CLI 默认 `true`）。
  - 按 `I9` 严格保留 `internal/knowledge/wiki/builder.go#L52` 的 `LightRAGAdminAPI` 接口名与 `cmd/ingest-steam` 的 `--wait-lightrag`/`--lightrag-wait-timeout` 标志名。
- **`deploy/graphiti/config.py`**：
  - 删除全部 `XLH_LIGHTRAG_LLM_*` / `XLH_LIGHTRAG_EMBEDDING_MODEL` 回退。
  - 补齐 `llm_base_url` 与 `llm_api_key` 非空校验（缺失时启动即抛 `ValueError` fail-fast）；同步更新 `deploy/graphiti/tests/test_graphiti_sidecar.py`。
- **替代方案比较**：若保留 `XLH_LIGHTRAG_*` 隐式回退，迁移后极易掩盖环境变量漏配并留下死配置；fail-closed 配合 `ROLLOUT` 两阶段 env 迁移更安全可靠。

### AC2：Graphiti 侧车 CI/CD 自动化部署与自动回滚链路
- **`scripts/check-deploy-needed.sh`**：
  - 在 `deploy_pattern` 新增 `deploy/graphiti/(Dockerfile\.ecs|requirements\.txt|[^/]+\.py)$`，严格排除 `deploy/graphiti/tests/`、`README.md`、`._*`（避免纯单测或元文件改动误触发构建与生产重启）。
- **`deploy/graphiti/Dockerfile.ecs`**：
  - 在 `COPY config.py auth.py schema.py adapters.py engine.py app.py /app/` **之后**声明 `ARG GRAPHITI_SOURCE_SHA256=dev` 与 `LABEL xlh.graphiti.source_sha256="${GRAPHITI_SOURCE_SHA256}"`，确保 `pip install` 缓存层永不被源码哈希击穿。
- **`deploy/docker-compose.ecs-2g.yml`（`graphiti` 镜像锚点）**：
  - 为 `graphiti` 服务显式固定 `image: xlh-graphiti:local`，便于构建前给健康旧镜像打 `xlh-graphiti:rollback` 标签并在失败时原地还原 `xlh-graphiti:local`。
- **`.github/workflows/deploy-ecs.yml`**：
  - `scp-action` 显式锁定精确 8 个运行时文件与 Compose（不传 `tests/`、不传 `._*`）：
    `source: "deploy/docker-compose.ecs-2g.yml,deploy/graphiti/Dockerfile.ecs,deploy/graphiti/requirements.txt,deploy/graphiti/*.py"`，`strip_components: 1`，落至隔离暂存目录 `/tmp/xlh-compose-sync-${{ github.run_id }}-${{ github.run_attempt }}`。
  - SSH 部署脚本原子化与自动回滚流程（`EXIT` trap 清理 `$COMPOSE_STAGE_DIR`、`deploy/.docker-compose.ecs-2g.yml.next`、`deploy/.graphiti.next`、`deploy/.graphiti.prev`）：
    1. **完整预检（零触碰现网文件）**：校验暂存 Compose 与 `${COMPOSE_STAGE_DIR}/graphiti/` 下全部 8 个运行时文件（`Dockerfile.ecs`、`adapters.py`、`app.py`、`auth.py`、`config.py`、`engine.py`、`requirements.txt`、`schema.py`）齐全；复制至 `deploy/.graphiti.next` 与 `deploy/.docker-compose.ecs-2g.yml.next`；执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/.docker-compose.ecs-2g.yml.next config --quiet`（失败立即退出，现网 Compose 与 `deploy/graphiti/` 原封不动）。
    2. **原子切换**：替换 `deploy/docker-compose.ecs-2g.yml` 与 `deploy/graphiti`（`rm -rf deploy/.graphiti.prev && mv deploy/graphiti deploy/.graphiti.prev && mv deploy/.graphiti.next deploy/graphiti`），清理残留 `/opt/xiaolanhe/deploy/._graphiti` 与 `deploy/graphiti/._*`。
    3. **确定性指纹**：使用固定文件序与 `LC_ALL=C` 计算含文件名的稳定摘要：
       `want_graphiti_sha="$( (cd deploy/graphiti && LC_ALL=C sha256sum Dockerfile.ecs adapters.py app.py auth.py config.py engine.py requirements.txt schema.py) | sha256sum | awk '{print $1}' )"`。
    4. **按需构建与健康前置（先 `graphiti` 后 `xiaolanhe`）**：
       - 通过 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml ps -q graphiti` 获取当前容器 ID（绝不硬编码容器名），读取其运行状态、镜像 ID `old_graphiti_img` 与标签 `xlh.graphiti.source_sha256`；同时检查本机 `xlh-graphiti:local` 镜像标签。
       - **仅当**目标镜像标签 `!= want_graphiti_sha`（或 `xlh-graphiti:local` 不存在）时：若 `old_graphiti_img` 非空先 `docker tag "$old_graphiti_img" xlh-graphiti:rollback`（防止构建覆盖和 prune 清除旧版本），再执行 `docker compose ... build --build-arg "GRAPHITI_SOURCE_SHA256=${want_graphiti_sha}" graphiti`。
       - 随后执行 `docker compose ... up -d --no-build --no-deps graphiti`（若镜像与 Compose 配置均未变且容器已健康运行则为快速幂等 no-op；若容器停用/不健康或 Compose env 更新则拉起恢复）。
       - 使用独立超时预算 `XLH_GRAPHITI_HEALTH_ATTEMPTS:-45`（45s）轮询 `http://127.0.0.1:9622/health` 返回 200 且运行容器镜像标签 `== want_graphiti_sha`。
       - **失败自动回滚**：若 `graphiti` 健康或标签校验失败，先打印 `graphiti` 最近 50 行日志；若存在 `old_graphiti_img`，立即执行 `docker tag "$old_graphiti_img" xlh-graphiti:local && docker compose ... up -d --no-build --no-deps graphiti` 并复验 `127.0.0.1:9622/health`，**绝不**执行 `xiaolanhe` 拉取/重启与镜像清理，直接 `exit 1`。
    5. **主应用滚动**：拉取 `xiaolanhe` `@sha256` -> `up -d --no-build --no-deps xiaolanhe` -> 同时轮询 `http://127.0.0.1:8088/healthz` 与 `http://127.0.0.1:8088/readyz` 返回 200 且运行容器 `.Image == expected` -> 清理过期 `xiaolanhe` 镜像标签与悬空层（`xlh-graphiti:rollback` 因带显式标签自动受保护）。
  - **有状态边界**：`postgres`、`redis`、`falkordb`、`searxng` 永不随常规 CI `--no-deps` 自动重启；`requirements.txt` 依赖大改在低峰维护窗口观察执行（记入 `public-deployment.md`）。

### AC3：前端全量分游戏图谱（含详情深链）、同对双边时态处理、竞态/重试/窄屏与可见文案
- **后端可选边时态透传（`I6`，完全向后兼容）**：
  - `internal/knowledge/entity/knowledge.go`：`GraphEdge` 增加 `ValidAt string`、`InvalidAt string`。
  - `internal/knowledge/repository/graphiti/client.go`：`GraphScoped` 解码侧车已返回的 `valid_at`、`invalid_at` 并写入 `entity.GraphEdge`。
  - `internal/knowledge/presenter/http.go`：`GraphEdgeResponse` 增加 `ValidAt string `json:"validAt,omitempty"`` 与 `InvalidAt string `json:"invalidAt,omitempty"``。
- **前端 API 封装（`frontend/xiaolanhe-web/src/lib/api.ts`）**：
  - `KnowledgeGraphEdge` 增加可选 `validAt?: string; invalidAt?: string`。
  - `fetchKnowledgeGraphLabels(q = '', limit = 60, signal?: AbortSignal, gameCode = '')` 透传 `gameCode`（保持前 3 个参数完全兼容）。
  - `fetchKnowledgeGraph(label = '*', maxDepth = 2, maxNodes = 60, signal?: AbortSignal, options?: { gameCode?: string; includeHistorical?: boolean })` 透传 `gameCode` 与 `includeHistorical=true`（为假时不传参）。
  - 新增 `listAllGames(signal?: AbortSignal): Promise<Game[]>`：循环调用 `GET /api/games?limit=50` 并跟随 `nextCursor`，按 `slug` 去重、检测重复 `nextCursor` 及最大 20 页上限防死循环，彻底解决 `listGames()` 默认 20 款截断。
- **游戏详情深链入口（`frontend/xiaolanhe-web/src/components/AdminTools.tsx`）**：
  - `GameGraph` 保持 `getGame(game)` 校验（非法 slug 如 `zelda/totk` 继续安全降级并提示 `未能定位游戏，已显示全局图谱。`，不发非法 `gameCode` 400）；校验成功后向 `KnowledgeGraphPage` 传入 `initialGameCode={result.slug}` 与 `initialGameName={result.name}`（保持 `activeLabel='*'` 直达该游戏 FalkorDB 分图，避免中英双语实体名不精确匹配空图）。
  - `KnowledgeGraphPageProps` 保留可选 `initialLabel?: string` 向后兼容，新增可选 `initialGameCode?: string`、`initialGameName?: string`。
- **前端图谱页交互、同对双边渲染与失败恢复（`KnowledgeGraphPage.tsx` & `styles.css`）**：
  - **Graphiti 7+1 类实体映射与兜底**：扩展 `TYPE_COLORS` / `TYPE_LABELS`（满足 WCAG AA 与白字对比度）覆盖 `game`（游戏作品）、`character`（角色/Boss）、`skill`（技能/卡牌）、`item`（道具/装备）、`mechanic`（机制/系统）、`quest`（任务/区域）、`patch`（补丁/版本）、`entity`（通用实体），保留旧键兜底；`normalizeType("")` 改为 `'entity'`。
  - **工具栏控件与状态转换**：
    1. 游戏筛选 `<select aria-label="游戏分图">`：默认 `""`（全部游戏），若当前非空 `gameCode` 尚未出现在已加载 `games` 中（深链初始化或目录加载失败）则渲染兜底 `<option value={gameCode}>{initialGameName || gameCode}</option>`；目录拉取失败时 fail-open 并在旁侧提供非阻塞重试提示。
    2. 切换 `gameCode` 时：清空 `searchInput`（`''`）、重置 `activeLabel='*'`、清空 `selectedNodeId`/`selectedEdgeId`/`hiddenTypes`、恢复 `maxNodes >= DEFAULT_GLOBAL_NODES`，并将 `gameCode` 加入 `GraphSearchInput` 的 `useEffect` 依赖数组立即中止旧建议请求。
    3. 「全局视图」按钮：同时重置 `gameCode=''`、`activeLabel='*'` 与 `searchInput=''`，确保从无图谱游戏或单游戏视图一键回到全库全局图谱。
    4. 「包含历史关系」开关（`<input type="checkbox" aria-label="包含历史关系">`）：默认 `false`，切换后携带 `includeHistorical` 重拉快照。
  - **同节点对并行当前边+历史边处理（导出纯函数 `buildGraphologyGraph` 供单测）**：
    - 在 `buildGraphologyGraph` 构图前，对 `edges` 按 `Boolean(edge.invalidAt)` 升序稳定排序，**始终优先保留当前有效边（`!edge.invalidAt`）占据 Sigma 单边槽位**（防止 `multi: false` 的 `hasEdge` 随机丢弃有效边），并在 `EdgeAttrs` 记录 `isHistorical: boolean` 与 `historicalParallelCount: number`。
    - 在 `edgeReducer` 中：对 `attrs.isHistorical === true` 的边，选中或节点聚焦时保持琥珀历史色（`#d97706` / `#f59e0b`），绝不覆写为活跃蓝 `#2563eb` / `#1d4ed8`。
    - 在右侧详情抽屉（节点邻接列表与边详情）中：**绝不丢弃**任何同对并行边；点击节点或边时，展示该对节点间的全部有效边与历史失效边，仅当 `Boolean(edge.invalidAt)` 为真时显示「历史关系（已失效）」徽标及格式化后的 `validAt`/`invalidAt` 时间戳（合法 ISO 格式化为北京时间/日期，非法字符串回退原文）。
  - **空态、竞态安全与错误重试**：
    - 区分 4 种空态文案，**绝不输出字面量 `「*」`**：选中游戏+全局（`游戏「{gameName}」暂无已索引的知识图谱，请切换其他游戏或点击「全局视图」`）、选中游戏+具体实体、全部游戏+全局、全部游戏+具体实体。
    - `loadGraph` 使用单调递增 `loadSeqRef` + `signal?.aborted` 保护 `try`/`catch`/`finally`（被中止或过时请求绝不触发 `setLoading(false)` 或覆盖状态）；加载出错时清空旧画布 `nodes`/`edges`、保留用户选择的 `gameCode`/`includeHistorical`/`searchInput`，并在 `.xlh-kg-overlay-status.error` 内提供「重试」按钮。
  - **窄屏响应式布局（`styles.css`）**：
    - `.xlh-kg-select--game select` 桌面端限宽 `max-width: 170px`、`<= 640px` 设为 `flex: 1 1 140px; min-width: 0; max-width: 100%`，并加 `overflow: hidden; text-overflow: ellipsis; white-space: nowrap`。
    - `.xlh-kg-toggle` 设 `white-space: nowrap`、`:focus-visible` 焦点环、`<= 400px` 保证 `>= 34px` 触控高度。
    - `<= 640px` 增大 `.xlh-kg-fallback` 顶部 `inset-top` 避免折行工具栏遮挡回退列表标题。
  - **可见文案清理（不动 DTO/API 键名）**：
    - `KnowledgeGraphPage.tsx`：`正在加载知识图谱并执行 ForceAtlas2 布局...`。
    - `KnowledgeAdmin.tsx`：`知识库管理`、`文档由 Graphiti 异步构建章节与图谱索引；这里只显示小蓝盒管理的 source。`、禁用/检查/失败文案去 LightRAG。
    - `AdminObservabilityPage.tsx`：`DEP_LABELS.lightrag` 与 KPI 卡片标题改为 `知识库 (Graphiti)`。
    - `AdminEvalPage.tsx`：`<span>` 与 `aria-label` 均改为 `知识检索模式`。
    - 同步更新 `KnowledgeGraphPage.test.tsx`、`AdminWorkspace.test.tsx`、`KnowledgeAdmin.test.tsx`、`AccountSettings.test.tsx`、`AdminObservabilityPage.test.tsx`、`AdminEvalPage.test.tsx`、`api.test.ts`。

### AC4：Graphiti Go 客户端接入 `internal/platform/metrics`
- **`internal/knowledge/usecase/truth_store.go` & `internal/knowledge/repository/postgres/store.go`**：
  - `TruthStore` 新增 `CountDocumentsByStatus(ctx context.Context) (map[string]int, error)`，PostgreSQL 执行 `SELECT UPPER(status), COUNT(*) FROM knowledge_documents GROUP BY UPPER(status)` 返回全表大写状态计数；同步更新 `stubTruthStore`、`fakeTruthStore` 与 `Makefile` `postgres-static`（纳入 `./internal/knowledge/repository/postgres`）。
- **`internal/platform/metrics/registry.go`**：
  - 仅在 `lightragOperations` 白名单追加 `"graph_labels"` 与 `"graph_snapshot"`（低基数固定常量，不改任何指标名或 DTO 字段名）。
- **`internal/knowledge/repository/graphiti/client.go`**：
  - 在 `graphiti.Config` 新增可选 `Metrics *platformmetrics.Registry`（零值默认 `platformmetrics.Default()`），便于外部 `package graphiti_test` 注入独立 Registry 零污染测试且不向 `entity`/`usecase` 泄漏指标类型。
  - **精确错误与降级分类（消除 `%v` 丢失与假 `ok` 盲区）**：
    - `Health`/`Delete`/`GraphLabelsScoped`/`GraphScoped` 内部保留 `%w` 错误链，由统一分类函数根据 `(ctx.Err(), reqCtx.Err(), statusCode, callErr)` 判定结果类别：`ctx` 取消 -> `"cancelled"`；`reqCtx` 超时 -> `"deadline"`；401/403/`entity.ErrContract` -> `"contract"`；404/`entity.ErrNotFound` -> `"not_found"`；400/`entity.ErrInvalidInput` -> `"invalid_input"`；409/`entity.ErrConflict` -> `"conflict"`；429/`entity.ErrCapacity` -> `"capacity"`；其余 5xx/网络/PG 故障统一归 `"unavailable"`（不误归 `"contract"`）。
    - **`Search(ctx, in)` 确定性口径**：当侧车 `/v1/search` 失败并降级返回 PG 结果时，`ObserveLightRAGRequest("query", sidecarOutcome, sidecarDur)` 与 `ObserveLightRAGQuery(normalizedMode, sidecarOutcome, totalDur)` 均明确记录实际侧车错误类（`"deadline"`/`"unavailable"`/`"contract"`/`"cancelled"`，**绝不**伪报 `"ok"`），保证 `/admin/observability` `ErrorRequests` 与 Grafana 面板真实反映侧车搜索异常；侧车正常 200 时两者记录 `"ok"`（空 `in.Mode` 归一化为 `"mix"`）。
    - **`Health(ctx)` 与 `List(ctx, in)`**：`Health` 记录 `ObserveLightRAGRequest("health", outcome, dur)`，同步更新 `SetLightRAGHealth(ok, false, false)` 与 `SetLightRAGBackend(true, ok, true)`（确保失败切换时两者同时归 0，Grafana 与 `/admin/observability` 同步转红）；`Health`（成功时）与 `List` 刷新 `SetLightRAGDocumentStatuses(counts)`（`CountDocumentsByStatus` 失败时降级记录 warn，不破坏主请求）。
    - `Create`/`Track`/`Delete`/`GraphLabelsScoped`/`GraphScoped` 均记录 `ObserveLightRAGRequest` 对应低基数操作名与耗时，绝不输出查询文本、游戏名或凭据。

### AC5：仓库彻底清理 LightRAG / Milvus / Fence / AGE 与编排/文档/测试对齐
- **删除清单**：`internal/knowledge/repository/lightrag/`、`internal/knowledge/importer/`、`internal/knowledge/entity/{alias_plan,graph_health}{,_test}.go`、`internal/knowledge/entity/knowledge.go#L289` (`NormalizeLegacyDraft`)、`internal/knowledge/usecase/graph_alias{,_test}.go`、`cmd/import-knowledge/`、`cmd/normalize-knowledge-graph/`、`deploy/lightrag/`、`deploy/docker-compose.lightrag.yml`、`deploy/check-lightrag-*.sh`、`deploy/lightrag-*.sh`、`deploy/check_lightrag_compose{,_test}.go`、`deploy/postgres/`、`deploy/render.app-only.example.yaml`。
- **更新清单**：
  - `Dockerfile`：删除 `normalize-knowledge-graph` 的 `go build` 与 `COPY`。
  - `deploy/docker-compose.ecs-2g.yml`：6 个默认服务（全部无 `profiles`）：
    - `postgres`: `image: ${XLH_POSTGRES_IMAGE:-pgvector/pgvector:pg17}`, `mem_limit: 420m`, 移除 `-c shared_preload_libraries=age`
    - `redis`: `mem_limit: 96m`
    - `falkordb`: `image: ${XLH_FALKORDB_IMAGE:-falkordb/falkordb-server:v4.24.1}`, `mem_limit: 320m`（仅面向现有 26 款稳态）
    - `graphiti`: `image: xlh-graphiti:local`, `mem_limit: 256m`, 6 个纯 `XLH_GRAPHITI_*` 必填插值（`XLH_GRAPHITI_API_KEY:?`、`XLH_GRAPHITI_LLM_BASE_URL:?`、`XLH_GRAPHITI_LLM_API_KEY:?`、`XLH_GRAPHITI_EMBEDDING_BASE_URL:?`、`XLH_GRAPHITI_EMBEDDING_API_KEY:?`、`XLH_GRAPHITI_RERANK_API_KEY:?`），支持 `GRAPHITI_SOURCE_SHA256` build-arg
    - `searxng`: `mem_limit: 256m`
    - `xiaolanhe`: `mem_limit: 192m`, `depends_on: { postgres: service_healthy, redis: service_healthy, graphiti: service_healthy }`, `XLH_KNOWLEDGE_PROVIDER: ${XLH_KNOWLEDGE_PROVIDER:-graphiti}`, `XLH_GRAPHITI_API_KEY: ${XLH_GRAPHITI_API_KEY:?XLH_GRAPHITI_API_KEY is required}`, 移除全部 `XLH_LIGHTRAG_*` 与 `xlh-lightrag-data` 卷
    - 总限额：`420 + 96 + 320 + 256 + 256 + 192 = 1540m`（较旧 7 容器编排 `1932m` 低 `392m`，较当前运行态 6 容器 `1420m` 上调 `+120m`）
  - `deploy/docker-compose.middleware.yml`：`postgres` 改为 `pgvector/pgvector:pg17`。
  - `Makefile`：移除 11 个 LightRAG/Milvus/Fence 目标、`LIGHTRAG_COMPOSE_FILE` 及 `pr-check`（含 `@bash -n deploy/check-lightrag-local.sh`）/`verify`/`ci`/`integration-live` 旧引用；将 `./internal/knowledge/repository/postgres` 纳入 `postgres-static`。
  - `.hooks/check-architecture.sh`：移除 `cmd/import-knowledge/*` 豁免，继续禁止 `milvus` 与 `mysql`，增加禁止 `internal/knowledge/repository/lightrag` / `internal/knowledge/importer` 回流规则。
  - `deploy/{ci_workflow,observability_config,release_workflow}_test.go`：重写为校验新 6 容器预算（`1540m`）、`falkordb: 320m`、`graphiti` 固定 `image: xlh-graphiti:local` 与 6 项必填 env、无 `profiles`/无 `age`/无 `XLH_LIGHTRAG_*`、`check-deploy-needed.sh` 精确正则、`deploy-ecs.yml` 完整暂存/指纹/先 `graphiti` 后 `xiaolanhe`/自动回滚/双探针 `/healthz`+`/readyz`、以及 `deploy/graphiti/__pycache__` 忽略。
  - `scripts/smoke-product.sh`：`/api/knowledge/search` 改为 `.provider == "graphiti"`，删除断言兼容 `"deleted"`，报错文案改 Graphiti，保留 `/api/chat/message` 的 `.citations[].source == "lightrag"`。
  - 文档与 env 模板：`ARCHITECTURE.md`、`README.md`、`docs/guidance/{public-deployment,local-verification}.md`、`docs/reference/evaluation-standard.md`、`.env.example`、`deploy/ecs-2g.env.example`、`deploy/docker-compose.search.yml`。

### AC6：阶段 3 兼容边界守护
- 保留清单：`internal/assistant/repository/lightrag/`、`Source: "lightrag"`、`internal/knowledge/wiki/builder.go` `LightRAGAdminAPI`、`cmd/ingest-steam` `--wait-lightrag`/`--lightrag-wait-timeout`、`internal/adminobs/*` JSON key `lightrag`、`cmd/xiaolanhe/main.go` 探针名 `lightrag`、`internal/platform/metrics` `xiaolanhe_lightrag_*`、`internal/platform/telemetry` `lightrag.*`、评测集与 `make eval`、`ChatMessageList.tsx#L35`、`scripts/ci-openai-stub.py`、`docs/reference/lightrag-eval-baseline.md`。
- 不修改任何助手路由、提示词、只读工具集、预算或降级逻辑（Assistant 保持严格只读）。

### AC7：ECS 零停机准备、CI 自动发布与维护窗口下线清理（ROLLOUT，零百炼费用）
1. **合并前（人工批准后，零影响准备）**：
   - 确认 PG `knowledge_documents` 中 `PENDING`/`PROCESSING` 行数为 `0`。
   - 在 ECS `/opt/xiaolanhe/backups/pre-lightrag-cleanup-20261228/`（保留既有 `t5-pre-20261228` 不动）用 `set -euo pipefail` 执行完整热备：
     - `pg_dump -U xlh -Fc xiaolanhe` -> 校验非零大小且 `pg_restore -l` 包含 `knowledge_documents` 与 `knowledge_document_episodes`；
     - `pg_dump -U xlh -Fc lightrag` -> 末次冷归档；
     - FalkorDB 核对 `INFO persistence` 中 `aof_rewrite_in_progress:0` 与 `rdb_bgsave_in_progress:0` -> 执行 `redis-cli BGSAVE` 并轮询 `LASTSAVE` 推进 -> 打包整个 `/var/lib/falkordb/data` 并验证 `tar -tf`；
     - 逐文件生成并核对 SHA-256 清单。
   - 备份 `/opt/xiaolanhe/deploy/ecs-2g.env` -> `ecs-2g.env.bak.20261228-pre-migration`，并备份 `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml` -> `docker-compose.ecs-2g.yml.bak.20261228-pre-migration`。
   - 对 `ecs-2g.env` 执行第一阶段**仅增量追加** `XLH_GRAPHITI_LLM_BASE_URL`、`XLH_GRAPHITI_LLM_API_KEY`、`XLH_GRAPHITI_LLM_MODEL`、`XLH_GRAPHITI_EMBEDDING_BASE_URL`、`XLH_GRAPHITI_EMBEDDING_API_KEY`、`XLH_GRAPHITI_EMBEDDING_MODEL`、`XLH_GRAPHITI_RERANK_API_KEY`（暂保留旧 `XLH_LIGHTRAG_*`）。
2. **PR 合并与 CI 自动发布**：
   - 合并 PR 到 `master`，验证 GitHub Actions `deploy-ecs` 一次绿灯：校验新 Compose -> 同步 8 个运行时文件 -> 构建带 `xlh.graphiti.source_sha256` 标签的 `xlh-graphiti:local` 并先验 `9622/health` -> 拉取并滚动 `xiaolanhe` 并验 `/healthz` + `/readyz`。
3. **维护窗口有状态切换、LightRAG 清理与零百炼费用核验**：
   - 确认全库（`xiaolanhe`、`postgres`、`template1`）`pg_extension` 无 `age`、`pg_db_role_setting` 与 `postgresql.auto.conf` 无 `age` 残留，记录切换前 PG 26 款/74 篇/461 章计数及 `(id, content_sha256)` 确定性 `md5`、FalkorDB 26 图谱节点/边总数与邻居容器 `RestartCount`。
   - 执行 `DROP DATABASE IF EXISTS lightrag WITH (FORCE);`。
   - 用 `docker image inspect pgvector/pgvector:pg17` 核实本机已缓存 17.12 镜像，执行 `docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps postgres`（不带 `--pull`），核对 `SHOW shared_preload_libraries;` 为空、`vector`/`pg_trgm` 正常及 74 篇/461 章 `md5` 一致。
   - 执行 `docker compose ... up -d --no-build --no-deps falkordb`（应用 `mem_limit: 320m`），核对 `HostConfig.Memory == 335544320`、26 图谱完整与无新增异常重启。
   - 全部核心验收通过后再删除 `deploy-lightrag-1`、`deploy-lightrag` 与旧 `deploy-postgres` 镜像、`deploy_xlh-lightrag-data` 卷、`/opt/xiaolanhe/deploy/._graphiti`、旧 `/opt/xiaolanhe/deploy/lightrag/` 及 `ecs-2g.env` 过时 `XLH_LIGHTRAG_*` 键（第二阶段清理），随后复跑 `docker compose ... config --quiet` 并确认 `ecs-2g.env` 剩余 `XLH_LIGHTRAG_*` 键数为 `0`（绝不打印密钥值）。
   - **严格零百炼费用只读验收**：仅调 `/healthz`、`/readyz`、`9622/health`、`/api/knowledge/graph?gameCode=...&includeHistorical=true`、`/api/admin/observability/overview`（断言 `dependencies[lightrag].status == "ok"`、`overview.lightrag.healthy == true`、`overview.lightrag.totalRequests > 0`、`overview.lightrag.documents.processed == 74`；`queriesTotal == 0` 属预期，**严禁**调用 `/api/knowledge/search`、`/api/chat/*` 或 `eval-live`），并核对 `free -m`、`docker stats` 与 `kirastream-*`/`redverse-gateway` `RestartCount` 不变。

---

## 风险与恢复

| 风险 | 控制措施 | 回退方案 |
|---|---|---|
| `ecs-2g.env` 缺 `XLH_GRAPHITI_*` 导致 CI Compose 校验失败 | 第一阶段仅增量追加 `XLH_GRAPHITI_*`，合并并验收后再删除旧键 | 恢复 `ecs-2g.env.bak.20261228-pre-migration` |
| `graphiti` 重建后启动崩溃导致现网受损 | 构建前 `docker tag "$old_graphiti_img" xlh-graphiti:rollback`；45s 健康与标签校验失败时 CI 自动执行 `docker tag "$old_graphiti_img" xlh-graphiti:local && up -d --no-build --no-deps graphiti` 还原并阻断 `xiaolanhe` 重启 | 手动同命令：`docker tag <old_image_id> xlh-graphiti:local && docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps graphiti` |
| `postgres` 切换 `pgvector/pgvector:pg17` 异常 | 合并前于本地隔离 Docker PG 17+AGE 复刻环境演练真实 AGE 图删库换镜像；ECS 保留 `docker-compose.ecs-2g.yml.bak.20261228-pre-migration`、`deploy-postgres` 镜像与经 `pg_restore -l` 校验的 26 款备份直至验收通过 | 恢复 `docker-compose.ecs-2g.yml.bak.20261228-pre-migration` 用旧 `deploy-postgres` 启动并按需从 `pre-lightrag-cleanup-20261228` 恢复 |
| `falkordb` 升至 `320m` 导致 2G 宿主机内存紧张 | 实时观测 `free -m`、`docker stats` 与邻居服务 `RestartCount` | 将 `falkordb` `mem_limit` 调回 `256m`/`200m` 并 `up -d --no-build --no-deps falkordb` |
| 凭据与隐私泄漏 | 所有测试、日志与观测标签严禁打印 `API_KEY`/`PASSWORD`/查询正文；ECS 仅查键名计数 | 若发现脱敏缺陷立即轮换密钥并阻断合并 |

## 架构合规与需求追踪矩阵

| 计划变更 | 所属模块/目录 | 对应 AC |
|---|---|---|
| 配置收敛、prod 默认 HTTPS 与超时预算校验 | `internal/config` | AC1 |
| 工厂移除 LightRAG 分支与 CLI 收敛 | `internal/knowledge/providerfactory`, `cmd/ingest-knowledge-wiki`, `cmd/ingest-steam` | AC1, AC6 |
| 侧车配置非空 fail-fast 与源码标签 | `deploy/graphiti` | AC1, AC2 |
| CI 路径过滤与侧车原子暂存/指纹构建/自动回滚部署 | `scripts/check-deploy-needed.sh`, `.github/workflows/deploy-ecs.yml` | AC2 |
| 边时态可选透传、详情深链、全量分游戏/历史双边图谱、重试/窄屏与文案 | `internal/knowledge/{entity,repository/graphiti,presenter}`, `frontend/xiaolanhe-web/src` | AC3 |
| `TruthStore.CountDocumentsByStatus` 与 Graphiti 指标上报（含降级错误分类） | `internal/knowledge/{usecase,repository/postgres,repository/graphiti}`, `internal/platform/metrics` | AC4 |
| 删除 LightRAG/Milvus/Fence/AGE/旧 CLI 与更新 Compose/Dockerfile/middleware/Makefile/测试/文档 | `internal/knowledge`, `cmd`, `deploy`, `Dockerfile`, `Makefile`, `.hooks`, `scripts`, `docs`, `ARCHITECTURE.md`, `README.md` | AC5 |
| 阶段 3 保留符号与评测回归零退化 | `internal/assistant`, `internal/admineval`, `internal/adminobs`, `docs/reference/lightrag-eval-baseline.md` | AC6 |
| ECS 26 款可读热备、两阶段 env、CI 自动发布与零付费下线清理 | 生产 ECS `/opt/xiaolanhe` | AC7 |
