# Contract: Web Search, Two-Layer Web Fetch & Tuned Agent Parameters

## 1. Complete Tuned Agent Parameter Matrix

| Variable | Previous | Optimal Default | Rationale |
|---|---|---|---|
| `XLH_AI_CHAT_MODEL` | `qwen3.5-flash` | `qwen3.5-flash` | Primary synthesis model. |
| `XLH_AI_FAST_MODEL` | *(unset)* | `""` *(reuses `XLH_AI_CHAT_MODEL`)* | Optional fast model for JSON triage, replan, webpage extraction, and compaction. |
| `XLH_AI_TEMPERATURE` | `0.4` *(hardcoded)* | `0.35` | Natural conversational answer generation temperature. |
| `XLH_AI_STRUCTURED_TEMPERATURE` | `0.4` *(shared)* | `0.0` | Deterministic temperature for JSON routing, decomposition, extraction, and L3 preferences. |
| `XLH_AI_TIMEOUT` | `60s` | `45s` | Per-call model HTTP safety cap (further bounded by active run context). |
| `XLH_ASSISTANT_TOTAL_TIMEOUT` | `45s` | `30s` | Fast interactive `T0..T3` turn ceiling. |
| `XLH_ASSISTANT_MAX_MODEL_CALLS` | `12` | `4` | Tight guardrail for `T0..T3` (`Triage + Replan + Answer <= 3`). |
| `XLH_ASSISTANT_MAX_TOOL_CALLS` | `12` | `8` | Bounded retrieval fan-out for `T0..T3`. |
| `XLH_LIGHTRAG_TIMEOUT` | `15s` | `15s` | Startup readiness and knowledge admin HTTP timeout. |
| `XLH_LIGHTRAG_QUERY_TIMEOUT` | `15s` *(overrode 4.5s)* | `6s` | Online chat `ParallelRetriever` timeout; prevents 15–30s tail stalls. |
| `XLH_RECENT_MESSAGE_WINDOW` | `8` | `10` | Preserves 5 complete user-assistant turns verbatim for multi-turn comparisons. |
| `XLH_SUMMARY_THRESHOLD` | `12000` | `8000` | Triggers rolling compaction earlier so turns 6–12 do not wait 18+ turns. |
| `XLH_SUMMARY_CAP` | `2000` | `2000` | Bounded rolling summary size in Unicode runes. |
| `XLH_SUMMARY_TIMEOUT` | `10s` | `10s` | Summary generation timeout; paired with `AsyncMemoryConfig.JobTimeout=25s` and `LeaseTTL=45s`. |
| `XLH_SEARCH_ENABLED` | `true` / `false` | `true` | Master toggle for external web search. |
| `XLH_SEARCH_PROVIDER` | *(searxng only)* | `auto` | `auto` (`ark` primary -> `searxng` fallback), `ark`, or `searxng`. |
| `XLH_VOLC_ARK_API_KEY` | `""` | `""` | Volcengine Ark Bearer API key (`ark-...`) used by `web_search` and second-baton `web_fetch`. |
| `XLH_VOLC_ARK_MODEL` | `""` | `doubao-seed-2-1-lite-260915` | Ark model/endpoint ID supporting built-in `web_search` / `web_fetch`. |
| `XLH_VOLC_ARK_BASE_URL` | `""` | `https://ark.cn-beijing.volces.com/api/v3` | Volcengine Ark API v3 base URL (`https://` enforced unless `XLH_VOLC_ARK_ALLOW_INSECURE=true`). |
| `XLH_VOLC_ARK_ALLOW_INSECURE` | `false` | `false` | Permits `http://` Ark URL only in local `httptest`. |
| `SEARXNG_BASE_URL` | `http://127.0.0.1:8080` | `http://127.0.0.1:8080` | Self-hosted SearXNG JSON endpoint (used as primary in `searxng` mode or fallback in `auto`). |
| `XLH_SEARCH_TIMEOUT` | `10s` | `5s` | Fast web search timeout for `T2/T3`. |
| `XLH_SEARCH_MAX_RESULTS` | `5` *(hardcoded)* | `5` | Max search results per query in fast search (`T2/T3`). |
| `XLH_DEEP_SEARCH_TIMEOUT` | *(new)* | `75s` | Total deadline for `T4_DEEP_SEARCH` multi-round execution. |
| `XLH_DEEP_SEARCH_WEB_TIMEOUT` | *(new)* | `8s` | Per-round search timeout during `T4_DEEP_SEARCH`. |
| `XLH_DEEP_SEARCH_MAX_RESULTS` | *(new)* | `8` | Candidate search results per query in `T4_DEEP_SEARCH` before URL dedup. |
| `XLH_DEEP_SEARCH_MAX_ROUNDS` | *(new)* | `3` | Maximum search-read-evaluate iterations (`1..4`). |
| `XLH_DEEP_SEARCH_PER_ROUND_FETCH` | *(new)* | `3` | Max newly discovered URLs fetched concurrently per round (`1..4`). |
| `XLH_DEEP_SEARCH_MAX_FETCHED_PAGES` | *(new)* | `6` | Total full-page fetches allowed across one `T4_DEEP_SEARCH` turn (`1..10`). |
| `XLH_DEEP_SEARCH_MAX_MODEL_CALLS` | *(new)* | `12` | Model-call budget for `T4_DEEP_SEARCH` (`<= 24`). |
| `XLH_DEEP_SEARCH_MAX_TOOL_CALLS` | *(new)* | `20` | Tool-call budget (searches + page fetches) for `T4_DEEP_SEARCH` (`<= 32`). |
| `XLH_WEB_FETCH_ENABLED` | *(new)* | `true` | Enables two-layer full-page fetching during `T4_DEEP_SEARCH`. |
| `XLH_CRAWLER_IMPLS` | *(new)* | `naive,ark` | Comma-separated two-layer chain (`naive`, `ark`, or `naive,ark`). |
| `XLH_WEB_FETCH_NAIVE_TIMEOUT` | *(new)* | `4s` | Timeout for first-baton Go native SSRF-safe Readability fetch. |
| `XLH_WEB_FETCH_ARK_TIMEOUT` | *(new)* | `8s` | Timeout for second-baton Volcengine Ark `web_fetch` call. |
| `XLH_WEB_FETCH_MIN_VALID_CHARS` | *(new)* | `250` | Minimum cleaned Markdown runes for `naive` to succeed without falling back to `ark`. |
| `XLH_WEB_FETCH_RAW_MAX_CHARS` | *(new)* | `50000` | Maximum raw Markdown runes read per page before extraction (`open_deep_research` standard). |
| `XLH_WEB_FETCH_PASSTHROUGH_CHARS` | *(new)* | `7000` | Pages `<= 7000` runes pass through verbatim without extra LLM calls (`LobeChat` standard). |
| `XLH_WEB_FETCH_EXTRACT_TARGET_CHARS` | *(new)* | `2500` | Target rune budget when extracting facts/tables from oversized (`7001..50000`) pages. |

