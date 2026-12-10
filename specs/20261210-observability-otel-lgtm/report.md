# Delivery Report: Local Full-Stack Observability (Grafana OTel-LGTM)

- **Spec**: `specs/20261210-observability-otel-lgtm/`
- **Branch**: `feat/observability-otel-lgtm`
- **Date**: 2026-12-10
- **Status**: **READY — All Tasks Complete (T1–T5 DONE)**

## 1. Summary of Changes

- **Config (`internal/config/config.go`, `observability_test.go`)**: Added `ObservabilityConfig` (`XLH_OTEL_ENABLED=false` by default, `XLH_OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318`, `XLH_OTEL_SERVICE_NAME=xiaolanhe`, `XLH_OTEL_SAMPLE_RATIO=1.0`).
- **Telemetry Platform Package (`internal/platform/telemetry/`)**: Implemented `Setup` (OTLP/HTTP trace exporter with noop fallback when disabled), `StartSpan`, `RecordError`, `TraceIDFromContext`, and `TraceContextHandler` (`slog.Handler` wrapper injecting `trace_id` and `span_id` on traced contexts).
- **Boundary Span Instrumentation (`cmd/xiaolanhe/main.go`, `internal/entry/http.go`, `internal/assistant/agent/eino/triage_node.go`, `internal/adapter/{eino/nodes.go,websearch/fallback.go,webfetch/chain.go}`)**:
  - Root HTTP span + `X-Trace-Id` developer header on non-probe routes.
  - Child spans for `assistant.triage`, `assistant.web_search`, `assistant.web_fetch`, and `assistant.synthesis` / `assistant.synthesis.stream_start`.
  - Clean Architecture strictly preserved (`usecase` and `entity` contain zero OTel imports).
- **Single-Container Grafana OTel-LGTM Stack (`deploy/docker-compose.observability.yml`, `deploy/observability/`)**:
  - Runs `grafana/otel-lgtm:0.11.12` (Prometheus + Loki + Tempo + OTel Collector + Grafana on `http://127.0.0.1:3000`).
  - Configures OTel Collector `prometheus/collector` receiver to scrape `http://host.docker.internal:8080/metrics` with Bearer `XLH_METRICS_TOKEN`.
  - Pre-provisions the 6-panel **XiaoLanHe Full-Stack & Agent Overview** dashboard (`uid: xiaolanhe-overview`).
- **CI Container Smoke Alignment (`scripts/ci-openai-stub.py`, `scripts/smoke-product.sh`)**:
  - Aligned the deterministic CI OpenAI stub with `UnifiedAssistant` (`TriageNode` JSON + `[ev_1]` citation marker) and updated `smoke-product.sh` to assert structured `.citations` instead of the retired legacy `\n\n来源：` suffix.

## 2. Verification Results

- `go test -race -count=1 ./internal/platform/telemetry/... ./internal/config/... ./internal/assistant/... ./internal/adapter/eino/... ./internal/adapter/websearch/... ./internal/adapter/webfetch/... ./internal/entry/... ./cmd/...`: **PASS**
- `make eval`: **70/70 PASS**
- `make hooks` / `make architecture` / `make spec-drift`: **PASS**
- `python3 scripts/test-ci-openai-stub.py`: **PASS**
- **Live E2E Observability Smoke**:
  - `GET http://127.0.0.1:8080/readyz` -> `{"status":"ready"}`
  - `GET http://127.0.0.1:8080/api/system/ping` -> `HTTP/1.1 200 OK` with `X-Trace-Id: 263e50fa71cf04937f768b8b7bf78752`
  - Grafana API `GET http://127.0.0.1:3000/api/dashboards/uid/xiaolanhe-overview` -> `title: XiaoLanHe Full-Stack & Agent Overview panels: 6`
  - Prometheus API `xiaolanhe_mysql_pool_open_connections` -> live scraped value `1` from `host.docker.internal:8080`
  - Tempo API `/api/traces/263e50fa71cf04937f768b8b7bf78752` -> ingested live span `GET /api/system/ping` under service `xiaolanhe`.
