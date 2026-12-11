GO_COVERAGE_MIN ?= 90
GOLANGCI_LINT_VERSION ?= v2.15.0

GO_VERSION := $(shell awk '$$1 == "go" {print $$2}' api/go.mod)
GOLANGCI_LINT_DIR := $(CURDIR)/api/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)-go$(GO_VERSION)
GOLANGCI_LINT := $(GOLANGCI_LINT_DIR)/golangci-lint

POSTGRES_PORT ?= 5432
OBJECTSTORE_PORT ?= 9090
export POSTGRES_PORT OBJECTSTORE_PORT

DATABASE_URL ?= postgres://civic:civic@localhost:$(POSTGRES_PORT)/civic?sslmode=disable
export DATABASE_URL

STORAGE_ENDPOINT ?= http://localhost:$(OBJECTSTORE_PORT)
STORAGE_BUCKET ?= civic-audio
STORAGE_ACCESS_KEY_ID ?= civic
STORAGE_SECRET_ACCESS_KEY ?= civic-secret
STORAGE_PATH_STYLE ?= true
export STORAGE_ENDPOINT STORAGE_BUCKET STORAGE_ACCESS_KEY_ID STORAGE_SECRET_ACCESS_KEY STORAGE_PATH_STYLE

.DEFAULT_GOAL := help

define fail-if-changed
	@if [ -n "$$(git status --porcelain -- $(1))" ]; then \
		git status --short -- $(1); \
		git diff -- $(1); \
		echo "Generated code in $(1)/ is out of date (or $(1)/ has uncommitted changes). Run 'make generate' and commit the result."; \
		exit 1; \
	fi
endef

.PHONY: help
help: ## List targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

print-%:
	@echo $($*)

.PHONY: install
install: install-tools install-web ## Install root and web dependencies and the git hooks in .githooks
	git config core.hooksPath .githooks

.PHONY: install-tools
install-tools: ## Install the root lint tools (Redocly CLI, Squawk)
	pnpm install --frozen-lockfile

.PHONY: install-web
install-web: ## Install web dependencies
	cd web && pnpm install --frozen-lockfile

.PHONY: dev-db
dev-db: ## Start local Postgres and S3-compatible object store (docker compose) and wait until healthy
	docker compose up -d --wait postgres objectstore

.PHONY: dev-db-down
dev-db-down: ## Stop local Postgres and object store (the Postgres data volume is kept)
	docker compose down

.PHONY: migrate
migrate: ## Apply goose + River migrations to DATABASE_URL
	cd api && go run ./cmd/migrate up

.PHONY: generate
generate: ## Regenerate Go and TypeScript code from openapi/
	cd api && go generate ./...
	cd web && pnpm generate

.PHONY: generate-check
generate-check: generate-check-api generate-check-web ## Fail if generated code differs from what is committed

.PHONY: generate-check-api
generate-check-api: ## Fail if generated Go code differs from what is committed
	cd api && go generate ./...
	$(call fail-if-changed,api)

.PHONY: generate-check-web
generate-check-web: ## Fail if generated TypeScript types differ from what is committed
	cd web && pnpm generate
	$(call fail-if-changed,web)

.PHONY: openapi-lint
openapi-lint: ## Lint the OpenAPI specs with Redocly
	REDOCLY_TELEMETRY=off pnpm exec redocly lint openapi/*.yaml $(if $(GITHUB_ACTIONS),--format=github-actions)

.PHONY: lint-migrations
lint-migrations: ## Lint SQL migrations with Squawk (all, or the files in MIGRATIONS)
	.github/scripts/lint-migrations.sh $(MIGRATIONS)

$(GOLANGCI_LINT):
	GOBIN=$(GOLANGCI_LINT_DIR) GOTOOLCHAIN=go$(GO_VERSION) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: lint-api
lint-api: $(GOLANGCI_LINT) ## go vet + golangci-lint (the CI version, built on first use)
	cd api && go vet ./... && $(GOLANGCI_LINT) run --allow-parallel-runners

.PHONY: lint-web
lint-web: ## eslint, prettier check, typecheck
	cd web && pnpm lint && pnpm format:check && pnpm typecheck

.PHONY: lint
lint: openapi-lint lint-migrations lint-api lint-web ## Run every linter

.PHONY: build
build: build-api build-web ## Build api and web

.PHONY: build-api
build-api: ## Build api
	cd api && go build ./...

.PHONY: build-web
build-web: ## Build web
	cd web && pnpm build

.PHONY: run-worker
run-worker: ## Build the api binaries into api/bin and run the worker, with the PDF extractor next to it
	cd api && go build -o bin/ ./cmd/... && bin/worker

.PHONY: test
test: test-api test-web test-pr-body ## Unit tests (api with -race, web, the pull request body check)

.PHONY: test-api
test-api: ## api unit tests with -race
	cd api && go test -race ./...

.PHONY: test-web
test-web: ## web unit tests
	cd web && pnpm test

.PHONY: test-pr-body
test-pr-body: ## Test the pull request body check in .github/scripts/check-pr-body.mjs
	node --test .github/scripts/check-pr-body.test.mjs

.PHONY: test-integration
test-integration: migrate ## Migrate, then run api integration tests (needs Postgres and the object store: make dev-db)
	cd api && go test -tags=integration ./...

.PHONY: coverage
coverage: coverage-api coverage-web ## Unit + integration coverage for api (needs make dev-db) and web; fails below the minimums

.PHONY: coverage-api
coverage-api: ## api unit + integration coverage (needs make dev-db); fails below GO_COVERAGE_MIN
	GO_COVERAGE_MIN=$(GO_COVERAGE_MIN) .github/scripts/go-coverage.sh "Go unit + integration" coverage.out integration

.PHONY: coverage-api-unit
coverage-api-unit: ## api unit coverage, reported only
	GO_COVERAGE_MIN=0 .github/scripts/go-coverage.sh "Go unit" coverage.unit.out

.PHONY: coverage-web
coverage-web: ## web unit coverage; fails below the thresholds in web/
	cd web && pnpm test:coverage

.PHONY: prepush
prepush: install lint test generate-check build ## Run before every push: install, every linter, unit tests, codegen drift, build (no Docker)

.PHONY: ci
ci: install lint test generate-check build ## Everything CI runs, on its own Postgres and object store so checkouts can run it at once
	$(if $(findstring n,$(firstword -$(MAKEFLAGS))),,+).github/scripts/with-test-services.sh $(MAKE_COMMAND) coverage
