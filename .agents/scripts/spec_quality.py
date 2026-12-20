"""Offline Format 2 checks. Trust neither document commands nor PR metadata as approval."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit

ENV = os.environ
LIMIT = 1024 * 1024
NAME = r"\d{8}-[A-Za-z0-9][\w.-]*"
STATES = "DRAFT APPROVED IMPLEMENTING VERIFYING BLOCKED READY ROLLOUT COMPLETE".split()
FILES = "spec.md research.md plan.md tasks.md test-plan.md review.md report.md".split()
HEADERS = {
    "U": "原话|出处", "R": "类型|定位|结论|边界",
    "I": "类型|来源|行为|删除后果|更小替代|确认",
    "AC": "范围|结果", "S": "验收|前提|操作|预期",
    "T": "阶段|验收|断言|工作", "V": "阶段|场景|环境|操作|断言",
    "B": "输入摘要|读者|首次判断", "J": "阶段|摘要|读者|结论|理由",
    "E": "对象|状态|数量|证据",
}
RECEIPT = ".spec-receipt.json"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(*values):
    return hashlib.sha256(json.dumps(values, ensure_ascii=False, sort_keys=True).encode()).hexdigest()


def git(*args):
    p = subprocess.run(["git", "--no-optional-locks", *args], capture_output=True, timeout=8)
    require(not p.returncode, "git " + args[0] + " failed")
    return p.stdout.decode().rstrip("\n")


def local(path):
    p = Path(path)
    return bool(p.parts) and not p.is_absolute() and ".." not in p.parts and str(p) == path and "\\" not in path


def blob(rev, path):
    require(local(path), "unsafe path")
    if rev:
        entry = git("ls-tree", rev, "--", ":(literal)" + path)
    else:
        entry = git("ls-files", "--stage", "--", ":(literal)" + path)
    if not entry:
        return None
    require(entry.startswith(("100644 ", "100755 ")), "not a regular file " + path)
    obj = rev + ":" + path
    require(int(git("cat-file", "-s", obj)) <= LIMIT, "large file " + path)
    return git("cat-file", "blob", obj)


def metadata(doc):
    fields = {}
    for n, line in enumerate(doc.splitlines(), 1):
        if line.startswith("## "):
            break
        match = re.fullmatch(r"- (\w+):\s*(.+)", line)
        if match:
            k, v = match.groups()
            require(k not in fields, f"spec.md:{n} duplicate {k}")
            fields[k] = v.strip()
    return fields


class Spec:
    def __init__(self, name, staged=False):
        require(re.fullmatch(NAME, name), "invalid CHANGE")
        self.folder = Path("specs") / name
        self.staged = staged
        self.docs = {f: self.read(f) for f in FILES}
        self.meta = metadata(self.docs["spec.md"])
        self.rows = {k: {} for k in HEADERS}
        self.where = {}
        self.attachments = {}
        self.warnings = []

    def read(self, name):
        path = self.folder / name
        require(local(name), "invalid local path")
        if self.staged:
            return blob("", str(path)) or ""
        for part in [path, *path.parents]:
            require(not part.is_symlink(), f"symlink {part}")
        if not path.exists():
            return ""
        require(path.is_file() and path.stat().st_size <= LIMIT, f"invalid file {path}")
        return path.read_text(encoding="utf8").rstrip("\n")

    def error(self, key, message):
        raise ValueError(f"{self.folder}/{self.where.get(key, 'spec.md')} {key} {message}")

    def need(self, key, ok, message):
        if not ok:
            self.error(key, message)

    def parse(self, filename, allowed):
        # Recognize reserved IDs anywhere, including after blank lines and appendices.
        table = None
        for n, line in enumerate(self.docs[filename].splitlines(), 1):
            line = line.strip()
            if not line.startswith("|"):
                require(not re.match(r"^(?:AC|[URISTVBJE])\d+\s*\|", line),
                        f"{filename}:{n} missing leading pipe")
                table = None
                continue
            key, *values = [v.strip() for v in line.strip("|").split("|")]
            if key in HEADERS:
                require(key in allowed and "|".join(values) == HEADERS[key],
                        f"{filename}:{n} invalid {key} header")
                table = key
                continue
            if re.fullmatch(r"[:\- ]+", key):
                continue
            match = re.fullmatch(r"(AC|[URISTVBJE])[1-9]\d*", key)
            if not match:
                require(not table and not re.match(r"^(AC|[URISTVBJE])\d", key),
                        f"{filename}:{n} invalid row {key}")
                continue
            kind = match[1]
            self.where[key] = f"{filename}:{n}"
            self.need(key, kind in allowed and key not in self.rows[kind], "unexpected or duplicate ID")
            self.need(key, line.endswith("|") and not line.endswith("||") and
                      len(values) == len(HEADERS[kind].split("|")) and
                      all(v not in ("", "TBD", "...") and (v != "TODO" or kind == "E") for v in values), "invalid columns")
            self.rows[kind][key] = values

    def refs(self, key, value, kinds):
        ids = value.split()
        self.need(key, ids and len(set(ids)) == len(ids), "empty or duplicate references")
        for ref in ids:
            self.need(key, any(ref in self.rows[k] for k in kinds), "unknown reference " + ref)
        return set(ids)

    def research(self):
        for field in ("Format", "Mode", "Branch", "Base", "Status", "Risk", "Owner"):
            self.need(field, self.meta.get(field), "required header")
        self.need("Branch", self.meta["Branch"] not in ("master", "main", "-"), "feature branch required")
        self.need("Format", self.meta["Format"] == "2", "expected 2")
        self.full = self.meta["Mode"] == "FULL"
        self.need("Mode", self.meta["Mode"] in ("LITE", "FULL"), "expected LITE or FULL")
        risk = self.meta["Risk"]
        self.need("Risk", risk in ("normal", "elevated", "high") and
                  (risk != "high" or self.full), "high requires FULL")
        self.independent = self.full or risk == "elevated"
        self.status = self.meta["Status"]
        self.need("Status", self.status in STATES, "invalid")
        base = self.meta["Base"]
        try:
            valid = re.fullmatch(r"[a-f0-9]{40}", base) and git("cat-file", "-t", base) == "commit"
            if valid:
                git("merge-base", "--is-ancestor", base, "HEAD")
        except ValueError:
            valid = False
        self.need("Base", valid, "expected ancestor commit SHA")
        self.parse("spec.md", ("I", "AC", "S") if self.full else ("U", "R", "I", "AC", "S"))
        if self.full:
            self.parse("research.md", ("U", "R"))
        for kind in ("U", "R"):
            self.need(kind, self.rows[kind], "missing input or research")
        for key, (kind, loc, fact, limit) in self.rows["R"].items():
            valid = False
            if kind == "git":
                m = re.fullmatch(r"([^:#]+)#L([1-9]\d*)(?:-L([1-9]\d*))?", loc)
                if m and local(m[1]):
                    src = blob(base, m[1])
                    valid = src and "\0" not in src and int(m[2]) <= int(m[3] or m[2]) <= len(src.splitlines())
            elif kind == "file" and local(loc) and loc.startswith("evidence/"):
                self.attachments[loc] = self.read(loc)
                valid = self.attachments[loc].strip()
            elif kind == "url":
                u = urlsplit(loc)
                valid = u.scheme == "https" and u.hostname and not u.username and (
                    re.search(r"/[0-9a-f]{40}/", u.path) or u.fragment.startswith("version=") and len(u.fragment) > 8)
            self.need(key, valid, "check evidence location/version")
        inputs = digest(list(self.rows["U"].items()))
        self.hashes = {"input": inputs, "research": digest(inputs, base, risk, self.rows["R"],
                       self.docs["research.md"], self.attachments)}

    def scope(self):
        items = self.rows["I"]
        self.need("I", items, "missing scope")
        seen = set()
        for key, (kind, src, behavior, loss, alternative, approval) in items.items():
            ids = self.refs(key, src, ("U", "R", "I"))
            self.need(key, all(not i.startswith("I") or i in seen for i in ids), "cyclic, forward or unapproved scope " + src)
            self.need(key, kind in ("USER", "EXISTING", "REQUIRED", "PROPOSAL", "UNKNOWN"), "invalid type")
            required = {"USER": "U", "EXISTING": "R", "REQUIRED": "I"}.get(kind)
            if required:
                self.need(key, any(i.startswith(required) for i in ids), "missing " + required + " source")
            if kind == "REQUIRED":
                self.need(key, "-" not in (loss, alternative), "explain necessity and smaller alternative")
            if kind == "PROPOSAL" and approval != "-":
                self.refs(key, approval, ("U",))
                self.need(key, approval not in ids and len(approval.split()) == 1, "separate confirmation required")
            if kind == "UNKNOWN" or kind == "PROPOSAL" and approval == "-":
                continue
            seen.add(key)
        self.need("I", any(items[key][0] in ("USER", "PROPOSAL") for key in seen),
                  "missing user goal or confirmed proposal")
        self.accepted = seen
        self.hashes["scope"] = digest(self.hashes["input"], self.rows["B"], items, self.hashes["research"])

    def trace(self):
        self.parse("tasks.md", ("T",))
        self.parse("test-plan.md", ("V",))
        self.parse("report.md", ("E",))
        for k in ("AC", "S", "T", "V"):
            self.need(k, self.rows[k], "no records")
        used = set()
        for ac, (refs, _) in self.rows["AC"].items():
            ids = self.refs(ac, refs, ("I",))
            for item in ids:
                self.need(item, item in self.accepted, f"not approved for {ac}")
            used.update(ids)
            if self.full:
                self.need(ac, re.search(r"\b" + ac + r"\b", self.docs["plan.md"]), "missing plan mapping")
        for item in self.accepted - used:
            self.error(item, "missing AC")
        mapped = {s: self.refs(s, v[0], ("AC",)) for s, v in self.rows["S"].items()}
        checks = {v: self.refs(v, row[1], ("S",)) for v, row in self.rows["V"].items()}
        for s in mapped:
            self.need(s, any(s in ids for ids in checks.values()), "missing assertion")
        covered, verified = set(), set()
        for task, (phase, acs, tests, _) in self.rows["T"].items():
            self.need(task, phase in ("PRE_MERGE", "ROLLOUT", "FOLLOW_UP"), "invalid phase")
            ids = self.refs(task, tests, ("V",))
            for v in ids:
                self.need(task, self.rows["V"][v][0] == phase, "phase mismatch " + v)
            targets = self.refs(task, acs, ("AC",))
            self.need(task, targets == {a for v in ids for s in checks[v] for a in mapped[s]},
                      "AC and test references disagree")
            verified.update(ids)
            if phase != "FOLLOW_UP":
                covered.update(targets)
        for ac in self.rows["AC"].keys() - covered:
            self.error(ac, "missing delivery task")
        for v in checks.keys() - verified:
            self.error(v, "missing task")
        definition = {f: self.docs[f] for f in ("spec.md", "plan.md", "tasks.md", "test-plan.md")}
        definition["spec.md"] = re.sub(r"(?m)^- Status: .+$", "", definition["spec.md"])
        self.hashes["final"] = digest(self.hashes["scope"], definition)


    def review(self, stage):
        require(stage in ("scope", "research", "final"), "invalid STAGE")
        roles = set()
        if self.independent and stage != "research":
            blind = self.rows["B"]
            self.need("B1", len(blind) == 1 and "B1" in blind and
                      blind["B1"][0] == self.hashes["input"] and
                      blind["B1"][1].upper() != "SELF", "missing or outdated independent baseline")
            roles.add("scope")
            if stage == "final":
                roles.update(("product", "technical", "test"))
        if stage == "research" or stage == "final" and self.meta["Risk"] == "high":
            roles.add("research")
        passed = set()
        for key, (role, token, reviewer, decision, reason) in self.rows["J"].items():
            self.need(key, role in ("product", "technical", "test", "scope", "research"), "invalid role")
            self.need(key, decision in ("PASS", "BLOCK", "RESOLVED"), "invalid decision")
            if stage == "final" or role in roles:
                self.need(key, decision != "BLOCK", "unresolved review")
            if role not in roles:
                continue
            phase = role if role in ("scope", "research") else "final"
            if decision == "PASS":
                self.need(key, token == self.hashes[phase], "stale " + phase)
                self.need(key, reviewer.upper() != "SELF", "independent reader required")
                if role == "scope":
                    self.need(key, reviewer == blind["B1"][1], "scope reader mismatch")
                passed.add(role)
        require(passed == roles, "missing review " + ", ".join(sorted(roles - passed)))

    def delivery(self):
        if self.status not in ("DRAFT", "BLOCKED"):
            approvals = re.findall(r"(?m)^- Approval: ([a-f0-9]{64}) +\S.*$", self.docs["review.md"])
            self.need("Approval", approvals == [self.hashes["final"]], "check human approval and version")
        outcomes = {}
        for key, (target, result, count, proof) in self.rows["E"].items():
            self.need(key, target not in outcomes and target in {**self.rows["T"], **self.rows["V"]},
                      "duplicate or unknown result target")
            outcomes[target] = (result, count, proof)
        if self.status in ("READY", "ROLLOUT", "COMPLETE"):
            self.need("report", not self.full or self.docs["report.md"], "missing Full report")
            for kind, expected in (("V", "PASS"), ("T", "DONE")):
                for key, row in self.rows[kind].items():
                    if row[0] == "PRE_MERGE" or row[0] == "ROLLOUT" and self.status == "COMPLETE":
                        result, count, proof = outcomes.get(key, ("", "", ""))
                        self.need(key, result == expected and re.fullmatch("[1-9][0-9]*", count)
                                  and proof.upper() not in ("-", "TODO", "N/A", "NONE"), "missing successful evidence")
        self.hashes["expect"] = digest(str(self.folder), self.docs, self.attachments)
        self.receipt = {"change": self.folder.name, "base": self.meta["Base"],
                        "status": self.status, "digest": self.hashes["expect"]}
        existing = self.read(RECEIPT)
        if existing or not self.staged and (self.folder / RECEIPT).exists():
            require(self.status == "COMPLETE" and json.loads(existing or "{}") == self.receipt, "receipt mismatch")

    def check(self, action, stage="final"):
        self.research()
        if action == "research":
            return self.hashes
        self.parse("review.md", ("B", "J"))
        if action == "review" and stage == "research":
            self.review(stage)
            return self.hashes
        self.scope()
        if action == "scope":
            return self.hashes
        if action == "review" and stage == "scope":
            self.review(stage)
            return self.hashes
        if self.full:
            self.parse("plan.md", ())
        self.trace()
        if action != "diff":
            try:
                self.review("final")
            except ValueError as e:
                if action == "review" or self.status not in ("DRAFT", "BLOCKED"):
                    raise
                self.warnings.append(str(e))
            self.delivery()
        return dict(self.hashes, warnings=self.warnings)

    def archive(self):
        require(self.status == "COMPLETE", "archive requires COMPLETE")
        if ENV.get("APPLY") != "1":
            return
        import fcntl
        # Serialize by directory inode, without leaving a lock file in the tree.
        directory = os.open(self.folder, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            try:
                fcntl.flock(directory, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                raise ValueError("archive busy, retry after preview") from None
            now = Spec(self.folder.name)
            now.check("check")
            require(now.receipt == self.receipt and ENV.get("EXPECT") == self.hashes["expect"],
                    "EXPECT differs, preview again")
            target = self.folder / RECEIPT
            if target.exists():
                return
            with tempfile.NamedTemporaryFile(dir=self.folder, delete=False, mode="w") as tmp:
                try:
                    tmp.write(json.dumps(self.receipt, sort_keys=True) + "\n")
                    tmp.flush()
                    os.fsync(tmp.fileno())
                    os.link(tmp.name, target)
                finally:
                    Path(tmp.name).unlink(missing_ok=True)
        finally:
            os.close(directory)


def baseline():
    ref = ENV.get("BASE_REF", "origin/master")
    require(ref and not ref.startswith("-"), "invalid BASE_REF")
    try:
        return git("merge-base", "HEAD", ref)
    except ValueError:
        raise ValueError("missing or unrelated BASE_REF") from None


def paths(base, staged):
    options = ["--cached"] if staged else []
    changes = git("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", *options, base, "--")
    if not staged:
        changes += git("ls-files", "--others", "--exclude-standard", "-z")
    return sorted(set(changes.split("\0")) - {""})


def branch():
    return ENV.get("GITHUB_HEAD_REF") or git("branch", "--show-current")


def folders(changed):
    return sorted({p.split("/")[1] for p in changed if re.match(r"^specs/" + NAME + r"/", p)})


def drift(staged):
    base = baseline()
    changed = paths(base, staged)
    production = any(re.match(r"^(cmd/|internal/|frontend/.*/src/|migrations/|prompts/|go\.(mod|sum)$|Dockerfile$|render\.yaml$)", p)
                     for p in changed)
    expected = branch()
    released = ENV.get("GITHUB_EVENT_NAME") in ("push", "workflow_dispatch") and not ENV.get("GITHUB_HEAD_REF")
    matches = []
    # The rollout PR itself uses the format approved before this tool existed.
    enabled = bool(git("ls-tree", base, "--", ".agents/scripts/spec_quality.py"))
    for name in folders(changed):
        item = Spec(name, staged)
        previous = blob(base, str(item.folder / "spec.md"))
        old = previous is not None and metadata(previous).get("Format") != "2"
        if previous and blob(base, str(item.folder / RECEIPT)) is not None:
            require(item.read(RECEIPT) == blob(base, str(item.folder / RECEIPT)),
                    "retain original archive receipt and record corrections separately")
        if item.meta.get("Format") != "2":
            require(old or not enabled and not production, f"{name}/spec.md Format 2 required")
            continue
        item.check("check")
        matches_branch = (expected == item.meta["Branch"] if expected else ENV.get("CHANGE") == name)
        if previous is None:
            require(released or matches_branch, "spec Branch mismatch")
        if production and (released or matches_branch):
            require(item.status in ("APPROVED", "IMPLEMENTING", "VERIFYING", "READY"),
                    "spec not approved for changes: " + item.status)
            matches.append(name)
    if production:
        require(len(matches) == 1, "production changes require one matching approved spec")
    return {"specs": matches, "paths": len(changed)}


def main(action):
    if action in ("drift", "staged"):
        return drift(action == "staged")
    name = ENV.get("CHANGE")
    if not name:
        b = branch()
        candidates = [n for n in folders(paths(baseline(), False))
                      if Spec(n).meta.get("Branch") == b and (action == "archive" or not (Path("specs") / n / RECEIPT).exists())]
        if not candidates and action == "check":
            candidates = [n for n in folders(paths(baseline(), False)) if Spec(n).meta.get("Branch") == b]
        require(len(candidates) == 1, "specify CHANGE for one active spec")
        name = candidates[0]
    spec = Spec(name)
    result = spec.check(action, ENV.get("STAGE", "final"))
    if action == "diff":
        result["paths"] = paths(spec.meta["Base"], False)
        result["acceptance"] = spec.rows["AC"]
    if action == "archive":
        spec.archive()
    return result


if __name__ == "__main__":
    try:
        print(json.dumps(main(sys.argv[1]), ensure_ascii=False))
    except (ValueError, OSError, subprocess.SubprocessError, RecursionError) as error:
        print(error, file=sys.stderr)
        sys.exit(1)
