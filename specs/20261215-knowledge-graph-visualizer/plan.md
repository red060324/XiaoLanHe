# Plan: Interactive Knowledge Graph Visualizer

## 1. Backend Layers

1. `internal/knowledge/entity/knowledge.go`:
   - Add `GraphInput{Label string, MaxDepth int, MaxNodes int}`, `GraphNode{ID, Label, EntityType string, Descriptions []string}`, `GraphEdge{ID, Source, Target, Keywords, Description string, Weight float64}`, `GraphSnapshot{Label string, Nodes []GraphNode, Edges []GraphEdge, IsTruncated bool}`.
2. `internal/knowledge/usecase/service.go`:
   - Define `GraphProvider` (`GraphLabels(ctx) ([]string, error)`, `Graph(ctx, entity.GraphInput) (entity.GraphSnapshot, error)`).
   - Implement `Service.GraphLabels` (case-insensitive substring filtering + bounded limit) and `Service.Graph` (defaults: `Label="*"`, `MaxDepth=2`, `MaxNodes=60`; clamps/validates `MaxDepth` 1..3, `MaxNodes` 1..120).
3. `internal/knowledge/repository/lightrag/client.go`:
   - Add `GraphLabels` calling `GET /graph/label/list`.
   - Add `Graph` calling `GET /graphs?label=...&max_depth=...&max_nodes=...`, mapping `properties.entity_id` / `labels[0]` -> `Label`, splitting `properties.description` on `<SEP>` into clean `Descriptions`, and mapping edges cleanly.
4. `internal/knowledge/presenter/http.go` & `internal/knowledge/entry/http.go`:
   - Add JSON DTOs and register `GET /api/knowledge/graph/labels` and `GET /api/knowledge/graph` guarded by `searchAdmission`.

## 2. Frontend UI

1. `frontend/xiaolanhe-web/src/lib/api.ts`: add `KnowledgeGraphNode`, `KnowledgeGraphEdge`, `KnowledgeGraphResponse`, `fetchKnowledgeGraphLabels`, `fetchKnowledgeGraph`.
2. `frontend/xiaolanhe-web/src/components/KnowledgeGraphPage.tsx`:
   - Lightweight deterministic force-directed layout (initial circle + ~120 synchronous relaxation steps on load so first paint is instant and stable, plus smooth node drag, wheel zoom, background pan).
   - Entity-type color palette, hover dim/highlight, search autocomplete dropdown, depth/maxNodes selectors, and right-side inspector panel with neighbor jump + "问小蓝盒" trigger.
3. `frontend/xiaolanhe-web/src/App.tsx` & `src/styles.css`:
   - Add `graph` tab (**「知识图谱」**) to top navbar and wire `onInspectGameGraph` from game catalog cards + `onAskAssistant` into the Copilot drawer.
