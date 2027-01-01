.DEFAULT_GOAL := all

.PHONY: all help generate build web test benchmark coverage format check lint lint-css lint-ci check-naming check-secrets clean watch docker \
	dev dev-backend dev-frontend dev-up dev-down dev-logs dev-shell dev-clean test-deployment check-catalogs check-queries \
	check-config-docs check-test-sleeps check-link-buttons check-button-colors check-row-symbols check-row-taps check-presentations check-title-menus

GO ?= go
NPM ?= npm
WEB_DIR ?= web
BUILD_DIR ?= build
BINARY ?= $(BUILD_DIR)/teanode
SERVER_BINARY ?= $(BUILD_DIR)/teanode-server
DOCKER_TAG ?= teanode:latest
DEV_COMPOSE ?= docker compose -f deploy/docker-compose.dev.yml

# The image the test database runs. The pgvector image is the stock one
# with the extension added; set TEST_POSTGRES_IMAGE=postgres:17 to prove the
# server still works where the extension is missing.
TEST_POSTGRES_IMAGE ?= pgvector/pgvector:pg17
DEV_ENVIRONMENT ?= dev/.env
GOLANGCI_LINT ?= golangci-lint

# Pinned rather than @latest. A new linter release adds checks, and with
# @latest that turns a green build red with nobody having changed any code —
# which is how five findings appeared here between one commit and the next.
# Raise it deliberately, and fix what the new version finds in that commit.
GOLANGCI_LINT_VERSION ?= v2.13.1

# Explicit package list: ./... would also pick up stray Go files vendored
# inside web/node_modules by npm packages.
GOPACKAGES ?= ./cmd/... ./internal/...

VERSION ?= $(shell git describe --tags 2>/dev/null || echo 0.1.0)
COMMIT ?= $(shell git describe --match=NeVeRmAtCh --always --abbrev=40 --dirty)
LDFLAGS := -s -w -extldflags "-static" \
	-X github.com/ziyan/teanode/internal/util/buildinfo.version=$(VERSION) \
	-X github.com/ziyan/teanode/internal/util/buildinfo.commit=$(COMMIT)

# Hidden directories are excluded wholesale rather than one at a time: .git
# was already, and a git worktree left under .claude has its own vendor
# directory, which made the format check fail on somebody else's upstream code.
GOFMTARGS := $(shell find . -mindepth 1 -maxdepth 1 -type d -not -path ./vendor -not -path ./web -not -name '.*') \
	$(shell find . -mindepth 1 -maxdepth 1 -type f -iname '*.go')

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "; print "Targets:"} /^[a-zA-Z0-9_.-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

all: format build test ## Format, build and test

generate: ## Run code generators
	@CGO_ENABLED=0 $(GO) generate -mod=vendor $(GOPACKAGES)

web: $(WEB_DIR)/node_modules ## Build the dashboard into internal/frontend/static
	cd $(WEB_DIR) && $(NPM) run build

$(WEB_DIR)/node_modules: $(WEB_DIR)/package.json $(WEB_DIR)/package-lock.json
	cd $(WEB_DIR) && $(NPM) ci
	@touch $@

build: generate ## Build teanode (the client) and teanode-server
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -mod=vendor -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/teanode
	CGO_ENABLED=0 $(GO) build -mod=vendor -ldflags '$(LDFLAGS)' -o $(SERVER_BINARY) ./cmd/teanode-server

format: ## Format Go code
	@gofmt -l -w $(GOFMTARGS)

check: ## Fail if code is not formatted
	@if [ -n "$$(gofmt -l -e $(GOFMTARGS))" ]; then \
		gofmt -l -e -d $(GOFMTARGS); \
		echo "ERROR: run 'make format' before committing" >&2; \
		exit 1; \
	fi

lint: lint-ci check-naming lint-css ## Run every linter (what to run before committing)

lint-css: $(WEB_DIR)/node_modules ## Check dashboard CSS
	cd $(WEB_DIR) && npm run lint:css

check-secrets: ## Fail if a secret or private reference is in a tracked file
	@scripts/check-secrets.bash

check-config-docs: ## Fail if a configuration field is not documented
	@scripts/check-config-docs.bash

check-test-sleeps: ## Keep test sleep counts from growing
	@python3 scripts/check-test-sleeps.py

