#!/usr/bin/env bash
set -euo pipefail

# Non-blocking Antigravity PreInvocation hook for XiaoLanHe.
# Fires only at turn start (invocationNum == 0) and injects a silent systemMessage
# reminding the Agent to follow xiaolanhe-feature-workflow (Spec-First) when on master
# or when the current branch does not yet have a complete Lite Spec three-pack.

python3 - <<'PY'
import json
import os
import subprocess
import sys

def emit(msg=None):
    if not msg:
        print("{}")
        return
    print(json.dumps({
        "injectSteps": [
            {
                "systemMessage": {
                    "systemMessage": msg
                }
            }
        ]
    }, ensure_ascii=False))

try:
    raw = sys.stdin.read().strip()
    payload = json.loads(raw) if raw else {}
except Exception:
    emit()
    sys.exit(0)

# Debounce: only fire once at turn start (invocationNum == 0)
if payload.get("invocationNum", 0) != 0:
    emit()
    sys.exit(0)

def git(*args):
    res = subprocess.run(
        ["git", *args],
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        text=True,
    )
    return res.returncode, res.stdout.strip()

rc, repo_root = git("rev-parse", "--show-toplevel")
if rc != 0 or not repo_root:
    emit()
    sys.exit(0)

rc, branch = git("rev-parse", "--abbrev-ref", "HEAD")
if rc != 0 or not branch:
    emit()
    sys.exit(0)

if branch in ("master", "main"):
    emit(
        "[Spec-First 提醒] 当前位于主干分支 `" + branch + "`。"
        "如本轮涉及功能开发、行为改动或架构调整，请先主动提醒用户并严格按 `xiaolanhe-feature-workflow` 执行："
        "先切出短生命周期分支，在 `specs/YYYYMMDD-feature-name/` 下补齐 Lite Spec 三件套（`spec.md`、`tasks.md`、`test-plan.md`）并经用户确认后再修改生产代码。"
        "（纯问答、调研或只读排查无需写 Spec。）"
    )
    sys.exit(0)

# Collect added/modified/untracked files under specs/ compared to origin/master (fallback: HEAD)
candidates = set()
rc_base, base_ref = git("merge-base", "HEAD", "origin/master")
if rc_base == 0 and base_ref:
    _, diff_out = git("diff", "--name-only", base_ref)
    for line in diff_out.splitlines():
        if line.startswith("specs/"):
            candidates.add(line)

_, status_out = git("status", "--porcelain", "--", "specs/")
for line in status_out.splitlines():
    if len(line) > 3:
        path = line[3:].strip().split(" -> ")[-1]
        if path.startswith("specs/"):
            candidates.add(path)

spec_dirs = set()
for rel in candidates:
    parts = rel.split("/")
    if len(parts) >= 3 and parts[0] == "specs":
        spec_dirs.add(os.path.join(repo_root, parts[0], parts[1]))

has_complete_lite_spec = False
for d in spec_dirs:
    if (
        os.path.isfile(os.path.join(d, "spec.md"))
        and os.path.isfile(os.path.join(d, "tasks.md"))
        and os.path.isfile(os.path.join(d, "test-plan.md"))
    ):
        has_complete_lite_spec = True
        break

if has_complete_lite_spec:
    emit()
else:
    emit(
        "[Spec-First 提醒] 当前分支 `" + branch + "` 尚未发现完整的 Lite Spec 三件套"
        "（`specs/YYYYMMDD-feature-name/{spec.md,tasks.md,test-plan.md}`）。"
        "如本轮准备修改生产代码，请先主动提醒用户并补齐 Spec 经确认后再动手；若为纯问答/调研可忽略本提醒。"
    )
PY
