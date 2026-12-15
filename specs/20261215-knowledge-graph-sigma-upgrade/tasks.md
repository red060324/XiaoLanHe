# Tasks

- [x] Create spec pack under `specs/20261215-knowledge-graph-sigma-upgrade/`
- [x] Raise backend `MaxNodes` cap to `1000` in `internal/knowledge/usecase/service.go` and update unit tests
- [x] Install `sigma`, `graphology`, `graphology-layout-forceatlas2`, `graphology-layout-noverlap` in `frontend/xiaolanhe-web`
- [x] Rewrite `KnowledgeGraphPage.tsx` with Sigma.js v3 WebGL engine, ForceAtlas2 + Noverlap layout, cursor-centered zoom, spotlight reducers, node dragging, and floating glassmorphism UI
- [x] Update `styles.css` for immersive full-viewport graph stage and floating panels
- [x] Add/update Vitest unit tests for `KnowledgeGraphPage`
- [x] Run full verification gates (`make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, `go test -race ./internal/knowledge/...`, `make web-test`, `make web-build`)
- [ ] Commit, push, deploy to ECS `:8088`, and verify in headless Chrome
