# Test Plan: Real Steam Game Catalog & LightRAG Knowledge Ingestion

## Unit & Contract Tests (PRE_MERGE)

1. **`internal/ingestion/steam/cleaner_test.go`**:
   - Verifies Steam HTML (`<h1>`, `<br>`, `<ul><li>`, `&amp;`, `&quot;`) and Steam BBCode (`[h2]`, `[list][*]`, `[url=https://...]text[/url]`, `[img]...[/img]`) are converted into clean Markdown without residual tags or control characters rejected by `knowledgeentity.NormalizeDraft`.
   - Verifies PC requirements extraction (`minimum` / `recommended`) and release date parsing across Chinese (`2024 年 8 月 20 日`) and English (`Aug 20, 2024`) formats.
2. **`internal/ingestion/steam/client_test.go`**:
   - Uses `httptest.NewServer` fixtures for bilingual `appdetails` (paid game + F2P game) and `GetNewsForApp`, verifying `CatalogSeedGame` mapping (Chinese name, English + custom aliases, platforms, CNY/USD minor amounts) and `knowledgeentity.NormalizeDraft` compatibility of generated guide & patch-note drafts.
3. **Repository Gates**:
   - `make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, `make postgres-static`.

## Live ECS Verification (POST_DEPLOY)

1. Verify `deploy-lightrag-1` `/health` shows `"summary_language": "Simplified Chinese"`.
2. Run `ingest-steam` on Hangzhou ECS (`121.41.28.41`) and verify `GET http://121.41.28.41:8088/api/games` returns populated real Steam games and LightRAG documents reach `PROCESSED` status.
