# AI Coding Harness

XiaoLanHe keeps its development workflow inside the repository so public
contributors and coding agents can use the same documented process and checks.

## Execution Chain

```text
AGENTS.md / ARCHITECTURE.md
  -> repo-owned feature Skill
  -> reviewed spec + tasks + test plan
  -> implementation
  -> local hooks through Makefile
  -> lightweight checks in GitHub Actions
  -> report + readiness review
```

## Repository Components

| Component | Purpose |
|---|---|
| `AGENTS.md`, `ARCHITECTURE.md` | Progressive repository context and stable boundaries |
| `docs/guidance/development-lifecycle.md` | Requirement-to-rollout states and human gates |
| `docs/guidance/spec-driven-development.md` and templates | Reviewable intent, design, tasks, tests and evidence |
| `skills/plugins/xiaolanhe/` | Feature workflow with research, independent review and testing skills |
| `sync_repo_skills.py` | Install the checked-in Skill into a local agent directory |
| `.hooks/` and `.pre-commit-config.yaml` | Text, link, placeholder, architecture and spec-drift checks |
| `Makefile` | One command surface for people, agents and CI |
| `.github/workflows/deploy-ecs.yml` | Check PRs and publish verified master builds |
| PR/readiness/report files | Delivery evidence and explicit residual risk |

## Public Repository Boundary

- Documentation must stand alone without access to an employer, organization,
  private document, private issue tracker or private command-line tool.
- Runtime and CI may use only public open-source packages and public service
  contracts. Optional hosted providers are configured through environment
  variables and are replaceable by local implementations.
- Examples use localhost, reserved example domains or public product URLs.
- Secrets, credentials, private endpoints and organization-specific project
  names never enter source control.
- More Skills, Agents, generators or module maps are added only after a repeated
  workflow proves they are needed.

## Adding Backpressure

Use a document for contextual guidance, a test for behavior, a hook for a
mechanical invariant, and a Skill only for a repeated multi-step workflow.
Keep automated checks reproducible with public tools. Run live integration checks separately on provisioned services.

## Spec reminder in Codex and Antigravity

Use the repository root as the active workspace. A chat started elsewhere
does not acquire project hooks by running a command in this repository.
Use the manual check below in that case. Requires Git, a POSIX shell and
Python 3.9+. No package installation or model request is required.

- Codex reads the trusted project configuration in
  [hooks.json](../../.codex/hooks.json). Review the UserPromptSubmit command
  and the repository scripts before trusting them via CLI /hooks. Review
  changes again when prompted. See [Codex Hooks](https://developers.openai.com/codex/hooks/).
- Antigravity uses [PreInvocation](../../.agents/hooks.json) on invocation
  zero only. Reopen the project after changing its configuration.
- Do not duplicate these entries in global configuration. The launcher
  runs only for the XiaoLanHe Go module. The shared Python script does no
  fetching or prompt logging. Errors return an empty object. A missing
  origin/master baseline requests a manual check.

Use a spec directory named YYYYMMDD-feature-name. Set Status, Branch and
Mode in [the template](spec-template.md). Use exactly one branch-matching
spec. New files count before staging. DRAFT reminds the agent to seek
approval, BLOCKED points to the blocker. A complete approved or later
spec is silent. No hook grants approval, blocks a turn or merges a PR.

### Diagnostics

From the root after a checkout, use these commands to check the current
branch, simulate both event envelopes and run the isolated regression suite.

```sh
python3 .agents/scripts/spec_reminder.py check
printf '%s' '{"invocationNum":0}' | .agents/scripts/spec_reminder_hook.sh
printf '%s' '{"hook_event_name":"UserPromptSubmit"}' | .agents/scripts/spec_reminder_hook.sh codex
python3 .agents/tests/test_workflow.py -v
git config --show-origin --get core.hooksPath
command -v pre-commit
make hooks architecture spec-drift
```

Run `make agent-check` or `python3 -I .agents/scripts/spec_reminder.py check`
without any installed Skill or event adapter. Inspect the JSON fields
`branch`, `specPath`, `mode`, `specStatus`, `specComplete`, `missingFiles`,
`approvalRequired` and `nextAction`. An empty `reminder` means no advisory.
A successful exit only means the inspection ran. Check the task scope and
actual approval record before acting. A blocked task stays blocked.
`CHECK_BASE` and `CHECK_ERROR` exit nonzero. Verify the checkout and
availability of origin/master before retrying.

With only a URL or missing tools, read AGENTS.md and the linked Skill on
the requested revision. Compare the spec Branch, Mode, Status, tasks and
test plan to the requested work. Report any unknown local state or unrun
checks. Client events are optional.

Check the actual client separately
on a branch without a spec, then with a complete approved spec. Verify
that a turn produces at most one reminder and read-only prompts need no
spec. Keep logs limited to branch, test outcome and client version.

The pre-commit executable being on PATH does not prove hook activation.
If a hooks directory is managed externally, preserve it and check its
delegation to the repository configuration. Inspect the output of an
ordinary authorized commit to verify delegation. Without that runner,
execute the Make checks explicitly. Revert the workflow change by PR and
restore the previous Skill from a reviewed backup if needed. Do not
disable unrelated hooks or change system trust settings.
