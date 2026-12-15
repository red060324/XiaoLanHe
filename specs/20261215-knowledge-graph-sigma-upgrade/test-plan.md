# Test Plan

## Backend Unit Tests
- `go test -race ./internal/knowledge/...`:
  - `Graph` accepts `max_nodes=1000`.
  - `Graph` rejects `max_nodes=1001` with `entity.ErrInvalidInput`.
  - Default `max_nodes` is `200` for `label="*"` and `80` for named entity labels.

## Frontend Unit Tests (`make web-test`)
- `KnowledgeGraphPage` renders initial graph controls, quick presets, and entity stats without crashing in `jsdom` (no WebGL2).
- Switching quick label (`*` global graph / specific game) triggers `fetchKnowledgeGraph` with expected `label`, `maxDepth`, `maxNodes`.
- Selecting a node displays its description, neighbors, and "问小蓝盒" callback.

## Build & Repo Gates
- `make fmt-check`
- `make vet`
- `make architecture`
- `make hooks`
- `make spec-drift`
- `make web-build` (verify main `index-*.js` entry bundle <= `512,000` bytes; `KnowledgeGraphPage` chunk is lazy-loaded).

## Live E2E Verification (Headless Chrome on `http://121.41.28.41:8088/`)
1. Open Knowledge Graph tab -> 0 console errors, WebGL `<canvas>` elements rendered by Sigma.js.
2. Switch to global graph (`*`) with `maxNodes=600` -> renders full 566 entities smoothly.
3. Verify wheel zoom at off-center cursor coordinates zooms toward cursor, and Fit View resets camera.
4. Click a node or search an entity -> floating right inspector opens with Simplified Chinese description and clickable neighbor pills.
