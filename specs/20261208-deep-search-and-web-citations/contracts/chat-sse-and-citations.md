# Contract: Chat Request, SSE Progress/Citations & Persistence

## 1. HTTP Request (`POST /api/chat/stream` & `POST /api/chat/message`)

```json
{
  "sessionId": "550e8400-e29b-41d4-a716-446655440000",
  "message": "黑神话第四章隐藏地图紫云山怎么进，有哪些容易错过的法宝和Boss？",
  "deepSearch": true
}
```

- `deepSearch` (optional `boolean`, defaults to `false`):
  - `false`: Uses standard `T0_DIRECT` .. `T3_PLANNING` low-latency adaptive routing.
  - `true`: Enters `T4_DEEP_SEARCH` bounded multi-round research & full-page reading loop.

## 2. SSE Stream Events (`POST /api/chat/stream`)

All events conform to standard `text/event-stream`. Existing `message` and `error` events remain backward compatible.

### 2.1 `event: progress` (JSON single-line payload)
Emitted in real time during retrieval and `T4_DEEP_SEARCH` rounds:

```text
event: progress
data: {"stepId":"s1","phase":"decompose","status":"done","round":0,"title":"已拆解为 3 个研究子问题","detail":"进入条件 / 支线Boss / 可收集法宝"}

event: progress
data: {"stepId":"s2","phase":"search","status":"done","round":1,"count":6,"title":"第 1 轮多源检索完成","detail":"命中 6 条候选资料"}

event: progress
data: {"stepId":"s3","phase":"read_page","status":"done","round":1,"domain":"gamersky.com","title":"精读网页正文：黑神话第四章紫云山全支线攻略"}
```

Allowed `phase` values: `decompose` | `search` | `read_page` | `evaluate` | `synthesize`.
Allowed `status` values: `running` | `done` | `degraded`.

### 2.2 `event: message` (Plaintext chunk)
Streams Markdown content tokens. Server-verified inline `[ev_X]` tokens are transformed on-the-fly into sequential 1-based markers `[1]`, `[2]`, ..., `[K]` matching the final `citations` array; unknown/fabricated `[ev_99]` markers are stripped.

### 2.3 `event: citations` (JSON array, emitted once before stream EOF when `K > 0`)

```text
event: citations
data: [{"index":1,"id":"ev_2","source":"web","title":"黑神话第四章紫云山全支线攻略","url":"https://www.gamersky.com/handbook/202408/1800000.shtml","domain":"gamersky.com","snippet":"击败碎玉池旁的黑手道人后，在盘丝洞底层再次击败他即可进入壁画开启紫云山..."},{"index":2,"id":"ev_1","source":"lightrag","title":"xlh-wukong-ch4.md","snippet":"紫云山击败毒敌大王与晦月魔君分别影响法宝绣花针获取顺序..."}]
```

- Only `http://` or `https://` public URLs (or internal `/api/...` catalog paths) are permitted in `url`.

## 3. REST Response (`POST /api/chat/message`)

```json
{
  "sessionId": "550e8400-e29b-41d4-a716-446655440000",
  "answer": "进入紫云山需要先在盘丝洞两次击败黑手道人 [1]，进入后注意优先完成靡道人与毒敌大王支线以免错过法宝绣花针 [2]。",
  "citations": [
    {
      "index": 1,
      "id": "ev_2",
      "source": "web",
      "title": "黑神话第四章紫云山全支线攻略",
      "url": "https://www.gamersky.com/handbook/202408/1800000.shtml",
      "domain": "gamersky.com",
      "snippet": "击败碎玉池旁的黑手道人后..."
    }
  ],
  "progress": [
    {
      "stepId": "s1",
      "phase": "decompose",
      "status": "done",
      "round": 0,
      "title": "已拆解为 3 个研究子问题"
    }
  ],
  "createdAt": "2026-12-08T09:30:00Z"
}
```

## 4. Storage Persistence (`conversation_message.metadata`)

Assistant messages persist structured JSON into the existing `conversation_message.metadata` column:

```json
{
  "deepSearch": true,
  "citations": [...],
  "progress": [...]
}
```

Note: `conversation_message.content` stores the clean Markdown answer (`[1]..[K]` inline markers, without duplicated raw URL footers), keeping L2 sliding-window token usage compact.
