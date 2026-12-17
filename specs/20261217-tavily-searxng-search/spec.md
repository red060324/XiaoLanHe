# 20261217 Tavily Primary + Docker SearXNG Fallback Search

## Scope
- Replace Volcengine Ark (`websearch/ark.go`, `webfetch/ark.go`, `XLH_VOLC_ARK_*`) with **Tavily** (`internal/adapter/websearch/tavily.go`, `internal/adapter/webfetch/tavily.go`, `XLH_TAVILY_*`) as the primary web search and second-baton webpage extraction provider.
- Retain and containerize **SearXNG** (`deploy/searxng/settings.yml` + `searxng` service in `deploy/docker-compose.ecs-2g.yml`) as the automatic fallback in `XLH_SEARCH_PROVIDER=auto` mode (`SEARXNG_BASE_URL=http://searxng:8080`).
- Raise the `web_search` per-item excerpt truncation in `internal/assistant/agent/eino/deep_search_react.go` from `450` chars to a `3500`-char safety cap so Tavily's clean Markdown chunks pass through intact without triggering redundant `web_fetch` calls.
- Inject dynamic `【当前日期】YYYY-MM-DD` at the start of User Messages in `deep_search_react.go` and `internal/adapter/eino/nodes.go` (keeping static System Prompts intact for prefix KV-Cache), and add `<hard_limits>` to `deepSearchReActSystemPrompt`.

## Verification
- Unit tests (`go test -race ./...`), `make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, and `go test ./deploy/...`.
- Production ECS verification: Docker `searxng` running cleanly alongside `xiaolanhe`, Tavily primary search verified live on `http://121.41.28.41:8088/`.
