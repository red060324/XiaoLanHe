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
| `xiaolanhe` | Go monolith + embedded React SPA | `192m` | Loopback only (`${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}` -> container `:8088`), reverse-proxied by host `/opt/gateway/` Caddy |

### Bootstrap & Environment Setup

1. Copy [`deploy/ecs-2g.env.example`](../../deploy/ecs-2g.env.example) to
   `deploy/ecs-2g.env` on the host and replace every placeholder with distinct
   high-entropy credentials (`XLH_POSTGRES_PASSWORD`, `XLH_REDIS_PASSWORD`,
   `XLH_LIGHTRAG_API_KEY` >= 32 chars, DashScope and Tavily keys). Never commit
   `deploy/ecs-2g.env`.
2. Start or maintain the stack (always include `-p deploy` to match the CI/CD project name and avoid duplicate containers). On production ECS, `/opt/xiaolanhe` is a **deployment runtime directory** that consumes CI/CD release artifacts (not a manual `git pull` development workspace); the host retains only private `deploy/ecs-2g.env` credentials and persistent Docker volumes:

```bash
# Initial bootstrap on a fresh host
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --build

# Emergency app-only manual restart (routine Compose & image updates are synced automatically by CI/CD)
XLH_APP_IMAGE=crpi-80dvxw9gjxwditzc-vpc.cn-hangzhou.personal.cr.aliyuncs.com/red-1/xiaolanhe:latest \
  docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe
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
  `Repository checks` (`verify`) and evaluates `scripts/check-deploy-needed.sh`
  (`should_deploy`). Docs/Spec-only pushes stop after `verify`; runtime, build,
  Compose, or workflow changes (and any `workflow_dispatch`) proceed to build
  and push the immutable image to Aliyun ACR -> upload `deploy/docker-compose.ecs-2g.yml`
  to an isolated `/tmp/xlh-compose-sync-<run_id>-<attempt>` staging directory ->
  validate it with `docker compose ... config --quiet` against the host's
  strictly read-only `deploy/ecs-2g.env` and atomically replace
  `/opt/xiaolanhe/deploy/docker-compose.ecs-2g.yml` (leaving the existing file
  untouched on validation failure) -> pull by `@sha256` digest from VPC ACR ->
  recreate `xiaolanhe` with `--no-build --no-deps` -> verify `/healthz`,
  running container `.Image == expected`, and port binding -> prune only stale
  `xiaolanhe` tags and dangling layers.
- **Stateful services boundary**: because CI/CD intentionally runs
  `up -d --no-build --no-deps xiaolanhe`, Compose changes affecting stateful
  containers (`postgres`, `redis`, `lightrag`, `searxng`) are synced to disk
  without automatically restarting those containers; apply stateful service
  changes deliberately during a planned maintenance window.

### Domain, HTTPS & Cookie Security

- In production on the shared Hangzhou ECS, TLS termination and `:80/:443`
  ingress are managed by the independent host gateway under `/opt/gateway/`
  (Caddy, shared with KiraStream; do not embed Caddy into
  `deploy/docker-compose.ecs-2g.yml` and do not modify `/opt/gateway/` or
  KiraStream `:8080` from XiaoLanHe deployments).
- `bluebox.redverse.top` proxies to `127.0.0.1:8088` (`flush_interval -1` for
  SSE streaming). XiaoLanHe binds to loopback by default
  (`XLH_HTTP_BIND=127.0.0.1`, `XLH_HTTP_PORT=8088`), with
  `XLH_PUBLIC_ORIGIN=https://bluebox.redverse.top` and `XLH_COOKIE_SECURE=true`,
  while public TCP `8088` remains closed in the ECS security group.
- Only during local/pre-TLS IP-only operation should `XLH_HTTP_BIND=0.0.0.0`,
  `XLH_PUBLIC_ORIGIN=http://<HOST_IP>:8088`, and `XLH_COOKIE_SECURE=false` be
  set explicitly.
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
compatible across adjacent application releases. Because `deploy-ecs.yml` keeps
`deploy/ecs-2g.env` strictly read-only, roll back `xiaolanhe` to a prior
commit-SHA tag or immutable `@sha256` digest without disturbing stateful volumes
by explicitly pulling from VPC ACR and recreating with `-p deploy --no-build --no-deps`:

```bash
export XLH_APP_IMAGE="crpi-80dvxw9gjxwditzc-vpc.cn-hangzhou.personal.cr.aliyuncs.com/red-1/xiaolanhe:<PREVIOUS_SHA_OR_DIGEST>"
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml pull xiaolanhe
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/readyz
```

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
