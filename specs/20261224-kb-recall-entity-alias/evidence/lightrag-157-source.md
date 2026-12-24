# LightRAG 1.5.7 源码与接口摘录

来源：线上 deploy-lightrag-1 容器内 `pip show lightrag-hku` 为 1.5.7，
路径 /usr/local/lib/python3.12/site-packages/lightrag。2026-12-24 只读查看。

## 默认值（constants.py L57-L61）

- DEFAULT_TOP_K = 40，DEFAULT_CHUNK_TOP_K = 20
- DEFAULT_MAX_ENTITY_TOKENS = 6000
- DEFAULT_MAX_RELATION_TOKENS = 8000
- DEFAULT_MAX_TOTAL_TOKENS = 30000

base.py L122-L132 中 QueryParam 的 max_entity_tokens、max_relation_tokens、max_total_tokens 分别取上述默认，可由请求覆盖。
容器环境未设置这几项，RERANK_BINDING=null。

## 正文预算（operate.py L5793-L5795）

```
buffer_tokens = 200  # reserved for reference list and safety buffer
available_chunk_tokens = max_total_tokens - (
    sys_prompt_tokens + kg_context_tokens + query_tokens + buffer_tokens
```

正文只能使用总预算扣除图谱上下文后的剩余部分。应用传入总预算 12000，而实体与关系默认上限合计 14000，
图谱上下文较多时正文预算为 0。

## 图谱接口（api/routers/graph_routes.py）

- GET /graph/label/list：返回全部实体名，线上返回 1750 个。
- GET /graphs?label=&max_depth=&max_nodes=：返回起点节点及属性，含 entity_id、file_path（多来源以 `<SEP>` 连接）、description。
- POST /graph/entities/merge（L694 起）：请求体 entities_to_change、entity_to_change_into。
  先 `check_pipeline_busy_or_raise`，再执行 amerge_entities：删除源实体，把关系转移到目标，合并重复关系，
  更新实体与关系向量，并合并实体、关系的分块跟踪。目标不存在时新建。文档注明“不可撤销，合并前须核对实体名”。
