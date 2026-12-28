# 现象与证据

## 用户原话与确认记录（按时间顺序）

|U|原话|出处|
|---|---|---|
|U1|先核查重启和数据完整性，再准备扩至 45 款的方案，保留 LightRAG 回退|前置会话指令（2026-12-27）|
|U2|扩容后面再做吧？我感觉是不是要把完整流程先做好，把之前的lightrag架构完整迁移到新的|本会话用户消息（2026-12-28）|
|U3|选择「阶段 1 + 阶段 2：Graphiti 扶正、补齐 CI 侧车部署与前端图谱链路，并彻底下线清理 LightRAG 引擎/旧基建/AGE（阶段 3 内部符号重命名后续单做）」|本会话用户多选确认 A1（2026-12-28）|
|U4|选择「直接以现有 26 款验证 + PG/FalkorDB 热备作为基线推进下线（不额外花百炼费用重跑全量 44 题）」|本会话用户多选确认 A2（2026-12-28）|

## 代码与运行态调查证据

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|internal/config/config.go#L115-L172|AdvancedAIConfig 仍保留 LightRAGConfig 且 ActiveKnowledgeProvider 默认回落 lightrag|仅反映基线提交 14cfe917 的配置结构体|
|R2|git|internal/config/config.go#L615-L760|loadAdvancedAI 默认 XLH_KNOWLEDGE_PROVIDER=lightrag 并校验 XLH_LIGHTRAG_* 参数；L660 将 XLH_GRAPHITI_BASE_URL 默认设为 http://graphiti:9622（在 prod 且未显式 AllowInsecure=true 时会触发 L712 失败）；L756 仅校验 LightRAG 超时与 OverallTimeout 关系，未校验 Graphiti 超时|删除 LightRAGConfig 时须同步迁移 L756 与 config_test.go 的 prod fail-closed 契约|
|R3|git|internal/knowledge/providerfactory/factory.go#L1-L90|providerfactory 默认构造 lightrag 客户端并直接依赖 internal/knowledge/repository/lightrag|仅代表工厂层，不含调用方默认参数|
|R4|git|deploy/docker-compose.ecs-2g.yml#L11-L261|ECS 编排仍将 lightrag 作为默认服务（512m）并声明 xlh-lightrag-data 卷（L260）、把 falkordb（200m）与 graphiti（256m）藏在 profiles: ["graphiti"]，postgres 构建 ./postgres 并加载 shared_preload_libraries=age，xiaolanhe 强依赖 XLH_LIGHTRAG_API_KEY 且默认 XLH_KNOWLEDGE_PROVIDER=lightrag、未声明 depends_on graphiti|生产运行态还依赖宿主机未入库的 ecs-2g.env|
|R5|git|.github/workflows/deploy-ecs.yml#L120-L213|CI 发布流程只同步 docker-compose.ecs-2g.yml 并以 --no-build --no-deps 重建 xiaolanhe，不同步也不重建 deploy/graphiti 侧车；同时 cmd/xiaolanhe/main.go#L204-L207 启动即校验 knowledgeService.Ready 否则退出，故自动化部署须先于 xiaolanhe 重建并健康检查 graphiti|不涵盖有状态服务（postgres/falkordb）的维护窗口切换|
|R6|git|scripts/check-deploy-needed.sh#L23-L37|deploy_pattern（L24）未包含 deploy/graphiti/ 运行时文件（Dockerfile.ecs、requirements.txt、顶层 *.py），仅修改 Graphiti 侧车代码不会触发 deploy-ecs 自动部署；需排除 deploy/graphiti/tests/ 避免纯单测改动误触发发布|依赖 git diff 路径匹配|
|R7|git|deploy/graphiti/config.py#L31-L55|Graphiti 侧车配置仍回退读取 XLH_LIGHTRAG_LLM_* 与 XLH_LIGHTRAG_EMBEDDING_MODEL，且未对 llm_base_url / llm_api_key 做非空 fail-fast 校验|删去旧回退时必须补齐非空校验并与 ECS ecs-2g.env 两阶段迁移协同|
|R8|git|cmd/ingest-knowledge-wiki/main.go#L174-L265|Wiki 导入 CLI 默认选择 lightrag 且包含 buildLightRAGClient 路径；internal/knowledge/wiki/builder.go#L52 的内部接口 LightRAGAdminAPI 与 graphiti.Client 兼容，按阶段 3 边界暂不改名|仅检查 provider 初始化与 builder 边界|
|R9|git|cmd/ingest-steam/main.go#L31-L33|Steam 导入 CLI 定义了 --wait-lightrag / --lightrag-wait-timeout 标志（在 Graphiti 分支下已正常工作，按阶段 3 边界保留标志名），且在 #L226-L313 默认选择 lightrag 并硬编码 knowledgelightrag.NewClient 分支|本轮仅移除 LightRAG provider 分支，不改名或破坏既有 CLI 标志|
|R10|git|cmd/import-knowledge/main.go#L17-L115|cmd/import-knowledge 为 LightRAG 专属旧库迁移工具，也是 internal/knowledge/importer/*、internal/knowledge/entity/knowledge.go#L289 NormalizeLegacyDraft 与 .hooks/check-architecture.sh 豁免项的唯一消费者|仅用于历史静态快照导入 LightRAG|
|R11|git|cmd/normalize-knowledge-graph/main.go#L18-L110|cmd/normalize-knowledge-graph 为 LightRAG 专属实体别名合并 CLI，也是 GraphAliasService / alias_plan / graph_health 的唯一 Go 运行时消费者；但 Dockerfile#L21,L31 显式编译并拷贝该二进制，deploy/observability_config_test.go#L151-L165 亦硬断言该构建项|删除该 CLI 时必须同步更新 Dockerfile 与 deploy 测试|
|R12|git|internal/knowledge/entry/http.go#L176-L246|后端 HTTP GET /api/knowledge/graph/labels 与 /api/knowledge/graph 已完整支持 gameCode 与 includeHistorical 查询参数|不含前端页面与客户端封装|
|R13|git|frontend/xiaolanhe-web/src/lib/api.ts#L750-L765|前端 fetchKnowledgeGraphLabels 与 fetchKnowledgeGraph 尚未透传 gameCode 与 includeHistorical；同文件 #L535-L540 的 listGames() 未传 limit/cursor，在 internal/catalog/usecase/service.go#L103-L119 默认 limit=20（最大 50 + nextCursor）下会被静默截断，无法覆盖 45 款目录或当前 26 款 Graphiti 游戏|图谱游戏下拉必须走分页循环拉全目录（limit=50 + nextCursor），不能直接复用未分页 listGames()|
|R14|git|frontend/xiaolanhe-web/src/components/KnowledgeGraphPage.tsx#L43-L71|图谱页 TYPE_COLORS/TYPE_LABELS 仅映射 LightRAG 11 类实体，缺少 deploy/graphiti/schema.py#L5-L13 的 7 类 Graphiti 实体（Game/Character/Skill/Item/Mechanic/Quest/Patch+Entity）；#L190-L220 GraphSearchInput 未传 gameCode；#L785-L865 缺游戏选择器、历史关系开关且加载文案仍写 LightRAG|另据 deploy/graphiti/engine.py#L649-L659，侧车边已返回 valid_at/invalid_at，但 Go client/entity/presenter 当前丢弃该字段，需一并透传（omitempty）才能在 includeHistorical=true 时区分历史失效边|
|R15|git|frontend/xiaolanhe-web/src/components/KnowledgeAdmin.tsx#L115-L210|知识管理页标题、说明、状态文案与失败报错仍硬编码 LightRAG（连带 AccountSettings.test.tsx#L100,L126 断言）|不包含 API 路由与后端结构|
|R16|git|frontend/xiaolanhe-web/src/components/AdminObservabilityPage.tsx#L22-L30|观测页依赖标签、KPI 卡片（#L493-L502）与 AdminEvalPage.tsx#L600-L602 仍显示 LightRAG 文案（读取既有 DTO overview.lightrag，连带 AdminObservabilityPage.test.tsx#L228）|DTO 字段名保留给阶段 3 单独处理，仅更新可见展示文案|
|R17|git|internal/knowledge/repository/graphiti/client.go#L1-L120|Graphiti Go 客户端未向 internal/platform/metrics 上报请求/检索/健康/文档状态指标，导致 /admin/observability 与 Grafana（deploy/observability/grafana/dashboards/xiaolanhe-overview.json#L72-L85 查 xiaolanhe_lightrag_service_healthy）知识引擎指标全为 0；且 internal/knowledge/usecase/truth_store.go#L76-L96 缺少按状态聚合文档数方法、internal/platform/metrics/registry.go#L708 的 lightragOperations 允许表未含图谱操作|需补齐 TruthStore.CountDocumentsByStatus、在 Health 同时调用 SetLightRAGHealth 与 SetLightRAGBackend，并将图谱操作纳入或安全映射到低基数操作允许表|
|R18|git|deploy/postgres/Dockerfile#L1-L25|自定义 PG17 镜像仅为了编译 Apache AGE 与初始化 lightrag 库（deploy/postgres/init/01-init-dbs.sql#L1-L10）；业务迁移 migrations/postgres/002_community_v2_upgrade.sql#L4-L17 仅需 pgvector 与 pg_trgm；同时 README.md#L50 原引导本地开发经由 deploy/postgres/Dockerfile 获取 pgvector 且 deploy/docker-compose.middleware.yml#L1-L16 仍用 postgres:17-alpine（不含 pgvector），删除 deploy/postgres/ 后须同步将 middleware 切至 pgvector/pgvector:pg17 并更新 README.md#L50 以免破坏本地开发|不包含历史已运行实例的卷清理顺序|
|R19|git|Makefile#L4-L150|Makefile 含 11 个专用 LightRAG/Milvus/Fence 目标及 4 个公共门禁引用（pr-check、verify、ci、integration-live）；deploy/ci_workflow_test.go#L1-L448 含 8 个旧脚本单测与 1 个仍引用 deploy/lightrag/__pycache__ 的 Python 字节码卫生测试；deploy/observability_config_test.go#L90-L170 与 deploy/release_workflow_test.go#L110-L190 及 #L288-L687 硬编码 7 服务预算、profiles:["graphiti"]、禁止 ${XLH_GRAPHITI_API_KEY:?、LightRAG YAML 与单文件 scp 步骤；另有 deploy/check_lightrag_compose{,_test}.go|删除旧脚本与扶正 Compose/CI 时须同步重写上述 deploy 测试包，保留有效安全与部署不变量|
|R20|git|ARCHITECTURE.md#L1-L192|架构与部署文档（ARCHITECTURE.md、README.md、docs/guidance/public-deployment.md、docs/guidance/local-verification.md、docs/reference/evaluation-standard.md#L1-L45、deploy/ecs-2g.env.example、.env.example、deploy/render.app-only.example.yaml、deploy/docker-compose.search.yml#L18-L21）仍以 LightRAG/AGE/Milvus 或 normalize-knowledge-graph 为主并含指向将被删除的 deploy/lightrag/* 链接（会触发 .hooks/check-doc-links.sh 失败）|不含历史 specs/ 归档及 docs/reference/lightrag-eval-baseline.md|
|R21|git|scripts/smoke-product.sh#L135-L165|产品冒烟脚本仍断言 /api/knowledge/search 返回 .provider == "lightrag" 且报错提示写 LightRAG（而助手引文 .source == "lightrag" 属阶段 3 保留契约）|需区分知识搜索 provider 与助手引文 source|
|R22|file|evidence/ecs-live-baseline.md|线上 ECS 26 款运行在 Graphiti+FalkorDB（used_memory=162.09M，docker stats 90.21 MiB / 200m，约 72 MiB 已换出到 swap；宿主机可用内存 852 MiB、已用 swap 1011/2047 MiB、根盘剩余 27G）；LightRAG 已停用（74 MB 旧库仅含过期 8 款）；ecs-2g.env 尚未配置 XLH_GRAPHITI_LLM_*/EMBEDDING_*；同机已缓存完全同版 PG 17.12 的 pgvector/pgvector:pg17；已有 t5-pre-20261228 备份但为 20 款快照，清理前须为当前 26 款做最新热备|宿主机只读快照，不代表未执行容器重启后的实际内存曲线|
|R23|git|internal/assistant/repository/lightrag/search.go#L1-L60|助手侧适配器与 Source="lightrag"、adminobs/telemetry 指标名、评测集深度耦合（40+ 文件），以及 cmd/xiaolanhe/main.go#L486-L492 探针名与 ChatMessageList.tsx#L35，按 U3 显式留待阶段 3 单独重构|本轮必须保持既有助手/评测/监控 DTO 协议与 make eval 100% 兼容|
|R24|git|Dockerfile#L1-L37|根 Dockerfile#L21,L31 编译并打包 ./cmd/normalize-knowledge-graph，删除该 CLI 时必须同步移除对应构建与 COPY 行|其余 5 个二进制（xiaolanhe/ingest-steam/ingest-community/eval-live/ingest-knowledge-wiki）保留|

