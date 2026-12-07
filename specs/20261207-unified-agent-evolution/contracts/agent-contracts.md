# Internal Unified Agent & Memory Contracts

- Status: `DRAFT`
- Authoritative spec: [../spec.md](../spec.md)
- Wire scope: Go 内部有界模型节点、受限补查 Agent 与 Redis/MySQL 记忆协调层之间的强类型 JSON 契约（非公开 HTTP 接口）

所有结构化模型输出均启用严格解码（`DisallowUnknownFields`）与字节/字符上限校验；`runId`、`userId`、预算上限、工具白名单与证据 ID 均由服务端应用状态生成并校验，绝不采信模型自报身份。

## 1. Triage And Query Plan (`TriageDecision`)

```json
{
  "schemaVersion": 2,
  "tier": "T3_PLANNING",
  "intent": "game_recommendation",
  "skillId": "recommend_games",
  "skillVersion": "2.0.0",
  "responseMode": "ranked_recommendation",
  "resolvedQuery": "推荐两款 60 元以内的 Switch 双人合作动作游戏",
  "targetGameQuery": "",
  "confirmCandidateSlug": "",
  "constraintOverrides": {
    "hard": {
      "region": "CN",
      "platforms": ["switch"],
      "maxPriceMinor": 6000,
      "currency": "CNY"
    },
    "soft": {
      "genres": ["action", "co-op"]
    },
    "clearedFields": []
  },
  "units": [
    {
      "id": "q1",
      "text": "Switch 双人合作 动作游戏 推荐",
      "sources": ["catalog", "lightrag", "forum"],
      "lightragMode": "mix",
      "freshness": "stable",
      "filters": {"region": "CN", "platforms": ["switch"], "gameCode": ""},
      "requiredFacets": ["multiplayer", "platform", "price"]
    }
  ]
}
```

约束：
- `tier` 枚举固定为 `T0_DIRECT`、`T1_CATALOG_FACT`、`T2_RESEARCH`、`T3_PLANNING`；
- `T0_DIRECT` 允许 `units` 为空；`T1_CATALOG_FACT` 要求非空 `targetGameQuery` 或 `confirmCandidateSlug`；`T2_RESEARCH` 与 `T3_PLANNING` 允许 `1..4` 个唯一 `QueryUnit`，且**所有单元 `requiredFacets` 去重并集总数上限为 `8`**；
- `EffectiveConstraints` 由 Go 代码按 `本轮/L1 会话覆盖 > L3 显式设定 > L3 已开启自动记忆` 确定性合并生成，并保留每个约束字段的来源标记（`turn` / `session` / `profile_explicit` / `profile_inferred`）。

## 2. L1 Session Working State (`WorkingState`)

```json
{
  "schemaVersion": 1,
  "activeGameSlug": "hollow-knight",
  "activeGameName": "空洞骑士",
  "pendingDisambiguation": {
    "originalQuery": "黑猴豪华版多少钱",
    "intent": "catalog_price",
    "region": "CN",
    "currency": "CNY",
    "candidates": [
      {"slug": "black-myth-wukong", "name": "黑神话：悟空", "score": 0.94}
    ]
  },
  "constraintOverrides": {
    "region": "CN",
    "platforms": ["switch"],
    "maxPriceMinor": 6000,
    "currency": "CNY"
  },
  "updatedAt": "2026-12-07T08:30:00Z"
}
```

## 3. L2 Structured Rolling Summary (`StructuredSummary`)

```json
{
  "schemaVersion": 1,
  "confirmedFacts": ["玩家已确认查询《空洞骑士》国区标准版（现价 58.00 CNY）"],
  "activeConstraints": ["本会话预算上限临时调整为 60.00 CNY，平台限定 Switch（旧预算 100.00 CNY 已作废）"],
  "rejectedItems": ["dead-cells（玩家表示已经玩过）"],
  "openQuestions": []
}
```

## 4. Run-Local Evidence Record (`EvidenceRecord`)

```json
{
  "id": "ev_1",
  "source": "lightrag",
  "evidenceKind": "relationship",
  "stableKey": "xlh-9f2c...txt#rel:hornet->needle",
  "title": "战斗机制与护符搭配指南",
  "content": "快速劈砍护符可显著缩短骨钉攻击间隔...",
  "url": "",
  "gameCode": "hollow-knight",
  "patchVersion": "1.5.78",
  "versionStatus": "verified",
  "score": 0.91
}
```

约束：
- `id`（`ev_1..ev_N`）仅由服务端 `EvidenceStore` 在单次运行内签发；
- `evidenceKind` 区分 `catalog_offer`、`chunk`、`entity`、`relationship`、`forum_post`、`external_web`；
- `versionStatus` 取值为 `verified`、`unverified` 或 `not_applicable`；
- `SynthesisNode` 输出正文中的 `[ev_k]` 经服务端正则提取与 `EvidenceStore` 核对后，仅把真实引用的记录格式化进最终回答的“来源”区块。
