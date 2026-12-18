# Spec-First Non-Blocking Agent Reminder Hook

- Status: `DRAFT`
- Owner: Red
- Source: User request (2026-12-17), modeled on Kirastream's `.agents/hooks.json` pattern with user's explicit preference: no interactive popup and no GitHub Actions CI block
- Branch: `chore/spec-reminder-hooks`
- Mode: `LITE`

## Goal

Ensure any Agent working in the `XiaoLanHe` workspace automatically receives a turn-start reminder whenever it is on `master` or on a branch that does not yet have a complete Lite Spec (`specs/YYYYMMDD-*/spec.md`, `tasks.md`, `test-plan.md`), prompting the Agent to remind the user and align on Spec-First before editing production code—without popping up confirmation dialogs and without adding GitHub Actions CI blocking gates.

## Decisions

- **Hook mechanism**: Use `.agents/hooks.json` with `PreInvocation` (gated on `invocationNum == 0` so it fires once per user turn, not on every follow-up tool call) returning `injectSteps: [{ systemMessage: { systemMessage: "..." } }]`.
- **Zero popup, zero CI block**: Do NOT use `PreToolUse` `ask`/`force_ask` modals and do NOT add a GitHub Actions `spec-gate` workflow. The Agent receives the injected system reminder directly and proactively reminds the user in chat when a feature/behavior change starts without a Spec.
- **What the hook checks**:
  1. Current git branch is `master` → inject reminder to cut a short-lived branch and write Lite Spec (`spec.md`, `tasks.md`, `test-plan.md`) before production code changes.
  2. Current git branch is a non-`master` branch with no new/modified `specs/YYYYMMDD-*/spec.md` (or missing `tasks.md` / `test-plan.md`) compared to `origin/master` → inject reminder that the current branch has no complete Lite Spec yet and the Agent should remind the user before modifying production code.
  3. Current branch already has a complete Lite Spec (`spec.md` + `tasks.md` + `test-plan.md`) → output `{}` (completely silent, zero token overhead).
- **Performance & safety**: Pure local `git` + filesystem check (<30ms), `timeout: 5`, fail-open (`{}` on non-git dir or unexpected error) so it never breaks a turn.

## Scope

### In scope
- `.agents/hooks.json` (`spec-reminder` `PreInvocation` hook entry)
- `.agents/scripts/spec_reminder_hook.sh` (executable POSIX/bash script reading stdin JSON, gating on `invocationNum == 0`, checking git branch + `specs/` three-pack, printing `injectSteps` JSON or `{}`)

### Non-goals
- No `PreToolUse` modal (`ask` / `force_ask`) or hard `deny`.
- No GitHub Actions `spec-gate` workflow or CI blocking.
- No changes to existing `.hooks/check-spec-drift.sh` or Go/web production code.

## Current-State Evidence

- **Reusable**: Existing repo `.hooks/check-spec-drift.sh` (used by `make spec-drift`), `docs/reference/{spec,task,test-plan}-template.md`, Antigravity `PreInvocation` `injectSteps` contract.
- **Migration debt**: None.
- **Uncertain**: None.

## Acceptance Criteria

- AC1: When `invocationNum != 0`, `.agents/scripts/spec_reminder_hook.sh` immediately returns `{}` (debounced, no repeated reminders mid-turn).
- AC2: When `invocationNum == 0` on `master` or on a feature branch missing `spec.md`/`tasks.md`/`test-plan.md`, the script outputs valid `PreInvocation` `injectSteps` JSON reminding the Agent to follow `xiaolanhe-feature-workflow` and remind the user before editing production code.
- AC3: When `invocationNum == 0` on a feature branch that already has `spec.md`, `tasks.md`, and `test-plan.md` under `specs/YYYYMMDD-*/`, the script outputs `{}` (silent).
- AC4: `.agents/hooks.json` is valid JSON conforming to Antigravity's `PreInvocation` schema; all repository gates (`make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`) pass.

## Assumptions And Open Questions

- `.agents/hooks.json` activates automatically when `XiaoLanHe` is opened as an active workspace in Antigravity.

## Clarify Decisions

- User explicitly requested: no popup modal (`不用弹窗`), let the Agent remind instead (`让agent提醒一下`), and no GitHub Actions CI blocking (`不要github的ci拦截`).