## 架构现状分类（可复用 vs 迁移债务 vs 未知）

### 1. 可复用实现（保留并扶正）
- `internal/knowledge/repository/graphiti/`、`deploy/graphiti/`、`migrations/postgres/007_knowledge_graphiti_store.sql`：已完成双通道召回、多 UUID 溯源与 26 款实测。
- `internal/knowledge/entry/http.go` 与 `internal/knowledge/usecase/service.go`：已支持 `gameCode` 与 `includeHistorical` 的后端 HTTP/UseCase 契约。
- `internal/catalog/usecase/service.go`（`GET /api/games?limit=50&cursor=...`）：支持游标分页拉全 45 款目录，前端封装分页辅助函数 `listAllGames()` 即可零后端改造拿到完整游戏列表。
- `internal/platform/metrics` 现有知识引擎观测聚合方法（暂沿用既有 `LightRAG*` 方法名与 DTO 键，留待阶段 3 改名）。

### 2. 迁移债务（本轮清理与闭环）
- **配置、工厂与 CLI**：`internal/config`（含 `L660` prod fail-closed 默认值 `https://127.0.0.1:9622` 与 `L756` Graphiti 超时预算校验及 `config_test.go`）、`internal/knowledge/providerfactory`、`cmd/ingest-knowledge-wiki`、`cmd/ingest-steam` 移除 LightRAG provider 初始化分支（保留 `internal/knowledge/wiki/builder.go#L52` 的 `LightRAGAdminAPI` 内部接口名与 `cmd/ingest-steam` 既有 `--wait-lightrag`/`--lightrag-wait-timeout` 标志名给阶段 3 单做），默认并唯一支持 `graphiti`（显式配 `XLH_KNOWLEDGE_PROVIDER=lightrag` 时 fail-fast 返回明确迁移报错）。
- **LightRAG / Milvus / AGE 专属代码与基建**：删除 `internal/knowledge/repository/lightrag/`、`internal/knowledge/importer/`、`internal/knowledge/entity/knowledge.go#L289` 死代码 `NormalizeLegacyDraft`、`cmd/import-knowledge/`、`cmd/normalize-knowledge-graph/`（同步更新根 `Dockerfile`）、`internal/knowledge/usecase/graph_alias{,_test}.go`、`internal/knowledge/entity/{alias_plan,graph_health}{,_test}.go`、`deploy/lightrag/`、`deploy/docker-compose.lightrag.yml`、`deploy/*lightrag*`、`deploy/check_lightrag_compose{,_test}.go`、`deploy/postgres/`（Compose 与 `docker-compose.middleware.yml` 统一改用 `pgvector/pgvector:pg17`）、`deploy/render.app-only.example.yaml`、Makefile 旧目标、`.hooks/check-architecture.sh` 过时豁免；并同步更新 `deploy/{ci_workflow,observability_config,release_workflow}_test.go` 与全部文档链接。
- **CI/CD 与 2G ECS 编排**：`deploy/docker-compose.ecs-2g.yml` 扶正 `falkordb`（`mem_limit: 320m`，仅基于现有 26 款实测 `used_memory=162.09M` 且约 72 MiB 换出至 swap 与 RDB/AOF CoW 余量不足；整栈 6 容器限额 `420+96+320+256+256+192=1540m`，较旧 7 容器编排 `1932m` 低 `392m`，较当前运行态 6 容器 `1420m` 上调 `+120m`，结合当前 6 容器实占 ~300 MiB / 宿主机可用 852 MiB 在安全预算内）与 `graphiti`（`256m`）为默认服务、`xiaolanhe` 增加 `depends_on: graphiti: condition: service_healthy`、移除 `lightrag` 与 `shared_preload_libraries=age`、切用 `pgvector/pgvector:pg17`；`deploy/graphiti/config.py` 移除 `XLH_LIGHTRAG_*` 回退并补齐 `GRAPHITI_LLM_BASE_URL`/`GRAPHITI_LLM_API_KEY` 非空 fail-fast；`scripts/check-deploy-needed.sh` 仅监听 `deploy/graphiti/(Dockerfile\.ecs|requirements\.txt|[^/]+\.py)$`；`deploy-ecs.yml` 自动同步 `deploy/graphiti/`、比对运行容器镜像标签 `xlh.graphiti.source_sha256`、先于 `xiaolanhe` 构建/重启并验证 `graphiti` `/health` 后再滚动 `xiaolanhe`。
- **可观测与前端闭环**：为 `TruthStore` 增补 `CountDocumentsByStatus` 并在 `internal/knowledge/repository/graphiti/client.go` 接入 `platformmetrics`（同时更新 `SetLightRAGHealth` + `SetLightRAGBackend` + 请求/查询耗时 + 文档状态分布 + 将图谱操作安全纳入允许表）；`entity.GraphEdge` / `graphiti/client.go` / `presenter` 透传可选 `validAt`/`invalidAt`（`omitempty`）；前端 `KnowledgeGraphPage.tsx` 接入全量分页游戏选择器（同步传入 `GraphSearchInput`）、`includeHistorical` 历史关系开关（区分历史失效边）、Graphiti 7 类实体色彩/中文图例映射，并统一 `KnowledgeGraphPage` / `KnowledgeAdmin` / `AdminObservabilityPage` / `AdminEvalPage` 用户可见文案与单测。

