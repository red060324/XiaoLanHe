---
name: xiaolanhe-feature-workflow
description: Use for XiaoLanHe feature requests, behavior or architecture changes, Agent work, and implementation-bound refactors. Requires reviewed scope, design, tasks, and test plan before production code changes.
---

# XiaoLanHe Feature Workflow

## Start without prior context

Read this file directly from the target revision. Local installation and
event hooks are optional. For changes, run `make agent-check` from the Git
root before editing and after changing branches. Inspect the returned
`specPath`, tasks and test plan. If the tool is unavailable, check the
branch, base, mode, files and approval manually. A URL-only review can
inspect the documents but cannot establish the state of a working tree.
Only continue an existing task if its scope matches the current request.
Never infer human permission from the JSON, a historical spec or a label.

## Intake

1. From the repository root, read `AGENTS.md`, `ARCHITECTURE.md`, the lifecycle
   and spec guidance, the requirement source, active specs, and relevant code.
2. Classify nearby code as reusable, migration debt, or uncertain.
3. Clarify goal, non-goals, acceptance criteria, modules, contracts, storage,
   dependencies, failure behavior, rollout, and verification.

## Branch, scope and approval

- For read-only questions, inspect and answer without creating a branch or spec.
- Before any edit, including CI, configuration and documentation, check the
  working tree and create or reuse a short-lived branch from current master.
  Leave unrelated work intact. Never commit or push directly to master.
- Use the exact branch name and explicit Status and Mode in the spec header.
  Hooks are advisory. File presence or silence does not grant approval.

## Research, scope and evidence

Use the repository's docs/reference/spec-quality.md and Format 2 templates
even if an older local copy of this Skill is installed. Follow
[research](../xiaolanhe-research/SKILL.md), [review](../xiaolanhe-spec-review/SKILL.md)
and [testing](../xiaolanhe-testing/SKILL.md) on the same revision.
Record the corrected user input before choosing a solution. Ordinary Lite
uses author counterexamples. Elevated Lite and Full require an independent
scope reading before the reader sees the proposal. High risk Full needs
independent research review before design. Keep unsupported proposals and
unknowns out of delivery. Resolve blocking findings and recheck the same
revision before handoff. Use SELF when independent review is unavailable
and clearly mark the draft discussion-only.

## Spec Gate

Create one authoritative `specs/YYYYMMDD-feature-name/` directory. Use the
templates under `docs/reference/`. Lite work needs `spec.md`, `tasks.md`, and
`test-plan.md`; cross-module, architecture, Agent, storage, public-contract, or
rollout work also needs `plan.md` and a final `report.md`.

For Agent work, explicitly classify Nodes versus Agents and define tools,
read/write scope, trusted context, cancellation, iteration/tool/time budgets,
memory, degraded behavior, observability, evals, and side-effect approval.

Present the spec, tasks, and test plan for human review. Stop before production
code until approval is explicit.

## Implementation And Verification

After approval, implement contract, business behavior, adapter, then wiring.
Keep framework/provider types at the boundary and add the smallest test proving
each changed behavior. If scope or design changes, update the spec before code.

Use the canonical Make targets in `docs/guidance/local-verification.md`. Run the
narrowest relevant check first, then every PRE_MERGE gate. Record commands,
executed tests, failures, skipped checks, and environment blockers.

## Handoff

Map acceptance criteria to the final diff and evidence. Report retained debt,
rollout/rollback state, and residual risk. A full spec is not READY while any
PRE_MERGE task is incomplete.

## PR and rollout

Once verified, promptly open a PR and check the final diff and required CI.
Get explicit human approval before merging or deploying. A merge into master
triggers automatic deployment. After approval and passing checks, merge via PR,
verify rollout, and clean up only the merged feature branch. Keep the local
trunk synchronized without disturbing other work.
