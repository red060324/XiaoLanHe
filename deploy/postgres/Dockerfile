# Unified PostgreSQL 17 image with pgvector + Apache AGE for XiaoLanHe + LightRAG.
FROM pgvector/pgvector:pg17 AS age-builder

ARG APT_MIRROR=mirrors.aliyun.com
RUN set -eux; \
    sed -i "s|deb.debian.org|${APT_MIRROR}|g; s|security.debian.org|${APT_MIRROR}|g; s|apt.postgresql.org/pub/repos/apt|${APT_MIRROR}/postgresql/repos/apt|g" /etc/apt/sources.list /etc/apt/sources.list.d/* 2>/dev/null || true; \
    apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      ca-certificates \
      flex \
      bison \
      git \
      postgresql-server-dev-17 \
    && rm -rf /var/lib/apt/lists/*

RUN git clone --depth 1 --branch PG17 https://github.com/apache/age.git /tmp/age \
    && cd /tmp/age \
    && make PG_CONFIG=/usr/bin/pg_config \
    && make PG_CONFIG=/usr/bin/pg_config install

FROM pgvector/pgvector:pg17

COPY --from=age-builder /usr/lib/postgresql/17/lib/age.so /usr/lib/postgresql/17/lib/age.so
COPY --from=age-builder /usr/share/postgresql/17/extension/age* /usr/share/postgresql/17/extension/
COPY init/01-init-dbs.sql /docker-entrypoint-initdb.d/01-init-dbs.sql
