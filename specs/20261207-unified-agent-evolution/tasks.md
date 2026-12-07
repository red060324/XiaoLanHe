# Tasks

实施严格按 **Phase 1 → Phase 2 → Phase 3** 三阶段顺序推进，每完成一个阶段先跑通对应单测与 `make verify` 门禁后再进入下一阶段。

## Phase 1: 必选 Redis 基础设施、统一四级编排、目录含价消歧与真实引用

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | 提炼顶层必选 `RedisConfig`（承接 `XLH_REDIS_URL` / `XLH_REDIS_ALLOW_INSECURE` / `XLH_REDIS_KEY_PREFIX`），接入启动强校验与 `/readyz` 并发探针；在 `.hooks/check-architecture.sh` 禁止 `usecase/entity` 导入 `go-redis` | AC2 | `go test ./internal/config/... ./cmd/xiaolanhe/...` & `make architecture` PASS |
| T2 | PRE_MERGE | DONE | 新增向后兼容 MySQL 迁移为 `game` 表添加 `platforms` 与 `aliases` JSON 数组列；在 `internal/catalog` 实现精确/别名/编辑距离模糊消歧排序与批量含价（`Editions + Prices + Platforms + Owned`）读取能力 | AC6, AC8 | `go test ./migrations/mysql/... ./internal/catalog/...` PASS |
| T3 | PRE_MERGE | DONE | 扩展领域契约（`Tier`、`TriageDecision`、`EffectiveConstraints`、统一 `requiredFacets` 并集 ≤ 8 校验）与 Skill v2 定义，实现 `TriageAndPlanNode` 及其确定性回退标记 | AC1, AC3, AC8, AC11 | `go test ./internal/assistant/entity/... ./internal/assistant/agent/eino/...` PASS |
| T4 | PRE_MERGE | DONE | 实现 `errgroup` 并行多源检索执行器（独立超时、`partial` 降级、联网搜索三类触发条件边界）与 Go 确定性推荐 `ConstraintEngine`（剔除已购/超硬预算/平台不符项） | AC6, AC7, AC8 | `go test -race ./internal/assistant/usecase/...` PASS |
| T5 | PRE_MERGE | DONE | 实现 `Evidence.ID` 全链路透传、内联 `[ev_id]` 解析校验器与流式真实尾注渲染器；在 `cmd/xiaolanhe/main.go` 移除 `XLH_ADVANCED_AI_ENABLED` 双轨分支与 `GameCopilot.nextAction`，完成 Phase 1 装配 | AC1, AC10 | `go test ./internal/... ./cmd/... ./migrations/...` & `make fmt-check vet eval hooks architecture mysql-static` PASS |

## Phase 2: 三级记忆（Redis + MySQL）、无断层滑窗压缩与用户可控自动记忆开关

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T6 | PRE_MERGE | DONE | 实现 Redis L1 会话工作态（`activeGameSlug`、`pendingDisambiguation`、会话临时约束覆盖）与 L2 热会话窗口缓存仓库；优化 MySQL `ConversationStore` 读取 `id > summary_through_message_id` 全量未压缩窗口并消除常规路径 `FOR UPDATE` 锁 | AC2, AC3, AC4, AC6 | `go test -race ./internal/usecase/... ./internal/adapter/mysql/... ./internal/assistant/...` PASS |
| T7 | PRE_MERGE | DONE | 将流式 `EOF` 与摘要刷新解耦为进程内按 `session_id` 合并的有界异步队列 + Redis 租约锁；实现双阈值（条数/字符）触发的四段结构化摘要压缩与乐观水位 CAS 回写 | AC4 | `go test -race ./internal/usecase/... ./internal/assistant/usecase/...` PASS |
| T8 | PRE_MERGE | DONE | 扩展 `player_profile` `$.assistant` 存储、Redis 画像缓存及 HTTP 接口：新增 `autoMemoryEnabled`（默认 `false`）、关闭时冻结保留 `inferredPreferences` 语义与 `DELETE /api/me/assistant-profile/inferred` 接口 | AC3, AC5 | `go test -race ./internal/assistant/... ./cmd/xiaolanhe/...` PASS |
| T9 | PRE_MERGE | DONE | 更新 React `AccountSettings` 与前端 API 客户端：新增“允许从对话自动学习偏好（默认关闭）”开关、冻结状态提示、已提炼标签展示与独立“清空自动记忆”按钮及 Vitest 测试 | AC5, AC12 | `make web-test` & `make web-build` PASS |

## Phase 3: 受限补查 Agent、异步画像提炼、全链路追踪与 60 题真实执行评测

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T10 | PRE_MERGE | DONE | 在知识检索边界实现 LightRAG `chunk / entity / relationship` 配额保底重排与补丁版本核验（`versionStatus`）；实现首轮缺侧面时的 1 步受限 `CorrectiveReplanAgent` 及 `MissingFacets` 向 `SynthesisNode` 的诚实透传 | AC7, AC8, AC9 | `go test -race ./internal/knowledge/repository/lightrag/... ./internal/assistant/repository/lightrag/... ./internal/assistant/agent/eino/... ./internal/assistant/usecase/...` PASS |
| T11 | PRE_MERGE | DONE | 实现 `PreferenceExtractorNode` 后台异步提炼任务：严格校验 `userID > 0 && autoMemoryEnabled == true`（事务落盘前二次校验开关防竞态），仅更新 `inferredPreferences` 并刷新缓存 | AC3, AC5 | `go test -race ./internal/assistant/... ./cmd/xiaolanhe/...` PASS |
| T12 | PRE_MERGE | DONE | 贯通 `X-Request-Id` 响应头与 `request_id + run_id` 步骤结构化事件，补齐 TTFT、各源耗时、缓存命中与回退原因低基数 Prometheus 指标及脱敏断言测试 | AC11 | `go test -race ./internal/platform/httpx/... ./internal/platform/metrics/... ./internal/assistant/usecase/...` PASS |
| T13 | PRE_MERGE | DONE | 重构 `internal/assistant/eval` 与 `cmd/eval-assistant` 为真实驱动编排管线的回放评测器，补齐覆盖 60 题黄金种子契约（含跨窗口更正、模糊查价、硬约束零违约、新旧补丁、自动记忆开关隔离）的评测套件 | AC12 | `go test -race ./internal/assistant/eval/...` & `make eval` (60/60 replay + fixture) PASS |
| T14 | PRE_MERGE | DONE | 同步更新 `ARCHITECTURE.md`、部署/配置示例文档，运行完整 `make ci` 门禁并产出 `specs/20261207-unified-agent-evolution/report.md` | AC1, AC2, AC12 | `make fmt-check vet eval web-test web-build hooks architecture spec-drift mysql-static` & `report.md` PASS |
| T15 | ROLLOUT | TODO | 在隔离本地/准生产容器栈（MySQL 8.4 + Redis 7.4 + LightRAG 1.5.7 + Milvus 2.6.11）执行 `make integration-live` 与授权后的真实外部模型 60 题端到端冒烟对比，记录首字延迟 P50/P95 与质量指标 | AC1, AC6, AC9, AC12 | 真实环境执行日志与 `report.md` 附录 |
| T16 | FOLLOW_UP | TODO | 当单实例进程内异步记忆队列在多副本水平扩容下需要跨实例合并调度时，迁移至独立分布式任务队列并接入 OpenTelemetry Exporter |  | Trigger: 应用扩展至 ≥2 个无状态 Go 副本时；Owner: red060324 |

Statuses: `TODO`, `IN_PROGRESS`, `DONE`, or `BLOCKED`. Every incomplete
PRE_MERGE row blocks READY.
