# Graphiti 1.0.1 + FalkorDB 杭州 2G ECS 实测基准记录

- 实测日期：2026-12-25（隔离临时容器 `--network poc-graphiti-net`，测完已全部清除）
- 宿主机：杭州 2 vCPU / 2 GiB ECS（与生产 5 容器并跑，生产容器全程 `restarts=0`、`oom=false`）
- 软件版本：`graphiti-core==1.0.1`、`falkordb==1.8.2`、`falkordb/falkordb-server:latest`（无前端 Browser UI）
- 模型配置：LLM `qwen3.8-flash`，Embedding `qwen3.7-text-embedding-flash`（1024 维），Reranker `qwen3-rerank`
- 实测语料：取自生产 `lightrag` 库的 2 篇真实跨游戏同名冲突中文攻略：
  - `slay_the_spire`：`《杀戮尖塔》静默猎手职业机制与构筑`（含 `催化剂（Catalyst）`、`幽灵形态（Wraith Form）`、`周密计划`、`爆发`、`有毒烟雾`）
  - `apex_legends`：`《Apex 英雄》五大传奇职业定位与团队被动技能体系`（含 `催化剂（Catalyst）`、`恶灵（Wraith）`、`控制位`）

## 1. 内存实测（Docker Cgroup RSS）

| 阶段 | `poc-falkordb`（200m 限额） | `poc-graphiti-py`（300m 限额） | 宿主机 `available` |
|---|---:|---:|---:|
| 空载 | `17.25 MiB` (8.62%) | `50.0 MiB` (16.67%) | `~972 MiB` |
| 入库峰值 | `10.74 MiB` (5.37%) | `102.7 MiB` (34.24%) | — |
| 入库 2 图 44 实体 / 35 边后 | `18.45 MiB` (9.23%) | `5.98 MiB`（脚本退出后） | `1,089 MiB` |

## 2. `qwen3.8-flash` 兼容性与入库耗时

### 2.1 `enable_thinking` 对照
- 默认（`extra_body=None`）：单次简单抽取耗时 `14.58s`，`completion_tokens=1,580`（含 `1,634` 字符思考链）；直接导致单章 `add_episode` 超 5 分钟超时。
- 关闭思考（`extra_body={"enable_thinking": False}`）：同题耗时 `4.74s`，`completion_tokens=528`（`reasoning_len=0`），**提速 3.1 倍、输出 Token 省 67%**。

### 2.2 `structured_output_mode` 对照
- `json_object` 模式：50 次调用中 49 次通过，第 50 次（补丁 `EdgeDuplicate`）将 JSON Schema 定义原样回吐（`{'properties': {'duplicate_facts': ...}}`）触发 Pydantic `ValidationError`。
- `json_schema` 模式（DashScope 原生支持）：Test 4B 补丁入库 8/8 次 LLM 调用 100% 通过，零报错，耗时 `13.12s`。

### 2.3 逐章入库明细（`enable_thinking=False`）

| Episode | `group_id` | 字符数 | 耗时 (s) | LLM 调用数 | Prompt Tokens | Comp Tokens | 产出实体 / 边 |
|---|---|---:|---:|---:|---:|---:|---|
| `sts_silent_cards` | `slay_the_spire` | 752 | 14.95 | 11 | 11,824 | 1,698 | 10 / 9 |
| `sts_silent_synergy` | `slay_the_spire` | 1,397 | 32.85 | 15 | 26,346 | 3,943 | 24 / 11 |
| `apex_classes_controller` | `apex_legends` | 1,524 | 21.21 | 18 | 18,347 | 2,761 | 17 / 16 |
| `sts_patch_2_4_json_schema` | `slay_the_spire` | 139 | 13.12 | 8 | 14,768 | 1,261 | 7 / 9 |

## 3. 物理隔离与检索实测

- **物理分图证据**：`GRAPH.LIST = ['default_db', 'slay_the_spire', 'apex_legends']`。
  - `slay_the_spire`：`27` 实体 / `19` 边，含 `催化剂(Catalyst)`、`幽灵形态 (Wraith Form)`，0 条 Apex 数据。
  - `apex_legends`：`17` 实体 / `16` 边，含 `催化剂 (Catalyst)`、`恶灵 (Wraith)`，0 条杀戮尖塔数据。
- **检索性能与隔离（`cap-kb-04`：`杀戮尖塔静默猎手让持续毒素层数翻倍的核心卡牌与保留联动策略`）**：
  - `STS_HYBRID_RRF`：**`152 ms`**，`has_催化剂=True`，`has_周密计划=True`，`apex_leak=False`。
  - `STS_HYBRID_QWEN3_RERANK`：**`479 ms`**（含 `qwen3-rerank` ~234 ms），Top 分数 `0.8959 / 0.8856`，`has_催化剂=True`，`has_周密计划=True`，`apex_leak=False`。
  - `STS_VECTOR_ONLY`：**`147 ms`**，召回与 Hybrid 一致。
  - `APEX_HYBRID_QWEN3_RERANK`（反查 Apex 催化剂）：**`448 ms`**，Top1 `催化剂（Catalyst）是控制位（Controller）的代表传奇之一`（`0.776`），0 条杀戮尖塔泄露。

## 4. FalkorDB 中文 BM25 缺陷实测（反例）

- `STS_BM25_ONLY_RAW_ZH`（中文整句）：`3 ms`，**`edges=0, nodes=0`**。
- `STS_BM25_ONLY_JIEBA`（查询侧 `jieba` 分词）：`2 ms`，**`edges=0, nodes=0`**。
- 直接调用 `db.idx.fulltext.queryNodes` / `queryRelationships`：
  - `'中毒'`（出现在 5+ 条事实中）：**`nodes=0, rels=0`**。
  - `'静默猎手'`：`nodes=1`（因括号前空格巧合切分），**`rels=0`**。
  - `'Catalyst'`（英文）：`nodes=3, rels=2`；`'Burst'`（英文）：`nodes=2, rels=1`。
- **结论**：FalkorDB 默认英文分词器导致中文全文索引失效；若不在图谱中污染原文加空格，必须在 PG 侧保留章节原文并用 `pg_trgm` / 中文关键词召回补齐精确词通道。

## 5. 双时态补丁自动失效实测（Test 4B, `json_schema`）

写入 2026-12-26 生效补丁（`有毒烟雾` 2 层→3 层、`催化剂` 移出静默猎手卡池）后，Cypher 核对结果：
- 旧边 `静默猎手 -[HAS_CORE_CARD]-> 有毒烟雾`（每回合施加 2 层中毒）：自动标记 `invalid_at = 2026-12-26T00:00:00+00:00`。
- 旧边 `周密计划 -[SYNERGIZES_WITH]-> 催化剂`、`催化剂 -[CORE_COMPONENT_OF]-> 静默猎手`：自动标记 `invalid_at = 2026-12-26T00:00:00+00:00`。
- 未受影响边 `有毒烟雾 -[CORE_COMPONENT_OF]-> 静默猎手`（中毒流核心组件）：准确保持 `invalid_at = None`。
- 新补丁边（`BUFFED` 3 层中毒 / `REMOVED_FROM_POOL`）：`valid_at = 2026-12-26T00:00:00+00:00`，`invalid_at = None`。
