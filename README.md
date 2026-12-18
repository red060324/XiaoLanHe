# XiaoLanHe

小蓝盒是游戏社区 Web 应用，提供游戏目录、社区讨论、优惠与订单、限时抢购和游戏助手。后端使用 Go、Hertz 和 Eino，前端使用 React。

## 从仓库开始开发

第一次接手项目时，先读 [AGENTS.md](AGENTS.md) 和 [开发流程 Skill](skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md)。只拿到 GitHub 链接时，请在同一分支阅读这两份文件。只读调研无需建立分支或规格。

准备修改时，在本地仓库根目录运行 `make agent-check`（需要 Git、Make 和 Python 3）。按输出的 `specPath` 和 `nextAction` 核对当前任务。没有执行环境时，按 [人工检查说明](docs/reference/ai-coding-harness.md) 核对可见信息，并说明哪些检查尚未运行。

所有改动都从最新 master 切短期分支，先准备规格、任务和测试计划，获批后实施。验证后提 PR，合并前另行取得授权。无需安装全局 Skill 或启用客户端 Hook。

## 架构与运行环境

- PostgreSQL 17 通过 pgx 持久化业务数据。Redis 提供缓存、工作状态和租约。限时抢购使用 Redis Lua 和 RocketMQ，订单事务负责库存与幂等校验。
- 统一助手 `UnifiedAssistant` 按 T0 到 T4 处理直接回答、目录查询、调研、规划和深度搜索。ReAct 工具可查询目录、知识库、搜索和读取网页。联网搜索支持 Tavily 和 SearXNG。助手只读，跨会话自动记忆默认关闭。
- [ECS 部署](deploy/docker-compose.ecs-2g.yml) 使用 PostgreSQL 的独立业务库和 LightRAG 库，知识存储使用 pgvector 和 Apache AGE。应用通过 LightRAG API 检索知识。另有 Redis、SearXNG 和应用服务。
- 下方为[本地中间件](deploy/docker-compose.middleware.yml)和 [LightRAG 与 Milvus 集成环境](deploy/docker-compose.lightrag.yml)的操作说明。具体存储边界见 [架构文档](ARCHITECTURE.md)。

## 本地集成环境

1. 准备 Go 1.23、Node 22、Docker，以及兼容 OpenAI API 的模型。
2. 仅在没有本地配置时复制 `.env.example`。其中仍有旧 MySQL 示例。将 `XLH_DATABASE_URL` 改成 PostgreSQL 连接串，凭证和库名与 `XLH_POSTGRES_USER`、`XLH_POSTGRES_PASSWORD`、`XLH_POSTGRES_DATABASE` 一致。仅隔离本地环境可使用 `postgres://xlh:REPLACE_ME@127.0.0.1:5432/xiaolanhe?sslmode=disable` 和 `XLH_DATABASE_ALLOW_INSECURE=true`。执行依赖 vector 的迁移前请确认数据库镜像已安装扩展。
3. 编辑凭证、Redis 地址和 fence 路径，再启动 PostgreSQL、Redis 和 RocketMQ。

```bash
test -e .env || cp .env.example .env
# 编辑 .env；host-run 应用须把两个 fence 路径设为同一个绝对宿主目录。
set -a
. ./.env
set +a
make middleware-config
make middleware-up
```

4. 为知识服务配置 LightRAG、Milvus、etcd 和 MinIO。首次空环境先生成并记录
   deployment generation 与 fence contract；已有 NanoVectorDB 工作区不能走此空库流程：

