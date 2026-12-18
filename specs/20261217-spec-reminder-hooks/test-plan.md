# Test Plan

## Scope And Environments
- Local shell verification of `.agents/scripts/spec_reminder_hook.sh` with simulated Antigravity `PreInvocation` stdin payloads.
- JSON validation of `.agents/hooks.json` and repo gates (`make hooks`, `make spec-drift`).

## Cases

| ID | Class | Layer | Scenario | Expected result | Command/evidence | Status |
|---|---|---|---|---|---|---|
| V1 | PRE_MERGE | unit | `invocationNum: 1` (mid-turn) | Returns `{}` immediately | `echo '{"invocationNum":1}' \| .agents/scripts/spec_reminder_hook.sh` | PASS |
| V2 | PRE_MERGE | unit | `invocationNum: 0` on `master` or branch without complete spec | Returns valid JSON with `injectSteps[0].systemMessage.systemMessage` reminder | shell test with temp git repo / branch | PASS |
| V3 | PRE_MERGE | unit | `invocationNum: 0` on branch with `specs/YYYYMMDD-*/{spec,tasks,test-plan}.md` | Returns `{}` (silent) | `echo '{"invocationNum":0}' \| .agents/scripts/spec_reminder_hook.sh` on current branch | PASS |
| V4 | PRE_MERGE | static | JSON syntax & repo gates | All pass with exit 0 | `python3 -m json.tool .agents/hooks.json && make hooks && make spec-drift` | PASS |

## Not Applicable
- Go unit tests & frontend Vitest: no Go or frontend code modified.

## Exit Criteria
All PRE_MERGE cases pass.
