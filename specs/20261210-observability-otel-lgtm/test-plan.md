# Test Plan: Grafana OTel-LGTM Observability

## 1. Unit & Race Tests (Deterministic, Offline)

1. `internal/config`:
   - Default `XLH_OTEL_ENABLED=false`, valid custom endpoint/ratio parsing, rejection of invalid sample ratio (`<=0` or `>1`) and invalid URL.
2. `internal/platform/telemetry`:
   - `Enabled=false` returns noop provider and clean shutdown without network calls.
   - `TraceContextHandler` injects `trace_id` and `span_id` when a valid span is in `context.Context`, and omits them cleanly when no span is active.
   - `sdktrace/tracetest.InMemoryExporter` verifies span hierarchy and bounded safe attributes (no secret leakage).
3. `internal/entry`:
   - HTTP middleware creates root span, records status code, and emits `X-Trace-Id` header when tracing is active.

## 2. Static & Architecture Gates

- `make fmt-check`
- `make vet`
- `go test -race -count=1 ./internal/... ./cmd/...`
- `make eval` (70/70)
- `make hooks`
- `make architecture` (verify `usecase`/`entity` remain 100% free of OTel imports)
- `make spec-drift`
- `docker compose -f deploy/docker-compose.observability.yml config --quiet`

## 3. Live Local E2E Smoke (With `grafana/otel-lgtm`)

1. Start `deploy/docker-compose.observability.yml` and verify Grafana (`http://127.0.0.1:3000/api/health`) returns `ok`.
2. Restart `./xiaolanhe` with `XLH_OTEL_ENABLED=true`.
3. Send a real chat request to `http://127.0.0.1:8080/api/chat/stream`, confirm `X-Trace-Id` header is returned, verify the trace appears in Tempo API and `xiaolanhe_assistant_*` metrics appear in Prometheus API.
