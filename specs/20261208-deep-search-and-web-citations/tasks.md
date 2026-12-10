# Tasks

实施按 **Phase 1 → Phase 2 → Phase 3** 顺序推进，每个阶段均通过单元/竞态测试后再进入下一阶段。

## Phase 1: Agent 全量参数调优、火山方舟搜索双驱动与 `naive -> ark` 两层网页抓取

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | 升级 `internal/config`、`.env.example` 与 `cmd/xiaolanhe/main.go`：落地全套科学参数默认值（温度分离 `0.0/0.35`、在线 `LightRAG` 超时 `6s` 与启动 `15s` 拆分、普通预算 `30s/4/8` 与深搜预算 `75s/12/20` 拆分、短期窗口 `10` 条与压缩阈值 `8000`、异步记忆 `JobTimeout=25s` & `LeaseTTL=45s`）及完备配置校验 | AC1, AC4, AC6 | `go test -race ./internal/config/... ./internal/assistant/usecase/... ./cmd/xiaolanhe/...` |
| T2 | PRE_MERGE | DONE | 扩展 `WebSearchItem` 与 `SearchWithLimit`，实现火山方舟 `POST /responses` (`web_search`) 适配器、`SearXNG` 参数化条数及 `auto` 自动故障降级路由器 | AC1, AC6 | `go test -race ./internal/adapter/websearch/... ./internal/usecase/...` |
| T3 | PRE_MERGE | DONE | 实现 `internal/adapter/webfetch`：公网 URL/DNS/Dial SSRF 防护器、纯 Go `naive` Readability+Markdown 提取器（`4s`、`>=250` 字与反爬壳识别）、火山方舟 `web_fetch` 第二棒提取器（`8s`）与 `XLH_CRAWLER_IMPLS="naive,ark"` 责任链，并新增轻量 `deploy/docker-compose.search.yml`（本地可选 `searxng`）与 `ARCHITECTURE.md` 更新 | AC2, AC6 | `go test -race ./internal/adapter/webfetch/...` |

## Phase 2: `T4_DEEP_SEARCH` 多轮循环、大页自适应摘录、流式角标重编号与 SSE 持久化

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T4 | PRE_MERGE | DONE | 实现 `DeepSearchExecutor`：支持 `deepSearch=true` 触发最多 3 轮并行检索 + 搜索结果白名单内最多 6 页并发精读（跨轮 URL 去重、两层失败退回搜索摘要、`<=7000` 字直通 / `7001..50000` 字按子问题定向摘录至 `~2500` 字）与实时 `ProgressEvent` 回调 | AC2, AC3, AC5 | `go test -race ./internal/assistant/...` |
| T5 | PRE_MERGE | DONE | 实现流式无阻塞 `[ev_X] -> [1]..[K]` 在线角标重编号状态机（跨 chunk 切分安全、剥离伪造 `[ev_99]`、仅提取真实引用）与结构化 `Citation` 元数据构建器，替换旧硬编码末尾 `citationSuffix` | AC5 | `go test -race ./internal/usecase/... ./internal/assistant/entity/... ./internal/adapter/eino/...` |
| T6 | PRE_MERGE | DONE | 升级 `internal/usecase/chat.go`、`internal/adapter/mysql/conversation.go`、`internal/presenter/chat.go`、`internal/entry/http.go` 与 `internal/platform/metrics`：支持 `deepSearch` 请求字段、SSE 实时 `event: progress` 与 `event: citations` 下发、`conversation_message.metadata` JSON 持久化读写及低基数 Prometheus 指标 | AC3, AC5, AC6 | `go test -race ./internal/entry/... ./internal/usecase/... ./internal/adapter/mysql/... ./internal/platform/metrics/...` |

## Phase 3: React 深度搜索/折叠轨迹/网页引用卡片 UI、回放评测与全量验收

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T7 | PRE_MERGE | DONE | 升级前端 `api.ts`、`conversationStore.ts`、`App.tsx` 与 `ChatMessageList.tsx`：新增「深度搜索」开关、气泡顶部可折叠检索轨迹组件、正文 `[1]` 悬停预览/安全跳转角标与气泡底部来源卡片栏，并补齐 Vitest 测试 | AC5 | `make web-test` & `make web-build` |
| T8 | PRE_MERGE | DONE | 扩展 `internal/assistant/eval` 回放评测套件（覆盖 Deep Search 多轮缺口闭合、超长页定向摘录、两层失败降级摘要及 `[1]..[K]` 引用零伪造），运行全量 `make ci` 并产出 `report.md` | AC1–AC6 | `make eval` (70/70) & `make ci` & `report.md` |
| T9 | ROLLOUT | DONE | 检查本机 Docker 中间件状态并执行本地端到端冒烟验证，记录实测证据至 `report.md` | AC1–AC5 | 本地全栈（`MySQL 8.4 + Redis 7.4 + 单容器 Milvus 2.6.11 + LightRAG 1.5.7 + SearXNG` + `http://localhost:8080`）`/readyz` 与 SSE 流式 `[1]` 引用冒烟通过，详见 `report.md` |

Statuses: `TODO`, `IN_PROGRESS`, `DONE`, or `BLOCKED`. Every incomplete
PRE_MERGE row blocks READY.