lint-ci: check check-secrets check-catalogs check-config-docs check-test-sleeps check-link-buttons check-button-colors check-row-symbols check-row-taps check-presentations check-tab-bars check-title-menus ## Run the linters CI runs
	@set -e; \
	if ! $(GOLANGCI_LINT) --version 2>/dev/null | grep -qF "$(GOLANGCI_LINT_VERSION:v%=%)"; then \
		$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	fi; \
	$(GOLANGCI_LINT) run $(GOPACKAGES)

# On lines of its own, so that two branches adding a check do not conflict.
.PHONY: check-errorprefix-marked
lint-ci: check-errorprefix-marked
check-errorprefix-marked: ## Keep package prefixes on marked errors
	@output="$$( $(GO) run scripts/check-errorprefix-marked.go scripts/testdata/errorprefix 2>&1 || true )"; \
		echo "$$output" | grep -q 'errorprefix.New needs literal package prefix' && \
		echo "$$output" | grep -q 'errorprefix.Errorf needs literal package prefix' && \
		echo "$$output" | grep -q 'wrong_package_test.go:.*needs literal package prefix "finance_test: "'
	@$(GO) test -count=1 scripts/check-errorprefix-marked.go scripts/check-errorprefix-marked_test.go
	@$(GO) run scripts/check-errorprefix-marked.go

.PHONY: check-error-text-clean
lint-ci: check-error-text-clean
check-error-text-clean: ## Keep error text clean at package output boundaries
	@output="$$( $(GO) run scripts/audit-error-text.go -check-clean ./scripts/testdata/error-text 2>&1 || true )"; \
		echo "$$output" | grep -q 'error becomes text without errorprefix.ForPerson'
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/api/v1api/apigraph/... ./internal/api/v1api/graphaccess ./internal/finance ./internal/agent/tools/finance ./internal/photo
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/client ./internal/dav ./internal/dns ./internal/models ./internal/mx
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/avatar ./internal/bimi ./internal/decide ./internal/faces ./internal/imap ./internal/mailbox ./internal/mailer ./internal/mcp ./internal/passwords ./internal/push ./internal/skills
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/cmd/...
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/agent/tools/...
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/agent ./internal/financejobs ./internal/ingest
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/db
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/llm
	@$(GO) run scripts/audit-error-text.go -check-clean ./internal/sources

# The naming, receiver and error-prefix conventions this project writes down,
# checked mechanically. Configured by .gogolint.yaml.
#
# A local-only check: CI does not run it, so a contributor who does not have
# the checker installed is never blocked by it, and this target says so and
# carries on rather than failing.
#
# A checker built with an older Go than go.mod names reports nothing and
# succeeds, so it first has to find one mistake of each rule.
NAMING_RULES := naming abbreviation singleletter receiver errorprefix deferunlock recover structtag
check-naming: ## Run the local naming and error-prefix checks
	@if ! hash gogolint >/dev/null 2>&1; then \
		echo "the naming checker is not installed; skipping the naming and error-prefix checks."; \
		exit 0; \
	fi; \
	found="$$(gogolint -quiet ./scripts/testdata/naming 2>&1 || true)"; \
	for rule in $(NAMING_RULES); do \
		case "$${found}" in \
		*"[$${rule}]"*) ;; \
		*) \
			echo "gogolint does not report the $${rule} mistake in scripts/testdata/naming; build it with the Go version of go.mod:" >&2; \
			echo "$${found}" >&2; \
			exit 1 ;; \
		esac; \
	done; \
	gogolint $(GOPACKAGES)

# -race, because CI runs -race and a test suite that passes here and fails
# there is a test suite nobody trusts. It found a race in a test that mutated
# a package variable in parallel, which this target had reported as passing.
test: generate ## Run tests under the race detector (starts a PostgreSQL container when docker is available)
	@set -e; \
	mkdir -p $(BUILD_DIR); \
	if ! hash gotestsum >/dev/null 2>&1; then \
		$(GO) install gotest.tools/gotestsum@latest; \
	fi; \
	if hash docker >/dev/null 2>&1; then \
		POSTGRES_CONTAINER="$$(docker run -d --rm \
			-e POSTGRES_DB=teanode \
			-e POSTGRES_USER=teanode \
			-e POSTGRES_PASSWORD=teanode \
			-e POSTGRES_HOST_AUTH_METHOD=trust \
			$(TEST_POSTGRES_IMAGE) -c fsync=off -c synchronous_commit=off -c full_page_writes=off)"; \
		trap "docker kill $${POSTGRES_CONTAINER} >/dev/null 2>&1" EXIT; \
		until docker exec $${POSTGRES_CONTAINER} pg_isready >/dev/null 2>&1; do sleep 1; done; \
		export TEANODE_TEST_DATABASE_HOST="$$(docker inspect --format '{{ range .NetworkSettings.Networks }}{{ .IPAddress }}{{ end }}' $${POSTGRES_CONTAINER})"; \
	fi; \
	gotestsum --format testname -- -mod=vendor -race -timeout 45m -cover -coverprofile=$(BUILD_DIR)/coverage.out $(GOPACKAGES); \
	$(GO) tool cover -func=$(BUILD_DIR)/coverage.out | tail -1

