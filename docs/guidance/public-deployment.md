# Public Deployment

XiaoLanHe deploys as a single Go web service backed by PostgreSQL 17
(`pgvector/pgvector:pg17`), Redis 7.4, FalkorDB v4.24.1, the Graphiti 1.0
FastAPI sidecar, and self-hosted SearXNG. Legacy MySQL, LightRAG, Milvus,
Rebuild Fence, and Apache AGE assets have been removed from the repository.

In the single-node production profile (`deploy/docker-compose.ecs-2g.yml`),
PostgreSQL 17 hosts the single `xiaolanhe` database (application relational
tables, embedded SQL migrations under `migrations/postgres/`, `pgvector`
community embeddings, and knowledge truth-store tables `knowledge_documents` /
`knowledge_document_episodes`). FalkorDB stores per-game temporal knowledge
graphs managed exclusively by the Graphiti 1.0 FastAPI sidecar.

This repository contains deployment templates, CI workflows, and validation
tools. It never purchases, provisions, or destructively wipes production cloud
resources automatically.

## Storage Ownership

| Data | System of record | Notes |
|---|---|---|
| accounts, sessions, profiles, conversations, feedback, admin ops indexes | PostgreSQL 17 (`xiaolanhe` DB) | UTC timestamps, `pgxpool`, embedded migrations (`migrations/postgres/`) |
| catalog, community (posts, comments, channels, topics, `pgvector` embeddings), promotions, orders, payments | PostgreSQL 17 (`xiaolanhe` DB) | foreign keys, checks, and durable idempotency |
| authoritative knowledge documents, chapter episodes, ingestion status | PostgreSQL 17 (`xiaolanhe` DB) | `knowledge_documents` & `knowledge_document_episodes` (`TruthStore`) |
| per-game temporal knowledge graphs, entities, bitemporal edges, graph vectors | FalkorDB v4.24.1 via Graphiti 1.0 sidecar | AOF + RDB persistence in `xlh-falkordb-data`; Go app reaches FalkorDB only through `:9622` |
| L1 working state, L2 profile cache, Steam price cache, web-fetch cache, auth rate limits | Redis 7.4 | AOF persistence; never the durable system of record |
| live web search fallback | SearXNG | secondary fallback behind Tavily (`XLH_SEARCH_PROVIDER=auto`) |
| in-process technical observability (metrics, redacted logs, local traces) | Go process memory (`<= 4 MiB` cap) | bounded ring buffers reset on restart; zero PG writes and zero extra containers |
| optional flash-sale reservation events | Redis Lua + RocketMQ 5.3.2 | disabled by default (`XLH_FLASH_SALE_ENABLED=false`); PostgreSQL remains the final stock/idempotency boundary |

## Single-Node 2 vCPU / 2 GiB ECS Production Topology

`deploy/docker-compose.ecs-2g.yml` runs the pinned 6-container stack (`1540m`
total container memory cap) tuned for a shared 2 vCPU / 2 GiB ECS node:

| Service | Container Role | Memory Cap (`mem_limit`) | Network Exposure |
|---|---|---|---|
| `postgres` | Official `pgvector/pgvector:pg17` (`xiaolanhe` DB with `pgvector` + `pg_trgm`) | `420m` | Internal Compose network only |
| `redis` | `redis:7.4-alpine` with password auth and AOF | `96m` | Internal Compose network only |
| `falkordb` | `falkordb/falkordb-server:v4.24.1` with AOF + RDB persistence (`xlh-falkordb-data`) | `320m` | Internal Compose network only |
| `graphiti` | Graphiti 1.0 FastAPI sidecar (`xlh-graphiti:local`, `deploy/graphiti/Dockerfile.ecs`) | `256m` | Loopback only (`127.0.0.1:9622`) + internal Compose network |
| `searxng` | Self-hosted `searxng/searxng` fallback search engine | `256m` | Internal Compose network only |
| `xiaolanhe` | Go monolith + embedded React SPA (`depends_on: postgres, redis, graphiti`) | `192m` | Loopback only (`${XLH_HTTP_BIND:-127.0.0.1}:${XLH_HTTP_PORT:-8088}` -> container `:8088`), reverse-proxied by host `/opt/gateway/` Caddy |

