GO_COVERAGE_MIN ?= 90
GOLANGCI_LINT_VERSION ?= v2.15.0
DEADCODE_VERSION ?= v0.54.0
SHELLCHECK_VERSION ?= v0.12.0
ACTIONLINT_VERSION ?= v1.7.12

GO_VERSION := $(shell awk '$$1 == "go" {print $$2}' api/go.mod)
GOLANGCI_LINT_DIR := $(CURDIR)/api/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)-go$(GO_VERSION)
GOLANGCI_LINT := $(GOLANGCI_LINT_DIR)/golangci-lint
DEADCODE_DIR := $(CURDIR)/api/bin/deadcode-$(DEADCODE_VERSION)-go$(GO_VERSION)
DEADCODE := $(DEADCODE_DIR)/deadcode
SHELLCHECK_DIR := $(CURDIR)/api/bin/shellcheck-$(SHELLCHECK_VERSION)
SHELLCHECK := $(SHELLCHECK_DIR)/shellcheck
SHELLCHECK_PLATFORM := $(shell uname -s | tr A-Z a-z).$(shell uname -m | sed s/arm64/aarch64/)
SHELLCHECK_SHA256_linux.x86_64 := 11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e
SHELLCHECK_SHA256_linux.aarch64 := 67c620344c90f87fe229844d537bc45499c9e6bb93efeb136d0ccf05b6f51aed
SHELLCHECK_SHA256_darwin.x86_64 := 5d7d970bb3b1f4bbc085bb832931732628969873df9e13678cd0204ab540fc65
SHELLCHECK_SHA256_darwin.aarch64 := c014f7e5f766d68c9ce6f2cd322f8c2b7e531dc7ad7f008b30ec76b6d606a307
SHELLCHECK_SHA256 ?= $(SHELLCHECK_SHA256_$(SHELLCHECK_PLATFORM))
ACTIONLINT_DIR := $(CURDIR)/api/bin/actionlint-$(ACTIONLINT_VERSION)-go$(GO_VERSION)
ACTIONLINT := $(ACTIONLINT_DIR)/actionlint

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

$(DEADCODE):
	GOBIN=$(DEADCODE_DIR) GOTOOLCHAIN=go$(GO_VERSION) go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)

.PHONY: lint-api
lint-api: $(GOLANGCI_LINT) $(DEADCODE) ## go vet + golangci-lint + deadcode (the CI versions, built on first use)
	cd api && go vet ./... && $(GOLANGCI_LINT) config verify && $(GOLANGCI_LINT) run --allow-parallel-runners
	cd api && dead="$$($(DEADCODE) -test -tags=integration ./...)" && if [ -n "$$dead" ]; then echo "$$dead"; exit 1; fi

.PHONY: lint-web
lint-web: ## eslint, prettier check, typecheck
	cd web && pnpm lint && pnpm format:check && pnpm typecheck

.PHONY: lint-comments
lint-comments: ## Fail on any comment outside the allowed directives
	node --test .github/scripts/check-comments.test.mjs
	node .github/scripts/check-comments.mjs

$(SHELLCHECK):
	@if [ -z "$(SHELLCHECK_SHA256)" ]; then echo "No pinned shellcheck $(SHELLCHECK_VERSION) checksum for $(SHELLCHECK_PLATFORM)."; exit 1; fi
	mkdir -p $(SHELLCHECK_DIR)
	tmp="$$(mktemp -d $(SHELLCHECK_DIR).XXXXXX)" && trap 'rm -rf "$$tmp"' EXIT && \
	curl -fsSL -o "$$tmp/shellcheck.tar.gz" https://github.com/koalaman/shellcheck/releases/download/$(SHELLCHECK_VERSION)/shellcheck-$(SHELLCHECK_VERSION).$(SHELLCHECK_PLATFORM).tar.gz && \
	actual="$$(shasum -a 256 "$$tmp/shellcheck.tar.gz" | cut -d ' ' -f 1)" && \
	if [ "$$actual" != "$(SHELLCHECK_SHA256)" ]; then echo "shellcheck $(SHELLCHECK_VERSION) $(SHELLCHECK_PLATFORM) checksum mismatch: expected $(SHELLCHECK_SHA256), got $$actual."; exit 1; fi && \
	tar -xzf "$$tmp/shellcheck.tar.gz" --strip-components 1 -C "$$tmp" shellcheck-$(SHELLCHECK_VERSION)/shellcheck && \
	mv "$$tmp/shellcheck" $(SHELLCHECK)

$(ACTIONLINT):
	GOBIN=$(ACTIONLINT_DIR) GOTOOLCHAIN=go$(GO_VERSION) go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

.PHONY: lint-scripts
lint-scripts: $(SHELLCHECK) $(ACTIONLINT) ## shellcheck the shell scripts, actionlint the workflows (pinned, fetched on first use)
	$(SHELLCHECK) --exclude=SC1090 .github/scripts/*.sh .githooks/* .claude/hooks/*.sh $$(grep -lE '^#!.*\b(ba)?sh\b' .claude/skills/*/scripts/*)
	$(ACTIONLINT) -shellcheck=$(SHELLCHECK)

.PHONY: check-pr-body
check-pr-body: ## Check a pull request body against the template: BODY=<file>, or this branch's pull request
	@if [ -n "$(BODY)" ]; then node .github/scripts/check-pr-body.mjs "$(BODY)"; else gh pr view --json body --jq .body | node .github/scripts/check-pr-body.mjs; fi

.PHONY: lint
lint:openapi-lint lint-migrations lint-api lint-web lint-comments lint-scripts ## Run every linter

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

.PHONY: smoke
smoke: install ## Boot the seeded stack on random ports (needs Docker) and check the public pages render the seed
	.github/scripts/smoke.sh

.PHONY: prepush
prepush: install lint test generate-check build ## Run before every push: install, every linter, unit tests, codegen drift, build (no Docker)

.PHONY: ci
ci: install lint test generate-check build ## Everything CI runs, on its own Postgres and object store so checkouts can run it at once
	$(if $(findstring n,$(firstword -$(MAKEFLAGS))),,+).github/scripts/with-test-services.sh $(MAKE_COMMAND) coverage