### 3. 明确保留的阶段 3 债务（本轮不动，严守边界）
- `internal/assistant/repository/lightrag/`、证据 `Source: "lightrag"`、`internal/knowledge/wiki/builder.go#L52` 的 `LightRAGAdminAPI` 内部接口名、`cmd/ingest-steam` 的 `--wait-lightrag`/`--lightrag-wait-timeout` 标志名、`adminobs` JSON key `lightrag`、`cmd/xiaolanhe/main.go` 健康探针名 `lightrag`、Prometheus 指标名 `xiaolanhe_lightrag_*`、Trace 属性 `lightrag.*`、评测集 `internal/admineval` / `internal/assistant/eval`、`ChatMessageList.tsx#L35`、`scripts/ci-openai-stub.py` 及历史基线 `docs/reference/lightrag-eval-baseline.md`。

## 关键风险、反例与替代方案比较

### 风险 1（高）：ECS `ecs-2g.env` 两阶段键迁移与 fail-closed 时序
- **触发链**：`R4` + `R7` + `R22` 表明线上 `ecs-2g.env` 目前无 `XLH_GRAPHITI_LLM_*` / `XLH_GRAPHITI_EMBEDDING_*` / `XLH_GRAPHITI_RERANK_API_KEY`。同时，在 PR 合并前旧版 `docker-compose.ecs-2g.yml` 仍要求 `XLH_LIGHTRAG_API_KEY:?`。
- **反例对照**：
  1. 若未先补齐 `XLH_GRAPHITI_*` 就合并新 Compose（含 `:?`），CI `docker compose config --quiet` 直接报错阻断发布；
  2. 若合并前就提前删除 `XLH_LIGHTRAG_API_KEY`，现有运行态手工/异常 `docker compose` 命令会立即报错；
  3. 若 `deploy/graphiti/config.py` 只删 `XLH_LIGHTRAG_*` 回退却不校验非空，空 Key 会放行启动并在真实请求时才报错。
