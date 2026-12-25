# LightRAG 1.5.7 JSON 抽取模式与线上偏好评测基线

2026-12-24 线上只读查验。

## 1. LightRAG 1.5.7 `ENTITY_EXTRACTION_USE_JSON`

源码位置：`/usr/local/lib/python3.12/site-packages/lightrag/`（`lightrag-hku 1.5.7`）。
- `lightrag.py#L743-L750`：`entity_extraction_use_json` 默认读取环境变量 `ENTITY_EXTRACTION_USE_JSON`（默认 `"false"`），注释建议 `Set ENTITY_EXTRACTION_USE_JSON=true in .env to enable`。
- `operate.py#L3989,L4013-L4015,L4189`：启用后向 LLM 传入 `response_format={"type": "json_object"}`，并使用 `entity_types_game.yaml` 中的 `entity_extraction_json_examples`。
- **DashScope 兼容性实测（2026-12-25 线上容器只读探测，未写库/未改图）**：
  - 在 `deploy-lightrag-1` 内读取现网环境变量 `LLM_MODEL=qwen3.8-flash`、`LLM_BINDING_HOST=https://dashscope.aliyuncs.com/compatible-mode/v1`、`OPENAI_LLM_EXTRA_BODY={"enable_thinking": false}`，发送单次只读 `/chat/completions`（带 `response_format={"type": "json_object"}`）：返回 HTTP 200 且 `json.loads` 解析为合法 JSON 对象（`valid_json=True`）。
  - 核查 LightRAG 1.5.7 内置 `PROMPTS["entity_extraction_json_system_prompt"]`（长度 5,513 字符）：已包含 `"json"` 关键字（满足 DashScope `json_object` 模式前置校验），且 `entity_extraction_json_examples` 结构可被 `entity_types_game.yaml` 覆盖。

## 2. 现有偏好评测线上实测与空集 Precision 边界（`eval_run_item`, `run_id=24`）

|题号|通过|模型实际输出 `addGenres`|`ExpectedGenres`|`genreRecall`|`genrePrecision`|
|---|---|---|---|---:|---:|
|golden-pref-01|true|`["roguelike", "action"]`|`["roguelike"]`|1.0|0.5|
|golden-pref-02|true|`["co-op"]`（`addDisliked=["horror"]`）|`[]`|1.0|1.0|
|golden-pref-03|true|`["rpg", "soulslike"]`|`["rpg"]`|1.0|0.5|
|golden-pref-04|true|`null`（零增量）|`[]`|1.0|1.0|

说明：
- `golden-pref-01` 对话明确含“肉鸽和动作类”，`golden-pref-03` 明确含“大型 RPG 和魂类”，模型抽取准确但旧黄金题 `ExpectedGenres` 仅写了一项。因此新增 `MinPrecision` 门槛必须默认为 0（不破坏既有 4 道 `golden-pref-*` 历史口径），仅在新 `cap-pref-*` 能力题中显式启用。
- `golden-pref-02` 的 `ExpectedGenres=[]` 而模型实际输出 `addGenres=["co-op"]`，但 `genrePrecision` 仍记为 `1.0`，根因是 `computeSetMetrics`（`internal/admineval/usecase/service.go#L1178-L1211`）在 `len(expSet) == 0` 时无条件返回 `(1.0, 1.0)` 而未检查 `len(actSet) > 0`。对 `MinPrecision > 0` 的新能力题必须按真实空期望精确度（`len(expSet)==0 && len(actSet)>0 => precision=0.0, recall=1.0`）或显式校验处理，同时保证 `MinPrecision == 0` 的既有 `golden-pref-02` 判定仍为 PASS。
