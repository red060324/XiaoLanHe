# Implementation Plan

## 1. Backend (`internal/knowledge/usecase/service.go`)
- Update `Service.Graph`:
  - When `in.MaxNodes == 0`: default to `200` if `in.Label == "*"`, otherwise `80`.
  - Raise upper validation bound from `120` to `1000`.
- Update `internal/knowledge/usecase/service_test.go` to cover `max_nodes=1000` allowed and `max_nodes=1001` rejected with `entity.ErrInvalidInput`.

## 2. Frontend Dependencies (`frontend/xiaolanhe-web/package.json`)
- Install:
  - `sigma` (v3)
  - `graphology`
  - `graphology-layout-forceatlas2`
  - `graphology-layout-noverlap`
- Use `sigma` directly via a dedicated React hook/effect instead of `@react-sigma/core` to stay 100% compatible with React 19 without peer-dependency overrides.

## 3. Graph Engine & Layout Module (`frontend/xiaolanhe-web/src/components/KnowledgeGraphPage.tsx`)
- Build an undirected/multi-safe `Graph` instance from `KnowledgeGraphSnapshot`:
  - Degree-based node sizing (`6..24` px) and type-based color palette.
  - Initial circular/seeded placement -> synchronous initial `forceAtlas2.assign` (with `inferSettings` tuned for Barnes-Hut when `nodes > 150`) -> `noverlap.assign` to eliminate node overlap.
  - Optional interactive "重新布局 / 力导向微调" button that runs an incremental ForceAtlas2 animation frame loop (toggleable pause/resume).
- Configure Sigma.js v3 renderer:
  - Cursor-centered wheel zoom (native Sigma camera).
  - `labelDensity: 0.07`, `labelGridCellSize: 60`, `labelRenderedSizeThreshold: 6`, `zIndex: true`, `renderEdgeLabels: false` (edge labels shown on hover/select or in inspector to keep global view clean).
  - `nodeReducer` & `edgeReducer` driven by refs (`hoveredNodeRef`, `selectedNodeIdRef`, `hiddenTypesRef`, `searchHighlightRef`) + `sigma.refresh({ skipIndexation: true })`.
  - Pointer drag handler (`downNode` -> `mousemovebody` -> `mouseup`) using `sigma.viewportToGraph`.
  - Smooth camera fly-to (`sigma.getCamera().animate(...)`) when clicking a neighbor in the inspector or focusing a node.
- Preserve `KnowledgeGraphPageProps` (`initialLabel`, `onInitialLabelConsumed`, `onAskAssistant`).

## 4. Floating Glassmorphism UI (`frontend/xiaolanhe-web/src/styles.css`)
- Full-bleed dark/light-compatible subtle dot-grid graph stage filling viewport height (`calc(100vh - 112px)`, `min-height: 620px`).
- Floating frosted-glass (`backdrop-filter: blur(12px)`) overlays for search bar, type filter chips, bottom-left controls, and right inspector drawer.

## 5. Verification & Deployment
- Local Go & frontend gates (`make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, `go test -race ./internal/knowledge/...`, `make web-test`, `make web-build`).
- Push to `origin/fix/websearch-fallback-timeout`, rebuild `xiaolanhe` container on ECS (`121.41.28.41:8088`), and verify live in headless Chrome.
