"""Exercise the public CLI in isolated repositories. No application services."""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CLI = ".agents/scripts/spec_quality.py"
NAME = "20261220-topic"
SOURCE = """|U|原话|出处|
|---|---|---|
|U1|直接输入话题名|评审修订 2|

|R|类型|定位|结论|边界|
|---|---|---|---|---|
|R1|git|ui.txt#L1|已有手工输入|未验证手机|
"""
SCOPE = """|I|类型|来源|行为|删除后果|更小替代|确认|
|---|---|---|---|---|---|---|
|I1|USER|U1|输入名称|不能添加|保留输入框|-|
|I2|REQUIRED|I1 R1|保护原文|误改内容|不解析正文|-|

|AC|范围|结果|
|---|---|---|
|AC1|I1 I2|输入后正文不变|

|S|验收|前提|操作|预期|
|---|---|---|---|---|
|S1|AC1|已有正文|添加名称|正文不变|
"""
TASK = """|T|阶段|验收|断言|工作|
|---|---|---|---|---|
|T1|PRE_MERGE|AC1|V1|输入框|
"""
VERIFY = """|V|阶段|场景|环境|操作|断言|
|---|---|---|---|---|---|
|V1|PRE_MERGE|S1|单测|输入 test|正文原样|
"""
RESULT = """|E|对象|状态|数量|证据|
|---|---|---|---|---|
|E1|V1|PASS|1|测试记录 case1|
|E2|T1|DONE|1|ui.txt AC1|
"""
BLIND = """|B|输入摘要|读者|首次判断|
|---|---|---|---|
|B1|{}|reader|保留原文，不强制井号|
"""
REVIEW = """|J|阶段|摘要|读者|结论|理由|
|---|---|---|---|---|---|
"""


