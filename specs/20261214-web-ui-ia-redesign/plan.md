# Implementation Plan: Web UI IA & Community Topics Redesign

## 1. Backend Layering (Clean Architecture)

1. **Migration (`migrations/mysql/031_add_community_post_topics.sql` + migration count tests)**:
   - Add `topics JSON NOT NULL DEFAULT (JSON_ARRAY())` to `community_post`.
   - Update expected migration count assertions in `migrations/mysql/schema_test.go` and `internal/platform/mysql/migrate_test.go` (and apply migration to local running MySQL container so live server works immediately).
2. **Entity (`internal/community/entity/community.go`)**:
   - Add `Topics []string` to `Post` and `PostDraft`, plus `NormalizeTopic(raw string) (string, error)` and normalization inside `PostDraft.Normalize()` (strip `#`, trim, deduplicate, max 5 topics, 1–24 runes each).
3. **Usecase (`internal/community/usecase/service.go`)**:
   - Add `Topic string` to `ListPostsInput` (normalized when non-empty) and pass `Topics` through `CreatePost` / `UpdatePost`.
4. **Repository (`internal/community/repository/mysql/store.go`)**:
   - Read/write `topics` JSON array in `CreatePost`, `UpdatePost`, `GetPost`, `ListPosts`, and add `AND JSON_CONTAINS(p.topics, JSON_QUOTE(?))` when `input.Topic != ""`.
5. **Presenter & Entry (`internal/community/presenter/`, `internal/community/entry/http.go`)**:
   - Accept `topics` in `postRequest` JSON body, read `?topic=` in `listPosts`, and emit `"topics": []string` in `PresentPost`.
6. **Conversation Auto-Title (`internal/assistant/agent/eino/summary.go`, `internal/usecase/chat.go`, `internal/entry/http.go`, `internal/repository/mysql/`)**:
   - Add lightweight `TitleNode` (single LLM call, `3s` timeout, 6–16 runes output sanitizer + heuristic fallback) wired into `usecase.Chat.GenerateTitle(ctx, sessionID, message, answer)` (updating `conversation_session.title` when `sessionID != ""`) and exposed via `POST /api/chat/title`.

## 2. Frontend Architecture (`frontend/xiaolanhe-web/src/`)

1. **API & Conversation Store (`lib/api.ts`, `lib/conversationStore.ts`)**:
   - Add `topics: string[]` to `CommunityPost`, `topics?: string[]` to `createCommunityPost` / `updateCommunityPost`, `topic?: string` to `listCommunityPosts`, and `generateChatTitle({ sessionId, message, answer })` calling `POST /api/chat/title`.
   - Add `customTitle?: boolean`, cleaned heuristic `buildConversationTitle` (stripping filler prefixes), `renameConversation`, `deleteConversation`, and `groupConversationsByDate` (`今天` / `昨天` / `更早`) in `conversationStore.ts`.
   - Trigger fire-and-forget `generateChatTitle` right after the first assistant reply in a conversation completes (skipping if `customTitle === true`).
2. **Dedicated Post Creation Component (`components/PostComposerPage.tsx`)**:
   - Focused creation studio: title, game selector, preset topic chips (`攻略心得`, `评测避坑`, `版本讨论`, `求助问答`, `组队交友`), custom `#话题` input (`Enter` to add, max 5), content editor with character counter, cancel/back, and publish handler returning to the newly created post or community feed.
3. **Feed-First Community Page (`components/CommunityPage.tsx`)**:
   - Remove the inline create-post form from the feed top; replace with a clean feed toolbar: topic filter pills + game selector + `+ 发帖` CTA.
   - Render `#话题` pills and game badges on post cards & post detail; clicking a topic pill filters the feed; add `"✦ 让小蓝盒总结/查证"` button on post detail to open the Copilot drawer with post context.
4. **Floating Copilot Drawer (`components/AssistantDrawer.tsx`)**:
   - Floating bottom-right launcher button (`✦ 问小蓝盒`) shown whenever `view !== 'assistant'`.
   - Slide-over right drawer reusing `<ChatMessageList />`, deep-search toggle, composer, context pill showing current active game/post + 2–3 contextual quick-ask chips, conversation switcher/new-chat button, and **"展开全屏 ↗"** button (`navigate('assistant')` without aborting stream).
5. **Assistant Sidebar & Shell (`App.tsx`, `styles.css`, `components/ui/primitives.tsx`)**:
   - Apply `frontend-design`, `react-best-practices`, and `web-design-guidelines`:
     - Build reusable UI primitives (`Avatar`, `Badge`, `Icon` wrappers using `lucide-react` vector icons — zero raw character glyphs).
     - Enforce strict `1160px` container alignment across topbar, community 2-column grid (`minmax(0, 1fr)` feed + `300px` sticky right rail with Copilot quick-ask card & Popular Games card), game library, and post composer (eliminating width mismatches and duplicate `+ 发布` buttons).
     - Avoid `transition: all`, enforce `font-variant-numeric: tabular-nums` on counts/prices, `line-clamp` on excerpts, `overscroll-behavior: contain` on drawer/sidebar, and `@media (prefers-reduced-motion: reduce)`.
   - Default `view` changed to `'community'`; topbar simplified to `社区 | 游戏库 | 游戏助手`, single `+ 发帖` CTA, and avatar account pill.
   - Assistant sidebar: collapsed state hides sidebar to `0px` with clean floating top-left expand + new-chat controls; expanded `260px` sidebar displays date-grouped chats (`今天 / 昨天 / 更早`) with hover rename & delete actions.
   - Game Library (`discover`): richer cover gradient/genre card header, and inside `selectedGame` detail view: "✦ 问小蓝盒这款游戏", "+ 发这篇游戏的帖子" (pre-fills `gameId` in `create-post`), and a "社区相关讨论" list for that game.
