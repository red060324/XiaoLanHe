# Development Lifecycle

Use this lifecycle for every feature, behavior change, architecture change,
storage change, Agent change, or non-trivial refactor.

## Default Flow

```text
request
  -> inspect and clarify
  -> short-lived branch from current master
  -> record sources and investigate
  -> independent scope reading for elevated Lite and Full
  -> draft spec and test plan
  -> review by risk and resolve findings
  -> human approval
  -> implementation
  -> local verification
  -> CI and interface verification
  -> review handoff
  -> merge approval
  -> rollout and observation
```

Existing work-in-progress code is research input. It does not bypass the spec
gate or become an architecture precedent.

## Lifecycle States

| State | Meaning | Exit evidence |
|---|---|---|
| `DRAFT` | Scope/design is being clarified | reviewable spec set |
| `APPROVED` | Human approved scope, design and test plan | explicit approval |
| `IMPLEMENTING` | Approved tasks are being changed | task updates and tests |
| `VERIFYING` | Behavior is complete; gates are running | verification evidence |
| `READY` | Every PRE_MERGE gate passed | readiness checklist |
| `ROLLOUT` | Change is deployed or smoke-tested | rollout evidence |
| `COMPLETE` | Required rollout work is done | final report |

`BLOCKED` is evidence, not a substitute for unfinished work. Record the exact
dependency, attempted checks and the decision required.

## 1. Intake And Clarification

Read the request, `AGENTS.md`, `ARCHITECTURE.md`, relevant specs, code and
tests. Classify nearby code as reusable, migration debt or uncertain.

Clarify until these are known or explicitly assumed:

- goal, scope and non-goals
- testable acceptance criteria
- affected modules, APIs, storage, config and external providers
- failure/degradation behavior
- verification and rollout depth
- operations requiring human approval

Ask focused blocking questions; record non-blocking assumptions in the spec.

## 2. Spec And Design

Follow `spec-driven-development.md`. Choose the lightest valid mode and create
the test plan before production code.

Human gate: present the authoritative spec, architecture compliance section,
tasks and test plan. Do not implement until the user approves them.

## 3. Branch And Implementation

After approval:

1. Verify the branch selected before drafting matches the approved spec.
   Push the short-lived branch for PR review and CI. Never push to master.
2. Re-read the approved architecture sections.
3. Implement contract -> business behavior -> external adapter -> wiring.
4. Keep changes inside the owning business module.
5. Add or update the smallest tests that prove changed behavior.
6. Update spec/tasks/test-plan before continuing if scope or design changes.

Do not add production fixtures, test-only branches, fake provider responses or
temporary credentials to make an online check pass.

### Local Branch Lifecycle Helpers

XiaoLanHe provides safe local branch helpers adapted to `red060324/XiaoLanHe`
and `master` (implemented in `.agents/scripts/branches.py`):

- `make task-start BRANCH=feat/example`: fetches `origin/master`, checks a clean
  working tree and all worktrees, creates and switches to the new standard task
  branch (`feat/`, `fix/`, `chore/`, `docs/`, `refactor/`), and automatically
  cleans idle local standard task branches that pass strict same-repo merged PR
  verification (remote branch deleted, single merged PR to `master`, matching
  `head.sha`, and no conflicting worktree).
- `make branch-check`: read-only refresh and preview of local branches, merge
  proof status, and worktree occupancy.
- `make branch-clean BRANCH=feat/example [TIP=<40-char SHA> APPLY=1] [WORKTREE=1]`:
  defaults to preview mode; requires the exact 40-character `TIP` and `APPLY=1`
  to compare-and-delete.

Operational prerequisites and safety boundaries:

- **GitHub CLI auth**: PR verification uses `gh api`; run `gh auth status`
  (or `gh auth login`) before using these targets.
- **Multi-worktree rule**: run `make task-start` and `make branch-clean APPLY=1`
  from a clean `master` main worktree. Running `branch-clean APPLY=1` from a
  secondary worktree or dirty tree is safely rejected without deleting refs.
- **Personal / non-standard branches**: branches outside `feat/`, `fix/`,
  `chore/`, `docs/`, `refactor/` (such as `red060324/*`) and `master` are never
  auto-deleted by `task-start` or `branch-clean`. After verifying merge status,
  remove personal branches manually with `git branch -d <branch>`.

## 4. Verification

Follow `local-verification.md`.

- Start with the exact changed package/test.
- Broaden according to risk.
- Agent logic uses deterministic fake models/tools before real-model smoke.
- API/storage changes require boundary/integration evidence.
- PR checks run on clean Linux. The production image builds after checks pass on master.

Record the command, whether tests actually executed, result and skipped checks.

## 5. Review Handoff

Full specs and cross-module changes produce `report.md`. A handoff includes:

- what changed and why
- acceptance-criterion traceability
- architecture compliance and retained debt
- exact verification evidence
- skipped/blocked checks and residual risk
- migration, deployment, rollback and follow-up work

Complete `docs/reference/readiness-checklist.md`. Any failed or incomplete
PRE_MERGE item blocks merge readiness.

## 6. Merge And Rollout

Human approval is required before merge, production deployment, destructive
schema change, paid external verification, or write operations against shared
environments.

For rollout:

- use backward-compatible migrations
- verify health and key user paths
- inspect logs, metrics and Agent traces
- confirm rollback revision/procedure
- record follow-up results in the spec report

After rollout record the observed version and evidence. Preview the in-place
receipt following [Format 2](../reference/spec-quality.md). Do not infer
COMPLETE from a merge or trigger another deployment automatically.

## Fast Path

Fast path is valid only for a narrow local change with no product behavior,
public contract, storage/config, Agent behavior, deployment or architecture
impact, or when the user explicitly requests it.

It still requires clear scope, a minimal task list, relevant verification and a
handoff note explaining why a full spec was unnecessary.