```bash
export XLH_LIGHTRAG_API_KEY='replace-with-a-distinct-private-key-of-32-plus-chars'
export XLH_LIGHTRAG_LLM_API_KEY='...'
export XLH_LIGHTRAG_EMBEDDING_API_KEY='...'
# 仅本地 Compose 的 loopback 明文端点需要此显式 override；生产不要设置为 true。
export XLH_LIGHTRAG_ALLOW_INSECURE=true
export XLH_MILVUS_MINIO_USER='replace-with-a-local-user'
export XLH_MILVUS_MINIO_PASSWORD='replace-with-a-local-password'
export XLH_MILVUS_ROOT_PASSWORD='replace-with-a-distinct-root-password'
export XLH_MILVUS_TOKEN='xlh_lightrag:replace-with-a-distinct-runtime-password'
export XLH_LIGHTRAG_DEPLOYMENT_GENERATION='local-empty-v1'
export XLH_LIGHTRAG_ATTEMPT_ID="bootstrap-$(date +%Y%m%d%H%M%S)"
export XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR="$(pwd -P)/.state/lightrag-fence"
export XLH_LIGHTRAG_REBUILD_FENCE_DIR="$XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR"
export XLH_LIGHTRAG_WRITER_EVIDENCE_HOST_DIR="$(pwd -P)/.state/lightrag-writer-evidence"
# 仅非 root；可省略，bootstrap 默认使用这个非 0 primary GID。
# export XLH_LIGHTRAG_SHARED_GID=$(id -g)
# 仅 root；替换为专用的非 0 数字 GID。
# export XLH_LIGHTRAG_SHARED_GID=replace-with-dedicated-nonzero-gid
export XLH_LIGHTRAG_UNCONTROLLED_WRITERS_ATTESTATION=no_uncontrolled_writers
make lightrag-static
bootstrap_output=$(make --no-print-directory lightrag-bootstrap-empty)
printf '%s\n' "$bootstrap_output"
export XLH_LIGHTRAG_DEPLOYMENT_GENERATION=$(
  printf '%s\n' "$bootstrap_output" | sed -n 's/^XLH_LIGHTRAG_DEPLOYMENT_GENERATION=//p' | tail -n 1
)
export XLH_LIGHTRAG_ATTEMPT_ID=$(
  printf '%s\n' "$bootstrap_output" | sed -n 's/^XLH_LIGHTRAG_ATTEMPT_ID=//p' | tail -n 1
)
export XLH_LIGHTRAG_WRITER_EVIDENCE_SHA256=$(
  printf '%s\n' "$bootstrap_output" | sed -n 's/^XLH_LIGHTRAG_WRITER_EVIDENCE_SHA256=//p' | tail -n 1
)
export XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256=$(
  printf '%s\n' "$bootstrap_output" | sed -n 's/^XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256=//p' | tail -n 1
)
export XLH_LIGHTRAG_SHARED_GID=$(
  printf '%s\n' "$bootstrap_output" | sed -n 's/^XLH_LIGHTRAG_SHARED_GID=//p' | tail -n 1
)
test -n "$XLH_LIGHTRAG_DEPLOYMENT_GENERATION"
test -n "$XLH_LIGHTRAG_ATTEMPT_ID"
test -n "$XLH_LIGHTRAG_WRITER_EVIDENCE_SHA256"
test -n "$XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256"
[[ "$XLH_LIGHTRAG_SHARED_GID" =~ ^[1-9][0-9]{0,9}$ ]]
(( XLH_LIGHTRAG_SHARED_GID <= 2147483647 ))
make lightrag-up
```

5. 将 bootstrap 输出的四个证据值和 `XLH_LIGHTRAG_SHARED_GID` 更新到当前 shell
   并持久化到后续部署配置，然后启动应用：

```bash
go run ./cmd/xiaolanhe
```

`make lightrag-up` 是唯一受支持的 steady-state Compose 启动入口：它在宿主机先
验证绝对 fence 路径和 generation/contract；容器入口先持有 `serving.lock` 共享租约，
再次验证 fence，再在整个 Gunicorn 进程组生命周期内监督并保留租约。控制器必须先
独占该锁再取得 `rebuild.lock`，因此运行中的 steady writer 与 fence 变更不能竞态。
不要使用裸 `docker compose up`；一次性 `milvus-init`/`lightrag-bootstrap` 位于
`bootstrap` profile，正常重启不会再次执行。Milvus server 使用 root 密码完成认证
配置，只有初始化 job 获得 root token；LightRAG 只获得独立 runtime token，且该
身份不能建库或管理用户。

