#!/usr/bin/env bash
# Opt-in only, for an empty, disposable local Compose project.
set -euo pipefail
project=${COMPOSE_PROJECT_NAME:?set a dedicated local Compose project}
[[ "$project" =~ ^[a-z0-9][a-z0-9_-]{0,63}$ ]]
compose=(docker compose -p "$project" -f deploy/docker-compose.lightrag.yml)
contract_sha256=$(bash deploy/lightrag-contract-hash.sh)
shared_gid=${XLH_LIGHTRAG_SHARED_GID:-$(id -g)}
[[ "$shared_gid" =~ ^[1-9][0-9]{0,9}$ ]]
(( shared_gid <= 2147483647 ))
export XLH_LIGHTRAG_SHARED_GID="$shared_gid"
: "${XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR:?}"

diagnose() {
  local rc=$?
  if (( rc != 0 )); then
    "${compose[@]}" logs --no-color lightrag lightrag-bootstrap milvus-init milvus milvus-etcd milvus-minio >&2 || true
  fi
  exit "$rc"
}
trap diagnose EXIT

bootstrap_output=$(bash deploy/lightrag-bootstrap-empty.sh \
  deploy/docker-compose.lightrag.yml "$project" | tee /dev/stderr)
reported() {
  awk -F= -v key="$1" '$1 == key { print substr($0, index($0, "=") + 1) }' <<<"$bootstrap_output"
}
[[ "$(reported XLH_LIGHTRAG_DEPLOYMENT_GENERATION)" == "$XLH_LIGHTRAG_DEPLOYMENT_GENERATION" ]]
[[ "$(reported XLH_LIGHTRAG_ATTEMPT_ID)" == "$XLH_LIGHTRAG_ATTEMPT_ID" ]]
reported_contract=$(reported XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256)
writer_sha256=$(reported XLH_LIGHTRAG_WRITER_EVIDENCE_SHA256)
reported_shared_gid=$(reported XLH_LIGHTRAG_SHARED_GID)
[[ "$reported_contract" == "$contract_sha256" ]]
[[ "$writer_sha256" =~ ^sha256:[0-9a-f]{64}$ ]]
[[ "$reported_shared_gid" == "$shared_gid" ]]
export XLH_LIGHTRAG_WRITER_EVIDENCE_SHA256="$writer_sha256"
export XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256="$reported_contract"

bash deploy/check-lightrag-milvus.sh deploy/docker-compose.lightrag.yml "$project"
bash deploy/lightrag-up.sh deploy/docker-compose.lightrag.yml "$project"
bash deploy/check-lightrag-live.sh http://127.0.0.1:9621 "$XLH_LIGHTRAG_API_KEY" \
  "$XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR" "$XLH_LIGHTRAG_DEPLOYMENT_GENERATION" \
  "$XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256" "$XLH_LIGHTRAG_SHARED_GID"