- **方案对比**：
  - 方案 A（推荐，两阶段幂等迁移）：合并 PR 前先备份 `ecs-2g.env` 并**仅增量追加** `XLH_GRAPHITI_LLM_*` / `XLH_GRAPHITI_EMBEDDING_*` / `XLH_GRAPHITI_RERANK_API_KEY`（暂保留旧 `XLH_LIGHTRAG_*`）；合并 PR 触发 CI 自动发布并验证新栈健康后，再在清理阶段移除过时 `XLH_LIGHTRAG_*` 键；同时 `config.py` 与 Compose 均 fail-closed 校验必填。
  - 方案 B（备选）：Compose 长期保留 `${XLH_LIGHTRAG_*}` 回退，违背彻底下线目标且易掩盖漏配。

### 风险 2（高）：`graphiti` 侧车 CI 自动部署与 2G 共享主机资源约束
- **反例对照**：
  1. 若 `check-deploy-needed.sh` 粗放匹配 `deploy/graphiti/`，仅改 `deploy/graphiti/tests/*` 会误触发 ACR 构建和生产重启；
  2. 若对比宿主机磁盘目录哈希而非运行容器镜像标签 `xlh.graphiti.source_sha256`，一次同步文件后中断的失败发布会导致下次发布误判“未变化”而跳过重建；
  3. 若先重建 `xiaolanhe` 再重建 `graphiti`，因 `cmd/xiaolanhe/main.go#L204` 启动强校验 `knowledgeService.Ready`，`xiaolanhe` 会直接 crash-loop；
  4. 宿主机当前已有 `1011 MiB` swap 使用量，仅修改 `.py` 时缓存构建耗时 ~13s 内存极低，但修改 `requirements.txt` 会触发主机内 `pip install`，可能短时争抢内存并累积 BuildKit 缓存。
