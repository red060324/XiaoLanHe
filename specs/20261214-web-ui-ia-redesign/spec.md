# Web UI Information Architecture & Community Topics Redesign Spec

## 1. Goal

Restructure XiaoLanHe's Web UI and module distribution into a cohesive **Community-First Gaming Hub + Game Library + Dual-Mode AI Copilot** experience:

1. **Community as Default Homepage (`社区`)**:
   - Landing page defaults to the Community feed (`community`), removing the bulky inline "发布帖子" form from the top of the feed.
   - Add topic filter chips (`全部`, `#攻略心得`, `#评测避坑`, `#版本讨论`, `#求助问答`, `#组队交友`, plus active custom topics) alongside game filtering.
2. **Dedicated Post Creation View (`创作 / 发布帖子`)**:
   - Prominent `+ 发布` button in the top navigation bar (and community header) navigates to a dedicated `create-post` view.
   - Supports associating a game, selecting preset topic chips, and adding custom `#话题` tags (up to 5 topics per post, 1–24 chars each), persisted in MySQL `community_post.topics` (`JSON`).
3. **Clean Top Navigation & Game Library (`游戏库`)**:
   - Consolidate top bar to 3 primary tabs: **`社区` | `游戏库` | `游戏助手`**, plus right-side **`+ 发布`** CTA and unified **Account entry** (removing the duplicate `账号` nav tab).
   - Upgrade `游戏库` (`discover`) cards and game detail view: show cover/visual badge, editions & regional prices, **related community posts for that game**, and a **"✦ 问助手这款游戏"** quick action.
4. **Floating / Side-Drawer AI Copilot (`悬浮球 + 右侧提问抽屉`)**:
   - On non-assistant views (`社区`, `创作`, `游戏库` / game detail, post detail), render a bottom-right floating trigger (`✦ 问小蓝盒`) that opens a right-side Copilot Drawer (`420px` desktop, full-width mobile).
   - **Context-aware quick prompts**: automatically detects if the user is viewing a specific game (`selectedGame`) or community post (`selectedPost`) and offers 1-click contextual questions (e.g., `"《游戏名》新手前几小时怎么玩？"`, `"《游戏名》各版本有什么区别？"`, `"帮我总结并核实这篇帖子的核心要点"`).
   - **Shared session sync**: shares `conversations` / `activeConversationId` with the full-screen `游戏助手` tab and includes an **"展开到全屏助手 ↗"** button to jump seamlessly mid-stream or mid-conversation.
5. **Redesigned Full-Screen Assistant Conversation Sidebar (`会话目录`)**:
   - Eliminate the awkward `108px` half-empty collapsed strip: when collapsed, the sidebar hides completely (`0px`), leaving a clean floating top-left expand + new-chat button group (ChatGPT / Doubao style).
   - Group conversations by time bucket (**`今天` / `昨天` / `更早`**).
   - **Two-Stage Auto-Summarized Conversation Titles** (ChatGPT / Doubao / LobeChat / Open WebUI pattern):
     - *Stage 1 (0ms optimistic title)*: When the first user message is sent, strip conversational filler prefixes (`请问`, `我想问一下`, `帮我看看`, etc.) for a clean immediate label without delaying streaming TTFT.
     - *Stage 2 (Async LLM summary title)*: Right after the first assistant reply finishes (unless the user manually renamed the chat, `customTitle === true`), asynchronously call `POST /api/chat/title` (`{ sessionId?, message, answer? }`) which invokes a lightweight `TitleNode` (`3s` timeout) to generate a concise **6–16 char** topic title (no quotes or trailing punctuation), persists it into `conversation_session.title` when `sessionId` exists, and smoothly updates the sidebar item. Falls back silently to Stage 1 on timeout/error.
   - Add hover/focus actions on each conversation item for **inline rename (`重命名`, sets `customTitle: true`)** and **delete (`删除`)** persisted in `conversationStore.ts`.

## 2. Non-Goals

