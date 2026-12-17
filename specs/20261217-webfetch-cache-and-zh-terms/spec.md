# WebFetch Raw-Page Cache, Singleflight & Chinese Game Terminology Localization

- Status: `DRAFT`
- Owner: Red
- Source: User request (2026-12-17) following live Deep Search E2E verification
- Branch: `feat/webfetch-cache-and-zh-terms`
- Mode: `LITE`

## Goal

1. Eliminate duplicate webpage fetches and unnecessary Tavily `/extract` credit usage when multiple questions or concurrent turns target the same URL, by adding a URL-level raw-page cache (Redis 15-minute TTL + in-process `singleflight`) at the `webfetch.ChainFetcher` boundary, while keeping per-question `ExtractRelevant` completely uncached and isolated.
2. Reduce tail latency on JS-heavy/overseas websites by tightening `XLH_WEB_FETCH_NAIVE_TIMEOUT` default from `4s` to `2.5s` without introducing hedged double-billing.
3. Improve Chinese readability of Deep Search answers synthesized from English patch notes or guides by adding explicit game-terminology localization rules to `prompts/synthesis.md`.

## Decisions

- **Cache boundary**: Cache ONLY the normalized raw Markdown `PageContent` keyed by `sha256(normalizedURL)` (`<prefix>:webfetch:page:<sha256>`), TTL `15m` (configurable via `XLH_WEB_FETCH_CACHE_TTL`, `0` disables caching). NEVER cache `ExtractRelevant` outputs so different questions on the same URL remain accurate and isolated.
- **Singleflight**: Deduplicate concurrent in-flight fetches for the exact same normalized URL inside `ChainFetcher` (using a lightweight keyed in-process singleflight) so simultaneous requests only hit `naive` / `tavily /extract` once.
- **Fail-open cache degradation**: Redis read/write failures log a warning and transparently fall through to live `ChainFetcher` execution; SSRF validation (`ValidatePublicURL`) ALWAYS executes before cache lookup or singleflight.
- **Keep existing context-budget thresholds**: Retain `RawMaxChars=50000`, `PassthroughChars=7000`, `ExtractTargetChars=2500` to prevent Context Rot / Lost-in-the-Middle degradation.
- **Terminology localization**: Enforce official/community-standard Chinese names for weapons, characters/legends/agents, skills, attachments, maps, and modes in `prompts/synthesis.md`, with optional `中文名（English）` on first mention and Chinese thereafter.

## Scope

### In scope
- `internal/adapter/webfetch/cache.go` (Redis-backed `PageCache` interface + Redis implementation + fail-open error handling)
- `internal/adapter/webfetch/chain.go` (wire optional `PageCache` + keyed in-process `singleflight` after SSRF pre-flight)
- `internal/config/config.go` (`XLH_WEB_FETCH_NAIVE_TIMEOUT` default `2.5s`, `XLH_WEB_FETCH_CACHE_TTL` default `15m`)
- `cmd/xiaolanhe/main.go` (wire `webfetch.NewRedisPageCache(redisConnection, cfg.Redis.KeyPrefix, cfg.WebFetch.CacheTTL)` into `ChainFetcher`)
- `prompts/synthesis.md` (add Chinese game-terminology localization rule under `<citation_and_formatting>`)
- Unit tests in `internal/adapter/webfetch/webfetch_test.go` and `internal/config/config_test.go`

### Non-goals
- No hedged/speculative racing between `naive` and `tavily /extract` (avoids wasted Tavily credits).
- No changes to `PassthroughChars` (`7000`), `RawMaxChars` (`50000`), or `ExtractTargetChars` (`2500`).
- No caching of `ExtractRelevant` LLM responses.

## Current-State Evidence

- **Reusable**: `internal/adapter/webfetch/chain.go` (`ChainFetcher`, SSRF pre-flight via `ValidatePublicURL`), `cmd/xiaolanhe/main.go` (`redisConnection` already initialized and shared with `steamprice.NewRedisCache`), `prompts/synthesis.md`.
- **Migration debt**: None in scope.
- **Uncertain**: None; Redis key prefix and connection lifecycle are already established in `cmd/xiaolanhe/main.go`.

## Acceptance Criteria

- AC1: Calling `ChainFetcher.Fetch` twice for the same public URL within `CacheTTL` hits the cache on the second call (0 downstream `naive`/`tavily` calls) and returns the cached `PageContent`.
- AC2: Concurrent `ChainFetcher.Fetch` calls for the same URL coalesce via `singleflight` so downstream fetchers execute only once; SSRF-blocked URLs are rejected before cache lookup and never hit Redis or downstream fetchers.
- AC3: Redis cache errors degrade gracefully (fail-open) without breaking `Fetch`; `XLH_WEB_FETCH_NAIVE_TIMEOUT` defaults to `2.5s` and `XLH_WEB_FETCH_CACHE_TTL` defaults to `15m`.
- AC4: `prompts/synthesis.md` explicitly requires Chinese official/community game terminology (with optional `中文名（English）` on first mention) for English source evidence, and live ECS Deep Search on Apex Season 31 patch notes outputs natural Chinese weapon/legend/mode names while reusing cached pages on repeat queries.

## Assumptions And Open Questions

- Assumes ECS Redis container (`deploy-redis-1`) has sufficient headroom for 15-minute `<=50KB` cached pages (currently `4 MiB / 96 MiB` used).

## Clarify Decisions

- User explicitly requested bundling `web_fetch` URL-level Redis 15m cache + `singleflight` + `NaiveTimeout=2.5s` with `prompts/synthesis.md` Chinese terminology localization in one PR, and requested strict adherence to `xiaolanhe-feature-workflow` spec-first review before production code edits.
