#!/usr/bin/env bash
set -euo pipefail

event_name="${EVENT_NAME:-${GITHUB_EVENT_NAME:-}}"
before_sha="${PUSH_BASE:-}"
head_sha="${HEAD_SHA:-${GITHUB_SHA:-HEAD}}"
repo_dir="${REPO_DIR:-.}"

if [ "$event_name" = "workflow_dispatch" ]; then
  echo "true"
  exit 0
fi

if [ "$event_name" != "push" ]; then
  echo "false"
  exit 0
fi

zero_sha="0000000000000000000000000000000000000000"
if [ -z "$before_sha" ] || [ "$before_sha" = "$zero_sha" ] || ! git -C "$repo_dir" cat-file -e "${before_sha}^{commit}" 2>/dev/null; then
  echo "true"
  exit 0
fi

deploy_pattern='^(cmd/|internal/|migrations/|prompts/|frontend/xiaolanhe-web/|go\.mod$|go\.sum$|Dockerfile$|\.dockerignore$|deploy/docker-compose\.ecs-2g\.yml$|deploy/graphiti/(Dockerfile\.ecs|requirements\.txt|[^/.][^/]*\.py)$|\.github/workflows/deploy-ecs\.yml$|scripts/check-deploy-needed\.sh$)'

changed_files="$(git -C "$repo_dir" -c core.quotePath=false diff --name-only "$before_sha" "$head_sha")"
if [ -z "$changed_files" ]; then
  echo "false"
  exit 0
fi

if printf '%s\n' "$changed_files" | grep -Eq "$deploy_pattern"; then
  echo "true"
else
  echo "false"
fi