### Bootstrap & Environment Setup

1. Copy [`deploy/ecs-2g.env.example`](../../deploy/ecs-2g.env.example) to
   `deploy/ecs-2g.env` on the host and replace every placeholder with distinct
   high-entropy credentials (`XLH_POSTGRES_PASSWORD`, `XLH_REDIS_PASSWORD`,
   `XLH_GRAPHITI_API_KEY` >= 32 chars, DashScope LLM/Embedding/Rerank keys, and
   Tavily key). Never commit `deploy/ecs-2g.env`.
2. Start or maintain the stack (always include `-p deploy` to match the CI/CD
   project name and avoid duplicate containers). On production ECS,
   `/opt/xiaolanhe` is a **deployment runtime directory** that consumes CI/CD
   release artifacts (not a manual `git pull` development workspace); the host
   retains only private `deploy/ecs-2g.env` credentials and persistent Docker
   volumes:

```bash
# Initial bootstrap on a fresh host
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --build

# Emergency app-only manual restart (routine Compose, sidecar & app updates are synced automatically by CI/CD)
XLH_APP_IMAGE=crpi-80dvxw9gjxwditzc-vpc.cn-hangzhou.personal.cr.aliyuncs.com/red-1/xiaolanhe:latest \
  docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe
```

3. Verify readiness and resource bounds without printing environment secrets:

```bash
docker ps --format '{{.Names}} {{.Image}} {{.Status}}'
docker stats --no-stream --format '{{.Name}} mem={{.MemUsage}} pct={{.MemPerc}}'
curl -fsS http://127.0.0.1:9622/health
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/readyz
```

### Automated CI/CD Release Gate

`.github/workflows/deploy-ecs.yml` enforces a unified release pipeline:

- **Pull Requests**: runs `Repository checks` (`make pr-check BASE_REF=...`)
  only; no deployment credentials are exposed.
- **Push to `master` (or manual `workflow_dispatch` on `master`)**: runs
  `Repository checks` (`verify`) and evaluates `scripts/check-deploy-needed.sh`
  (`should_deploy`). Docs/Spec-only pushes and non-runtime sidecar edits
  (`deploy/graphiti/tests/*`, `README.md`, `._*`) stop after `verify`; runtime,
  `deploy/graphiti/{Dockerfile.ecs,requirements.txt,*.py}`, Compose, or workflow
  changes (and any `workflow_dispatch`) proceed to:
  1. Build and push the immutable `xiaolanhe` image to Aliyun ACR.
  2. Upload `deploy/docker-compose.ecs-2g.yml` and the 8 Graphiti runtime files
     to an isolated `/tmp/xlh-compose-sync-<run_id>-<attempt>` staging directory
     (excluding `tests/` and AppleDouble dotfiles).
  3. Validate all 8 sidecar files and `docker compose ... config --quiet` against
     the strictly read-only host `deploy/ecs-2g.env` before atomically replacing
     `deploy/docker-compose.ecs-2g.yml` and `deploy/graphiti/` (leaving live
     files untouched on validation failure).
  4. Compute the locale-independent SHA-256 fingerprint across the 8 Graphiti
     runtime files (`LC_ALL=C sha256sum`) and compare against `xlh-graphiti:local`
     label `xlh.graphiti.source_sha256`. When changed, tag the prior image as
     `xlh-graphiti:rollback`, build `xlh-graphiti:local` with
     `--build-arg GRAPHITI_SOURCE_SHA256=...`, recreate `graphiti` with
     `--no-build --no-deps`, and verify `127.0.0.1:9622/health` + label match
     before touching `xiaolanhe`. On failure, dump logs, automatically restore
     `xlh-graphiti:local` to the prior image, block `xiaolanhe` rollout and
     pruning, and exit non-zero.
  5. Pull `xiaolanhe` by `@sha256` digest from VPC ACR, recreate `xiaolanhe`
     with `--no-build --no-deps`, verify both `127.0.0.1:8088/healthz` and
     `127.0.0.1:8088/readyz` plus running container `.Image == expected`, and
     prune only stale `xiaolanhe` tags and dangling layers.
