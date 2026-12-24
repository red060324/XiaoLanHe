"""Offline unit tests for .agents/scripts/branches.py and Makefile branch targets."""
import fcntl
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest

REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT_PATH = REPO_ROOT / ".agents" / "scripts" / "branches.py"
MAKEFILE_PATH = REPO_ROOT / "Makefile"
OFFICIAL_REPO = "red060324/XiaoLanHe"


def _git(cwd, *args, check=True):
    env = os.environ.copy()
    env.update({
        "GIT_AUTHOR_NAME": "Test User",
        "GIT_AUTHOR_EMAIL": "test@example.com",
        "GIT_COMMITTER_NAME": "Test User",
        "GIT_COMMITTER_EMAIL": "test@example.com",
        "GIT_TERMINAL_PROMPT": "0",
    })
    res = subprocess.run(
        ["git", *args],
        cwd=str(cwd),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    if check and res.returncode != 0:
        raise AssertionError(f"git {args} failed ({res.returncode}):\n{res.stdout}\n{res.stderr}")
    return res


def _install_gh_stub(bin_dir: Path, pr_map_file: Path, mode_file: Path):
    gh_path = bin_dir / "gh"
    gh_path.write_text(
        f"""#!/usr/bin/env python3
import json, os, sys, time
from pathlib import Path

mode = Path({str(mode_file)!r}).read_text().strip() if Path({str(mode_file)!r}).exists() else "ok"
if mode == "fail":
    sys.stderr.write("gh auth failed\\n")
    sys.exit(1)
if mode == "badjson":
    sys.stdout.write("not-json")
    sys.exit(0)
if mode == "sleep":
    time.sleep(5)
    sys.exit(0)

head_arg = ""
args = sys.argv[1:]
for i, arg in enumerate(args):
    if arg == "-f" and i + 1 < len(args) and args[i + 1].startswith("head="):
        head_arg = args[i + 1].split("=", 1)[1]
branch = head_arg.split(":", 1)[1] if ":" in head_arg else head_arg
data = json.loads(Path({str(pr_map_file)!r}).read_text()) if Path({str(pr_map_file)!r}).exists() else {{}}
prs = data.get(branch, [])
sys.stdout.write(json.dumps([prs]))
""",
        encoding="utf-8",
    )
    gh_path.chmod(gh_path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def _install_git_wrapper_with_fake_origin(bin_dir: Path, real_git: str, fake_origin_url: str):
    """Wrap git so `remote get-url origin` returns the official GitHub URL while all git ops hit the local bare remote."""
    wrapper = bin_dir / "git"
    wrapper.write_text(
        f"""#!/usr/bin/env python3
import os, subprocess, sys
args = sys.argv[1:]
if args == ["remote", "get-url", "origin"]:
    sys.stdout.write({fake_origin_url!r} + "\\n")
    sys.exit(0)
os.execv({real_git!r}, [{real_git!r}, *args])
""",
        encoding="utf-8",
    )
    wrapper.chmod(wrapper.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


class BranchesScriptTests(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xlh-branches-test-"))
        self.bare = self.tmp / "origin.git"
        self.repo = self.tmp / "main-wt"
        self.bin_dir = self.tmp / "bin"
        self.bin_dir.mkdir()
        self.pr_map_file = self.tmp / "prs.json"
        self.gh_mode_file = self.tmp / "gh_mode.txt"
        self.pr_map_file.write_text("{}", encoding="utf-8")
        self.gh_mode_file.write_text("ok", encoding="utf-8")

        self.real_git = shutil.which("git")
        self.assertIsNotNone(self.real_git)
        _install_gh_stub(self.bin_dir, self.pr_map_file, self.gh_mode_file)
        _install_git_wrapper_with_fake_origin(
            self.bin_dir,
            self.real_git,
            f"https://github.com/{OFFICIAL_REPO}.git",
        )

        _git(self.tmp, "init", "--bare", "-b", "master", str(self.bare))
        _git(self.tmp, "clone", str(self.bare), str(self.repo))
        (self.repo / "README.md").write_text("init\n", encoding="utf-8")
        _git(self.repo, "add", "README.md")
        _git(self.repo, "commit", "-m", "initial")
        _git(self.repo, "push", "-u", "origin", "master")
        self.base_sha = _git(self.repo, "rev-parse", "HEAD").stdout.strip()

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _set_prs(self, mapping):
        self.pr_map_file.write_text(json.dumps(mapping), encoding="utf-8")

    def _merged_pr(self, branch, head_sha, merge_sha, *, number=42, head_repo=OFFICIAL_REPO, base_repo=OFFICIAL_REPO, base_ref="master", state="closed", merged_at="2026-12-24T00:00:00Z"):
        return {
            "number": number,
            "state": state,
            "merged_at": merged_at,
            "merge_commit_sha": merge_sha,
            "head": {"ref": branch, "sha": head_sha, "repo": {"full_name": head_repo}},
            "base": {"ref": base_ref, "repo": {"full_name": base_repo}},
        }

    def _create_merged_branch(self, branch, *, delete_remote=True):
        _git(self.repo, "switch", "-c", branch, "master")
        f = self.repo / f"{branch.replace('/', '_')}.txt"
        f.write_text(f"work on {branch}\n", encoding="utf-8")
        _git(self.repo, "add", f.name)
        _git(self.repo, "commit", "-m", f"feat: {branch}")
        head_sha = _git(self.repo, "rev-parse", "HEAD").stdout.strip()
        _git(self.repo, "push", "-u", "origin", branch)
        _git(self.repo, "switch", "master")
        _git(self.repo, "merge", "--no-ff", branch, "-m", f"merge {branch}")
        merge_sha = _git(self.repo, "rev-parse", "HEAD").stdout.strip()
        _git(self.repo, "push", "origin", "master")
        if delete_remote:
            _git(self.repo, "push", "origin", "--delete", branch)
        return head_sha, merge_sha

    def _run_branches(self, *args, cwd=None, env_extra=None):
        env = os.environ.copy()
        env["PATH"] = f"{self.bin_dir}:{env.get('PATH', '')}"
        if env_extra:
            env.update(env_extra)
        return subprocess.run(
            [sys.executable, "-IB", str(SCRIPT_PATH), *args],
            cwd=str(cwd or self.repo),
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )

    def _local_branches(self):
        out = _git(self.repo, "for-each-ref", "--format=%(refname:short)", "refs/heads").stdout
        return set(line.strip() for line in out.splitlines() if line.strip())

    def test_task_start_creates_branch_and_cleans_only_verified_merged_standard_branches(self):
        merged_head, merged_merge = self._create_merged_branch("feat/done-task", delete_remote=True)
        remote_still_head, remote_still_merge = self._create_merged_branch("fix/remote-present", delete_remote=False)
        # Personal non-standard branch (even if merged, must NEVER be auto-deleted)
        personal_head, personal_merge = self._create_merged_branch("red060324/personal-branch", delete_remote=True)
        # Unmerged task branch
        _git(self.repo, "switch", "-c", "feat/unmerged", "master")
        (self.repo / "unmerged.txt").write_text("wip\n", encoding="utf-8")
        _git(self.repo, "add", "unmerged.txt")
        _git(self.repo, "commit", "-m", "wip")
        _git(self.repo, "switch", "master")
        # Merged branch occupied by another worktree
        wt_head, wt_merge = self._create_merged_branch("chore/occupied-wt", delete_remote=True)
        wt_path = self.tmp / "extra-wt"
        _git(self.repo, "worktree", "add", str(wt_path), "chore/occupied-wt")

        self._set_prs({
            "feat/done-task": [self._merged_pr("feat/done-task", merged_head, merged_merge, number=101)],
            "fix/remote-present": [self._merged_pr("fix/remote-present", remote_still_head, remote_still_merge, number=102)],
            "red060324/personal-branch": [self._merged_pr("red060324/personal-branch", personal_head, personal_merge, number=103)],
            "chore/occupied-wt": [self._merged_pr("chore/occupied-wt", wt_head, wt_merge, number=104)],
            "feat/unmerged": [],
        })

        res = self._run_branches("start", env_extra={"BRANCH": "feat/next-task"})
        self.assertEqual(res.returncode, 0, f"stdout={res.stdout}\nstderr={res.stderr}")
        self.assertIn("已开始 feat/next-task", res.stdout)
        self.assertIn("已清理 feat/done-task", res.stdout)

        branches = self._local_branches()
        self.assertIn("master", branches)
        self.assertIn("feat/next-task", branches)
        self.assertNotIn("feat/done-task", branches)
        self.assertIn("fix/remote-present", branches)
        self.assertIn("red060324/personal-branch", branches)
        self.assertIn("feat/unmerged", branches)
        self.assertIn("chore/occupied-wt", branches)

    def test_auto_proof_negative_cases_retain_branches(self):
        # 1. head.sha != local tip (local extra commit after merge)
        h1, m1 = self._create_merged_branch("feat/sha-mismatch", delete_remote=True)
        _git(self.repo, "switch", "feat/sha-mismatch")
        (self.repo / "extra.txt").write_text("local only\n", encoding="utf-8")
        _git(self.repo, "add", "extra.txt")
        _git(self.repo, "commit", "-m", "local drift")
        _git(self.repo, "switch", "master")

        # 2. Multiple PRs with same branch name
        h2, m2 = self._create_merged_branch("feat/multi-pr", delete_remote=True)
        # 3. Cross-repo fork PR
        h3, m3 = self._create_merged_branch("feat/fork-pr", delete_remote=True)
        # 4. Open PR
        h4, m4 = self._create_merged_branch("feat/open-pr", delete_remote=True)

        self._set_prs({
            "feat/sha-mismatch": [self._merged_pr("feat/sha-mismatch", h1, m1, number=201)],
            "feat/multi-pr": [
                self._merged_pr("feat/multi-pr", h2, m2, number=202),
                self._merged_pr("feat/multi-pr", h2, m2, number=203),
            ],
            "feat/fork-pr": [self._merged_pr("feat/fork-pr", h3, m3, number=204, head_repo="stranger/XiaoLanHe")],
            "feat/open-pr": [self._merged_pr("feat/open-pr", h4, m4, number=205, state="open", merged_at=None)],
        })

        res = self._run_branches("start", env_extra={"BRANCH": "feat/clean-check"})
        self.assertEqual(res.returncode, 0, f"stdout={res.stdout}\nstderr={res.stderr}")
        branches = self._local_branches()
        for kept in ("feat/sha-mismatch", "feat/multi-pr", "feat/fork-pr", "feat/open-pr"):
            self.assertIn(kept, branches, f"branch {kept} should have been retained:\n{res.stdout}")

    def test_refusals_for_dirty_tree_personal_branch_in_progress_git_and_wrong_origin(self):
        # Dirty tree refusal
        (self.repo / "dirty.txt").write_text("untracked\n", encoding="utf-8")
        res = self._run_branches("start", env_extra={"BRANCH": "feat/dirty-reject"})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("未提交改动", res.stderr)
        (self.repo / "dirty.txt").unlink()

        # Starting from personal non-standard branch red060324/*
        _git(self.repo, "switch", "-c", "red060324/personal-wip", "master")
        res = self._run_branches("start", env_extra={"BRANCH": "feat/from-personal"})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("非项目标准任务分支", res.stderr)
        self.assertIn("git branch -d", res.stderr)
        _git(self.repo, "switch", "master")

        # In-progress Git markers (MERGE_HEAD / REBASE_HEAD)
        for marker in ("MERGE_HEAD", "REBASE_HEAD"):
            marker_path = self.repo / ".git" / marker
            marker_path.write_text(self.base_sha + "\n", encoding="utf-8")
            res = self._run_branches("start", env_extra={"BRANCH": "feat/marker-reject"})
            marker_path.unlink()
            self.assertNotEqual(res.returncode, 0)
            self.assertIn(marker, res.stderr)

        # Wrong origin URL rejected; case-insensitive SSH origin accepted
        _install_git_wrapper_with_fake_origin(self.bin_dir, self.real_git, "https://github.com/other/repo.git")
        res = self._run_branches("start", env_extra={"BRANCH": "feat/wrong-origin"})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("未知 origin", res.stderr)

        _install_git_wrapper_with_fake_origin(self.bin_dir, self.real_git, "git@github.com:red060324/xiaolanhe")
        res = self._run_branches()
        self.assertEqual(res.returncode, 0, res.stderr)

    def test_gh_failures_fail_closed_without_deleting_branches(self):
        h1, m1 = self._create_merged_branch("feat/gh-fail-case", delete_remote=True)
        self._set_prs({"feat/gh-fail-case": [self._merged_pr("feat/gh-fail-case", h1, m1)]})

        for mode in ("fail", "badjson"):
            self.gh_mode_file.write_text(mode, encoding="utf-8")
            res = self._run_branches("start", env_extra={"BRANCH": f"feat/after-{mode}"})
            self.assertEqual(res.returncode, 0, res.stderr)
            self.assertIn("feat/gh-fail-case", self._local_branches())
            _git(self.repo, "switch", "master")

        # Direct timeout check against sleeping gh stub
        self.gh_mode_file.write_text("sleep", encoding="utf-8")
        res = subprocess.run(
            [
                sys.executable,
                "-IB",
                "-c",
                f"import sys; sys.path.insert(0, {str(SCRIPT_PATH.parent)!r}); import branches; branches.fetch_prs('feat/gh-fail-case', timeout=0.2)",
            ],
            cwd=str(self.repo),
            env={**os.environ, "PATH": f"{self.bin_dir}:{os.environ.get('PATH', '')}"},
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("超时", res.stderr)

    def test_mid_round_ref_change_skips_deletion(self):
        h1, _ = self._create_merged_branch("feat/mid-round-mutated", delete_remote=True)
        stale_sha = self.base_sha
        self.assertNotEqual(h1, stale_sha)
        res = subprocess.run(
            [
                sys.executable,
                "-IB",
                "-c",
                f"import sys; sys.path.insert(0, {str(SCRIPT_PATH.parent)!r}); import branches; branches._delete_local_branch_ref('feat/mid-round-mutated', {stale_sha!r})",
            ],
            cwd=str(self.repo),
            env={**os.environ, "PATH": f"{self.bin_dir}:{os.environ.get('PATH', '')}"},
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("分支引用已变化", res.stderr)
        self.assertIn("feat/mid-round-mutated", self._local_branches())

    def test_concurrent_lock_conflict_fails_fast(self):
        lock_file = self.repo / ".git" / "xiaolanhe-task-start.lock"
        fd = os.open(str(lock_file), os.O_CREAT | os.O_RDWR, 0o600)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            res = self._run_branches("start", env_extra={"BRANCH": "feat/lock-conflict"})
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("锁冲突", res.stderr)
        finally:
            fcntl.flock(fd, fcntl.LOCK_UN)
            os.close(fd)

    def test_branch_check_and_branch_clean_preview_apply_and_worktree_safety(self):
        h1, m1 = self._create_merged_branch("feat/manual-clean", delete_remote=True)
        self._create_merged_branch("red060324/keep-me", delete_remote=True)
        self._set_prs({"feat/manual-clean": [self._merged_pr("feat/manual-clean", h1, m1, number=301)]})

        # branch-check is read-only
        res = self._run_branches()
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertIn("feat/manual-clean", res.stdout)
        self.assertIn("feat/manual-clean", self._local_branches())

        # branch-clean preview without --apply does not delete
        res = self._run_branches(env_extra={"BRANCH": "feat/manual-clean"})
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertIn("feat/manual-clean", self._local_branches())

        # Truncated / wrong TIP refused
        res = self._run_branches("--apply", env_extra={"BRANCH": "feat/manual-clean", "TIP": h1[:7]})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("40 位", res.stderr)
        self.assertIn("feat/manual-clean", self._local_branches())

        # Master protection
        master_sha = _git(self.repo, "rev-parse", "master").stdout.strip()
        res = self._run_branches("--apply", env_extra={"BRANCH": "master", "TIP": master_sha})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("保护 master", res.stderr)

        # Personal branch refused on --apply
        personal_sha = _git(self.repo, "rev-parse", "red060324/keep-me").stdout.strip()
        res = self._run_branches("--apply", env_extra={"BRANCH": "red060324/keep-me", "TIP": personal_sha})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("非标准任务分支", res.stderr)
        self.assertIn("red060324/keep-me", self._local_branches())

        # Secondary worktree refused on --apply
        sub_wt = self.tmp / "sub-wt"
        _git(self.repo, "worktree", "add", "-b", "feat/sub-wt-branch", str(sub_wt), "master")
        res = self._run_branches("--apply", cwd=sub_wt, env_extra={"BRANCH": "feat/manual-clean", "TIP": h1})
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("master 主工作树", res.stderr)
        self.assertIn("feat/manual-clean", self._local_branches())

        # Valid 40-char TIP + --apply from clean master main worktree deletes cleanly
        res = self._run_branches("--apply", env_extra={"BRANCH": "feat/manual-clean", "TIP": h1})
        self.assertEqual(res.returncode, 0, f"stdout={res.stdout}\nstderr={res.stderr}")
        self.assertIn("已清理本地分支 feat/manual-clean", res.stdout)
        self.assertNotIn("feat/manual-clean", self._local_branches())

    def test_makefile_wiring_and_default_goal_unchanged(self):
        makefile_text = MAKEFILE_PATH.read_text(encoding="utf-8")
        # First non-comment, non-assignment target must still be fmt-check
        first_target = ""
        for line in makefile_text.splitlines():
            if not line or line.startswith(("#", "\t", " ", ".")):
                continue
            if "=" in line and (":" not in line or line.index("=") < line.index(":") + 2):
                continue
            if ":" in line:
                candidate = line.split(":", 1)[0].strip()
                if candidate and " " not in candidate:
                    first_target = candidate
                    break
        self.assertEqual(first_target, "fmt-check")
        for expected in (
            "task-start:",
            "branch-check:",
            "branch-clean:",
            "python3 -IB .agents/scripts/branches.py start",
        ):
            self.assertIn(expected, makefile_text)

        # Dry-run Makefile expansion for all 3 targets
        for make_args, expected_cmd in (
            (["-n", "task-start", "BRANCH=feat/demo"], "python3 -IB .agents/scripts/branches.py start"),
            (["-n", "branch-check"], "python3 -IB .agents/scripts/branches.py"),
            (["-n", "branch-clean", "BRANCH=feat/demo", "APPLY=1", "WORKTREE=1"], "--apply --worktree"),
        ):
            res = subprocess.run(
                ["make", "-f", str(MAKEFILE_PATH), *make_args],
                cwd=str(REPO_ROOT),
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(res.returncode, 0, res.stderr)
            self.assertIn(expected_cmd, res.stdout)


if __name__ == "__main__":
    unittest.main()
