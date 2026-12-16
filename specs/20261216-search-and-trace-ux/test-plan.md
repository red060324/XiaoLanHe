# Test Plan

- Go unit tests:
  - `go test -race ./internal/assistant/agent/eino/... ./internal/adapter/eino/... ./internal/usecase/...`
  - Verify `web_search` circuit-breaker trips after 2 consecutive errors and stops calling underlying web searcher.
  - Verify `ModelNodes` only numbers public `http(s)://` URL evidence for citations and places internal catalog/LightRAG facts in unnumbered context (preventing `xlh-*.txt` citations).
- Frontend unit tests & build:
  - `make web-test` (all tests pass, including updated `ChatMessageList.test.tsx` asserting `已深度思考` header, grouped search chips, and Markdown table repair).
  - `make web-build` (entry bundle <= `512,000` bytes).
- Repo gates:
  - `make fmt-check && make vet && make architecture && make hooks && make spec-drift`
- Live ECS verification after PR merge & GitHub Actions auto-deploy:
  - `GET http://127.0.0.1:8088/api/search/web?query=Valorant` returns `200` with real web results (no `deadline_exceeded`).