bootstrap 会用固定 LightRAG 镜像运行一次有界 root ownership 初始化，只处理 fence
与 writer-evidence bind mount：fence 使用 `1000:<shared-gid>`，writer evidence 使用
`<operator-uid>:1000`。初始化器会先通过 no-follow descriptor 完整只读验证两棵树并
拒绝意外节点、alias、hardlink 和超限内容，并通过两个稳定的根目录 inode 排除并发
initializer，之后才将已验证目录临时冻结为 `root:root`/`0700`。可变普通文件会复制到
私有新 inode，仅新 inode 接受 chown/chmod，随后 fsync 并原子替换；因此预持 FD 或
后建外部 hardlink 指向的旧 inode 不会被特权修改。两把 lock 只在缺失时安全创建一次；
已有 lock 必须已经满足精确 owner/group/mode，且其 inode 永不替换，从而保持所有预开
FD 与路径访问处于同一 `flock` 域。子目录验证并 fsync 后，两棵根先以最终 owner 和
`0000` 模式完成持久化，再先发布并 fsync writer root，最后在初始化锁仍被持有时用一次
fence root `fchmod` 作为提交点；提交前 fence 不可遍历，提交后整棵树已满足契约，不依赖事后回滚。
最终目录为 `02750`，文件为 `0640`；中断遗留的 frozen/sealed 状态由普通重试
fail closed，必须显式执行 privileged 运维检查/恢复。正常
LightRAG 仍由官方 entrypoint 以 root 初始化数据卷后降权至 UID/GID `1000`；这些路径
都没有 world 权限。仅有界初始化器与 bootstrap/controller job 以读写方式挂载 fence；
steady LightRAG 和 readiness reader 均只读挂载。
若 Go 应用也在容器中运行，保持应用镜像自身 UID/GID，将 fence 只读挂载并添加
`--group-add "$XLH_LIGHTRAG_SHARED_GID"`；不要用 `--user 1000` 或 world-readable
权限绕过共享组。

默认监听 `:8088`。React 开发服务器可在 `frontend/xiaolanhe-web` 中执行
`npm run dev`；生产镜像会构建并由 Go 服务托管前端。

### LightRAG 与知识管理

统一助手和知识接口通过 LightRAG 访问知识。Milvus 集成环境需单独核对工作区、存储类型和部署围栏。切换存储前请阅读对应的迁移说明。

管理员可以在账号页提交、跟踪、分页查看和精确删除 LightRAG 文档。已有
NanoVectorDB 工作区必须在停止所有 writer、完成全量备份并取得单独授权后，运行三类
官方 rebuild 和 fence 验证；仅修改环境变量不构成迁移。操作说明见
[`deploy/lightrag/README.md`](deploy/lightrag/README.md)。

一次性导入旧 PostgreSQL 知识默认只 dry-run。它是隔离的迁移工具，不会链接到
正常服务，也不会启动持续同步：

```bash
go run ./cmd/import-knowledge --limit 20 \
  --manifest ./artifacts/legacy-knowledge-manifest.json \
  --checkpoint ./artifacts/legacy-knowledge-checkpoint.json
go run ./cmd/import-knowledge --execute --limit 20 \
  --manifest ./artifacts/legacy-knowledge-manifest.json \
  --checkpoint ./artifacts/legacy-knowledge-checkpoint.json
go run ./cmd/import-knowledge --reconcile --limit 20 \
  --manifest ./artifacts/legacy-knowledge-manifest.json \
  --checkpoint ./artifacts/legacy-knowledge-checkpoint.json \
  --reconciliation-report ./artifacts/legacy-knowledge-reconciliation.json
```

