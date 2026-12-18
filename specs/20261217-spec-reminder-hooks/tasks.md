# Tasks

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | Add `.agents/hooks.json` (`PreInvocation` hook) and `.agents/scripts/spec_reminder_hook.sh` | AC1, AC2, AC3, AC4 | `.agents/hooks.json`, `.agents/scripts/spec_reminder_hook.sh` |
| T2 | PRE_MERGE | DONE | Verify hook script against 4 stdin/git scenarios (mid-turn debounce, `master`, feature branch without spec, feature branch with complete 3-file spec) and run all repo gates | AC1, AC2, AC3, AC4 | V1, V2a, V2b, V3, V4 PASS |

Statuses: `TODO`, `IN_PROGRESS`, `DONE`, or `BLOCKED`. Every incomplete
PRE_MERGE row blocks READY.