## 2. Volcengine Ark `web_search` Wire Contract

- **Endpoint**: `POST {XLH_VOLC_ARK_BASE_URL}/responses`
- **Headers**: `Authorization: Bearer {XLH_VOLC_ARK_API_KEY}`, `Content-Type: application/json`
- **Request Payload**:
  ```json
  {
    "model": "doubao-seed-2-1-lite-260915",
    "store": false,
    "tools": [
      {
        "type": "web_search",
        "max_keyword": 2
      }
    ],
    "input": [
      {
        "role": "user",
        "content": "..."
      }
    ]
  }
  ```
- **Response Mapping**:
  - Parses `output[].content[]` (`type == "output_text"`): collects `annotations[]` (`type == "url_citation"`, `title`, `url`) together with structured per-source summaries/snippets and deduplicates valid `http/https` URLs up to `limit`.
  - Any HTTP non-2xx or API `error` object returns a typed upstream error so `FallbackSearch` automatically routes to `SearXNG` when `XLH_SEARCH_PROVIDER=auto` and `SEARXNG_BASE_URL` is configured.

## 3. Two-Layer Web Fetcher (`naive -> ark`) & Security Contract

1. **Allowlist & SSRF Guard (`internal/adapter/webfetch/ssrf.go`)**:
   - Target URL MUST come from the current turn's search result allowlist.
   - Scheme must be `http` or `https`, no `user:pass@`, port empty or `80`/`443` (unless test loopback override is explicitly injected in unit tests), host non-empty and not `localhost`, `*.local`, `*.internal`, `host.docker.internal`.
   - Custom `DialContext` resolves DNS and blocks connection to any loopback (`127.0.0.0/8`, `::1`), RFC1918/ULA private (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`), link-local/metadata (`169.254.0.0/16`, `fe80::/10`), CGNAT (`100.64.0.0/10`), multicast, or unspecified IP (preventing DNS-rebinding SSRF as well as direct IP SSRF), and validates every HTTP redirect target through the exact same check (max 3 redirects).
2. **First Baton — `naive` (`internal/adapter/webfetch/naive.go`)**:
   - Pure Go HTML Readability + Markdown extractor (zero external container, `< 15MB` memory): strips `<script>`, `<style>`, `<nav>`, `<header>`, `<footer>`, `<aside>`, `<noscript>`, `<svg>`, `<form>`; prefers `<article>` / `<main>` content blocks; converts headings, paragraphs, lists, code blocks, and HTML tables into clean Markdown.
   - Rejects and triggers second baton if HTTP status >= 400, extracted rune count `< XLH_WEB_FETCH_MIN_VALID_CHARS` (`250`), or body matches JS challenge shells (`Enable JavaScript and cookies`, `Just a moment...`, `Checking your browser`, `Please turn JavaScript on`).
3. **Second Baton — `ark` (`internal/adapter/webfetch/ark.go`)**:
   - Calls `POST {XLH_VOLC_ARK_BASE_URL}/responses` with `tools: [{"type": "web_fetch"}]` instructing extraction of verbatim Markdown facts/tables from the validated public URL.
4. **Summary Safety Net & Oversized Page Extraction**:
   - If all configured batons fail, returns `ErrFetchUnavailable` and `DeepSearchExecutor` retains the search item's `Summary`/`Snippet` (`status="degraded"`).
   - Fetched Markdown is capped at `50,000` runes: if `<= 7,000` runes, passed straight to `EvidenceStore`; if `> 7,000` runes, compressed via concurrent targeted extraction scoped to the active sub-query (`~2,500` runes, paragraph-safe `7,000`-rune fallback on timeout).
