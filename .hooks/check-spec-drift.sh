#!/usr/bin/env bash
set -euo pipefail
# Read the index once, regardless of pre-commit's filename batching.
exec python3 -IB .agents/scripts/spec_quality.py staged
