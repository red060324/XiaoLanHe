# Sanitized ECS Live Baseline Snapshot (2026-12-28)

Read-only inspection of the Hangzhou 2 vCPU / 2 GiB shared ECS host (`<ECS_HOST>`, deploy directory `/opt/xiaolanhe`) prior to Graphiti full migration and LightRAG decommissioning. All credentials, API keys, passwords, and host IP addresses are redacted.

## Host Capacity

- RAM: `1870 MiB` total, `1018 MiB` used, `852 MiB` available
- Swap: `2047 MiB` total, `1011 MiB` used, `1036 MiB` free
- Root filesystem (`/`): `40G` total, `11G` used, `27G` available (`29%`)

## Running & Stopped Containers (`docker ps -a`)

| Container | Image | State | Memory Usage (`docker stats`) |
|---|---|---|---|
| `deploy-xiaolanhe-1` | `<ACR_VPC>/red-1/xiaolanhe` (PR #36 digest `sha256:016631a2...`) | Up 4h | `19.84 MiB / 192 MiB` (`10.33%`) |
| `deploy-graphiti-1` | `deploy-graphiti` (PR #36 `engine.py`) | Up 4h (healthy) | `100.8 MiB / 256 MiB` (`39.36%`) |
| `deploy-falkordb-1` | `falkordb/falkordb-server:v4.24.1` | Up 45h (healthy) | `90.21 MiB / 200 MiB` (`45.11%`); `INFO memory used_memory_human=162.09M`, `peak=162.89M` |
| `deploy-postgres-1` | `deploy-postgres` (PG `17.12`, custom AGE build) | Up 13d (healthy) | `46.46 MiB / 420 MiB` (`11.06%`) |
| `deploy-redis-1` | `redis:7.4-alpine` | Up 13d (healthy) | `3.50 MiB / 96 MiB` (`3.64%`) |
| `deploy-searxng-1` | `searxng/searxng:latest` | Up 10d (healthy) | `39.47 MiB / 256 MiB` (`15.42%`) |
| `deploy-lightrag-1` | `deploy-lightrag` | Exited (137) 2d ago | stopped |
| Co-located shared host services (`redverse-gateway`, `kirastream-*`) | `caddy:2-alpine`, `pgvector/pgvector:pg17`, `kirastream-*` | Up | Out of XiaoLanHe scope (must remain untouched) |

## PostgreSQL 17 & Extension Compatibility

- `deploy-postgres-1`: `PostgreSQL 17.12 (Debian 17.12-1.pgdg13+1)` (`deploy-postgres` image)
- Co-located `kirastream-postgres` uses upstream `pgvector/pgvector:pg17` already cached locally on ECS, exact same version `PostgreSQL 17.12 (Debian 17.12-1.pgdg13+1)`
- Databases on `deploy-postgres-1`: `xiaolanhe` (`28 MB`), `lightrag` (`74 MB`, stale 8 games / 28 docs)
- Installed extensions in `xiaolanhe` DB: `pg_trgm 1.6`, `plpgsql 1.0`, `vector 1.0.0` (Apache `age` is NOT installed in `xiaolanhe` DB)
- `SHOW shared_preload_libraries;` on `deploy-postgres-1`: `age` (configured solely for legacy LightRAG `PGGraphStorage`)

## Environment Key Inventory (`/opt/xiaolanhe/deploy/ecs-2g.env`, Keys Only)

Present non-secret flags:
- `XLH_KNOWLEDGE_PROVIDER=graphiti`
- `XLH_LIGHTRAG_WORKSPACE=xiaolanhe_v1`
- `XLH_LIGHTRAG_{KV,VECTOR,GRAPH,DOC_STATUS}_STORAGE=PG*Storage`
- `XLH_LIGHTRAG_LLM_MODEL=qwen3.8-flash`
- `XLH_LIGHTRAG_EMBEDDING_MODEL=qwen3.7-text-embedding-flash`

Critical migration observation:
- `XLH_GRAPHITI_API_KEY` is present in `ecs-2g.env`.
- `XLH_GRAPHITI_LLM_BASE_URL`, `XLH_GRAPHITI_LLM_API_KEY`, `XLH_GRAPHITI_LLM_MODEL`, `XLH_GRAPHITI_EMBEDDING_BASE_URL`, `XLH_GRAPHITI_EMBEDDING_API_KEY`, `XLH_GRAPHITI_EMBEDDING_MODEL`, and `XLH_GRAPHITI_RERANK_API_KEY` are **NOT yet set** in `ecs-2g.env` — `deploy-graphiti-1` currently obtains DashScope LLM/Embedding/Rerank endpoints and keys through the `docker-compose.ecs-2g.yml` fallback `${XLH_GRAPHITI_*:-${XLH_LIGHTRAG_*}}`.
- Removing `XLH_LIGHTRAG_*` fallback from `docker-compose.ecs-2g.yml` before adding `XLH_GRAPHITI_*` keys to ECS `deploy/ecs-2g.env` would fail `docker compose config --quiet` (if `:?`) or start `graphiti` with empty model credentials during CI/CD deployment.

## Persistent Volumes & Existing Backups

- Volumes: `deploy_xlh-pg-data`, `deploy_xlh-redis-data`, `deploy_xlh-falkordb-data`, `deploy_xlh-lightrag-data` (legacy)
- Verified paired backup directory `/opt/xiaolanhe/backups/t5-pre-20261228/`:
  - `falkordb-data.tar` (`103,567,360` bytes)
  - `pg-knowledge-data.sql` (`3,057,746` bytes)
- Note: live knowledge base currently holds **26 games / 74 docs / 461 PG chapters** (6 games ingested after `t5-pre-20261228`), so a fresh pre-cleanup paired backup of current 26-game PG (`xiaolanhe`) + FalkorDB is still required before executing any destructive cleanup (`DROP DATABASE lightrag`, `postgres` image switch, or `deploy_xlh-lightrag-data` removal).
- Note: `/opt/xiaolanhe/deploy/._graphiti` (macOS AppleDouble metadata file) exists from an earlier manual copy and should be cleaned up during sidecar sync.
