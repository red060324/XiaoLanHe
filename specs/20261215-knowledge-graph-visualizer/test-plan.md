# Test Plan: Interactive Knowledge Graph Visualizer

## Automated Tests (PRE_MERGE)

1. `internal/knowledge/repository/lightrag/client_test.go`:
   - Mock `/graph/label/list` and `/graphs` matching live LightRAG 1.5.7 JSON (`<SEP>` descriptions, `is_truncated`, `DIRECTED` edges) and verify clean entity/edge decoding.
2. `internal/knowledge/entry/http_test.go`:
   - Verify `GET /api/knowledge/graph/labels` filtering & limit, `GET /api/knowledge/graph` happy path and invalid `maxDepth`/`maxNodes` 400 rejection.
3. `frontend/xiaolanhe-web/src/components/KnowledgeGraphPage.test.tsx`:
   - Mock `fetchKnowledgeGraphLabels` and `fetchKnowledgeGraph`; verify nodes/edges render, clicking a node displays its Simplified Chinese description & connected relationships, and clicking "问小蓝盒" invokes the Copilot callback.
4. Full gates: `make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, `make web-test`, `make web-build`.

## Live Verification (POST_DEPLOY)

- Verify `GET http://121.41.28.41:8088/api/knowledge/graph/labels` and `GET http://121.41.28.41:8088/api/knowledge/graph?label=黑神话：悟空&maxDepth=2&maxNodes=60` return live Apache AGE graph data with HTTP 200.
