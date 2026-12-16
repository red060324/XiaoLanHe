# Tasks

- [x] Cut feature branch `fix/search-and-trace-ux` from `master`
- [x] Create lite spec pack under `specs/20261216-search-and-trace-ux/`
- [ ] Raise `XLH_SEARCH_TIMEOUT`, `XLH_DEEP_SEARCH_WEB_TIMEOUT`, `XLH_WEB_FETCH_ARK_TIMEOUT` to `15s` in `deploy/docker-compose.ecs-2g.yml` and ReAct defaults
- [ ] Add `web_search` consecutive-failure circuit-breaker and query deduplication in `internal/assistant/agent/eino/deep_search_react.go` + unit tests
- [ ] Restrict inline `[1]` citation numbering & `参考来源` to public `http(s)://` URL evidence in `internal/adapter/eino/nodes.go` while keeping internal catalog/KB facts as unnumbered context + unit tests
- [ ] Refine `prompts/synthesis.md` for symmetric comparisons and clean Markdown tables, plus add table-line normalization in `ChatMessageList.tsx`
- [ ] Redesign `SearchProgressPanel` in `ChatMessageList.tsx` and `styles.css` to frameless `已深度思考` trigger + left-vertical-line timeline with horizontal search chips + update `ChatMessageList.test.tsx`
- [ ] Run Go & frontend verification gates, open PR, merge into `master` (auto-deleting branch and triggering GitHub Actions ECS deploy), and verify live `/api/search/web?query=Valorant` on ECS
