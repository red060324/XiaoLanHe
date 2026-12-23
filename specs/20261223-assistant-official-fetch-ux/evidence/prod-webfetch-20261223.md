# 生产链路与抓取探活取证（2026-12-23 `session_id=20`）

- 来源：杭州 2G ECS 只读日志（`request_id=2309e860ebf4ff14d01ce06175f13bbf`、`trace_id=c351cc6f7a564f6d98b31c8c9b8a1f59`）、`/admin/observability` 链路瀑布图截图与 ECS 容器外网只读 `curl` 探活（不含任何密钥或环境变量）。

## 1. 链路瀑布图观测（`T2_RESEARCH`, `latency_ms=24492`, `ttft_ms=16552`）

- `assistant.triage`（ok）：`tier=T2_RESEARCH`、`skill_id=research_guide`、`web.enabled=true`，生成 2 条中英混杂子查询：`Apex Legends 2026 最新赛季 更新内容 / Apex Legends 当前版本 平衡性调整`
- `assistant.lightrag.search`（ok）：`mode=mix`、`results=5`、`latency_ms=8949`
- `assistant.web_search` ×2（ok）：`provider=tavily`、`freshness=recent`、`results=5`、`degraded=false`（全部命中 2026-11-25 至 2026-12-15 Season 31 Split 2 资讯，但因中英混杂查询 + `max_results=5`，`ea.com` 英文官网未进前 5）
- `assistant.web_fetch` #1（error）：`error.class=deadline`、`fetch.cache_hit=false`（`fastNaiveChain` 2.2s 超时）
- `assistant.web_fetch` #2（error）：`error.class=deadline`、`fetch.cache_hit=false`（`fastNaiveChain` 2.2s 超时）
- `assistant.web_fetch` #3（error）：`error.class=internal_error`、`fetch.cache_hit=false`（单篇 `tavilyFallbackChain` 选中 Tier 2 的 `steamdb.info`，被 Cloudflare 拦截返回 `ErrInsufficientContent`，被遥测误归类为 `internal_error`，且未尝试第 2 篇候选）
- 前端折叠栏对本次 `T2_RESEARCH`（`deepSearch=false`）仍显示「✦ 已深度思考」，与真正的 `T4_DEEP_SEARCH` 混淆。

## 2. 杭州 ECS 外网出站探活（2026-12-23 实测）

```text
https://steamdb.info/patchnotes/26772072                          -> HTTP 403 (0.93s, Cloudflare)
https://www.sportskeeda.com/esports/apex-legends-season-31-...    -> HTTP 403 (dns=0.65s tls=1.75s total=2.11s)
https://games.gg/zh-CN/apex-legends/guides/...                    -> HTTP 403 (dns=0.12s tls=1.34s total=2.48s)
https://www.ea.com/games/apex-legends/news                        -> HTTP 301 (dns=0.45s tls=0.58s total=0.67s)
```