# --- development ------------------------------------------------------------

dev: dev-up dev-backend ## Start the dev services and run the server

dev-up: ## Start PostgreSQL and MinIO for development (PROFILE=full also starts ClamAV and SpamAssassin)
	@$(DEV_COMPOSE) $(if $(PROFILE),--profile $(PROFILE),) up -d
	@$(DEV_COMPOSE) exec -T postgres sh -c 'until pg_isready -U teanode >/dev/null 2>&1; do sleep 1; done'
	@echo "postgres ready on 127.0.0.1:15432, minio on 127.0.0.1:19000, redis on 127.0.0.1:16379"

dev-down: ## Stop the dev services
	@$(DEV_COMPOSE) --profile full down

dev-logs: ## Follow the dev service logs
	@$(DEV_COMPOSE) logs -f

dev-shell: ## Print the command that puts the dev environment in your shell
	@echo "set -a; . ./$(DEV_ENVIRONMENT); set +a"

dev-clean: ## Stop the dev services and delete all development state
	@$(DEV_COMPOSE) --profile full down --volumes
	@rm -rf dev
	@echo "removed dev/ and the development volumes"

dev-backend: build ## Run the server against the dev database, setting it up if needed
	@scripts/dev-config.bash
	@set -a; . ./$(DEV_ENVIRONMENT); set +a; ./$(SERVER_BINARY) run

dev-frontend: $(WEB_DIR)/node_modules ## Run the dashboard dev server, proxying to the dev backend
	cd $(WEB_DIR) && $(NPM) run dev

# --- everything else --------------------------------------------------------

benchmark: ## Run benchmarks
	@$(GO) test -mod=vendor -bench=. $(GOPACKAGES)

coverage: test ## Generate an HTML coverage report
	@$(GO) tool cover -html=$(BUILD_DIR)/coverage.out -o $(BUILD_DIR)/coverage.html

watch: ## Rebuild on source change (requires inotifywait)
	@set -e; \
	while true; do \
		inotifywait --quiet --recursive --event modify --event delete --event move \
			--exclude '(^\./(\.git|vendor|build|web/node_modules)/)' .; \
		$(MAKE) format build || true; \
	done

check-catalogs: $(WEB_DIR)/node_modules ## Check the translations against the English catalog
	@cd $(WEB_DIR) && node scripts/check-catalogs.mjs

check-link-buttons: ## Fail on a button styled as a link that does not say why
	@node $(WEB_DIR)/scripts/check-link-buttons.mjs

check-button-colors: ## Fail on an iPhone button or row whose symbol and words are different colors
	@node ios/scripts/check-button-colors.mjs

check-row-symbols: ## Fail on an iPhone page row whose symbol is not in the shared column and the text color
	@node ios/scripts/check-row-symbols.mjs

check-row-taps: ## Fail on an iPhone list row where one press does several things
	@node ios/scripts/check-row-taps.mjs

check-presentations: ## Fail on an iPhone sheet or cover attached inside a list or a menu
	@node ios/scripts/check-presentations.mjs

check-tab-bars: ## Fail on an iPhone screen with a bottom bar of its own that leaves the tab bar showing
	@node ios/scripts/check-tab-bars.mjs

check-title-menus: ## Fail on an iPhone title menu attached without the small title it needs
	@node ios/scripts/check-title-menus.mjs

check-queries: $(WEB_DIR)/node_modules ## Validate the dashboard's GraphQL against a running server
	@cd $(WEB_DIR) && TEANODE_URL=$(or $(TEANODE_URL),http://127.0.0.1:8833) node scripts/check-queries.mjs

test-deployment: ## Bring the whole stack up in Docker and prove it works end to end
	@scripts/test-deployment.bash

docker: ## Build the container image, dashboard included
	@docker build -t $(DOCKER_TAG) -f deploy/Dockerfile \
		--build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) .

clean: ## Remove build artifacts
	rm -rf $(BUILD_DIR)
	rm -rf $(WEB_DIR)/node_modules
	rm -rf internal/frontend/static
