# Knowledge Graph Sigma.js + ForceAtlas2 Upgrade Spec

## Background
The v1 Knowledge Graph page used a hand-written SVG renderer with a basic Fruchterman-Reingold loop and a backend cap of `120` nodes. In real usage with 566 LightRAG entities on ECS, three issues surfaced:
1. Mouse wheel zoom scaled around the SVG top-left `(0, 0)` origin instead of the pointer position.
2. Labels overlapped heavily and communities clumped together without ForceAtlas2 / Noverlap / Label Grid LOD.
3. The backend `max_nodes <= 120` cap prevented viewing the full 566-entity global graph (`label=*`).

## Goals
1. **LightRAG-Parity Rendering Engine**: Replace the custom SVG canvas with **Sigma.js v3 (WebGL) + Graphology + ForceAtlas2 + Noverlap**, matching official LightRAG WebUI's layout quality, cursor-centered zoom, and 60fps smooth pan/zoom.
2. **Full Global Graph Support**: Raise backend `GET /api/knowledge/graph` `max_nodes` limit from `120` to `1000` (matching LightRAG's default `max_graph_nodes=1000`).
3. **Immersive Floating Glassmorphism UI**:
   - Full-height interactive WebGL graph canvas.
   - Floating top-left search & filter bar (entity search with live suggestions, quick game presets + `*` global graph, depth `1-3`, max nodes `60/150/300/600/1000`, entity type filter pills).
   - Floating bottom-left camera & layout controls (Zoom In, Zoom Out, Fit View, Run/Stop ForceAtlas2, Fullscreen toggle).
   - Floating right inspector drawer on node/edge selection (type badge, degree, description, clickable 1-hop neighbors with smooth camera fly-to, "以此实体深入探索", and "问小蓝盒").
4. **Hover/Selection Spotlight & Node Dragging**:
   - `nodeReducer` / `edgeReducer` highlights the hovered or selected node and its 1-hop neighborhood while dimming unrelated nodes/edges.
   - Dragging any node repositions it smoothly without panning the camera.
5. **Bundle & Test Safety**:
   - `KnowledgeGraphPage` remains `React.lazy` split so the main entry bundle stays below `512 KB`.
   - Cleanly guard WebGL initialization in non-WebGL environments (e.g. Vitest `jsdom`) so unit tests remain fast and deterministic.

## Non-Goals
- No graph mutation (editing/deleting entities or relations) from the public UI.
- No exposure of LightRAG internal port `9621` to the public internet.
