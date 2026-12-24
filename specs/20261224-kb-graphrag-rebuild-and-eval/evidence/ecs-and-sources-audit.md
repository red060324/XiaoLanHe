# 现网 ECS LightRAG 实库、15 数据源实测与开源评测标准审计证据

审计时间：2026-12-24（基线提交 `0668c1d3105c4e9fdc4c75d7b605757cdb4c0b41`）

## 1. 现网 ECS `lightrag` 实库状态

- `lightrag_doc_status`：`processed = 36` 份文档，`total_chunks = 48`，`avg_len = 1989` 字符，全部为 Steam 商店简介、硬件配置表及促销/周边公告（如冬季特卖、亚历山大键帽、`Hades` 艺术展、`Balatro` 黑胶）。
- `lightrag_vdb_*`：`566` 实体 / `664` 关系 / `48` chunks，每条记录均携带 `file_path`（当前为无游戏归属的 `xlh-<64hex>.txt`）。
- 度中心度 Top 25 噪声枢纽：`推荐配置(22)`、`最低配置(17)`、`统配置要求(16，chunk 截断碎词)`、`PC(16)`、`Windows 10(15)`、`Steam(15)`、`系统配置要求(13)`、`Alexander, Warrior Jar Artisan Keycap(11)`；双语割裂：`Hollow Knight(14)` vs `空洞骑士(13)`；URL 污染实体：`https://store.steampowered.com/app/2358720/`。

## 2. ECS `deploy-lightrag-1`（`lightrag-hku==1.5.7`）源码校验

- `LightRAG.__post_init__` 明确拒绝废弃环境变量 `ENTITY_TYPES`（若设置会直接 `SystemExit`）。
- 官方扩展配置为 `ENTITY_TYPE_PROMPT_FILE` 指向 YAML 文件（`lightrag/prompt.py:752-855`），须同时提供三个非空字段：`entity_types_guidance`（string）、`entity_extraction_examples`（list[str]）与 `entity_extraction_json_examples`（list[str]）。
- 服务器配置支持 `CHUNK_SIZE`（默认 `1200`）与 `CHUNK_OVERLAP_SIZE`（默认 `100`）。

## 3. 15 个公开游戏数据源与模拟抓取对比

- **MediaWiki API 可用（HTTP 200）**：
  - `bg3.wiki/w/api.php?action=parse`：`Classes` 11,460 chars / 19 节；
  - `eldenring.wiki.gg/api.php?action=parse`：`Malenia, Blade of Miquella` 11,096 chars / 15 节（直抓 HTML 含 30.6% 导航与广告噪声）；
  - `blackmythwukong.fandom.com/api.php?action=parse`：`Staff Stances` 6,814 chars / 8 节（直抓 HTML 返回 403）；
  - `cyberpunk.fandom.com/api.php?action=parse`：`Cyberware` 14,750 chars / 14 节（直抓 HTML 返回 403）；
  - `hades.wiki.gg/api.php`、`apexlegends.wiki.gg/api.php`、`hollowknight.fandom.com/api.php` 均返回 HTTP 200；
  - `zh.wikipedia.org/w/api.php?action=query&prop=extracts` 成功时返回 6k~7k 中文纯文本，间歇连接重置，仅作中文辅助。
- **不可靠/反爬源**：`wiki.biligame.com`（BWIKI）内容接口返回 `HTTP 567`；`*.huijiwiki.com` 返回 `HTTP 403`；Steam 社区 Guides 顶部充斥 MOD 合集与互动地图水帖。

## 4. 开源 RAG & GraphRAG 评测标准

- **RAGAS**：`Context Precision`、`Context Recall`、`Context Entity Recall`、`Faithfulness`、`Answer Relevancy`。
- **Microsoft GraphRAG / LightRAG 官方评测**：`Comprehensiveness`、`Diversity`、`Empowerment`、`Directness`。
- **公开基准参考**：`GraphRAG-Bench`（构建→检索→生成全链路多跳推理）、`MultiHop-RAG`（跨实体/跨文档多跳关联）、`CRAG`（噪声/缺失证据鲁棒性）、`RAGBench (TRACe)`（可解释检索-生成诊断）。
