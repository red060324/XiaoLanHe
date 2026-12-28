# XiaoLanHe（小蓝盒）

小蓝盒是一个面向玩家的**游戏社区与只读 AI 游戏助手** Web 应用，采用 Go（Hertz + Eino）模块化单体后端与 React 前端。核心功能包括：

- **游戏发现与 Steam 多区查价**：游戏目录检索、多地区实时售价对比与按游戏分图联动的知识图谱。
- **游戏社区**：分区发现与关注、双分区发帖、自定义话题、楼中楼评论、Markdown 预览与草稿、收藏浏览去重，以及基于 PostgreSQL `pgvector` + Redis 的混合推荐流（推荐 / 最热 / 最新 / 精华）。
- **只读 AI 游戏助手（`UnifiedAssistant`）**：`T0`–`T4` 五档自适应编排（直答、目录查价、多源并行研究、约束规划、有界 ReAct 深度搜索），集成 **Graphiti 1.0 + FalkorDB** 时态知识图谱、Tavily 主搜 + 自托管 SearXNG 兜底、流式引用重编号、垂类护栏与提示注入防护。
- **账号与安全**：Argon2id 密码哈希、Redis 防爆破限流、昵称/简介维护、修改密码互踢与多设备会话管理。
- **独立管理后台（`/admin`）**：PostgreSQL 运营看板（含助手降级率追踪）、分区管理、推荐话题、知识文档、分游戏/历史关系知识图谱可视化，以及进程内零额外容器的 `/admin/observability` 技术观测（指标与健康、脱敏日志、链路追踪瀑布图）。

## 从仓库开始开发

第一次接手项目时，先读 [AGENTS.md](AGENTS.md) 和 [开发流程 Skill](skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md)。只拿到 GitHub 链接时，请在同一分支阅读这两份文件。只读调研无需建立分支或规格。

准备修改时，在本地仓库根目录运行 `make agent-check`（需要 Git、Make 和 Python 3）。按输出的 `specPath` 和 `nextAction` 核对当前任务。没有执行环境时，按 [人工检查说明](docs/reference/ai-coding-harness.md) 核对可见信息，并说明哪些检查尚未运行。

所有改动都从最新 `master` 切短期分支，先准备规格、任务和测试计划，获批后实施。验证后提 PR，合并前另行取得授权。无需安装全局 Skill 或启用客户端 Hook。

## 架构与运行环境

- **统一关系、向量与知识真源存储**：PostgreSQL 17（官方 `pgvector/pgvector:pg17`，`pgxpool` + 嵌入式 SQL 迁移 `migrations/postgres/`）承载全部业务数据、社区推荐向量与知识文档/章节真源（`knowledge_documents` / `knowledge_document_episodes`）。
- **时态知识图谱引擎**：Graphiti 1.0 FastAPI 侧车（`deploy/graphiti/`）搭配 FalkorDB v4.24.1 按游戏隔离构建并检索时态知识图谱（7 类游戏领域实体 + `validAt`/`invalidAt` 双时态关系）。
- **缓存与工作态**：Redis 7.4 负责助手 L1 工作态、L2 画像缓存、Steam 多区价格缓存、网页抓取缓存与认证限流。
- **联网检索**：Tavily 主搜索 + 自托管 SearXNG 兜底；网页抓取采用 `naive -> tavily` 链式策略并带 SSRF 防护与缓存。
- **2G 单机生产编排**：[deploy/docker-compose.ecs-2g.yml](deploy/docker-compose.ecs-2g.yml) 打包完整 6 容器栈（`postgres`、`redis`、`falkordb`、`graphiti`、`searxng`、`xiaolanhe`，总限额 `1540m`），适配 2 vCPU / 2 GiB 共享 ECS。
- **可选本地集成档案**：如需验证 RocketMQ 限时抢购或本地观测栈，可使用 [deploy/docker-compose.middleware.yml](deploy/docker-compose.middleware.yml) 与 [deploy/docker-compose.observability.yml](deploy/docker-compose.observability.yml)。详细存储边界见 [ARCHITECTURE.md](ARCHITECTURE.md)。

## 本地启动

### 方式一：一键运行 6 容器整栈（推荐，与 ECS 一致）