- **Stateful services & Python dependency upgrades**: because CI/CD intentionally
  recreates only `graphiti` and `xiaolanhe` with `--no-deps`, Compose changes
  affecting stateful containers (`postgres`, `redis`, `falkordb`, `searxng`) are
  synced to disk without automatically restarting those containers; apply
  stateful changes deliberately during a planned maintenance window. Major
  `deploy/graphiti/requirements.txt` dependency upgrades that re-run `pip install`
  on the 2 GiB host should also be scheduled in a low-peak maintenance window.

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

### PostgreSQL 17 (`xiaolanhe` database) & FalkorDB

Take verified consistent backups of both PostgreSQL and FalkorDB before major
upgrades or manual data maintenance:

```bash
# PostgreSQL logical backup + readability verification
docker exec deploy-postgres-1 pg_dump -U xlh -Fc xiaolanhe > xiaolanhe-$(date +%Y%m%d).dump
docker exec -i deploy-postgres-1 pg_restore -l < xiaolanhe-$(date +%Y%m%d).dump | grep -E 'knowledge_documents|knowledge_document_episodes'

# FalkorDB snapshot backup (confirm no rewrite/save in flight, trigger BGSAVE, wait for LASTSAVE advance)
docker exec deploy-falkordb-1 redis-cli BGSAVE
docker exec deploy-falkordb-1 tar -czf - -C /var/lib/falkordb/data . > falkordb-$(date +%Y%m%d).tar.gz
tar -tzf falkordb-$(date +%Y%m%d).tar.gz
```

Rehearse restores into an isolated `pgvector/pgvector:pg17` instance using
`pg_restore --clean --if-exists` and an isolated `falkordb/falkordb-server:v4.24.1`
volume, then verify `schema_migrations`, row/content digests, and `:9622/health`.

### Application & Sidecar Rollback

All database migrations in `migrations/postgres/` are designed to be backward
compatible across adjacent application releases. Because `deploy-ecs.yml` keeps
`deploy/ecs-2g.env` strictly read-only, roll back `xiaolanhe` or `graphiti`
without disturbing stateful volumes:

```bash
# Roll back xiaolanhe to a prior commit-SHA tag or immutable @sha256 digest
export XLH_APP_IMAGE="crpi-80dvxw9gjxwditzc-vpc.cn-hangzhou.personal.cr.aliyuncs.com/red-1/xiaolanhe:<PREVIOUS_SHA_OR_DIGEST>"
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml pull xiaolanhe
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps xiaolanhe
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/readyz

# Manual Graphiti sidecar rollback (CI also tags xlh-graphiti:rollback before every rebuild)
docker tag xlh-graphiti:rollback xlh-graphiti:local
docker compose -p deploy --env-file deploy/ecs-2g.env -f deploy/docker-compose.ecs-2g.yml up -d --no-build --no-deps graphiti
curl -fsS http://127.0.0.1:9622/health
```

## Optional Local Integration Profiles

These checked-in profiles are **not** deployed on the 2G ECS node; they remain
available for local integration testing and static verification:

1. **Local Middleware Stack (`deploy/docker-compose.middleware.yml`)**: starts
   `pgvector/pgvector:pg17`, Redis 7.4, and RocketMQ 5.3.2 on loopback
   (`make middleware-up`) for local development and optional flash-sale
   integration testing.
2. **Local Observability Stack (`deploy/docker-compose.observability.yml`)**:
   runs `grafana/otel-lgtm` locally with pre-provisioned PostgreSQL/HTTP/Assistant
   dashboards under `deploy/observability/`.

## Verification Targets

```bash
make pr-check BASE_REF=origin/master
make postgres-static
make graphiti-static
make verify
```

Live integration targets (`make postgres-live`, `make redis-live`,
`make rocketmq-live`, `make integration-live`) require explicitly configured
local services and are documented in [`local-verification.md`](local-verification.md).
