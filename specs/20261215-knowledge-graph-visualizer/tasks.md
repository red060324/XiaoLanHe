# Tasks: Interactive Knowledge Graph Visualizer

- [x] **T1**: Add graph domain entities (`internal/knowledge/entity`), `GraphProvider` & service methods (`internal/knowledge/usecase`), and LightRAG `/graph/label/list` + `/graphs` client methods (`internal/knowledge/repository/lightrag`) with unit tests.
- [x] **T2**: Add presenter DTOs and `GET /api/knowledge/graph/labels` + `GET /api/knowledge/graph` HTTP routes (`internal/knowledge/presenter`, `internal/knowledge/entry`) with HTTP tests.
- [x] **T3**: Implement `fetchKnowledgeGraph*` API client helpers (`src/lib/api.ts`), interactive SVG force-directed `KnowledgeGraphPage.tsx`, top-nav **「知识图谱」** tab wiring in `App.tsx`, and Vitest unit tests.
- [x] **T4**: Run full verification (`make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, `go test -race ./internal/knowledge/...`, `make web-test`, `make web-build`), commit, deploy to Hangzhou ECS (`121.41.28.41:8088`), verify live `/api/knowledge/graph` & UI, and write `report.md`.
