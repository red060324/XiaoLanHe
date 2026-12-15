# Spec: Interactive Knowledge Graph Visualizer (Option 2)

## 1. Goal

Embed an interactive, read-only **Knowledge Graph Visualizer** directly inside XiaoLanHe's web UI so users and operators can visually explore LightRAG's PostgreSQL/Apache AGE entity-relationship graph (`566+` entities) without SSH tunnels or exposing LightRAG's private port.

## 2. Scope

### Backend (`internal/knowledge/`)
- Add read-only domain types (`GraphNode`, `GraphEdge`, `GraphInput`, `GraphSnapshot`) in `internal/knowledge/entity`.
- Add `GraphLabels(ctx, query, limit)` and `Graph(ctx, input)` in `internal/knowledge/usecase/service.go` behind an optional `GraphProvider` interface (preserving full backward compatibility with existing `Provider` fakes).
- Implement `GraphLabels` (`GET /graph/label/list`) and `Graph` (`GET /graphs?label=...&max_depth=...&max_nodes=...`) in `internal/knowledge/repository/lightrag/client.go`.
- Expose rate-limited read-only HTTP routes in `internal/knowledge/entry/http.go`:
  - `GET /api/knowledge/graph/labels?q=<filter>&limit=<1..100>`
  - `GET /api/knowledge/graph?label=<entity_or_*>&maxDepth=<1..3>&maxNodes=<1..120>`

### Frontend (`frontend/xiaolanhe-web/`)
- Add `fetchKnowledgeGraphLabels` and `fetchKnowledgeGraph` in `src/lib/api.ts`.
- Add a zero-extra-dependency interactive SVG Force-Directed Graph component (`src/components/KnowledgeGraphPage.tsx`):
  - Top navigation entry **「知识图谱」** alongside `社区` / `游戏库` / `游戏助手`.
  - Quick-jump pills for flagship games + searchable entity selector (`labels`) + depth (`1`/`2` hops) and node-limit (`30`/`60`/`100`) selectors.
  - Interactive canvas: drag nodes, mouse-wheel zoom & pan, hover neighbor highlighting, color-coded by entity type, legend, and reset-view control.
  - Right-side detail inspector: click any node or edge to view its Simplified Chinese description (splitting `<SEP>` cleanly into paragraphs), connected relationships, click-to-focus neighbor navigation, and a quick **「问小蓝盒」** action that opens the Copilot drawer with that entity.
  - Optional quick-jump button on game detail cards in `CommercePage` ("查看知识图谱") that switches to the Knowledge Graph tab focused on that game.

## 3. Non-Goals

- No graph mutations (no node/edge editing or deletion from the public UI).
- No heavy third-party graph npm packages that would bloat the 512 KB production entry bundle budget.

## 4. Acceptance Criteria

1. `GET /api/knowledge/graph/labels` and `GET /api/knowledge/graph` validate bounds (`maxDepth` 1..3, `maxNodes` 1..120), sanitize `<SEP>` descriptions into clean strings, and never leak internal LightRAG API keys or raw filesystem paths.
2. Clean Architecture boundaries (`make architecture`) and entry bundle budget (`make web-build`, <= 512 KB) remain green.
3. Unit tests cover backend LightRAG graph parsing + HTTP handler validation, and frontend Vitest tests cover rendering nodes/edges, searching labels, and selecting a node to inspect its details.
4. Deployed live to Hangzhou ECS (`http://121.41.28.41:8088`), verified end-to-end against the real 566-entity Apache AGE graph.