第一条命令会扫描已冻结源并生成不可变 manifest 和初始 checkpoint；`--execute`
每次最多处理 100 份文档，重复同一命令会从 checkpoint 的连续成功水位安全续跑，
不再接受旧的 `--after-id` 参数。完成后必须运行 `--reconcile` 并保留报告。此隔离工具
默认使用 HTTPS LightRAG 端点；只有本地或受控环境才能显式设置
`XLH_LIGHTRAG_ALLOW_INSECURE=true` 后连接 HTTP，避免将 API key 和导入正文意外发送到
明文端点。它不会把 LightRAG ID 写回 PostgreSQL。

### 启用 Redis + RocketMQ 限时抢购

```bash
export XLH_FLASH_SALE_ENABLED=true
export XLH_REDIS_URL='redis://:password@127.0.0.1:6379/0'
export XLH_REDIS_ALLOW_INSECURE=true # local Compose only; production uses rediss://
export XLH_ROCKETMQ_NAMESERVERS='127.0.0.1:9876'
export XLH_ROCKETMQ_ALLOW_INSECURE=true # local Compose only; production configures ACL
export XLH_METRICS_TOKEN='replace-with-a-distinct-32-character-operator-token'
go run ./cmd/xiaolanhe
```

本地 Compose 是集成环境，不是 PostgreSQL、Redis、RocketMQ 或 Milvus 的高可用生产
拓扑。生产部署必须使用私网、认证、持久化、监控和经过演练的备份/恢复。

## 主要接口

- 健康：`GET /healthz`、`GET /readyz`。
- 运行指标：`GET /metrics`，仅配置 `XLH_METRICS_TOKEN` 时注册，并要求独立的
  `Authorization: Bearer <token>` 运维凭证。
- 账号与画像：`/api/auth/*`、`GET /api/me`、
  `GET/PUT/DELETE /api/me/assistant-profile`。
- 目录、社区、优惠、订单和限时抢购：`/api/games`、`/api/community/*`、
  `/api/deals`、`/api/coupons/*`、`/api/orders/*`、`/api/flash-sales/*`。
- 助手：`POST /api/chat/message`、`POST /api/chat/stream`。
- 知识：`GET /api/knowledge/search`、`POST /api/knowledge/documents`、
  `GET /api/admin/knowledge/tracks/:trackId`、
  `GET /api/admin/knowledge/documents`、
  `DELETE /api/admin/knowledge/documents/:documentId`。管理接口要求 admin；写接口还要求
  同源校验。

## 验证

[统一工作流](.github/workflows/deploy-ecs.yml) 在 PR 上运行轻量检查。推送至 master 或手动选择 master 时，检查通过后才构建镜像并部署到杭州 ECS。发布凭据仅供发布作业使用。

在开发分支上执行 `npm --prefix frontend/xiaolanhe-web ci` 和 `make pr-check BASE_REF=origin/master` 可复现 PR 检查。完整本地验证和按需集成测试见[验证指南](docs/guidance/local-verification.md)。以下命令用于扩展验证。

```bash
make postgres-static
make milvus-static
make fence-static
make verify
make ci BASE_REF=origin/master
```

需要相应本地服务和显式配置时再运行 `make postgres-live`、`make milvus-live`、
`make fence-live` 和 `make lightrag-live`。`make lightrag-lifecycle` 会创建隔离环境、
调用真实模型/embedding，并执行写入、删除、备份和恢复，因此需要明确确认且可能产生
费用；它不属于无凭证的日常检查。

`make eval` 运行固定 transcript 上的离线确定性门禁，输出 baseline/candidate 的
路由、facet、Recall@8、引用、画像一致性、调用预算和 fixture latency。它不调用
真实模型，也不等价于真实 LightRAG/Milvus 效果；凭证化的真实评测属于 rollout。

部署拓扑、备份、恢复和回滚见
[`docs/guidance/public-deployment.md`](docs/guidance/public-deployment.md)。当前迁移的
权威规格见
[`specs/20261215-postgres-unified-storage-and-decoupled-config/`](specs/20261215-postgres-unified-storage-and-decoupled-config/)；
生产云资源采购、数据 cutover、破坏性清理和付费 rebuild 均需单独批准，仓库配置不会
自动执行这些动作。
