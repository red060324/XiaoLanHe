"""Offline, advisory Spec-First checks. Never include event data in output."""
import json
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LIMIT = 1024 * 1024
PREFIX = "[Spec-First] 仅在准备改动时遵循 xiaolanhe-feature-workflow。只读问答可忽略。"



def git(*args, deadline):
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        raise TimeoutError
    return subprocess.run(
        ["git", "--no-optional-locks", *args], cwd=ROOT, stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
        timeout=remaining, check=True).stdout.decode("utf-8")


def metadata(text):
    # Constrain parsing to the header, never infer approval from prose.
    header = text.partition("\n## ")[0].replace("`", "")
    fields = {}
    for line in header.splitlines():
        for field in line.split("·"):
            match = re.fullmatch(r"\s*-?\s*(Status|Mode|Branch|Format|Risk):\s*(\S+)\s*", field)
            if match:
                fields.setdefault(match[1], []).append(match[2])
            elif line.startswith("状态 "):
                key, _, val = field.strip().partition(" ")
                if key in ("状态", "分支"):
                    fields.setdefault({"状态": "Status", "分支": "Branch"}[key], []).append(val)
                elif key in ("FULL", "LITE"):
                    fields.setdefault("Mode", []).append(key)
    return {k: v[0] for k, v in fields.items() if len(v) == 1}


def read_doc(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_size > LIMIT:
        return ""
    return path.read_text(encoding="utf-8").strip()


ACTIONS = {
    "DRAFT": "REVIEW_SPEC",
    "APPROVED": "IMPLEMENT",
    "IMPLEMENTING": "CONTINUE_IMPLEMENTATION",
    "VERIFYING": "VERIFY",
    "READY": "REQUEST_MERGE_APPROVAL",
    "ROLLOUT": "VERIFY_ROLLOUT",
    "COMPLETE": "COMPLETE",
    "BLOCKED": "RESOLVE_BLOCKER",
}


def state(branch, action, message="", *, status=None, mode=None, missing=None, folder=None):
    complete = bool(folder and mode in ("FULL", "LITE") and not missing)
    return {
        "branch": branch or None,
        "specPath": str(folder.relative_to(ROOT)) if folder else None,
        "specStatus": status,
        "mode": mode,
        "specComplete": complete,
        "missingFiles": missing or [],
        "approvalRequired": action in {"REVIEW_SPEC", "REQUEST_MERGE_APPROVAL"}
        or not complete or status not in ACTIONS,
        "nextAction": action,
        "reminder": message,
    }


def inspect_workflow():
    deadline = time.monotonic() + 3

    def run(*args):
        return git(*args, deadline=deadline)

    if ROOT != Path.cwd() and ROOT not in Path.cwd().parents:
        return state(None, "CHECK_ERROR")
    if Path(run("rev-parse", "--show-toplevel").rstrip("\n")).resolve() != ROOT:
        return state(None, "CHECK_ERROR")
    branch = run("branch", "--show-current").strip()
    if not branch or branch in ("main", "master"):
        return state(branch, "CREATE_BRANCH", "当前为主干或分离 HEAD，请先从最新主干切出短期分支，再准备规格。")
    try:
        base = run("merge-base", "HEAD", "origin/master").strip()
    except subprocess.CalledProcessError:
        return state(branch, "CHECK_BASE", "请先核实 origin/master 基线和本分支规格。")

    changed = run("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, "--", "specs/")
    untracked = run("ls-files", "--others", "--exclude-standard", "-z", "--", "specs/")
    folders = set()
    for path in (changed + untracked).split("\0"):
        parts = path.split("/")
        if len(parts) >= 3 and re.fullmatch(r"\d{8}-[\w.-]+", parts[1]):
            folders.add(ROOT / "specs" / parts[1])

    if (ROOT / "specs").is_symlink():
        return state(branch, "CHECK_SPEC", "请人工核实规格目录。")
    candidates = []
    for folder in folders:
        if time.monotonic() >= deadline:
            raise TimeoutError
        if folder.is_symlink() or not folder.is_dir():
            continue
        fields = metadata(read_doc(folder / "spec.md"))
        if fields.get("Status") == "COMPLETE" and read_doc(folder / ".spec-receipt.json"):
            continue
        if fields.get("Branch") == branch:
            candidates.append((folder, fields))
    if not candidates:
        return state(branch, "CREATE_SPEC", "缺少本分支匹配的 spec.md，请核对 Branch 并准备规格、任务和测试计划。")
    if len(candidates) != 1:
        return state(branch, "CHECK_SPEC", "本分支存在多份规格，请明确唯一有效版本。")
    folder, fields = candidates[0]
    mode, status = fields.get("Mode"), fields.get("Status")
    info = dict(folder=folder, mode=mode, status=status)
    if mode not in ("LITE", "FULL"):
        return state(branch, "CHECK_SPEC", "请核对规格模式 Mode（LITE/FULL）。", **info)
    required = ["tasks.md", "test-plan.md"]
    if mode == "FULL":
        required.append("plan.md")
    modern = fields.get("Format") == "2"
    if modern and mode == "FULL":
        required.append("research.md")
    if modern and (mode == "FULL" or fields.get("Risk") == "elevated" or status != "DRAFT"):
        required.append("review.md")
    if modern and status in ("READY", "ROLLOUT", "COMPLETE"):
        required.append("report.md")
    missing = [name for name in required if not read_doc(folder / name)]
    if missing:
        return state(branch, "COMPLETE_SPEC", "规格缺少有效文件：" + "、".join(missing),
                     missing=missing, **info)
    if status not in ACTIONS:
        return state(branch, "CHECK_SPEC", "规格状态不明，请核实 Status 和人工批准记录。", **info)
    message = {
        "BLOCKED": "请先核对规格中的阻塞原因。",
        "DRAFT": "草案待评审，用户明确批准后再改生产代码。",
    }.get(status, "")
    if modern:
        message += " 请执行 make spec-check，并按风险核对调研、独立范围判断与评审版本。"
    return state(branch, ACTIONS[status], message, **info)


def event(client):
    if client != "check":
        raw = sys.stdin.buffer.read(LIMIT + 1)
        if len(raw) > LIMIT:
            return {}
        obj = json.loads(raw)
        if not isinstance(obj, dict):
            return {}
        if client == "antigravity":
            n = obj.get("invocationNum")
            if type(n) is not int or n != 0:
                return {}
        elif client != "codex" or obj.get("hook_event_name") != "UserPromptSubmit":
            return {}
    report = inspect_workflow()
    if client == "check":
        report["pre_commit_on_path"] = bool(shutil.which("pre-commit"))
        return report
    msg = report["reminder"]
    if not msg:
        return {}
    if client == "codex":
        return {"hookSpecificOutput": {"hookEventName": "UserPromptSubmit",
                                       "additionalContext": PREFIX + msg}}
    return {"injectSteps": [{"systemMessage": {"systemMessage": PREFIX + msg}}]}


if __name__ == "__main__":
    try:
        result = event(sys.argv[1])
    except (OSError, ValueError, subprocess.SubprocessError, RecursionError, IndexError):
        result = state(None, "CHECK_ERROR") if sys.argv[1:] == ["check"] else {}
    sys.stdout.buffer.write((json.dumps(result, ensure_ascii=False) + "\n").encode("utf-8"))
    if result.get("nextAction") in {"CHECK_ERROR", "CHECK_BASE"}:
        sys.exit(1)
