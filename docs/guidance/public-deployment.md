# Public Deployment

XiaoLanHe deploys as a single Go web service backed by PostgreSQL 17, Redis 7.4,
official LightRAG 1.5.7, and self-hosted SearXNG. Legacy MySQL adapters,
migrations, and cutover tooling have been removed from the repository.

In the default single-node production profile (`deploy/docker-compose.ecs-2g.yml`),
PostgreSQL 17 hosts two isolated databases on one instance:

- `xiaolanhe`: all application relational tables, embedded SQL migrations
  (`migrations/postgres/`), and `pgvector` embeddings for community hybrid
  recommendations.
- `lightrag`: LightRAG's KV (`PGKVStorage`), doc-status (`PGDocStatusStorage`),
  vector (`PGVectorStorage` via `pgvector`), and graph (`PGGraphStorage` via
  `Apache AGE`) tables. The Go application accesses LightRAG exclusively through
  the official LightRAG HTTP API and never reads or writes `lightrag` tables
  directly.

This repository contains deployment templates, CI workflows, and validation
tools. It never purchases, provisions, or destructively wipes production cloud
resources automatically.

## Storage Ownership

| Data | System of record | Notes |
|---|---|---|
| accounts, sessions, profiles, conversations, feedback, admin ops indexes | PostgreSQL 17 (`xiaolanhe` DB) | UTC timestamps, `pgxpool`, embedded migrations (`migrations/postgres/`) |
| catalog, community (posts, comments, channels, topics, `pgvector` embeddings), promotions, orders, payments | PostgreSQL 17 (`xiaolanhe` DB) | foreign keys, checks, and durable idempotency |
| L1 working state, L2 profile cache, Steam price cache, web-fetch cache, auth rate limits | Redis 7.4 | AOF persistence; never the durable system of record |
| knowledge documents, chunks, entities, relations, vectors, ingestion status | Official LightRAG 1.5.7 -> PostgreSQL 17 (`lightrag` DB) | `PGKVStorage` + `PGDocStatusStorage` + `PGVectorStorage` + `PGGraphStorage` |
| live web search fallback | SearXNG | secondary fallback behind Tavily (`XLH_SEARCH_PROVIDER=auto`) |
| in-process technical observability (metrics, redacted logs, local traces) | Go process memory (`<= 4 MiB` cap) | bounded ring buffers reset on restart; zero PG writes and zero extra containers |
| optional flash-sale reservation events | Redis Lua + RocketMQ 5.3.2 | disabled by default (`XLH_FLASH_SALE_ENABLED=false`); PostgreSQL remains the final stock/idempotency boundary |

## Single-Node 2 vCPU / 2 GiB ECS Production Topology

`deploy/docker-compose.ecs-2g.yml` runs the pinned 5-container stack tuned for
a shared 2 vCPU / 2 GiB ECS node:

| Service | Container Role | Memory Cap (`mem_limit`) | Network Exposure |
|---|---|---|---|
| `postgres` | Custom PG 17 image (`deploy/postgres/Dockerfile`) with `pgvector` + `Apache AGE` | `420m` | Internal Compose network only |
| `redis` | `redis:7.4-alpine` with password auth and AOF | `96m` | Internal Compose network only |
| `lightrag` | Official LightRAG 1.5.7 (`deploy/lightrag/Dockerfile.ecs`) backed by PG `lightrag` DB | `512m` | Loopback only (`127.0.0.1:9621`) + internal Compose network |
| `searxng` | Self-hosted `searxng/searxng` fallback search engine | `256m` | Internal Compose network only |
| `xiaolanhe` | Go monolith + embedded React SPA | `192m` | Public HTTP (`XLH_HTTP_PORT`, Compose default `:80` -> container `:8088`; `deploy/ecs-2g.env.example` sets `8088`) |

### Bootstrap & Environment Setup

1. Copy [`deploy/ecs-2g.env.example`](../../deploy/ecs-2g.env.example) to
   `deploy/ecs-2g.env` on the host and replace every placeholder with distinct
   high-entropy credentials (`XLH_POSTGRES_PASSWORD`, `XLH_REDIS_PASSWORD`,
   `XLH_LIGHTRAG_API_KEY` >= 32 chars, DashScope and Tavily keys). Never commit
   `deploy/ecs-2g.env`.
2. Start or update the stack:

```bash
docker compose --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --build
```

3. Verify readiness and resource bounds without printing environment secrets:

```bash
docker ps --format '{{.Names}} {{.Image}} {{.Status}}'
docker stats --no-stream --format '{{.Name}} mem={{.MemUsage}} pct={{.MemPerc}}'
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/readyz
```

### Automated CI/CD Release Gate

`.github/workflows/deploy-ecs.yml` enforces a unified release pipeline:

- **Pull Requests**: runs `Repository checks` (`make pr-check BASE_REF=...`)
  only; no deployment credentials are exposed.
- **Push to `master` (or manual `workflow_dispatch` on `master`)**: runs
  `Repository checks` -> builds and pushes the immutable commit-SHA image to
  Aliyun ACR -> pulls from VPC ACR on the Hangzhou ECS host and recreates
  `xiaolanhe` while leaving stateful containers untouched.

### Domain, HTTPS & Cookie Security

- During IP-only operation (before ICP filing / TLS termination), `XLH_HTTP_PORT=8088`,
  `XLH_PUBLIC_ORIGIN=http://<ECS_IP>:8088`, and `XLH_COOKIE_SECURE=false` are used.
- Once a custom domain and reverse-proxy TLS termination (e.g. Caddy/Nginx on
  `:443`) are configured, update `XLH_PUBLIC_ORIGIN=https://<domain>` and set
  `XLH_COOKIE_SECURE=true`.
- Keep `XLH_METRICS_TOKEN` unset unless scraping `GET /metrics` from a trusted
  private collector over an authenticated channel (`Authorization: Bearer <token>`).
- Optional external OTLP export (`XLH_OTEL_ENABLED=true`,
  `XLH_OTEL_EXPORTER_OTLP_ENDPOINT`) is off by default on 2G ECS; local/off-host
  LGTM testing uses `deploy/docker-compose.observability.yml`.

## Backup, Restore & Rollback

### PostgreSQL 17 (`xiaolanhe` and `lightrag` databases)

Take consistent logical backups of both databases before major upgrades or
manual data maintenance:

```bash
docker exec deploy-postgres-1 pg_dump -U xlh -Fc xiaolanhe > xiaolanhe-$(date +%Y%m%d).dump
docker exec deploy-postgres-1 pg_dump -U xlh -Fc lightrag  > lightrag-$(date +%Y%m%d).dump
```

Rehearse restores into an isolated PostgreSQL 17 instance with `pgvector` and
`Apache AGE` installed using `pg_restore --clean --if-exists`, then verify
schema migrations (`schema_migrations`), row counts, and LightRAG `/health`.

### Application Rollback

All database migrations in `migrations/postgres/` are designed to be backward
compatible across adjacent application releases. To roll back the `xiaolanhe`
service to a prior commit SHA image tag without disturbing stateful volumes,
re-pin the image tag in the ECS deployment and recreate `xiaolanhe`, then
re-verify `/healthz` and `/readyz`.

## Optional Local Integration Profiles

These checked-in profiles are **not** deployed on the 2G ECS node; they remain
available for local integration testing and static verification:

1. **Local Middleware Stack (`deploy/docker-compose.middleware.yml`)**: starts
   PostgreSQL 17, Redis 7.4, and RocketMQ 5.3.2 on loopback (`make middleware-up`)
   for local development and optional flash-sale integration testing.
2. **LightRAG + Milvus + Rebuild Fence Stack (`deploy/docker-compose.lightrag.yml`)**:
   pins official LightRAG 1.5.7 with `JsonKVStorage`, `MilvusVectorDBStorage`
   (Milvus 2.6.11 + etcd 3.5.25 + MinIO), `NetworkXStorage`, and
   `JsonDocStatusStorage`, guarded by the five-state rebuild fence. Always use
   `make lightrag-static`, `make lightrag-bootstrap-empty`, and `make lightrag-up`
   (see [`deploy/lightrag/README.md`](../../deploy/lightrag/README.md)); never
   run bare `docker compose up` on that file.
3. **Local Observability Stack (`deploy/docker-compose.observability.yml`)**:
   runs `grafana/otel-lgtm` locally with pre-provisioned PostgreSQL/HTTP/Assistant
   dashboards under `deploy/observability/`.

## Verification Targets

```bash
make pr-check BASE_REF=origin/master
make postgres-static
make milvus-static
make fence-static
make verify
```

Live integration targets (`make postgres-live`, `make milvus-live`,
`make fence-live`, `make lightrag-live`) require explicitly configured local
services and are documented in [`local-verification.md`](local-verification.md).
