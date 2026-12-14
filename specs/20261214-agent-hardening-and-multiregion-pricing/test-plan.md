# Test Plan: Agent Hardening & Multi-Region Pricing

1. **`internal/adapter/steamprice/client_test.go`**:
   - Mock `httptest.Server` for Steam `storesearch` + multi-region `appdetails` (`CN`, `HK`, `US`, `JP`, `TW`, plus user-requested `KR`); verify formatted comparison table, discount calculation, and Redis cache hit avoiding repeat HTTP calls.
2. **`internal/usecase/citations_test.go`**:
   - Verify `[1]`, `[1, 2]`, `[1、2]`, legacy `[ev_2]`, out-of-range `[99]` stripping, `` `arr[1]` `` / ```` ```go\ns[1]\n``` ```` code-block preservation, and stripping of both `[外网资讯，非站内售价]` and `[外网权威正文，非站内售价]`.
3. **`internal/assistant/usecase/preference_extractor_test.go` & `memory_test.go`**:
   - Verify Mem0-style `remove*` and bidirectional mutual exclusion (`addDisliked: ["魂类"]` evicts `"魂类"` from `FavoriteGenres`) and line-safe Markdown summary truncation.
4. **Full Regression**:
   - `go test -race -count=1 ./internal/... ./migrations/...`
   - `make architecture && make hooks && make web-test`
