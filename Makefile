GO ?= go
# Flutter SDK, pinned to 3.50.1 (ADR 0009); only the client targets need it.
FLUTTER ?= flutter
DART ?= dart
# Go test binaries run from the repo, not %TEMP% (Windows App Control blocks them there; ADR 0012).
GOTMP = mkdir -p .gotmp && TMP="$(CURDIR)/.gotmp" TEMP="$(CURDIR)/.gotmp"
# Load .env when present (local dev); CI passes the variables directly.
ENV = if [ -f .env ]; then set -a; . ./.env; set +a; fi

# Tool versions: the same pins run locally and in CI.
GOVULNCHECK_VERSION = v1.10.0
GITLEAKS_VERSION    = v8.30.1
# Coverage floor (software-testing skill) for domain/service packages.
COVER_FLOOR = 80
DOMAIN_PKGS = internal/auth internal/checks internal/devices internal/networks
# Branch a PR is compared against by changelog-check.
BASE ?= origin/main

.DEFAULT_GOAL := check

.PHONY: check ci fmt fmt-check vet lint tidy-check test test-integration api-check vuln secrets \
	changelog-check compose-check gen up down migrate run build clean client-gen client-check client-gen-check client-lint client-test web

check: fmt-check vet lint test
	@echo "check ok"

# Everything CI runs (needs `make up` for the integration tests).
ci: check tidy-check api-check test-integration vuln secrets compose-check
	@echo "ci ok"

fmt:
	@gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); [ -z "$$out" ] || { echo "gofmt needed:"; echo "$$out"; exit 1; }

vet:
	@$(GO) vet ./... && $(GO) vet -tags=integration ./...

lint:
	@golangci-lint run ./... && golangci-lint run --build-tags=integration ./...

tidy-check:
	@$(GO) mod tidy -diff >/dev/null || { echo "go.mod/go.sum not tidy: run go mod tidy"; exit 1; }

test:
	@$(GOTMP) $(GO) test -race -shuffle=on ./...

# Needs PostgreSQL (`make up`). Each test gets its own migrated schema.
# Runs unit + integration tests together and enforces the coverage floor.
test-integration:
	@$(ENV); export TEST_DATABASE_URL="$${TEST_DATABASE_URL:-$$DATABASE_URL}"; \
	if [ -z "$$TEST_DATABASE_URL" ]; then echo "TEST_DATABASE_URL or DATABASE_URL is required (see .env.example)"; exit 1; fi; \
	$(GOTMP) $(GO) test -race -shuffle=on -count=1 -tags=integration -coverprofile=.gotmp/coverage.out ./...
	@sh scripts/cover-check.sh .gotmp/coverage.out $(COVER_FLOOR) $(DOMAIN_PKGS)

# Contract lint + generated Go code is up to date with the contract.
api-check:
	@npx --yes @redocly/cli@2 lint --format=summary api/openapi.yaml
	@mkdir -p .gotmp && cd .gotmp && $(GO) tool oapi-codegen -config ../api/oapi-codegen.yaml ../api/openapi.yaml && \
	cmp -s api.gen.go ../internal/api/gen/api.gen.go || { echo "internal/api/gen is stale: run make gen"; exit 1; }

vuln:
	@$(GOTMP) $(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

# Secret scan of the git history (CI checks out the full history).
secrets:
	@$(GOTMP) $(GO) run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) git --redact --no-banner .

# Every PR with a visible effect records it under [Unreleased] in CHANGELOG.md.
# Run on a branch: make changelog-check (BASE=main when origin is not fetched).
changelog-check:
	@git diff --name-only $(BASE)...HEAD | grep -qx CHANGELOG.md || \
	{ echo "CHANGELOG.md not updated against $(BASE): add a line under [Unreleased] (or label the PR skip-changelog)"; exit 1; }

gen:
	@$(GOTMP) $(GO) generate ./...

# The compose file is valid; uses .env.example so it needs no secrets.
compose-check:
	@docker compose --env-file .env.example -f deploy/compose/docker-compose.yml config --quiet

up:
	@docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d --wait

down:
	@docker compose --env-file .env -f deploy/compose/docker-compose.yml down

migrate:
	@$(ENV); $(GOTMP) $(GO) run ./cmd/goops-server migrate

run:
	@$(ENV); $(GOTMP) $(GO) run ./cmd/goops-server

build:
	@$(GO) build -o bin/ ./cmd/...

clean:
	@rm -rf bin dist .gotmp client/build
	@find internal/platform/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +

# --- Web client (client/, ADR 0009) ---

# Regenerate the Dart API client from the contract (plain DTOs + Dio, no build_runner).
client-gen:
	@cd client && $(DART) run swagger_parser >/dev/null

# Format, analyze and test the client; fail when the generated client is stale.
client-check: client-gen-check client-lint client-test
	@echo "client-check ok"

# lib/api is what swagger_parser generates from api/openapi.yaml.
client-gen-check:
	@cd client && $(DART) run swagger_parser --check >/dev/null

client-lint:
	@cd client && $(DART) format --set-exit-if-changed --output=none lib/main.dart lib/core lib/design_system lib/features test
	@cd client && $(FLUTTER) analyze --no-pub

client-test:
	@cd client && $(FLUTTER) test --no-pub

# Release web build embedded into goops-server (run before `make build`).
web:
	@cd client && $(FLUTTER) build web --release --no-web-resources-cdn --csp --web-content-hash --no-source-maps >/dev/null
	@find internal/platform/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +
	@cp -R client/build/web/. internal/platform/webui/dist/
	@# The build targets the CanvasKit renderer: drop the skwasm/wimp renderers, debug symbols and source maps.
	@cd internal/platform/webui/dist && rm -f canvaskit/skwasm* canvaskit/wimp* flutter.js.map && find . -name "*.symbols" -delete
	@echo "web ok: internal/platform/webui/dist"
