REDOCLY_CLI_VERSION ?= 2.78.0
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

DATABASE_URL ?= postgres://civic:civic@localhost:5432/civic?sslmode=disable
export DATABASE_URL

STORAGE_ENDPOINT ?= http://localhost:9090
STORAGE_BUCKET ?= civic-audio
STORAGE_ACCESS_KEY_ID ?= civic
STORAGE_SECRET_ACCESS_KEY ?= civic-secret
STORAGE_PATH_STYLE ?= true
export STORAGE_ENDPOINT STORAGE_BUCKET STORAGE_ACCESS_KEY_ID STORAGE_SECRET_ACCESS_KEY STORAGE_PATH_STYLE

.DEFAULT_GOAL := help

.PHONY: help
help: ## List targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: install
install: ## Install web dependencies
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
generate-check: generate ## Fail if generated code differs from what is committed
	@if [ -n "$$(git status --porcelain -- api web)" ]; then \
		git status --short -- api web; \
		echo "Generated code is out of date (or api/ and web/ have uncommitted changes)."; \
		exit 1; \
	fi

.PHONY: openapi-lint
openapi-lint: ## Lint the OpenAPI specs with Redocly
	REDOCLY_TELEMETRY=off npx --yes @redocly/cli@$(REDOCLY_CLI_VERSION) lint openapi/*.yaml

.PHONY: lint-migrations
lint-migrations: ## Lint SQL migrations with Squawk
	.github/scripts/lint-migrations.sh

$(GOLANGCI_LINT):
	GOBIN=$(GOLANGCI_LINT_DIR) GOTOOLCHAIN=go$(GO_VERSION) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(DEADCODE):
	GOBIN=$(DEADCODE_DIR) GOTOOLCHAIN=go$(GO_VERSION) go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)

.PHONY: lint-api
lint-api: $(GOLANGCI_LINT) $(DEADCODE) ## go vet + golangci-lint + deadcode (the CI versions, built on first use)
	cd api && go vet ./... && $(GOLANGCI_LINT) config verify && $(GOLANGCI_LINT) run
	cd api && dead="$$($(DEADCODE) -test -tags=integration ./...)" && if [ -n "$$dead" ]; then echo "$$dead"; exit 1; fi

.PHONY: lint-web
lint-web: ## eslint, prettier check, typecheck
	cd web && pnpm lint && pnpm format:check && pnpm typecheck

.PHONY: lint-comments
lint-comments: ## Fail on any comment CLAUDE.md does not allow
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
	$(SHELLCHECK) --exclude=SC1090 .github/scripts/*.sh $$(grep -lE '^#!.*\b(ba)?sh\b' .claude/skills/*/scripts/*)
	$(ACTIONLINT) -shellcheck=$(SHELLCHECK)

.PHONY: lint
lint: openapi-lint lint-migrations lint-api lint-web lint-comments lint-scripts ## Run every linter

.PHONY: build
build: ## Build api and web
	cd api && go build ./...
	cd web && pnpm build

.PHONY: run-worker
run-worker: ## Build the api binaries into api/bin and run the worker, with the PDF extractor next to it
	cd api && go build -o bin/ ./cmd/... && bin/worker

.PHONY: test
test: ## Unit tests (api with -race, web)
	cd api && go test -race ./...
	cd web && pnpm test

.PHONY: test-integration
test-integration: migrate ## Migrate, then run api integration tests (needs Postgres and the object store: make dev-db)
	cd api && go test -tags=integration ./...

.PHONY: coverage
coverage: ## Unit + integration coverage for api (needs make dev-db) and web; fails below the minimums
	GO_COVERAGE_MIN=$(GO_COVERAGE_MIN) .github/scripts/go-coverage.sh "Go unit + integration" coverage.out integration
	cd web && pnpm test:coverage

.PHONY: prepush
prepush: install lint test generate-check build ## Run before every push: install, every linter, unit tests, codegen drift, build (no Docker)

.PHONY: ci
ci: install lint test generate-check build dev-db coverage ## Everything CI runs
