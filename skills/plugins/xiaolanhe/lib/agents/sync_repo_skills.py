#!/usr/bin/env python3
"""Install the repository-owned XiaoLanHe skills into an agent skill root."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import shutil
import tempfile
from pathlib import Path


SOURCE = Path(__file__).resolve().parents[2] / "skills"
LOCK = ".xiaolanhe_repo_skills.lock.json"


def digest(root: Path) -> str:
    value = hashlib.sha256()
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise ValueError("refusing symlinks inside skills")
        if not path.is_file():
            continue
        value.update(str(path.relative_to(root)).encode() + b"\0")
        value.update(hashlib.sha256(path.read_bytes()).digest())
    return value.hexdigest()


def skill_name(root: Path) -> str:
    for line in (root / "SKILL.md").read_text(encoding="utf-8").splitlines():
        if line.startswith("name:"):
            return line.split(":", 1)[1].strip()
    raise ValueError(f"missing skill name: {root}")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--target-root", type=Path, default=Path.home() / ".agents" / "skills")
    parser.add_argument("--prune", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    skills = [(skill_name(path), path) for path in sorted(SOURCE.iterdir()) if (path / "SKILL.md").is_file()]
    if not skills:
        raise ValueError(f"no skills found under {SOURCE}")

    lock_path = args.target_root / LOCK
    if lock_path.is_symlink():
        raise ValueError("refusing a symlinked lock")
    previous = json.loads(lock_path.read_text()) if lock_path.exists() else {}
    hashes = previous.get("digests", {})
    managed = {name: source for name, source in skills}
    old = set(previous.get("managed_skills", []))
    if len(managed) != len(skills):
        raise ValueError("duplicate skill name")
    changes = []
    conflicts = []
    for name in sorted(set(managed) | (old if args.prune else set())):
        if not re.fullmatch(r"[a-z0-9][a-z0-9-]*", name):
            raise ValueError("invalid managed skill name")
        target = args.target_root / name
        source = managed.get(name)
        if target.is_symlink() or (target.exists() and not target.is_dir()):
            conflicts.append(name)
            continue
        before = digest(target) if target.exists() else None
        after = digest(source) if source else None
        if before == after:
            print(f"already-current: {name}")
        elif before is not None and (name not in old or hashes.get(name) != before):
            conflicts.append(name)
        else:
            changes.append((target, source, before))
        if after is None:
            hashes.pop(name, None)
        else:
            hashes[name] = after
    if conflicts:
        print("Local changes or unknown baseline, no changes made: " + ", ".join(conflicts))
        return 1

    for target, source, before in changes:
        action = "install" if source else "prune"
        print(f"{'would-' if args.dry_run else ''}{action}: {target}")
        if args.dry_run:
            continue
        args.target_root.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=args.target_root) as tmp:
            replacement = Path(tmp) / "new"
            if source:
                shutil.copytree(source, replacement)
            if target.is_symlink() or (digest(target) if target.exists() else None) != before:
                raise RuntimeError("local skill changed during sync")
            if before is not None:
                target.rename(Path(tmp) / "old")
            try:
                if source:
                    replacement.rename(target)
            except OSError:
                if before is not None:
                    (Path(tmp) / "old").rename(target)
                raise

    if not args.dry_run:
        args.target_root.mkdir(parents=True, exist_ok=True)
        names = set(managed) if args.prune else old | set(managed)
        state = {"managed_skills": sorted(names), "digests": hashes}
        content = json.dumps(state, indent=2, sort_keys=True) + "\n"
        if not lock_path.exists() or lock_path.read_text() != content:
            with tempfile.NamedTemporaryFile("w", dir=args.target_root, delete=False) as tmp:
                tmp.write(content)
            Path(tmp.name).replace(lock_path)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
