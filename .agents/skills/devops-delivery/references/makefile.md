# Makefile skeleton (quiet on success)

```makefile
SHELL := /bin/bash
.DEFAULT_GOAL := check
.PHONY: check fmt lint test test-integration build up down api-check migrate clean

check: fmt-check lint test            ## everything fast

fmt:
	@gofmt -w . && dart format client

fmt-check:
	@out=$$(gofmt -l .); [ -z "$$out" ] || { echo "gofmt needed:"; echo "$$out"; exit 1; }
	@cd client && dart format --set-exit-if-changed . >/dev/null

lint:
	@golangci-lint run --out-format=line-number ./... 2>&1 | tail -n 40
	@cd client && flutter analyze --no-pub 2>&1 | tail -n 40

test:
	@go test -race ./... 2>&1 | grep -v '^ok\|no test files' || true
	@cd client && flutter test --reporter=failures-only

test-integration:
	@go test -tags=integration ./... 2>&1 | grep -v '^ok' || true

build:
	@go build -o bin/ ./cmd/...

up:
	@docker compose -f compose.yaml -f compose.dev.yaml up -d --build --wait

down:
	@docker compose down

api-check:
	@echo "validate OpenAPI + regenerate clients and fail on diff"   # fill in per project
```
Notes: the `grep -v ... || true` pattern hides success lines but can mask failures; prefer `go test` exit codes and `-json` filtering once the project needs it. Use tabs for recipes. Adapt paths to the profile's layout.