class Quality(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.env = {k: v for k, v in os.environ.items()
                    if not k.startswith(("GIT", "CHANGE", "BASE_REF", "APPLY", "EXPECT", "STAGE", "MAKE"))}
        self.env["GIT_CONFIG_GLOBAL"] = os.devnull
        self.git("init", "-q", "-b", "master")
        shutil.copytree(ROOT / ".agents/scripts", self.root / ".agents/scripts")
        (self.root / "ui.txt").write_text("input\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.git("update-ref", "refs/remotes/origin/master", "HEAD")
        self.base = self.git("rev-parse", "HEAD")
        self.git("switch", "-qc", "topic")
        self.folder = self.root / "specs" / NAME
        self.folder.mkdir(parents=True)
        self.spec = self.folder / "spec.md"
        self.spec.write_text(f"""# Test
- Format: 2
- Mode: LITE
- Risk: normal
- Branch: topic
- Base: {self.base}
- Owner: tester
- Status: DRAFT

## Scope
""" + SOURCE + SCOPE)
        (self.folder / "tasks.md").write_text(TASK)
        (self.folder / "test-plan.md").write_text(VERIFY)

    def git(self, *args):
        return subprocess.check_output(["git", "-c", "user.name=Test", "-c",
            "user.email=test@example.invalid", *args], cwd=self.root, env=self.env, text=True).strip()

    def cli(self, action="check", fail="", **env):
        p = subprocess.run([sys.executable, "-IB", CLI, action], text=True, cwd=self.root,
                           env=dict(self.env, **env), capture_output=True, timeout=12)
        self.assertEqual(p.returncode, int(bool(fail)), p.stderr + p.stdout)
        if fail:
            self.assertIn(fail, p.stderr)
        else:
            return json.loads(p.stdout)

    def replace(self, old, new, path=None):
        path = path or self.spec
        self.assertIn(old, path.read_text())
        path.write_text(path.read_text().replace(old, new))

    def test_research(self):
        self.cli("research")
        for bad in ("../ui.txt#L1", "ui.txt#L2", "/ui.txt#L1"):
            self.replace("ui.txt#L1", bad)
            self.cli("research", "R1")
            self.replace(bad, "ui.txt#L1")
        self.replace(self.base, "f"*40)
        self.cli("research", "Base")

    def test_scope(self):
        self.cli()
        for bad in ("PROPOSAL", "UNKNOWN"):
            self.replace("USER", bad)
            self.cli(fail="I1")
            self.replace(bad, "USER")
        self.replace("I1 R1", "I2 R1")
        self.cli(fail="I2")

    def test_confirmed_and_orphan(self):
        self.replace("USER", "PROPOSAL")
        self.replace("|-|\n|I2", "|U2|\n|I2")
        self.replace("|U1|直接", "|U2|确认名称|后续确认|\n|U1|直接")
        self.cli()
        self.replace("I1 I2", "I1")
        self.cli(fail="I2")

    def test_appendix(self):
        f = self.folder / "test-plan.md"
        for row in ("|V1|PRE_MERGE|S1|单测|输入|断言|", "|V2|bad|", "|V3|PRE_MERGE|S1|单测|输入|断言|"):
            f.write_text(VERIFY + "\n## 附录\n\n" + row + "\n")
            self.cli(fail=row[1:3])

    def test_review(self):
        self.replace("normal", "high")
        self.replace("LITE", "FULL")
        self.replace(SOURCE, "")
        (self.folder / "research.md").write_text(SOURCE)
        (self.folder / "plan.md").write_text("AC1 保留正文")
        review = self.folder / "review.md"
        review.write_text("SELF")
        d = self.cli("diff")
        self.cli("review", "B1", STAGE="scope")
        first = BLIND.format(d["input"])
        review.write_text(first)
        d = self.cli("diff")
        entries = first + "\n" + REVIEW
        for i, role in enumerate(("scope", "product", "technical", "test", "research")):
            if role == "research":
                self.cli("review", "research", STAGE="research")
            key = role if role in ("scope", "research") else "final"
            entries += f"|J{i+1}|{role}|{d[key]}|reader|PASS|对照原始记录|\n"
            review.write_text(entries)
        self.cli("review")
        review.write_text(entries + "\n|J6|test|" + d["final"] + "|reader|BLOCK|遗漏|\n")
        self.cli("review", "J6")
        review.write_text(entries)
        (self.folder / "plan.md").write_text("AC1 改动方案")
        self.cli("review", STAGE="scope")
        self.cli("review", "final")
        self.replace("直接", "取消", self.folder / "research.md")
        self.cli("review", "B1", STAGE="scope")

    def approve(self):
        digest = self.cli("diff")["final"]
        (self.folder / "review.md").write_text(f"- Approval: {digest} 已确认测试样例\n")
        self.replace("DRAFT", "VERIFYING")

    def test_complete(self):
        self.approve()
        self.replace("VERIFYING", "READY")
        report = self.folder / "report.md"
        for invalid in ("PASS|0", "SKIP|1", "FAIL|1", "TODO|1"):
            report.write_text(RESULT.replace("PASS|1", invalid))
            self.cli(fail="V1")
        report.write_text(RESULT)
        self.cli()
        self.cli("archive", "COMPLETE")
        self.replace("READY", "COMPLETE")
        before = set(self.folder.iterdir())
        token = self.cli("archive")["expect"]
        self.assertEqual(before, set(self.folder.iterdir()))
        self.cli("archive", "EXPECT", APPLY="1", EXPECT="bad")
        import fcntl
        fd = os.open(self.folder, os.O_RDONLY)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX)
            self.cli("archive", "archive busy", APPLY="1", EXPECT=token)
            self.assertEqual(before, set(self.folder.iterdir()))
        finally:
            os.close(fd)
        self.cli("archive", APPLY="1", EXPECT=token)
        self.cli("archive", APPLY="1", EXPECT=token)
        report.write_text(RESULT + "\nchanged")
        self.cli(fail="receipt")

    def test_drift(self):
        (self.root / "internal").mkdir()
        (self.root / "internal/a.go").write_text("package example")
        (self.root / "docs").mkdir()
        (self.root / "docs/random.md").write_text("irrelevant")
        self.git("add", "internal", "docs")
        self.cli("staged", "spec")
        self.cli("drift", "DRAFT")
        self.approve()
        self.git("add", "specs")
        self.replace("Format: 2", "Format: 1")
        self.cli("staged")
        self.cli("drift", "Format")
        self.replace("Format: 1", "Format: 2")
        self.cli("drift", "Branch", GITHUB_HEAD_REF="unrelated")
        self.cli("drift", "BASE_REF", BASE_REF="missing")
        self.cli("drift")
        self.git("commit", "-qm", "change")
        self.git("switch", "--detach", "-q")
        self.cli("drift", GITHUB_HEAD_REF="topic")
        self.cli("drift", CHANGE=NAME)
        self.cli("drift", "Branch", CHANGE="wrong")

    def test_unresolved_optional_review(self):
        self.approve()
        review = self.folder / "review.md"
        review.write_text(review.read_text() + REVIEW + "|J1|test|abc|reader|BLOCK|正文改变|\n")
        self.cli(fail="J1")

    def test_placeholder(self):
        self.approve()
        self.replace("VERIFYING", "READY")
        (self.folder / "report.md").write_text(RESULT.replace("测试记录 case1", "TODO"))
        self.cli(fail="V1")

    def test_rollout_required_only_after_ready(self):
        (self.folder / "tasks.md").write_text(TASK + "|T2|ROLLOUT|AC1|V2|验证上线版本|\n")
        (self.folder / "test-plan.md").write_text(VERIFY + "|V2|ROLLOUT|S1|ECS|检查|可读|\n")
        self.approve()
        report = self.folder / "report.md"
        report.write_text(RESULT)
        self.replace("VERIFYING", "READY")
        self.cli()
        self.replace("READY", "COMPLETE")
        self.cli(fail="V2")
        report.write_text(RESULT + "|E3|V2|PASS|1|health 200|\n|E4|T2|DONE|1|部署记录|\n")
        self.cli()

    def test_legacy_and_reminder(self):
        old = self.root / "specs/20261010-old"
        old.mkdir()
        (old / "spec.md").write_text("legacy")
        self.git("add", str(old))
        self.git("commit", "-qm", "historical")
        self.git("update-ref", "refs/remotes/origin/master", "HEAD")
        (old / "spec.md").write_text("legacy update")
        self.cli("drift")
        self.replace("normal", "elevated")
        out = subprocess.check_output([sys.executable, "-IB", ".agents/scripts/spec_reminder.py", "check"],
                                      cwd=self.root, env=self.env)
        self.assertIn("review.md", json.loads(out)["missingFiles"])
        self.cli("review", "B1", STAGE="scope")

    def test_approved_change_invalidated(self):
        self.approve()
        (self.folder / "report.md").write_text(RESULT)
        self.cli()
        self.replace("输入名称", "输入名称后自动关注")
        self.cli(fail="Approval")

    def test_fast_docs(self):
        shutil.rmtree(self.folder)
        (self.root / "docs").mkdir()
        (self.root / "docs/notes.md").write_text("scope and checks")
        self.cli("drift")
        self.cli("check", "CHANGE", CHANGE="../")


if __name__ == "__main__":
    unittest.main()
