# 开源与业界做法调研

2026-12-24 网页检索。除 LightRAG 部分已对照线上 1.5.7 源码核实外，其余条目来自检索摘要，未逐篇精读原文，仅作方向参考。

## 检索预算

- LightRAG 文档与社区说明：实体预算 + 关系预算应小于总预算，正文用剩余预算；正文为空时的常见修法是调整这三项。
  已由线上源码 operate.py L5793-L5795 核实。
- LightRAG 支持重排序模型（rerank），线上未启用。

## 实体消歧与别名合并

|做法|代表|要点|
|---|---|---|
|抽取提示约束命名|各方案通用|降低但不消除拆分|
|归一后精确匹配合并|Microsoft GraphRAG 按 title、type 分组；Graphiti 第一层精确或归一匹配|确定、零成本，只处理写法差异|
|程序找候选 + LLM 判断|Graphiti（Zep）：精确、模糊、向量与 BM25 经 RRF 找候选，LLM 只做判定|处理真同义，成本高、有随机性|
|相似度阈值自动合并|Neo4j LLM Graph Builder（DUPLICATE_SCORE_VALUE 0.97、DUPLICATE_TEXT_DISTANCE 5）|简单，误合并风险高|
|加同义边不合并|HippoRAG|LightRAG 无该结构|
|本体约束对齐|蚂蚁 KAG / OpenSPG|需整体换架构|
|事后调用合并接口|LightRAG merge_entities，官方说明用于抽取后清理重复与名称变体|1.5.7 已提供 HTTP 接口|

LightRAG 社区讨论（issue #1657 等）同时强调反向风险：同名不同义的实体不应被合并。

## 参考位置

- LightRAG：https://github.com/HKUDS/LightRAG （lightrag-hku 1.5.7）
- Graphiti：https://github.com/getzep/graphiti 与 Zep 技术博客
- Microsoft GraphRAG：https://github.com/microsoft/graphrag
- Neo4j LLM Graph Builder：https://github.com/neo4j-labs/llm-graph-builder
- HippoRAG：https://github.com/OSU-NLP-Group/HippoRAG
- KAG / OpenSPG：https://github.com/OpenSPG/KAG
