# 开源与大厂评测及知识图谱标准调研

2026-12-24 网页检索整理（方向参考，具体实现对照本仓库代码落地）。

## 1. 公开知识图谱与抽取标准
- **W3C RDF/OWL/SHACL & Schema.org (`VideoGame`) & Wikidata**：强调规范标签 + 别名索引、有限关系谓词、以及类 SHACL 的结构合规校验（重复率、未分类占比、域隔离）。
- **LightRAG 1.5.x 官方规范**：推荐 `ENTITY_TYPE_PROMPT_FILE` 与 `ENTITY_EXTRACTION_USE_JSON=true`（结构化 JSON 抽取）。由于 LightRAG 以节点名称字符串为主键、应用前端 `GraphLabels` 仅按节点名称做子串匹配，保留官方英文在规范名 `中文(Official English)` 中可同时满足中英文检索与防止分裂。

## 2. 分节点评测指标体系
- **检索排序（BEIR）**：Recall@K、MRR（首个相关命中倒数排名）、NDCG@K。
- **RAG 质量（RAGAS / TruLens）**：Context Precision、Context Recall、Context Entity Recall、Faithfulness / Groundedness、Answer Relevancy。
- **Agent 与生产一致性（Anthropic *Demystifying Evals for AI Agents* / DeepEval / LangSmith）**：
  - 区分 **回归集（Regression，接近 100%）** 与 **能力集（Capability，保留难题驱动迭代，避免题干泄漏答案）**；
  - 区分 **`pass@k`**（至少 1 次通过的能力上限）与 **`pass^k`**（连续 k 次全过的生产一致性）；
  - 同时监控 Precision（防幻觉多抽）、Abstention（知识边界拒编）与 Over-refusal（防过度拒答）。

## 3. 开源评测工具选型对照（适配 Go 单体 + 2G ECS）
- **RAGAS（Python）**：`TestsetGenerator` 擅长基于图谱逆向合成多跳题与标准上下文，适合离线造题。
- **Promptfoo（Node CLI，YAML 驱动，语言无关）**：零侵入 Go 后端与 2G ECS，本地/CI 用 `promptfooconfig.yaml` 直连 HTTP API 跑 RAG 指标、多 Prompt 对比与红队安全测试。
- **Langfuse（自托管）**：需额外常驻服务与存储，当前 2G 内存单机 ECS 暂不引入。
