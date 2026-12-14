# Test Plan: Web UI IA & Community Topics Redesign

## 1. Backend Tests

- **Migration Contract Tests**:
  - `go test -race -count=1 ./migrations/mysql/... ./internal/platform/mysql/...` — verifies `031_add_community_post_topics.sql` syntax and migration count invariants.
- **Community Entity / Usecase / HTTP / MySQL Store Tests**:
  - `go test -race -count=1 ./internal/community/...`
  - Cover:
    1. `PostDraft.Normalize()` strips `#`, trims, deduplicates topics, rejects `> 5` topics or `> 24` runes.
    2. `POST /api/community/posts` & `PUT /api/community/posts/:id` persist and return `topics`.
    3. `GET /api/community/posts?topic=攻略心得` filters posts matching the requested topic.

- **Chat Auto-Title Tests**:
  - `go test -race -count=1 ./internal/assistant/agent/eino/... ./internal/entry/...`
  - Cover `TitleNode` output sanitization (strips quotes/punctuation, caps length, falls back cleanly on model timeout) and `POST /api/chat/title` HTTP response.

## 2. Frontend Tests (`make web-test` & `make web-build`)

- **Navigation & Homepage (`App.test.tsx`)**:
  - Default landing view is `社区` (`community`); duplicate topbar `账号` nav tab is removed while right-side account login/profile entry still works.
  - Clicking `+ 发布` navigates to dedicated `PostComposerPage` (or prompts login if signed out).
- **Community & Creation (`CommunityPage.test.tsx` / `App.test.tsx`)**:
  - Creating a post with preset/custom topics sends `topics` to `POST /api/community/posts` and renders `#话题` badges.
  - Topic filter pills call `GET /api/community/posts?topic=...`.
- **Assistant Sidebar, Auto-Title & Floating Copilot Drawer**:
  - First-turn completion calls `generateChatTitle` asynchronously and updates the sidebar conversation title unless manually renamed (`customTitle`).
  - Assistant sidebar groups conversations (`今天`), supports inline rename and delete (auto-creating fresh conversation if last one deleted), and collapses cleanly.
  - Floating `✦ 问小蓝盒` opens `AssistantDrawer` on `社区` / `游戏库`, shows contextual quick prompts when viewing a game/post, and expands to full-screen `游戏助手` preserving the same conversation messages.

## 3. Architecture & Live Build Verification

- `make architecture`
- `make hooks`
- `make web-test`
- `make web-build`
- `go build -o xiaolanhe ./cmd/xiaolanhe` (note: check if frontend `dist/` is embedded or served so live `:8080` serves the newly built UI!).
