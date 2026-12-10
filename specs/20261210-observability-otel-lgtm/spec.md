# Feature Spec: Local Full-Stack Observability (Grafana OTel-LGTM: Metrics + Logs + Traces)

- **Branch**: `feat/observability-otel-lgtm`
- **Date**: 2026-12-10
- **Owner**: Red
- **Status**: DRAFT — Awaiting Review

## 1. Goal

Provide a 100% free, open-source, single-container observability stack (`grafana/otel-lgtm`: Prometheus + Loki + Tempo + OTel Collector + Grafana) wired into XiaoLanHe so developers can diagnose latency, errors, fallback cascades, token cost, and Agent retrieval quality across **Metrics → Traces → Logs** from a single local Grafana UI (`http://127.0.0.1:3000`).

## 2. Non-Goals

- No paid/SaaS APM or cloud telemetry vendors.
- No user-facing trace/log IDs leaked into end-user chat UI error messages (developer-facing only, via HTTP response header `X-Trace-Id` + structured logs + Grafana).
- No breaking changes to existing `/metrics` Prometheus exposition, `/healthz`, `/readyz`, or Clean Architecture layer boundaries (`usecase`/`entity` must NOT import OpenTelemetry or adapter packages).
- No mandatory runtime dependency: when `XLH_OTEL_ENABLED=false` (default in CI/unit tests), tracing is a zero-overhead noop and application startup succeeds without an OTel Collector.

## 3. Functional Requirements

1. **Optional OpenTelemetry Tracing (`internal/platform/telemetry`)**:
   - Controlled by env vars:
     - `XLH_OTEL_ENABLED` (default `false`)
     - `XLH_OTEL_EXPORTER_OTLP_ENDPOINT` (default `http://127.0.0.1:4318`, OTLP/HTTP)
     - `XLH_OTEL_SERVICE_NAME` (default `xiaolanhe`)
     - `XLH_OTEL_SAMPLE_RATIO` (default `1.0` in `(0, 1]`)
   - Graceful shutdown flushes pending spans on process exit.
   - Zero-panic, non-blocking export: collector downtime must NEVER fail or slow down user requests.
2. **Trace-Log Correlation (`trace_id` + `span_id` in `slog`)**:
   - Wrap the default `slog.Handler` with a lightweight `TraceContextHandler` that automatically appends `trace_id` and `span_id` to every `*Context` log record when a valid span exists in `ctx` (still strictly excluding secrets, raw prompts, and API keys).
3. **Key Spans Across HTTP + Agent Pipeline**:
   - HTTP entry middleware (`internal/entry/http.go`): root server span per request (`http.method`, `http.route`, `http.status_code`), attaches `X-Trace-Id` response header when tracing is active.
   - Agent & retrieval spans (implemented cleanly at boundary/platform without violating `check-architecture.sh`):
     - `assistant.prepare` / `assistant.triage` (`tier`, `skill_id`, `fallback_reason`)
     - `assistant.retrieval` (`source`, `evidence_count`, `partial`)
     - `assistant.fast_web_read` / `assistant.deep_search` (`rounds`, `fetched_pages`)
     - `assistant.web_search` (`provider`, `degraded`) & `assistant.web_fetch` (`provider`)
     - `assistant.synthesis` (`route`, `response_mode`, `citations_count`)
4. **One-Command Local `grafana/otel-lgtm` Compose & Pre-Provisioned Dashboard**:
   - Add `deploy/docker-compose.observability.yml` running `grafana/otel-lgtm` (Grafana on `127.0.0.1:3000`, OTLP HTTP on `127.0.0.1:4318`, OTLP gRPC on `127.0.0.1:4317`) plus a Prometheus scrape job targeting `host.docker.internal:8080/metrics` with `XLH_METRICS_TOKEN` Bearer auth (or local scrape config).
   - Provision a ready-to-use **XiaoLanHe Full-Stack & Agent Overview** Grafana dashboard JSON covering:
     - Agent QPS & latency by tier (`T0`–`T4`), TTFT P50/P95, fallback rate
     - Web search & web fetch success/degraded/error counts by provider (`ark`, `searxng`, `naive`)
     - LLM request latency & token usage (`xiaolanhe_model_*`)
     - LightRAG query latency & health, MySQL connection pool & retries, Flash Sale operations
     - Explore links for Tempo Traces and Loki Logs correlated by `trace_id`.

## 4. Acceptance Criteria

- [ ] `XLH_OTEL_ENABLED=false` leaves CI, unit tests, and default startup 100% unaffected (zero external network calls).
- [ ] `XLH_OTEL_ENABLED=true` exports spans to `grafana/otel-lgtm` and `slog.*Context` automatically logs `trace_id` & `span_id`.
- [ ] Starting `deploy/docker-compose.observability.yml` exposes Grafana at `http://127.0.0.1:3000` with the pre-provisioned **XiaoLanHe Full-Stack & Agent Overview** dashboard populated from live `/metrics` and Tempo traces.
- [ ] All Clean Architecture (`make architecture`), hooks (`make hooks`), Go `-race` tests, and 70/70 eval cases pass.