- Do **not** re-enable payment, coupon, or order UI (`COMMERCE_UI_ENABLED` remains `false`, backend & `CommercePage` tests remain intact).
- Do **not** alter Agent backend retrieval/ReAct logic or `/api/chat/stream` wire format.
- Do **not** introduce external rich-text/WYSIWYG dependencies or external CSS frameworks.

## 3. Public API & Storage Contracts

### 3.1 MySQL Migration (`migrations/mysql/031_add_community_post_topics.sql`)

```sql
ALTER TABLE community_post ADD COLUMN topics JSON NOT NULL DEFAULT (JSON_ARRAY());
```

### 3.2 Community HTTP Contract (`/api/community/posts`)

- `POST /api/community/posts` & `PUT /api/community/posts/:id` request body:
  - Existing: `gameId?: string|number`, `title: string`, `content: string`
  - Added (optional, backward-compatible): `topics?: string[]`
  - Validation (`entity.PostDraft.Normalize`):
    - Trim whitespace and leading `#` from each topic; drop empty strings; deduplicate case-insensitively preserving order.
    - Max **5** topics per post; each topic `1..24` runes, no control characters or newlines (returns `400 invalid_argument` if exceeded or invalid).
- `GET /api/community/posts` query parameters:
  - Existing: `gameId`, `cursor`, `q`, `limit`
  - Added: `topic` (optional exact normalized topic filter via `JSON_CONTAINS(p.topics, JSON_QUOTE(?))`).
- `Post` response payload (`GET /api/community/posts`, `GET /api/community/posts/:id`, `POST`, `PUT`):
  - Always includes `"topics": string[]` (empty array `[]` when none).

### 3.3 Auto Conversation Title HTTP Contract (`POST /api/chat/title`)

- Request body: `{ "sessionId"?: string, "message": string, "answer"?: string }`
- Behavior:
  - Uses lightweight `TitleNode` (`3s` timeout, single fast LLM call, no tools) to summarize the opening exchange into a concise **6–16 rune** title matching the user's language (no quotes, markdown, or trailing punctuation).
  - If `sessionId` is valid, persists `conversation_session.title` in MySQL (best-effort).
  - If the LLM call times out or errors, returns a deterministic cleaned heuristic title so the endpoint remains resilient.
- Response (`200 OK`): `{ "title": string }`

## 4. Failure & Degraded Behavior

- Unauthenticated user clicking `+ 发布`: prompts login (`account` view) cleanly and preserves draft awareness.
- Invalid/oversized topics: frontend enforces 5-topic / 24-char limit interactively; backend strictly validates and returns `400` on malformed requests.
- Deleting the last remaining conversation in Assistant sidebar: automatically creates a fresh empty draft conversation so `activeConversation` is never undefined.
- Closing Copilot drawer or expanding to full-screen `游戏助手` while streaming: **does NOT abort** `activeStreamRef` — streaming continues seamlessly into the shared conversation state!

## 5. Acceptance Criteria

1. Opening `/` lands on `社区` feed by default (no inline post creation form cluttering the feed top); clicking `+ 发布` opens the dedicated creation view with game selector, preset topic chips, and custom topic input.
2. Publishing/updating a post persists `topics` in MySQL `community_post.topics`, displays `#话题` badges on feed cards & post detail, and filters accurately via `?topic=...`.
3. Top navigation shows `社区 | 游戏库 | 游戏助手`, `+ 发布`, and a single unified account button (no duplicate `账号` nav tab).
4. `游戏库` detail view shows related community posts for that game and a 1-click button to ask the AI Copilot about that game.
5. Floating `✦ 问小蓝盒` button & right-side Copilot drawer work across `社区` and `游戏库`, offer context-aware quick prompts, share live conversation state with full-screen `游戏助手`, and can expand to full-screen mid-conversation without losing state.
6. Full-screen `游戏助手` left sidebar collapses cleanly to `0px` (no `108px` empty strip), groups chats into `今天 / 昨天 / 更早`, auto-summarizes first-turn conversation titles via `POST /api/chat/title` (respecting manual rename overrides), and supports inline rename & delete.
7. Backend tests (`internal/community/...`, `migrations/mysql/...`, `internal/platform/mysql/...`), `make architecture`, `make web-test`, and `make web-build` all pass.
