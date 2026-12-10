# Design Plan: Grafana OTel-LGTM Observability

## 1. Architecture & Clean Boundary Compliance

Per `.hooks/check-architecture.sh`:
- `internal/assistant/usecase`, `internal/usecase`, and `entity` packages **must not** import OpenTelemetry SDKs or adapter packages.
- Therefore, all OpenTelemetry SDK initialization, OTLP exporter setup, and `slog.Handler` trace-context enrichment live in **`internal/platform/telemetry/`** (platform layer).
- Span instrumentation is placed strictly at boundary packages allowed to import `internal/platform/telemetry`:
  1. `internal/entry/http.go`: Hertz tracing middleware (extracts/creates root span, records status code, sets `X-Trace-Id`).
  2. `internal/assistant/agent/eino/` (`triage_node.go`, `deep_search_nodes.go`, `web_adapter.go`, `web_fetch_adapter.go`): child spans around Triage, DeepSearch planner/extractor, WebSearch, and WebFetch.
  3. `internal/adapter/eino/` (`nodes.go`, `direct.go`): child span around Synthesis (`GenerateAnswer` / `StreamAnswer`).
  4. `internal/adapter/websearch/` & `internal/adapter/webfetch/`: child spans with provider/degraded attributes.
  5. `cmd/xiaolanhe/main.go`: initializes `telemetry.Setup(ctx, cfg.Observability)` on startup, installs `telemetry.NewTraceSlogHandler(...)` as default `slog.Logger`, and defers `shutdown(ctx)`.

## 2. Config Surface (`internal/config/config.go`)

Add `ObservabilityConfig`:
- `XLH_OTEL_ENABLED` (bool, default `false`)
- `XLH_OTEL_EXPORTER_OTLP_ENDPOINT` (http/https URL, default `http://127.0.0.1:4318`)
- `XLH_OTEL_SERVICE_NAME` (string, default `xiaolanhe`)
- `XLH_OTEL_SAMPLE_RATIO` (float64 in `(0, 1]`, default `1.0`)

## 3. Local Docker Stack (`deploy/observability/` + `deploy/docker-compose.observability.yml`)

- Single container: `grafana/otel-lgtm:0.11.12` (pinned tag, Apache-2.0/AGPLv3, free & open-source).
- Mounts:
  - `deploy/observability/grafana/dashboards/xiaolanhe-overview.json` (auto-provisioned dashboard)
  - `deploy/observability/grafana/provisioning/dashboards/xiaolanhe.yaml`
  - Optional Prometheus scrape config (or OTel Collector `prometheus` receiver) scraping `http://host.docker.internal:8080/metrics` with Bearer token from `XLH_METRICS_TOKEN`.
- Also expose `Makefile` shortcuts (`observability-up`, `observability-down`).

## 4. Failure & Degradation Behavior

- If `grafana/otel-lgtm` is stopped while `XLH_OTEL_ENABLED=true`, OTel `BatchSpanProcessor` drops spans asynchronously after its bounded queue fills; HTTP requests and SSE chat streaming remain completely unblocked.
- Sensitive fields (API keys, auth cookies, raw user messages/prompts) are never attached to span attributes.
