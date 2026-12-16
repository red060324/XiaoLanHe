# Search Timeout, ReAct Circuit-Breaker, Web-Only Citations & Deep-Thinking Trace UI Spec

## Background
Live production trace for "对比一下apex和无畏契约" on ECS revealed 5 issues:
1. All 6 `web_search` calls timed out at `5s` (`XLH_SEARCH_TIMEOUT=5s` < Ark web search latency `6-12s`), causing 0 external results for Valorant.
2. ReAct deep search ran 5 turns / 12 tool calls (`ttft_ms=47420`, `latency_ms=60644`) without circuit-breaking repeated `web_search` timeouts or deduplicating missed catalog/KB lookups.
3. Internal catalog and LightRAG chunks (`xlh-<hash>.txt`, `[patch:unknown status:unverified]`) were numbered as inline citations and shown in `参考来源` even though users cannot click them to open a web page.
4. Comparison answers dumped unrequested free-to-play price tables / PC spec sheets for one side and occasionally collapsed Markdown tables onto a single line.
5. The thinking/search progress box looked like a heavy debug log card (`思考与检索过程（共 13 步）` + 13 flat lines + `共 5 轮，调用 12 次工具`).

## Goals
1. **Fix Web Search Timeouts**: Raise ECS `XLH_SEARCH_TIMEOUT`, `XLH_DEEP_SEARCH_WEB_TIMEOUT`, and `XLH_WEB_FETCH_ARK_TIMEOUT` to `15s` (and ReAct default `SearchTimeout` to `15s`) so Ark web search completes reliably.
2. **ReAct Timeout Circuit-Breaker & Dedup**: After 2 consecutive `web_search` failures/timeouts in a single run, short-circuit further `web_search` calls with a clear non-retryable message; deduplicate repeated identical tool queries so TTFT stays fast.
3. **Web/URL-Only Citations**: Only evidence with a public `http(s)://` URL is numbered for `[1]` inline citations and rendered in `参考来源`. Internal catalog/LightRAG facts remain in the LLM synthesis context as unnumbered reference facts so accuracy is preserved without exposing `xlh-<hash>.txt` or `[patch:unknown]`.
4. **Synthesis Prompt & Table Normalization**: Guide symmetric comparison answers (skip unrequested F2P price/spec dumps) and guarantee Markdown table line breaks both in prompt and frontend `normalizeAssistantContent`.
5. **Minimal "已深度思考" Timeline UI**: Replace the heavy bordered card with a frameless subtle header (`正在深度思考…` -> `已深度思考` / `已深度思考 · 查阅 N 篇网页`), auto-collapsed when answer text streams, expanding into a clean left-border timeline with horizontal search-query chips.
