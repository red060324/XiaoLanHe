# Tasks: Grafana OTel-LGTM Observability

- [x] **T1 (PRE_MERGE)**: Add `ObservabilityConfig` to `internal/config/config.go` with validation and unit tests (`XLH_OTEL_*`).
- [x] **T2 (PRE_MERGE)**: Implement `internal/platform/telemetry/` (`Setup`, OTLP/HTTP trace exporter, noop mode when disabled, `TraceContextHandler` for `slog` `trace_id`/`span_id` injection) + unit tests with `sdktrace/tracetest`.
- [x] **T3 (PRE_MERGE)**: Add HTTP root tracing middleware (`X-Trace-Id`) in `internal/entry/http.go` and child spans at boundary adapters (`internal/adapter/eino/`, `internal/adapter/websearch/`, `internal/adapter/webfetch/`, `internal/assistant/agent/eino/`) + wire startup/shutdown in `cmd/xiaolanhe/main.go`.
- [x] **T4 (PRE_MERGE)**: Add `deploy/docker-compose.observability.yml`, OTel Collector Prometheus scrape config, and pre-provisioned Grafana dashboard `deploy/observability/grafana/dashboards/xiaolanhe-overview.json` + `Makefile` targets (`observability-up` / `observability-down`) + `ARCHITECTURE.md` update.
- [x] **T5 (PRE_MERGE)**: Run full local verification (`gofmt`, `go test -race`, `make eval`, `make hooks`, `make architecture`, `make spec-drift`), start `grafana/otel-lgtm` locally, verify metrics + trace + correlated logs in Grafana/Prometheus/Tempo, and write `report.md`.
