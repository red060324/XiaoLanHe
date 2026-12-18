# XiaoLanHe Repo Skills

The repository owns one implementation workflow Skill:
`plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md`.

Sync it into the shared agent skill directory after checkout or pull:

```bash
python3 skills/plugins/xiaolanhe/lib/agents/sync_repo_skills.py --prune
```

The script only prunes names recorded in its own lock file. The checked-in
Skill remains the source of truth.

Run the same command with `--dry-run` first. The sync records a digest for
each managed Skill. A locally modified directory, an unknown legacy baseline
that differs from the checked-in source, or an unsafe path stops the sync
before installation or pruning. Review a diff and reconcile the changes in
a branch. If a local variant must be retained, keep a separate backup and use
`--target-root` with a new directory to preview the repository version.
Do not delete unknown local edits to complete a sync.
