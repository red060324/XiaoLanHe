# AGENTS.md - XiaoLanHe Repository Map

XiaoLanHe is a Go modular monolith for a game community, game discovery,
promotions, orders, and a read-only game assistant.

## Read Order

1. Read `ARCHITECTURE.md` for dependency and module boundaries.
2. For feature or behavior work, read
   `docs/guidance/development-lifecycle.md`,
   `docs/guidance/spec-driven-development.md`, and
   `skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md`.
3. Read the active spec and the closest module code/tests.
4. Treat existing code as current-state evidence, not automatic precedent.

## Documentation Map

| Need | Read |
|---|---|
| Architecture and module boundaries | `ARCHITECTURE.md` |
| End-to-end development lifecycle | `docs/guidance/development-lifecycle.md` |
| Spec format and review gates | `docs/guidance/spec-driven-development.md` |
| Local and CI verification | `docs/guidance/local-verification.md` |
| Review/merge/rollout decision | `docs/reference/readiness-checklist.md` |
| Public AI Coding harness | `docs/reference/ai-coding-harness.md` |

## Portable start

Open the [repository Skill](skills/plugins/xiaolanhe/skills/xiaolanhe-feature-workflow/SKILL.md)
directly. It is usable without plugins, hooks or a user installation.
When reading only a GitHub URL, follow the links on the same revision and
do not claim to have checked a local branch or run tests.

Before changes, run `make agent-check` at the root, then read the
matching spec, tasks and test plan. Check the working tree before switching
branches. Protect unrelated work. A spec for another task is not approval.
Use a short-lived branch based on current master even for docs and CI.
Never commit or push directly to master. Read-only work needs no branch
or spec. See the [workflow guide](docs/reference/ai-coding-harness.md)
for manual checks, optional adapters and troubleshooting.

## Scope and review

For new specs follow [Format 2](docs/reference/spec-quality.md). Preserve the
user's original constraints and corrections. After investigation, establish
scope before proposing acceptance criteria. For elevated Lite and Full use an
independent reader who sees the user input before the proposal. Record a
missing review honestly. File checks cannot establish human consent.
See [research](skills/plugins/xiaolanhe/skills/xiaolanhe-research/SKILL.md),
[independent review](skills/plugins/xiaolanhe/skills/xiaolanhe-spec-review/SKILL.md)
and [testing](skills/plugins/xiaolanhe/skills/xiaolanhe-testing/SKILL.md).

## Hard Rules

- Production code follows Clean Architecture's dependency rule.
- Organize the repository by business module; do not create repository-wide
  horizontal `usecase`, `entity`, or `repository` dumping grounds.
- Entry and Presenter own HTTP/SSE protocol adaptation only.
- UseCases orchestrate; Entities own business rules; Repositories own external
  access mechanics.
- Eino, Hertz, pgx, model DTOs, and provider errors do not enter public UseCase
  or Entity contracts.
- Create interfaces only at a real cross-boundary dependency or when multiple
  implementations exist.
- The assistant is read-only. It must not claim coupons, create orders, pay, or
  mutate community content unless a later reviewed spec explicitly adds that
  capability.
- Keep UnifiedAssistant orchestration and ReAct tool calls bounded and read-only.
- The Agent and ordinary HTTP services deploy in one Go process until a
  measured scaling, isolation, or long-running-work requirement justifies a
  separate service.

## Spec Gate

Every feature or behavior change must have one authoritative active spec under
`specs/YYYYMMDD-feature-name/`. Present the spec, plan, tasks, and test plan for
review before changing production code.

Use `make pr-check BASE_REF=origin/master` to reproduce Actions checks.
Use `make verify` and `make ci` locally for broader coverage as needed. Report checks that were not run; compilation or an empty test selection
is not test evidence.
