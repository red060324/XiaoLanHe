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
SILENT = {"APPROVED", "IMPLEMENTING", "VERIFYING", "READY", "ROLLOUT", "COMPLETE"}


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
            match = re.fullmatch(r"\s*-?\s*(Status|Mode|Branch):\s*(\S+)\s*", field)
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


def reminder():
    deadline = time.monotonic() + 3

    def run(*args):
        return git(*args, deadline=deadline)

    if ROOT != Path.cwd() and ROOT not in Path.cwd().parents:
        return ""
    if Path(run("rev-parse", "--show-toplevel").rstrip("\n")).resolve() != ROOT:
        return ""
    branch = run("branch", "--show-current").strip()
    if not branch or branch in ("main", "master"):
        return "当前为主干或分离 HEAD，请先从最新主干切出短期分支，再准备规格。"
    try:
        base = run("merge-base", "HEAD", "origin/master").strip()
    except subprocess.CalledProcessError:
        return "请先核实 origin/master 基线和本分支规格。"

    changed = run("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, "--", "specs/")
    untracked = run("ls-files", "--others", "--exclude-standard", "-z", "--", "specs/")
    folders = set()
    for path in (changed + untracked).split("\0"):
        parts = path.split("/")
        if len(parts) >= 3 and re.fullmatch(r"\d{8}-[\w.-]+", parts[1]):
            folders.add(ROOT / "specs" / parts[1])

    if (ROOT / "specs").is_symlink():
        return "请人工核实规格目录。"
    candidates = []
    for folder in folders:
        if time.monotonic() >= deadline:
            raise TimeoutError
        if folder.is_symlink() or not folder.is_dir():
            continue
        fields = metadata(read_doc(folder / "spec.md"))
        if fields.get("Branch") == branch:
            candidates.append((folder, fields))
    if not candidates:
        return "缺少本分支匹配的 spec.md，请核对 Branch 并准备规格、任务和测试计划。"
    if len(candidates) != 1:
        return "本分支存在多份规格，请明确唯一有效版本。"
    folder, fields = candidates[0]
    mode = fields.get("Mode")
    if mode not in ("LITE", "FULL"):
        return "请核对规格模式 Mode（LITE/FULL）。"
    required = ["tasks.md", "test-plan.md"]
    if mode == "FULL":
        required.append("plan.md")
    missing = [name for name in required if not read_doc(folder / name)]
    if missing:
        return "规格缺少有效文件：" + "、".join(missing)
    status = fields.get("Status")
    if status == "BLOCKED":
        return "请先核对规格中的阻塞原因。"
    if status == "DRAFT":
        return "草案待评审，用户明确批准后再改生产代码。"
    if status not in SILENT:
        return "规格状态不明，请核实 Status 和人工批准记录。"
    return ""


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
    msg = reminder()
    if client == "check":
        return {"reminder": msg, "pre_commit_on_path": bool(shutil.which("pre-commit"))}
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
        result = {}
    print(json.dumps(result, ensure_ascii=False))
