# 召回预算线上只读探测

2026-12-24，杭州 ECS，LightRAG 1.5.7，workspace xiaolanhe_v1，28 份文档重建后。
在 LightRAG 容器内调用 POST /query/data，载荷与应用一致（top_k=20、chunk_top_k=12、include_references=true，
查询末尾追加 `Game-Code: <slug>`），不写入任何数据。

脚本（见 `probe-scripts.md`）完整复现应用链路与评测规则：
- 客户端：`normalizeEvidence`（`client.go#L1672-L1755`），2000-rune 截断、去重、正文 16 / 关系 8 / 实体 8 配额并回填至 32。
- 知识服务：`filterEvidenceByGameCode`（`service.go#L103-L157`），冲突剔除、同游戏优先、无归属其次，再按各题 `KBLimit`（kb-01..08 为 5，kb-09..12 为 6）截断。
- 评测判定（`admineval/usecase/service.go#L826` & `golden/cases.go#L201-L426`）：`hits >= MinHits`、`ExpectedKeywords == 1.0`、`ExpectedEntities >= 0.8`、`ForbiddenKeywords == 0`、`crossGameLeakCount == 0`。

## 四组预算对照（完整 12 题）

|配置（ent/rel/total）|通过|01 mix|06 hybrid|07 mix|10 mix|其余 8 题|kw / forb / leak|
|---|---:|---|---|---|---|---|---|
|现状（默认 6k/8k，总 12k）|10/12|rawC=0 ent=0.25 rrrrr 失败|rawC=5 ccccc|rawC=2 ent=0.50 ccrrr 失败|rawC=6 cccccc|全过，全正文|kw=1.0 forb=0 leak=0|
|3000 / 3000 / 12000|12/12|rawC=6 ent=1.00 cccrr|rawC=6 ccccr（正文减 1）|rawC=6 ent=1.00 ccccc|rawC=7 ccccrr（正文减 2）|全过，全正文|kw=1.0 forb=0 leak=0|
|4000 / 4000 / 20000|12/12|rawC=12 ent=1.00 ccccc|rawC=12 ccccc|rawC=12 ent=1.00 ccccc|rawC=12 cccccc|全过，全正文|kw=1.0 forb=0 leak=0|
|6000 / 8000 / 30000|12/12|rawC=12 ent=1.00 ccccc|rawC=12 ccccc|rawC=12 ent=1.00 ccccc|rawC=12 cccccc|全过，全正文|kw=1.0 forb=0 leak=0|

说明：
- `3k/3k/12k` 虽然 12 题通过，但因 `rawC` 只有 6–7 且混入 1–2 段他游戏正文，过滤后 `kb-06`、`kb-10` 前 5/6 条里的正文分别掉为 4 条，且图谱上下文从 51 实体 / 89 关系缩减为 29 / 50。
- `/query/data` 只返回检索上下文，不调用答案生成 LLM。`6000/8000/30000` 为 LightRAG 1.5.7 默认值，显式传入后对共享此入口的助手主链路（`assistant/repository/lightrag/search.go#L40`）零图谱削减，同时为正文保留约 15,000 token，使全部 12 题稳定返回 11–12 段正文且无任何回归。

## 延迟与响应体大小实测（kb-01）

|配置|耗时 (ms)|响应大小 (bytes)|实体数|关系数|正文段数|
|---|---:|---:|---:|---:|---:|
|现状（12k）|468|73,916|51|89|0|
|3k/3k/12k|492|57,727|29|50|6|
|4k/4k/20k|552|88,592|40|68|12|
|6k/8k/30k|480|104,872|51|89|12|

`client.go#L30` 的 `maxResponseBytes` 上限为 2 MiB（2,097,152 bytes），`6k/8k/30k` 约占 5%。

## 反证与 kb-07 过滤核对

- 对照“仅轮转应用侧排序、不改预算”：kb-01 仍为 0 段正文、实体覆盖 0.75（低于 0.8 门槛），排除纯排序修法。
- kb-07 现状下过滤前正文 2 段、过滤后仍 2 段，“进阶”只出现在过滤后第 6 位实体（被前 5 截断），排除游戏过滤误删正文。
- 边界：本探测为 Python 复现脚本而非应用二进制本身，且 LightRAG 关键词提取可能命中 LLM 缓存；最终验收须在部署后由应用容器内 `eval-live` 连续两轮实跑 12 题（含 Judge）确认。