```bash
cp deploy/ecs-2g.env.example deploy/ecs-2g.env
# 填入真实 DashScope / Tavily API Key、Graphiti 内部密钥与强密码
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --build
```

### 方式二：宿主机运行 Go + 前端开发服务器

1. 准备 Go 1.23+、Node 22+、Docker 以及兼容 OpenAI API 的模型（默认 DashScope）。
2. 复制环境变量模板并填入本地配置：

```bash
test -e .env || cp .env.example .env
# 编辑 .env，确认 PostgreSQL 17、Redis、AI API Key 与 Graphiti 侧车凭据
set -a
. ./.env
set +a
```

3. 启动本地 PostgreSQL 17（`pgvector/pgvector:pg17`）+ Redis 7.4（`deploy/docker-compose.middleware.yml` 同时包含可选 RocketMQ）：

```bash
make middleware-config
make middleware-up
```

4. 启动后端（默认监听 `:8088`）与 React 开发服务器：

```bash
go run ./cmd/xiaolanhe
# 另一终端启动前端开发模式
npm --prefix frontend/xiaolanhe-web run dev
```

生产 Docker 镜像会自动构建 React 静态产物并由 Go 服务直接托管。

## 主要接口

- **健康与指标**：`GET /healthz`、`GET /readyz`；`GET /metrics`（仅在配置 `XLH_METRICS_TOKEN` 时注册，要求独立 `Authorization: Bearer <token>` 运维凭证）。
- **账号与画像**：`/api/auth/*`、`GET /api/me`、`PUT /api/account/profile`、`PUT /api/account/password`、`/api/account/sessions/*`、`GET/PUT/DELETE /api/me/assistant-profile`。
- **游戏与社区**：`/api/games/*`、`/api/community/posts/*`、`POST/PUT /api/community/channels/*`、`/api/community/topics/*`。
- **AI 游戏助手与公开知识检索**：`POST /api/chat/message`、`POST /api/chat/stream`、`POST /api/chat/feedback`、`POST /api/chat/title`、`GET /api/knowledge/search`。
- **管理后台（`admin` 角色 + 写接口同源校验）**：
  - 运营看板：`GET /api/admin/ops/overview`
  - 技术观测：`GET /api/admin/observability/{overview,logs,traces,traces/:traceId}`
  - 知识库与图谱管理：`GET /api/knowledge/graph`（支持 `gameCode` 与 `includeHistorical`）、`GET /api/knowledge/graph/labels`（支持 `gameCode`）、`POST /api/knowledge/documents`、`GET /api/admin/knowledge/tracks/:trackId`、`GET /api/admin/knowledge/documents`、`DELETE /api/admin/knowledge/documents/:documentId`
  - 社区配置与治理：`POST /api/admin/community/channels`、`PUT /api/admin/community/channels/:id`、`PUT /api/admin/community/topic-presets`、`PUT /api/admin/community/posts/:id/{status,flags}`、`PUT /api/admin/community/comments/:id/status`
- **保留后端但未在前台/后台 UI 暴露的可选交易接口**：`/api/deals`、`/api/coupons/*`、`/api/orders/*`、`/api/flash-sales/*`（后端完整保留，`XLH_FLASH_SALE_ENABLED` 默认关闭）。

## 验证与发布

[统一工作流](.github/workflows/deploy-ecs.yml) 在 PR 上运行轻量检查；推送至 `master` 或手动触发时，检查通过后自动构建镜像、推送至阿里云 ACR，并同步 Compose 与 Graphiti 侧车到杭州 ECS（先校验 Graphiti `:9622/health` 并在异常时自动回滚，再滚动主应用校验 `/healthz` 与 `/readyz`）。

在开发分支上复现 PR 检查：

```bash
npm --prefix frontend/xiaolanhe-web ci
make pr-check BASE_REF=origin/master
```

更多本地验证、数据库实测与静态检查见 [验证指南](docs/guidance/local-verification.md)：

```bash
make postgres-static
make graphiti-static
make verify
make ci BASE_REF=origin/master
```

`make eval` 运行固定 transcript 上的离线确定性门禁（`cmd/eval-assistant`），不调用真实模型也不产生费用。部署拓扑、备份恢复与安全基线见 [`docs/guidance/public-deployment.md`](docs/guidance/public-deployment.md)。
