BUF := go run github.com/bufbuild/buf/cmd/buf@v1.76.0
IMAGE ?= edgerunner:latest
RUNNER_IMAGE ?= edgerunner-runner:latest
AGAINST ?= .git\#branch=main

GOIMPORTS := go run golang.org/x/tools/cmd/goimports@v0.54.0
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
# Go files outside hidden directories (.git, CI caches), Air's tmp/ and web/.
GO_FILES := find . \( -path './.*' -o -path ./tmp -o -path ./web \) -prune -o -type f -name '*.go' -print
# Hand-written Go files: generated bindings keep their generators' imports.
EDITED_GO_FILES := $(GO_FILES) | xargs grep -L '^// Code generated .* DO NOT EDIT\.$$'

.PHONY: generate proto proto-lint proto-breaking generate-check
generate: proto

# The pipeline runs check, cover, build and image; `make ci` runs them here.
.PHONY: ci check fmt fmt-check imports imports-check lint vet vuln
ci: check cover build image

check: fmt-check imports-check vet lint vuln generate-check

fmt:
	$(GO_FILES) | xargs gofmt -w

fmt-check:
	@out=$$($(GO_FILES) | xargs gofmt -l); \
	if [ -n "$$out" ]; then echo "Not formatted (run make fmt):"; echo "$$out"; exit 1; fi

imports:
	$(EDITED_GO_FILES) | xargs $(GOIMPORTS) -local edgerunner -w

imports-check:
	@out=$$($(EDITED_GO_FILES) | xargs $(GOIMPORTS) -local edgerunner -l); \
	if [ -n "$$out" ]; then echo "Imports not organized (run make imports):"; echo "$$out"; exit 1; fi

# The daemon inside the runner builds for Linux only.
lint:
	$(GOLANGCI_LINT) run ./...
	$(subst go run,go run -exec 'env GOOS=linux',$(GOLANGCI_LINT)) run ./runner/...

vet:
	go vet ./...
	go vet -tags contract ./tests/contract/
	GOOS=linux go vet ./runner/...

# Scans with the Go toolchain on PATH: update Go when the standard library
# is affected.
vuln:
	$(GOVULNCHECK) ./...

.PHONY: test test-race cover build
test:
	go test -count=1 ./...

test-race:
	go test -count=1 -race ./...

# Runs the tests once with the race detector and writes coverage.out.
cover:
	go test -count=1 -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

build:
	CGO_ENABLED=0 go build -trimpath -o bin/ ./cmd/...

# Build the production image (no Air, no Go toolchain).
.PHONY: image
image:
	docker build -t "$(IMAGE)" .

# Build the image of the runner containers, for the architecture of the Docker
# host unless DOCKER_DEFAULT_PLATFORM names another.
.PHONY: runner-image
runner-image:
	docker build -t "$(RUNNER_IMAGE)" -f runner/Dockerfile .

# Test real runners against a fake LLM endpoint. This needs Docker, but not
# the image, which it builds. RUNNER_CONTRACT_PARALLEL limits the containers
# at a time.
RUNNER_CONTRACT_PARALLEL ?= 4
.PHONY: runner-contract
runner-contract: runner-image
	RUNNER_IMAGE="$(RUNNER_IMAGE)" go test -count=1 -tags contract -parallel $(RUNNER_CONTRACT_PARALLEL) ./tests/contract/

proto:
	$(BUF) generate --path api --path internal/conf $(if $(OUT),--output "$(OUT)")
	$(BUF) generate --template buf.gen.runner.yaml --path internal/runner $(if $(OUT),--output "$(OUT)")

proto-lint:
	$(BUF) lint

proto-breaking:
	$(BUF) breaking --against "$(AGAINST)"

generate-check:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	$(MAKE) proto OUT="$$tmp"; \
	sh scripts/check-proto.sh "$$tmp"

# The dashboard in web/. These need Bun; web-e2e also needs Docker.
.PHONY: web-check web-e2e
web-check:
	cd web && bun install --frozen-lockfile && bun run check

web-e2e:
	cd web && bun install --frozen-lockfile && bun run test:e2e

.PHONY: db-migrate
db-migrate:
	go run ./cmd/migrate up

.PHONY: db-rollback
db-rollback:
	go run ./cmd/migrate down

.PHONY: db-seed
db-seed:
	go run ./cmd/seed

# What Compose runs on every start: migrates, updates the system roles and
# creates the administrator only while there is none.
.PHONY: db-setup
db-setup: db-migrate
	go run ./cmd/seed -first-admin

.PHONY: db-status
db-status:
	go run ./cmd/migrate status

# Leaves the runner image alone, which can take many minutes to rebuild.
.PHONY: dev
dev:
	docker compose build app setup web
	docker compose up

.PHONY: observability
observability:
	docker compose --profile observability up -d --wait

