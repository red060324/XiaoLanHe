import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SYNC = ROOT / "skills/plugins/xiaolanhe/lib/agents/sync_repo_skills.py"


class Workflow(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="workflow test ")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        shutil.copy(ROOT / "go.mod", self.root)
        shutil.copytree(ROOT / ".agents", self.root / ".agents")
        if (ROOT / ".codex").exists():
            shutil.copytree(ROOT / ".codex", self.root / ".codex")
        self.git("init", "-q", "-b", "master")
        self.git("update-ref", "refs/heads/master", self.git(
            "commit-tree", self.git("mktree"), "-m", "baseline"))
        self.git("update-ref", "refs/remotes/origin/master", "HEAD")
        self.spec = self.root / "specs/20261218-example"

    def git(self, *args):
        return subprocess.check_output(
            ["git", "-c", "user.name=Test", "-c", "user.email=t@example.invalid", *args],
            cwd=self.root, input="", text=True).strip()

    def invoke(self, payload, client="agy", cwd=None):
        cfg = ".agents/hooks.json" if client == "agy" else ".codex/hooks.json"
        hooks = json.loads((self.root / cfg).read_text())
        if client == "agy":
            cmd, = hooks["spec-reminder"]["PreInvocation"]
        else:
            event, = hooks["hooks"]["UserPromptSubmit"]
            cmd, = event["hooks"]
        result = subprocess.run(cmd["command"], shell=True, input=payload, text=True,
                                capture_output=True, cwd=cwd or self.root, timeout=5, check=True)
        self.assertEqual(result.stderr, "")
        self.assertNotIn("secret-test", result.stdout)
        return json.loads(result.stdout)

    def test_portable_entry(self):
        shutil.copy(ROOT / "Makefile", self.root)
        home = self.root / "empty-home"
        home.mkdir()

        def check(action):
            result = subprocess.run(
                ["make", "agent-check"], cwd=self.root, capture_output=True,
                text=True, check=True, env={"HOME": str(home), "PATH": os.environ["PATH"]})
            state = json.loads(result.stdout)
            self.assertEqual(state["nextAction"], action)
            self.assertFalse(any(home.iterdir()))
            return state

        self.assertEqual(check("CREATE_BRANCH")["branch"], "master")
        self.git("switch", "-qc", "codex/demo")
        check("CREATE_SPEC")
        self.spec.mkdir(parents=True)
        f = self.spec / "spec.md"
        header = "- Branch: codex/demo\n- Mode: FULL\n- Status: "
        f.write_text(header + "DRAFT")
        self.assertEqual(check("COMPLETE_SPEC")["missingFiles"],
                         ["tasks.md", "test-plan.md", "plan.md"])
        for name in ("tasks.md", "test-plan.md", "plan.md"):
            (self.spec / name).write_text("content")
        result = check("REVIEW_SPEC")
        self.assertTrue(result["specComplete"] and result["approvalRequired"])
        self.assertEqual(result["specStatus"], "DRAFT")
        for status, action in [("APPROVED", "IMPLEMENT"), ("BLOCKED", "RESOLVE_BLOCKER"),
                               ("READY", "REQUEST_MERGE_APPROVAL"), ("COMPLETE", "COMPLETE")]:
            f.write_text(header + status)
            self.assertEqual(check(action)["specStatus"], status)

    def test_discovery(self):
        skill = "skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md"
        self.assertIn("AGENTS.md", (ROOT / "README.md").read_text())
        self.assertIn(skill, (ROOT / "AGENTS.md").read_text())
        self.assertIn("make agent-check", (ROOT / skill).read_text())
        alias = ROOT / ".agents/skills/xiaolanhe-feature-workflow"
        if alias.is_symlink():
            self.assertTrue((alias / "SKILL.md").samefile(ROOT / skill))
        else:
            self.assertEqual((alias.parent / alias.read_text()).resolve(), (ROOT / skill).parent)

    def test_debounce(self):
        self.assertEqual(self.invoke('{"invocationNum":1}'), {})

    def check(self, fragment, cwd=None):
        agy = self.invoke('{"invocationNum":0,"prompt":"secret-test"}', cwd=cwd)
        codex = self.invoke('{"hook_event_name":"UserPromptSubmit","prompt":"secret-test"}',
                            "codex", cwd)
        if fragment is None:
            self.assertEqual((agy, codex), ({}, {}))
            return
        msg = agy["injectSteps"][0]["systemMessage"]["systemMessage"]
        self.assertIn(fragment, msg)
        self.assertEqual(codex, {"hookSpecificOutput": {
            "hookEventName": "UserPromptSubmit", "additionalContext": msg}})

    def test_bad_events(self):
        for payload in ("{}", "invalid", "[]", '{"invocationNum":false}', "x"*1100000):
            self.assertEqual(self.invoke(payload), {})
        self.assertEqual(self.invoke('{"hook_event_name":"Stop"}', "codex"), {})

    def test_workflow(self):
        self.check("主干")
        self.git("switch", "-qc", "codex/demo")
        self.check("缺少")
        self.spec.mkdir(parents=True)
        f = self.spec / "spec.md"
        f.write_text("状态 DRAFT · FULL · 分支 `codex/demo` · 基线 abc\n")
        self.check("tasks.md")
        for file in ("tasks.md", "test-plan.md"):
            (self.spec / file).write_text("abc")
        self.check("plan.md")
        (self.spec / "plan.md").write_text("abc")
        self.check("评审", self.spec)
        f.write_text(f.read_text().replace("DRAFT", "APPROVED"))
        self.check(None)
        self.git("add", "specs")
        self.check(None)
        self.git("update-ref", "HEAD", self.git("commit-tree", self.git("write-tree"),
                                                "-p", "HEAD", "-m", "spec"))
        self.check(None)
        (self.spec / "plan.md").unlink()
        self.check("plan.md")
        f.write_text("- Status: `BLOCKED`\n- Branch: `codex/demo`\n- Mode: `LITE`\n")
        self.check("阻塞")
        f.write_text(f.read_text().replace("BLOCKED", "APPROVED"))
        self.check(None)
        other = self.spec.with_name("20261218-other")
        shutil.copytree(self.spec, other)
        self.check("多份")
        f.write_text(f.read_text().replace("demo", "other"))
        self.check(None)
        (other / "tasks.md").write_text(" ")
        self.check("tasks.md")
        self.git("update-ref", "-d", "refs/remotes/origin/master")
        self.check("基线")

    def test_unrelated(self):
        self.git("switch", "-qc", "codex/demo")
        self.spec.mkdir(parents=True)
        (self.spec / "spec.md").write_text("状态 APPROVED · FULL · 分支 codex/other")
        self.check("缺少")
        self.git("switch", "--detach", "-q")
        self.check("分支")

    def test_sync_preserves_local_edits(self):
        plugin = self.root / "plugin"
        shutil.copytree(SYNC.parents[2], plugin)
        script = plugin / "lib/agents" / SYNC.name
        target = self.root / "install"
        name = "xiaolanhe-feature-workflow"
        installed = target / name / "SKILL.md"
        source = plugin / "skills" / name / "SKILL.md"

        def sync(*args):
            return subprocess.run([sys.executable, str(script), "--target-root", str(target),
                                   "--prune", *args], capture_output=True).returncode

        self.assertEqual(sync("--dry-run"), 0)
        self.assertFalse(target.exists())
        self.assertEqual(sync(), 0)
        unrelated = target / "private"
        unrelated.mkdir()
        stamp = installed.stat().st_mtime_ns
        self.assertEqual(sync(), 0)
        self.assertEqual(installed.stat().st_mtime_ns, stamp)
        source.write_text(source.read_text() + "\nUpdate\n")
        self.assertEqual(sync(), 0)
        self.assertEqual(installed.read_bytes(), source.read_bytes())
        installed.write_text("local")
        self.assertEqual(sync(), 1)
        self.assertEqual(installed.read_text(), "local")
        self.assertTrue(unrelated.is_dir())

    def test_prune(self):
        target = self.root / "install"
        extra = target / "retired" / "SKILL.md"
        extra.parent.mkdir(parents=True)
        extra.write_text("local")
        lock = target / ".xiaolanhe_repo_skills.lock.json"
        lock.write_text('{"managed_skills":["retired"]}')
        cmd = [sys.executable, str(SYNC), "--target-root", str(target), "--prune"]
        self.assertEqual(subprocess.run(cmd, capture_output=True).returncode, 1)
        self.assertEqual(extra.read_text(), "local")

    def test_symlink_and_unknown_state(self):
        self.git("switch", "-qc", "codex/demo")
        self.spec.mkdir(parents=True)
        f = self.spec / "spec.md"
        f.write_text("状态 UNKNOWN · LITE · 分支 codex/demo")
        (self.spec / "tasks.md").write_text("tasks")
        (self.spec / "test-plan.md").symlink_to(self.root / "go.mod")
        self.check("test-plan.md")
        (self.spec / "test-plan.md").unlink()
        (self.spec / "test-plan.md").write_text("tests")
        self.check("状态不明")

    def test_timeout(self):
        binary = self.root / "git"
        binary.write_text("#!/bin/sh\nexec sleep 7\n")
        binary.chmod(0o755)
        result = subprocess.run(
            [sys.executable, ".agents/scripts/spec_reminder.py", "codex"],
            cwd=self.root, input='{"hook_event_name":"UserPromptSubmit"}',
            env=dict(os.environ, PATH=str(self.root)+os.pathsep+os.environ["PATH"]),
            text=True, capture_output=True, timeout=5, check=True)
        self.assertEqual(json.loads(result.stdout), {})

    def test_not_project(self):
        (self.root / "go.mod").unlink()
        self.check(None)


if __name__ == "__main__":
    unittest.main()
