GO_PACKAGES ?= ./...
WEB_DIR := frontend/xiaolanhe-web
BASE_REF ?= origin/master
LIGHTRAG_COMPOSE_FILE ?= deploy/docker-compose.lightrag.yml

.PHONY: fmt-check vet test test-race eval web-test web-build hooks architecture spec-drift verify ci integration-live docker-build middleware-config middleware-up middleware-down postgres-static postgres-live redis-live rocketmq-live milvus-static milvus-live fence-static fence-live lightrag-static lightrag-config lightrag-bootstrap-empty lightrag-up lightrag-down lightrag-live lightrag-lifecycle graphiti-static

fmt-check:
	@files="$$(gofmt -l $$(find cmd internal -type f -name '*.go'))"; \
	if [ -n "$$files" ]; then echo "Go files need formatting:"; echo "$$files"; exit 1; fi

vet:
	go vet $(GO_PACKAGES)

test:
	go test -count=1 $(GO_PACKAGES)

test-race:
	go test -race -count=1 $(GO_PACKAGES)

eval:
	go run ./cmd/eval-assistant

web-test:
	npm --prefix $(WEB_DIR) test

web-build:
	npm --prefix $(WEB_DIR) run build

hooks:
	@bash -n .hooks/*.sh
	@.hooks/check-text-basics.sh $$({ git diff --name-only $(BASE_REF)...HEAD 2>/dev/null; git diff --name-only; git ls-files --others --exclude-standard; } | sort -u)
	@.hooks/check-doc-links.sh $$(find . -name '*.md' -not -path './.git/*' -not -path './frontend/xiaolanhe-web/node_modules/*')
	@.hooks/check-no-placeholders.sh $$(find cmd internal frontend/xiaolanhe-web/src .github -type f \( -name '*.go' -o -name '*.ts' -o -name '*.tsx' -o -name '*.yml' -o -name '*.yaml' \))

architecture:
	.hooks/check-architecture.sh

spec-drift:
	python3 -IB .agents/scripts/spec_quality.py drift

.PHONY: pr-check
pr-check:
	@command -v rg >/dev/null || { echo "ripgrep is required" >&2; exit 1; }
	@git merge-base HEAD "$(BASE_REF)" >/dev/null || { echo "Missing or unrelated BASE_REF" >&2; exit 1; }
	@bash -n deploy/check-lightrag-local.sh
	$(MAKE) fmt-check vet hooks architecture spec-drift workflow-test graphiti-static test web-test

verify: fmt-check vet test eval web-test hooks architecture postgres-static lightrag-static graphiti-static web-build

ci: fmt-check vet test test-race eval web-test hooks architecture postgres-static lightrag-static graphiti-static spec-drift web-build

graphiti-static:
	@python3 -m py_compile deploy/graphiti/*.py deploy/graphiti/tests/*.py
	@python3 -m unittest discover -v -s deploy/graphiti/tests

# Provision real services locally before running this opt-in target. Every target
# below requires its connection variables and fails instead of silently skipping.
integration-live: postgres-live redis-live rocketmq-live lightrag-live

docker-build:
	docker build -t xiaolanhe:local .

middleware-config:
	docker compose -f deploy/docker-compose.middleware.yml config --quiet

middleware-up:
	docker compose -f deploy/docker-compose.middleware.yml up --detach --wait

middleware-down:
	docker compose -f deploy/docker-compose.middleware.yml down

observability-up:
	docker compose -f deploy/docker-compose.observability.yml up --detach

observability-down:
	docker compose -f deploy/docker-compose.observability.yml down

postgres-static:
	@go test -count=1 ./internal/storage ./internal/adapter/postgres ./internal/account/repository/postgres ./internal/assistant/repository/postgres ./internal/catalog/repository/postgres ./internal/community/repository/postgres ./internal/flashsale/repository/postgres ./internal/order/repository/postgres ./internal/promotion/repository/postgres ./migrations/postgres

postgres-live:
	@test -n "$$XLH_POSTGRES_TEST_DSN" || { echo "XLH_POSTGRES_TEST_DSN is required" >&2; exit 2; }
	@go test -count=1 -v ./internal/adapter/postgres -run '^TestPostgresMigrationIntegration$$'

redis-live:
	@test -n "$$XLH_TEST_REDIS_URL" || { echo "XLH_TEST_REDIS_URL is required" >&2; exit 2; }
	@go test -count=1 -v ./internal/flashsale/repository/redis -run 'Integration$$'

rocketmq-live:
	@test -n "$$XLH_TEST_ROCKETMQ_NAMESERVERS" || { echo "XLH_TEST_ROCKETMQ_NAMESERVERS is required" >&2; exit 2; }
	@test -n "$$XLH_TEST_ROCKETMQ_BROKER_ADDR" || { echo "XLH_TEST_ROCKETMQ_BROKER_ADDR is required" >&2; exit 2; }
	@go test -count=1 -v ./internal/flashsale/repository/rocketmq -run '^TestRocketMQTransactionCommitAndRollbackIntegration$$'

milvus-static:
	@bash deploy/check-lightrag-compose.sh
	@bash -n deploy/check-lightrag-milvus.sh
	@go test -count=1 ./deploy
	@python3 -m unittest deploy/lightrag/test_init_milvus.py

milvus-live:
	@bash deploy/check-lightrag-milvus.sh "$(LIGHTRAG_COMPOSE_FILE)" "$${COMPOSE_PROJECT_NAME:-}"

fence-static:
	@bash -n deploy/check-lightrag-fence.sh deploy/lightrag-bootstrap-empty.sh deploy/lightrag-up.sh deploy/lightrag-contract-hash.sh
	@python3 -m unittest deploy/lightrag/test_prepare_shared_fence.py deploy/lightrag/test_validate_shared_fence_host.py deploy/lightrag/test_rebuild_fence.py deploy/lightrag/test_guarded_start.py

fence-live:
	@test -n "$$XLH_LIGHTRAG_REBUILD_FENCE_DIR" || { echo "XLH_LIGHTRAG_REBUILD_FENCE_DIR is required" >&2; exit 2; }
	@test -n "$$XLH_LIGHTRAG_DEPLOYMENT_GENERATION" || { echo "XLH_LIGHTRAG_DEPLOYMENT_GENERATION is required" >&2; exit 2; }
	@test -n "$$XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256" || { echo "XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256 is required" >&2; exit 2; }
	@test -n "$$XLH_LIGHTRAG_SHARED_GID" || { echo "XLH_LIGHTRAG_SHARED_GID is required" >&2; exit 2; }
	@bash deploy/check-lightrag-fence.sh "$$XLH_LIGHTRAG_REBUILD_FENCE_DIR" "$$XLH_LIGHTRAG_DEPLOYMENT_GENERATION" "$$XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256" "$$XLH_LIGHTRAG_SHARED_GID"

lightrag-static: milvus-static fence-static
	@bash -n deploy/check-lightrag-live.sh deploy/check-lightrag-lifecycle.sh

lightrag-config: lightrag-static
	@test -n "$$XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR" && test "$${XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR#/}" != "$$XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR" || { echo "XLH_LIGHTRAG_REBUILD_FENCE_HOST_DIR must be absolute" >&2; exit 2; }
	@test -n "$$XLH_LIGHTRAG_WRITER_EVIDENCE_HOST_DIR" && test "$${XLH_LIGHTRAG_WRITER_EVIDENCE_HOST_DIR#/}" != "$$XLH_LIGHTRAG_WRITER_EVIDENCE_HOST_DIR" || { echo "XLH_LIGHTRAG_WRITER_EVIDENCE_HOST_DIR must be absolute" >&2; exit 2; }
	docker compose --profile bootstrap -f $(LIGHTRAG_COMPOSE_FILE) config --quiet

lightrag-bootstrap-empty: lightrag-static
	@bash deploy/lightrag-bootstrap-empty.sh "$(LIGHTRAG_COMPOSE_FILE)"

lightrag-up: lightrag-static
	@bash deploy/lightrag-up.sh "$(LIGHTRAG_COMPOSE_FILE)" "$${COMPOSE_PROJECT_NAME:-}"

lightrag-down:
	docker compose -f $(LIGHTRAG_COMPOSE_FILE) down

lightrag-live: milvus-live fence-live
	@bash deploy/check-lightrag-live.sh http://127.0.0.1:9621 "$$XLH_LIGHTRAG_API_KEY" "$$XLH_LIGHTRAG_REBUILD_FENCE_DIR" "$$XLH_LIGHTRAG_DEPLOYMENT_GENERATION" "$$XLH_LIGHTRAG_REBUILD_CONTRACT_SHA256" "$$XLH_LIGHTRAG_SHARED_GID"

lightrag-lifecycle:
	@bash deploy/check-lightrag-lifecycle.sh

# Advisory only. Keep the default target and existing CI gates unchanged.
.PHONY: agent-check
agent-check:
	@python3 -I .agents/scripts/spec_reminder.py check

export BASE_REF
.PHONY: spec-scope-check research-check spec-check spec-diff spec-review-check spec-archive workflow-test
spec-scope-check:
	@python3 -IB .agents/scripts/spec_quality.py scope
research-check:
	@python3 -IB .agents/scripts/spec_quality.py research
spec-check:
	@python3 -IB .agents/scripts/spec_quality.py check
spec-diff:
	@python3 -IB .agents/scripts/spec_quality.py diff
spec-review-check:
	@python3 -IB .agents/scripts/spec_quality.py review
spec-archive:
	@python3 -IB .agents/scripts/spec_quality.py archive
workflow-test:
	python3 -B -m unittest discover -s .agents/tests

.PHONY: task-start branch-check branch-clean
task-start:
	@python3 -IB .agents/scripts/branches.py start
branch-check:
	@python3 -IB .agents/scripts/branches.py
branch-clean:
	@python3 -IB .agents/scripts/branches.py $(if $(filter 1,$(APPLY)),--apply) $(if $(filter 1,$(WORKTREE)),--worktree)