- **方案对比**：
  - 方案 A（推荐）：`deploy-ecs.yml` 同步 `deploy/graphiti/` 运行时文件到独立暂存目录 -> 校验 Compose -> 计算非测试文件 SHA-256 并比对 `deploy-graphiti-1` 的镜像标签 `xlh.graphiti.source_sha256` -> 仅在标签不匹配或容器未健康运行时带 `--build-arg GRAPHITI_SOURCE_SHA256=...` 构建并 `up -d --no-deps graphiti`，等待 `127.0.0.1:9622/health` 返回 200 后，再拉取并滚动 `xiaolanhe` -> 仅清理陈旧构建缓存（不误删活跃层）。同时在文档中明确：`requirements.txt` 依赖大改应在低峰维护窗口观察执行；有状态服务（`postgres`、`falkordb` 限额调整）仍不随 CI `--no-deps` 自动重启，而是在 `ROLLOUT` 维护窗口显式切换。
  - 方案 B（备选）：GitHub Actions 构建第二份 `graphiti` 镜像推至阿里云个人版 ACR。需新增并维护第二个 ACR 仓库、增加每次 CI 构建时长，单机 2G 场景收益低于方案 A（未来扩多机时再演进）。

### 风险 3（高）：PostgreSQL 去除 Apache AGE 与删除 `lightrag` 库顺序
- **触发链**：`R18` + `R22` 表明 `deploy-postgres-1` 与同机已缓存 `pgvector/pgvector:pg17` 均为完全相同的 `PostgreSQL 17.12 (Debian 17.12-1.pgdg13+1)`，仅差异在 `age.so` 与 `shared_preload_libraries=age`。
- **反例对照**：若未先 `DROP DATABASE IF EXISTS lightrag WITH (FORCE);` 且未检查 `pg_db_role_setting` / `postgresql.auto.conf` 是否残留 `age` 配置就直接无 `age.so` 重启，后续备份或清理 `lightrag` 库内 `ag_catalog` 对象可能失败。
- **安全顺序**：为当前 **26 款** `xiaolanhe` DB 与 `falkordb` 卷做最新成对热备（独立目录，保留 `t5-pre-20261228` 不覆盖）并校验 SHA-256 -> 检查 `pg_db_role_setting` 与 `postgresql.auto.conf` 无 `age` 残留 -> `DROP DATABASE IF EXISTS lightrag WITH (FORCE);` -> 用新 Compose（`image: pgvector/pgvector:pg17`，无 `shared_preload_libraries=age`）重建 `postgres` 并校验 `xiaolanhe` 74 篇/461 章与 `pgvector` 扩展完好 -> 用新 Compose 重建 `falkordb`（`mem_limit: 320m`）核对 26 图谱完整 -> 删除已停用的 `deploy-lightrag-1` 容器、`deploy-lightrag` 与旧 `deploy-postgres` 镜像、`deploy_xlh-lightrag-data` 卷及 `/opt/xiaolanhe/deploy/._graphiti` 与旧 `deploy/lightrag/` 目录。并在合并前先于本地隔离 Docker PG 17+AGE 复刻环境演练完整“删库+去 AGE 换镜像”步骤。

### 风险 4（中）：删除旧 CLI 与全仓测试、文档链接一致性
- **核验结论**：`cmd/import-knowledge`、`internal/knowledge/importer/*`、`NormalizeLegacyDraft`、`cmd/normalize-knowledge-graph`、`GraphAliasService` / `alias_plan` / `graph_health` 无业务 HTTP/助手调用方；唯一隐藏硬依赖为根 `Dockerfile`、3 个 `deploy/*_test.go` 与文档相对链接（均已纳入 `R11`/`R19`/`R20`/`R24` 闭环清单）。

### 未知与待实测边界
- `U3`/`U4` 已完全定调范围与免付费放行基线。剩余需实测确认项仅在执行阶段验证：
  1. 本地隔离 Docker 演练“PG 17+AGE -> `DROP DATABASE lightrag WITH (FORCE)` -> 无 `age` 换用 `pgvector/pgvector:pg17`”零报错；
  2. ECS 维护窗口切换 `postgres` 镜像与 `falkordb: 320m` 后，与共驻服务（`kirastream-*`、`redverse-gateway`）共存的实时内存/swap 水位、26 款只读图谱/检索核验及 `/admin/observability` 真实指标非零核验。
