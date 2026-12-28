# Local And CI Verification

Run from the repository root. `Makefile` is the canonical command interface.

## Commands

| Command | Purpose |
|---|---|
| `make agent-check` | Report branch, spec and next step as JSON without changing files |
| `make fmt-check` | Verify Go formatting without rewriting files |
| `make vet` | Go static analysis |
| `make test` | Go unit/integration tests that need no external service |
| `make test-race` | Race detector for concurrent/streaming/Agent work |
| `make eval` | Run the versioned deterministic Assistant baseline/candidate quality and safety gate |
| `make web-test` | Frontend Vitest behavior tests |
| `make web-build` | TypeScript and Vite production build |
| `make architecture` | Clean Architecture import boundary check |
| `make spec-drift BASE_REF=origin/master` | Check the full change against a matching approved spec |
| `make graphiti-static` | Compile and unit-test the Graphiti 1.0 FastAPI sidecar (`deploy/graphiti/`) |
| `make postgres-static` | Run static/unit tests across all PostgreSQL repository and migration packages |
| `make verify` | Normal local Go/frontend/architecture/Graphiti gate |
| `make pr-check BASE_REF=origin/master` | Reproduce the GitHub Actions check job |
| `make ci BASE_REF=origin/master` | Extended local suite including race tests, eval and production web build |
| `make docker-build` | Deployment image build when deployment files change |
| `make integration-live` | Fail-fast PostgreSQL, Redis and RocketMQ integration gate after provisioning the real local stack |

Use an exact package/test first during development:

```bash
go test ./internal/assistant/... -run '^TestName$' -count=1
```

## PR and release checks

Install Go from go.mod, Node 22, ripgrep and the locked web dependencies
(`npm --prefix frontend/xiaolanhe-web ci`). Fetch master and ensure Git has
the merge base. Run `make pr-check BASE_REF=origin/master` on your branch.
It runs formatting, vet, hooks, architecture, spec drift, workflow tests,
Graphiti sidecar static tests, Go tests and Vitest.
Run `make workflow-test` for offline workflow regression cases. These also run
in pr-check. The [Format 2 checks](../reference/spec-quality.md) validate
recorded evidence and versions. Review approval remains a human decision.

The [ECS workflow](../../.github/workflows/deploy-ecs.yml) compares PRs to
the base SHA, pushes to the previous master SHA and manual runs to HEAD^.
Only successful master push or manual master runs publish and deploy.
PR jobs never use deployment credentials. Branch protection is separate.

For opt-in middleware tests, follow the [local setup](../../README.md),
configure the test endpoints required by the Makefile (`XLH_POSTGRES_TEST_DSN`,
`XLH_TEST_REDIS_URL`, `XLH_TEST_ROCKETMQ_*`), then run `make integration-live`.

## Change-To-Check Matrix

| Change | Minimum evidence |
|---|---|
| Docs only | `git diff --check`, relevant link/manual review |
| Go behavior | exact test, affected package, `make verify` |
| Agent/stream/concurrency | deterministic loop tests, cancellation, `make test-race` |
| HTTP/SSE contract | presenter/handler tests and wire-level case |
| PostgreSQL/schema | migration on clean DB, compatibility/constraint cases |
| Provider adapter | local stub success/error/timeout/malformed cases |
| Graphiti sidecar | `make graphiti-static`, `go test -v ./deploy` |
| Frontend | affected test when present and `make web-build` |
| Docker/deploy | `make docker-build`, health and rollback plan |
| Real model/search | ROLLOUT smoke only; record cost-bearing credentials/environment |

## Agent Verification

Unit and pre-merge tests must use deterministic fake model events and fake
tools. Cover tool selection, observation, refined queries, stop conditions,
partial failure, all failure, timeout and cancellation.

Real-model output is nondeterministic and cannot replace unit tests. Record
route accuracy, tool calls, citation validity, latency, token usage and stop
reason during rollout smoke.

## Result Classification

| Outcome | Classification |
|---|---|
| Named tests executed and passed | PASS |
| Assertion/panic after execution | CODE/TEST FAILURE |
| No matching tests or only compilation | UNVERIFIED |
| Missing database/provider/credential | ENVIRONMENT BLOCKED |
| User explicitly skips a relevant check | SKIPPED WITH RISK |

Exit code zero without an executed test is not a test pass. Record exact
commands, executed tests, elapsed time when relevant and the first stable
failure.

## External Services

Do not use production data or paid providers for routine unit tests. Before a
shared-environment write, paid model smoke, deployment or destructive migration,
show the target, payload/action, expected side effect and rollback, then obtain
human approval.

## Handoff Evidence

Report separately:

- local unit/static result
- GitHub Actions result
- integration/interface result
- rollout/real-provider result
- skipped or blocked checks and residual risk
